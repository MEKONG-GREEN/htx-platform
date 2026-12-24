/**
 * Phiên bản dạng dữ liệu của bản đọc lưu trên máy (src/lib/readCache.ts). Tăng số này mỗi khi API đổi dạng dữ liệu mà
 * màn hình dùng khi mất mạng (thêm trường bắt buộc, đổi tên trường): app mới bỏ bản lưu của bản cũ, không cho sửa trên
 * dữ liệu thiếu trường rồi bị máy chủ từ chối.
 *  - 2: bước nhật ký, đợt thu có updatedAt (chống ghi đè khi làm việc mất mạng).
 */
export const READ_CACHE_VERSION = 2;

/** Khóa bản lưu: phiên bản, người đăng nhập, HTX đang làm việc, khóa truy vấn. */
export function readCacheKey(
  userId: string | null | undefined,
  htxId: string | null | undefined,
  key: readonly unknown[],
): string {
  return JSON.stringify([READ_CACHE_VERSION, userId ?? null, htxId ?? null, ...key]);
}

/** Đầu khóa chung của mọi bản lưu có khóa truy vấn bắt đầu bằng `key` (gồm cả chính khóa đó). */
export function readCachePrefix(
  userId: string | null | undefined,
  htxId: string | null | undefined,
  key: readonly unknown[],
): string {
  return readCacheKey(userId, htxId, key).slice(0, -1);
}

/** Đầu khóa của bản lưu phiên bản hiện tại; dòng không bắt đầu bằng chuỗi này là của bản app cũ. */
export const READ_CACHE_KEY_PREFIX = `[${READ_CACHE_VERSION},`;
