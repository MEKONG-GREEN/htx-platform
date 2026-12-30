import { ApiClientError } from '@htx/api-client';
import { vi } from '@htx/shared';
import { writeErrorText } from './conflict';

/**
 * Luật thuần của hàng đợi ảnh (src/lib/photos.ts), tách ra để test không cần SQLite, tệp hay mạng.
 */

/** Hạn cho một lần tải ảnh lên kho: quá hạn thì hủy, giữ ảnh lại để lần sau, không giữ cả hàng đợi mãi. */
export const PHOTO_UPLOAD_TIMEOUT_MS = 60_000;

/** Một ảnh trong hàng đợi trên máy. owner là chủ ảnh (id bước nhật ký, hoặc "task:<id>", "receipt:<id>"...). */
export interface QueuedPhoto {
  id: string;
  htxId: string;
  owner: string;
  uri: string;
}

/** Đầu chuỗi owner của ảnh kết quả việc được giao; máy chủ chỉ nhận tệp từ đúng người đã khai báo ảnh. */
export const TASK_OWNER = 'task:';

/** Ảnh không rõ ai chụp mà máy chủ báo không phải của người đang đăng nhập: chờ đúng người, không phải lỗi để báo. */
export class NotMyPhotoError extends Error {}

/** Các thao tác thật (tệp, SQLite, API) mà hàng đợi cần. */
export interface PhotoQueueDeps {
  /** Phiên đăng nhập còn là phiên lúc bắt đầu; không thì dừng. */
  keepGoing: () => boolean;
  exists: (it: QueuedPhoto) => boolean;
  /** Máy chủ báo không còn ảnh này và sẽ không bao giờ nhận: bỏ, không chờ mãi. */
  isGone: (it: QueuedPhoto, err: unknown) => boolean;
  uploadUrl: (it: QueuedPhoto) => Promise<string>;
  /** PUT tệp lên link ký sẵn, trả mã HTTP. */
  put: (it: QueuedPhoto, url: string) => Promise<number>;
  markUploaded: (it: QueuedPhoto) => Promise<void>;
  deleteFile: (it: QueuedPhoto) => void;
  remove: (it: QueuedPhoto) => Promise<void>;
  /** Ghi lý do ảnh chưa tải được để màn hiện cho người dùng; null là chỉ cần chờ (mất mạng...). */
  failed: (it: QueuedPhoto, reason: string | null) => Promise<void>;
}

/**
 * Lý do ảnh chưa tải được để hiện cho người dùng. Chỉ nói khi máy chủ trả lỗi thật; mất mạng, quá hạn, chờ đăng nhập lại
 * (401) hay khai báo ảnh còn trong hàng đợi ghi nên máy chủ chưa biết ảnh (404) thì chờ là được, trả null.
 */
export function photoFailureText(err: unknown): string | null {
  if (!(err instanceof ApiClientError) || err.status === 401 || err.status === 404) return null;
  return writeErrorText(err) || vi.error.INTERNAL_ERROR;
}

async function dropPhoto(it: QueuedPhoto, deps: PhotoQueueDeps): Promise<void> {
  await deps.remove(it);
  deps.deleteFile(it);
}

/**
 * Tải lần lượt các ảnh đang chờ. Ảnh nào lỗi (mất mạng, kho không tới được, khai báo ảnh chưa tới máy chủ) thì giữ lại
 * cho lần sau và đi tiếp ảnh kế, để một ảnh hỏng không chặn các ảnh sau. Trả số ảnh đã xong.
 */
export async function drainPhotoQueue(
  items: readonly QueuedPhoto[],
  deps: PhotoQueueDeps,
): Promise<number> {
  let done = 0;
  for (const it of items) {
    if (!deps.keepGoing()) break;
    try {
      if (deps.exists(it)) {
        const url = await deps.uploadUrl(it);
        const status = await deps.put(it, url);
        if (status < 200 || status > 299) {
          await deps.failed(it, vi.error.PHOTO_STORAGE_UNAVAILABLE);
          continue;
        }
        await deps.markUploaded(it);
        try {
          deps.deleteFile(it);
        } catch {
          // Ảnh đã lên kho: không xóa được bản trên máy thì bỏ qua, không tải lại.
        }
      }
      await deps.remove(it);
      done++;
    } catch (err) {
      if (deps.isGone(it, err)) {
        await dropPhoto(it, deps).catch(() => undefined);
        continue;
      }
      // Giữ lại, lần sau thử tiếp. Không ghi được lý do (SQLite lỗi) cũng không chặn ảnh kế.
      await deps.failed(it, photoFailureText(err)).catch(() => undefined);
    }
  }
  return done;
}

/** Lý do hiện dưới lưới ảnh: của ảnh đầu tiên có lỗi máy chủ, không có thì null. */
export const waitingReason = (photos: readonly { lastError: string | null }[]): string | null =>
  photos.find((p) => p.lastError !== null)?.lastError ?? null;

export { withTimeout } from './timeout';
