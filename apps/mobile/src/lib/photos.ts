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

/** API xin link tải lên và báo đã lên theo chủ của ảnh. */
function apisFor(owner: string): {
  url: (id: string, headers: Record<string, string>) => Promise<string>;
  done: (id: string, headers: Record<string, string>) => Promise<unknown>;
} {
  if (owner.startsWith(RECEIPT)) {
    return {
      url: async (id, headers) => (await receiptPhotoUploadUrl(id, {}, { headers })).data.uploadUrl,
      done: (id, headers) => receiptPhotoUploaded(id, {}, { headers }),
    };
  }
  if (owner.startsWith(SAMPLE)) {
    return {
      url: async (id, headers) =>
        (await weighSamplePhotoUploadUrl(id, {}, { headers })).data.uploadUrl,
      done: (id, headers) => weighSamplePhotoUploaded(id, {}, { headers }),
    };
  }
  if (owner.startsWith(TASK)) {
    return {
      url: async (id, headers) => (await taskPhotoUploadUrl(id, {}, { headers })).data.uploadUrl,
      done: (id, headers) => taskPhotoUploaded(id, {}, { headers }),
    };
  }
  if (owner.startsWith(BATCH)) {
    return {
      url: async (id, headers) =>
        (await weighBatchPhotoUploadUrl(id, {}, { headers })).data.uploadUrl,
      done: (id, headers) => weighBatchPhotoUploaded(id, {}, { headers }),
    };
  }
  return {
    url: async (id, headers) => (await diaryPhotoUploadUrl(id, {}, { headers })).data.uploadUrl,
    done: (id, headers) => diaryPhotoUploaded(id, {}, { headers }),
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

/** Ảnh chờ tải lên của một bước (hiện "Chờ tải lên"). */
export async function queuedFor(stepId: string): Promise<{ id: string; uri: string }[]> {
  const d = await db();
  return d.getAllAsync<{ id: string; uri: string }>(
    'SELECT id, uri FROM photo_queue WHERE step_id = ? ORDER BY created_at',
    stepId,
  );
}

/**
 * Tải các ảnh đang chờ lên kho: xin link ký sẵn, PUT tệp, báo đã lên. Lỗi (mất mạng, khai báo chưa tới server) giữ
 * lại để lần sau; trả số ảnh đã tải.
 */
export async function uploadPending(): Promise<number> {
  const d = await db();
  const items = await d.getAllAsync<{ id: string; htx_id: string; step_id: string; uri: string }>(
    'SELECT id, htx_id, step_id, uri FROM photo_queue ORDER BY created_at',
  );
  let done = 0;
  for (const it of items) {
    const headers = { 'X-Htx-Id': it.htx_id };
    try {
      const file = new File(it.uri);
      if (file.exists) {
        const api = apisFor(it.step_id);
        const uploadUrl = await api.url(it.id, headers);
        const res = await file.upload(uploadUrl, {
          httpMethod: 'PUT',
          mimeType: 'image/jpeg',
          headers: { 'Content-Type': 'image/jpeg' },
        });
        if (res.status < 200 || res.status > 299) continue;
        await api.done(it.id, headers);
        file.delete();
      }
      await d.runAsync('DELETE FROM photo_queue WHERE id = ?', it.id);
      done++;
    } catch {
      // Giữ lại, thử lần sau (mất mạng hoặc khai báo ảnh còn trong outbox).
    }
  }
  return done;
}
