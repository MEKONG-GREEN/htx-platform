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

/** Các thao tác thật (tệp, SQLite, API) mà hàng đợi cần. */
export interface PhotoQueueDeps {
  exists: (it: QueuedPhoto) => boolean;
  uploadUrl: (it: QueuedPhoto) => Promise<string>;
  /** PUT tệp lên link ký sẵn, trả mã HTTP. */
  put: (it: QueuedPhoto, url: string) => Promise<number>;
  markUploaded: (it: QueuedPhoto) => Promise<void>;
  deleteFile: (it: QueuedPhoto) => void;
  remove: (it: QueuedPhoto) => Promise<void>;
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
    try {
      if (deps.exists(it)) {
        const url = await deps.uploadUrl(it);
        const status = await deps.put(it, url);
        if (status < 200 || status > 299) continue;
        await deps.markUploaded(it);
        try {
          deps.deleteFile(it);
        } catch {
          // Ảnh đã lên kho: không xóa được bản trên máy thì bỏ qua, không tải lại.
        }
      }
      await deps.remove(it);
      done++;
    } catch {
      // Giữ lại, lần sau thử tiếp.
    }
  }
  return done;
}

export { withTimeout } from './timeout';
