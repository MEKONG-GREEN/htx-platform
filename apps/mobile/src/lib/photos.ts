import * as Crypto from 'expo-crypto';
import { Directory, File, Paths } from 'expo-file-system';
import { ImageManipulator, SaveFormat } from 'expo-image-manipulator';
import * as ImagePicker from 'expo-image-picker';
import {
  ApiClientError,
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
  NotMyPhotoError,
  PHOTO_UPLOAD_TIMEOUT_MS,
  TASK_OWNER as TASK,
  withTimeout,
  type QueuedPhoto,
} from '@/logic/photoQueue';
import { OUTBOX_SEND_TIMEOUT_MS, ownedBy } from '@/logic/outbox';
import { SessionChangedError } from '@/logic/offlineRead';
import { localDb } from './db';
import { emitQueueChange } from './queueEvents';
import { loadSession, sessionGeneration } from './session';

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

function folder(): Directory {
  const dir = new Directory(Paths.document, 'nhat-ky-anh');
  dir.create({ idempotent: true, intermediates: true });
  return dir;
}

/**
 * Đường dẫn hiện tại của ảnh đã lưu. iOS đổi đường dẫn thư mục app sau khi cập nhật app, nên dựng lại từ tên tệp thay vì
 * tin đường dẫn đã ghi.
 */
const currentUri = (uri: string): string =>
  new File(folder(), uri.slice(uri.lastIndexOf('/') + 1)).uri;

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

/** Xóa tệp ảnh của các thao tác đã bỏ; tệp không còn thì thôi. */
export function deletePhotoFiles(uris: readonly string[]): void {
  for (const uri of uris) {
    try {
      new File(currentUri(uri)).delete();
    } catch {
      // Không xóa được tệp thì chỉ tốn chỗ, không ảnh hưởng dữ liệu.
    }
  }
}

interface PhotoRow {
  id: string;
  user_id: string | null;
  htx_id: string;
  step_id: string;
  uri: string;
  last_error: string | null;
  op_status: string | null;
  op_error: string | null;
}

/**
 * Ảnh không rõ ai chụp mà máy chủ báo không phải của người này ("<người>:<ảnh>"): ẩn với họ trong lần mở app này, giữ
 * trên máy cho đúng người chụp.
 */
const notMine = new Set<string>();
const claimKey = (userId: string, photoId: string) => `${userId}:${photoId}`;

/** Ảnh trên máy của người đang đăng nhập kèm trạng thái thao tác khai báo ảnh, cũ trước. */
async function myPhotos(): Promise<PhotoRow[]> {
  const s = await loadSession();
  if (!s) return [];
  const who = { userId: s.user.id, htxIds: s.memberships.map((m) => m.htxId) };
  const d = await localDb();
  const rows = await d.getAllAsync<PhotoRow>(
    `SELECT p.id, p.user_id, p.htx_id, p.step_id, p.uri, p.last_error,
       o.status AS op_status, o.last_error AS op_error
     FROM photo_queue p LEFT JOIN outbox o ON o.id = p.op_id
     ORDER BY p.rowid`,
  );
  return rows
    .filter(
      (r) =>
        ownedBy({ userId: r.user_id, htxId: r.htx_id }, who) &&
        !notMine.has(claimKey(who.userId, r.id)),
    )
    .map((r) => ({ ...r, uri: currentUri(r.uri) }));
}

/** Ảnh trên máy chờ tải lên; lastError là lý do lần gửi gần nhất hỏng (null: chỉ cần chờ có mạng). */
export interface WaitingPhoto {
  id: string;
  uri: string;
  lastError: string | null;
  /** Máy chủ đã nhận khai báo ảnh và bản đọc trên máy đã tính ảnh này. */
  declared: boolean;
}

/** Ảnh chờ tải lên của một bước (hiện "Chờ tải lên" kèm lý do nếu máy chủ trả lỗi). */
export async function queuedFor(stepId: string): Promise<WaitingPhoto[]> {
  return (await myPhotos())
    .filter((r) => r.step_id === stepId)
    .map((r) => ({
      id: r.id,
      uri: r.uri,
      lastError: r.op_status === 'failed' ? r.op_error : r.last_error,
      declared: r.op_status === null,
    }));
}

/** Số ảnh đang chờ để hiện ở trang chủ; ảnh của thao tác lỗi đã báo ở phần lỗi. */
export async function waitingPhotoCount(): Promise<number> {
  return (await myPhotos()).filter((r) => r.op_status !== 'failed').length;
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
  const generation = sessionGeneration();
  const me = (await loadSession())?.user.id;
  const d = await localDb();
  // Khai báo ảnh chưa tới máy chủ thì chưa tải tệp: máy chủ chưa biết ảnh này.
  const rows = (await myPhotos()).filter(
    (r) => r.op_status !== 'pending' && r.op_status !== 'failed',
  );
  const items: QueuedPhoto[] = rows.map((r) => ({
    id: r.id,
    htxId: r.htx_id,
    owner: r.step_id,
    uri: r.uri,
  }));
  const unclaimed = new Set(rows.filter((r) => r.user_id === null).map((r) => r.id));
  const refuse = (it: QueuedPhoto, err: unknown): never => {
    const others =
      me !== undefined &&
      sameSession() &&
      unclaimed.has(it.id) &&
      it.owner.startsWith(TASK) &&
      err instanceof ApiClientError &&
      err.status === 403;
    if (!others) throw err;
    notMine.add(claimKey(me, it.id));
    throw new NotMyPhotoError();
  };
  const headers = (it: QueuedPhoto) => ({ 'X-Htx-Id': it.htxId });
  const sameSession = () => generation === sessionGeneration();
  const done = await drainPhotoQueue(items, {
    // Đăng xuất giữa chừng: không tải ảnh của người cũ bằng token của người mới.
    keepGoing: sameSession,
    exists: (it) => new File(it.uri).exists,
    // Cuộn đã được cân lại: máy chủ thay lần cân cũ cùng ảnh của nó. Đã đổi phiên thì 404 có thể chỉ vì người đang đăng
    // nhập không thấy lô đó.
    isGone: (it, err) =>
      sameSession() &&
      it.owner.startsWith(SAMPLE) &&
      err instanceof ApiClientError &&
      err.status === 404,
    // Xin link và báo đã lên cũng có hạn chờ: một lần gọi treo không được chặn cả hàng đợi ảnh đến khi mở lại app.
    uploadUrl: (it) =>
      withTimeout(
        (signal) => apisFor(it.owner).url(it.id, { headers: headers(it), signal }),
        OUTBOX_SEND_TIMEOUT_MS,
      ).catch((err: unknown) => refuse(it, err)),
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
      // Tải tệp có thể lâu: đã đổi phiên thì để người chụp báo ở lần sau.
      if (!sameSession()) throw new SessionChangedError();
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
  if (items.length > 0) emitQueueChange();
  return done;
}
