import * as Crypto from 'expo-crypto';
import { Directory, File, Paths } from 'expo-file-system';
import { ImageManipulator, SaveFormat } from 'expo-image-manipulator';
import * as ImagePicker from 'expo-image-picker';
import * as SQLite from 'expo-sqlite';
import {
  diaryPhotoUploaded,
  diaryPhotoUploadUrl,
  receiptPhotoUploaded,
  taskPhotoUploaded,
  taskPhotoUploadUrl,
  receiptPhotoUploadUrl,
  weighBatchPhotoUploaded,
  weighBatchPhotoUploadUrl,
  weighSamplePhotoUploaded,
  weighSamplePhotoUploadUrl,
  type PhotoInput,
} from '@htx/api-client';
import {
  drainPhotoQueue,
  PHOTO_UPLOAD_TIMEOUT_MS,
  withTimeout,
  type QueuedPhoto,
} from '@/logic/photoQueue';
import { OUTBOX_SEND_TIMEOUT_MS } from '@/logic/outbox';

/**
 * Hàng đợi ảnh nhật ký (FN-15 BR-06, G4-11). Chụp ảnh → nén cạnh dài 1.600 px (~500 KB, quyết định 08/12) → giữ tệp
 * trong thư mục app. Khai báo ảnh (id, thời gian chụp, GPS) đi qua outbox như mọi thao tác ghi, nên bước bắt buộc ảnh
 * xác nhận được cả khi mất mạng; tệp tải lên kho sau bằng link ký sẵn, xong thì xóa bản trên máy.
 *
 * Ảnh hóa đơn phiếu nhập (G5-13) dùng chung hàng đợi: cột step_id giữ "receipt:<id phiếu>" để chọn đúng API tải lên.
 * Ảnh cuộn cân mẫu và ảnh hiện trường của lô (FN-23, G6) dùng "sample:<id lô>" và "batch:<id lô>".
 * Ảnh kết quả việc được giao (FN-25, G7) dùng "task:<id việc>".
 */

const RECEIPT = 'receipt:';
const SAMPLE = 'sample:';
const BATCH = 'batch:';
const TASK = 'task:';

/** Chủ của ảnh hóa đơn trong hàng đợi. */
export const receiptOwner = (receiptId: string) => `${RECEIPT}${receiptId}`;
/** Chủ của ảnh cuộn mẫu, ảnh hiện trường của lô cân trong hàng đợi. */
export const sampleOwner = (batchId: string) => `${SAMPLE}${batchId}`;
export const batchOwner = (batchId: string) => `${BATCH}${batchId}`;
/** Chủ của ảnh kết quả việc được giao trong hàng đợi. */
export const taskOwner = (taskId: string) => `${TASK}${taskId}`;

/** Tùy chọn gọi API ảnh: header HTX và tín hiệu hủy khi quá hạn. */
interface CallOpts {
  headers: Record<string, string>;
  signal: AbortSignal;
}

/** API xin link tải lên và báo đã lên theo chủ của ảnh. */
function apisFor(owner: string): {
  url: (id: string, o: CallOpts) => Promise<string>;
  done: (id: string, o: CallOpts) => Promise<unknown>;
} {
  if (owner.startsWith(RECEIPT)) {
    return {
      url: async (id, o) => (await receiptPhotoUploadUrl(id, {}, o)).data.uploadUrl,
      done: (id, o) => receiptPhotoUploaded(id, {}, o),
    };
  }
  if (owner.startsWith(SAMPLE)) {
    return {
      url: async (id, o) => (await weighSamplePhotoUploadUrl(id, {}, o)).data.uploadUrl,
      done: (id, o) => weighSamplePhotoUploaded(id, {}, o),
    };
  }
  if (owner.startsWith(TASK)) {
    return {
      url: async (id, o) => (await taskPhotoUploadUrl(id, {}, o)).data.uploadUrl,
      done: (id, o) => taskPhotoUploaded(id, {}, o),
    };
  }
  if (owner.startsWith(BATCH)) {
    return {
      url: async (id, o) => (await weighBatchPhotoUploadUrl(id, {}, o)).data.uploadUrl,
      done: (id, o) => weighBatchPhotoUploaded(id, {}, o),
    };
  }
  return {
    url: async (id, o) => (await diaryPhotoUploadUrl(id, {}, o)).data.uploadUrl,
    done: (id, o) => diaryPhotoUploaded(id, {}, o),
  };
}

let dbPromise: Promise<SQLite.SQLiteDatabase> | null = null;

function db() {
  dbPromise ??= SQLite.openDatabaseAsync('htx.db').then(async (d) => {
    await d.execAsync(`
      CREATE TABLE IF NOT EXISTS photo_queue (
        id TEXT PRIMARY KEY NOT NULL,
        htx_id TEXT NOT NULL,
        step_id TEXT NOT NULL,
        uri TEXT NOT NULL,
        created_at TEXT NOT NULL
      );
    `);
    // Bảng tạo từ bản trước chưa có cột lý do chưa tải được.
    const cols = await d.getAllAsync<{ name: string }>('PRAGMA table_info(photo_queue)');
    if (!cols.some((c) => c.name === 'last_error')) {
      await d.execAsync('ALTER TABLE photo_queue ADD COLUMN last_error TEXT');
    }
    return d;
  });
  return dbPromise;
}

function folder(): Directory {
  const dir = new Directory(Paths.document, 'nhat-ky-anh');
  dir.create({ idempotent: true, intermediates: true });
  return dir;
}

export type Shot =
  { status: 'ok'; input: PhotoInput; uri: string } | { status: 'denied' | 'canceled' };

/** Chụp và nén một ảnh; trả nội dung khai báo (id tạo trên máy, thời gian chụp, GPS nếu có). */
export async function takePhoto(gps: { lat: string; lng: string } | null): Promise<Shot> {
  const perm = await ImagePicker.requestCameraPermissionsAsync();
  if (!perm.granted) return { status: 'denied' };
  const res = await ImagePicker.launchCameraAsync({ mediaTypes: ['images'], quality: 1 });
  if (res.canceled) return { status: 'canceled' };
  const asset = res.assets[0];
  if (!asset) return { status: 'canceled' };
  const ctx = ImageManipulator.manipulate(asset.uri);
  if (asset.width >= asset.height) ctx.resize({ width: Math.min(asset.width, 1600) });
  else ctx.resize({ height: Math.min(asset.height, 1600) });
  const img = await (await ctx.renderAsync()).saveAsync({ compress: 0.7, format: SaveFormat.JPEG });
  const id = Crypto.randomUUID();
  const file = new File(img.uri);
  const dest = new File(folder(), `${id}.jpg`);
  file.moveSync(dest);
  return {
    status: 'ok',
    uri: dest.uri,
    input: {
      id,
      takenAt: new Date().toISOString(),
      ...(gps ? { lat: gps.lat, lng: gps.lng } : {}),
    },
  };
}

/** Ghi tệp vào hàng đợi tải lên (sau khi khai báo ảnh đã vào outbox). */
export async function queueUpload(htxId: string, stepId: string, photoId: string, uri: string) {
  const d = await db();
  await d.runAsync(
    'INSERT OR IGNORE INTO photo_queue (id, htx_id, step_id, uri, created_at) VALUES (?, ?, ?, ?, ?)',
    photoId,
    htxId,
    stepId,
    uri,
    new Date().toISOString(),
  );
}

/** Ảnh trên máy chờ tải lên; lastError là lý do lần tải gần nhất hỏng (null: chỉ cần chờ có mạng). */
export interface WaitingPhoto {
  id: string;
  uri: string;
  lastError: string | null;
}

/** Ảnh chờ tải lên của một bước (hiện "Chờ tải lên" kèm lý do nếu máy chủ trả lỗi). */
export async function queuedFor(stepId: string): Promise<WaitingPhoto[]> {
  const d = await db();
  return d.getAllAsync<WaitingPhoto>(
    'SELECT id, uri, last_error AS lastError FROM photo_queue WHERE step_id = ? ORDER BY created_at',
    stepId,
  );
}

let uploading: Promise<number> | null = null;
let again = false;

/**
 * Tải các ảnh đang chờ lên kho: xin link ký sẵn, PUT tệp, báo đã lên. Ảnh lỗi (mất mạng, kho không tới được, khai báo
 * chưa tới server) giữ lại cho lần sau và không chặn các ảnh khác; useOutboxSync gọi lại khi mở app, quay lại app và
 * định kỳ. Chỉ chạy một lượt một lúc: gọi trong lúc đang chạy thì chạy thêm một lượt ngay sau, để ảnh vừa xếp hàng
 * không phải chờ lần định kỳ. Trả số ảnh đã tải.
 */
export function uploadPending(): Promise<number> {
  if (uploading) {
    again = true;
    return uploading;
  }
  uploading = (async () => {
    let total = 0;
    try {
      do {
        again = false;
        total += await uploadOnce();
      } while (again);
    } finally {
      // Bỏ cờ ngay sau lần kiểm `again` cuối, không chờ tới lượt microtask sau: lệnh gọi tới sau đó chạy lượt mới.
      uploading = null;
    }
    return total;
  })();
  return uploading;
}

async function uploadOnce(): Promise<number> {
  const d = await db();
  const rows = await d.getAllAsync<{ id: string; htx_id: string; step_id: string; uri: string }>(
    'SELECT id, htx_id, step_id, uri FROM photo_queue ORDER BY created_at',
  );
  const items: QueuedPhoto[] = rows.map((r) => ({
    id: r.id,
    htxId: r.htx_id,
    owner: r.step_id,
    uri: r.uri,
  }));
  const headers = (it: QueuedPhoto) => ({ 'X-Htx-Id': it.htxId });
  return drainPhotoQueue(items, {
    exists: (it) => new File(it.uri).exists,
    // Xin link và báo đã lên cũng có hạn chờ: một lần gọi treo không được chặn cả hàng đợi ảnh đến khi mở lại app.
    uploadUrl: (it) =>
      withTimeout(
        (signal) => apisFor(it.owner).url(it.id, { headers: headers(it), signal }),
        OUTBOX_SEND_TIMEOUT_MS,
      ),
    put: async (it, url) => {
      const res = await withTimeout(
        (signal) =>
          new File(it.uri).upload(url, {
            httpMethod: 'PUT',
            mimeType: 'image/jpeg',
            headers: { 'Content-Type': 'image/jpeg' },
            // Phiên nền của iOS có thể hoãn rất lâu: tải ngay khi app đang mở, quá hạn thì hủy và thử lại sau.
            sessionType: 'foreground',
            signal,
          }),
        PHOTO_UPLOAD_TIMEOUT_MS,
      );
      return res.status;
    },
    markUploaded: async (it) => {
      await withTimeout(
        (signal) => apisFor(it.owner).done(it.id, { headers: headers(it), signal }),
        OUTBOX_SEND_TIMEOUT_MS,
      );
    },
    deleteFile: (it) => new File(it.uri).delete(),
    remove: async (it) => {
      await d.runAsync('DELETE FROM photo_queue WHERE id = ?', it.id);
    },
    failed: async (it, reason) => {
      await d.runAsync('UPDATE photo_queue SET last_error = ? WHERE id = ?', reason, it.id);
    },
  });
}
