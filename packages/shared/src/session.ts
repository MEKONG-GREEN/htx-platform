/**
 * Refresh token bị API từ chối hẳn (sai, hết hạn, đã thu hồi, tài khoản bị khóa): chỉ khi đó mới xóa phiên. Lỗi mạng,
 * 5xx, 429 hay trang lỗi của proxy là trục trặc tạm thời; giữ refresh token để thử lại, không đăng xuất người dùng.
 */
export const refreshRejected = (status: number | null | undefined): boolean =>
  status === 400 || status === 401 || status === 403;

/** Thời gian giữ kết quả làm mới thành công cho request đến sau còn mang refresh token cũ. */
export const REFRESH_RESULT_KEEP_MS = 30_000;

/**
 * Gộp các lần làm mới cùng một refresh token trong một tiến trình: request đang chờ dùng chung một lần gọi API, kết quả
 * thành công được giữ thêm `keepMs` cho request đến sau mà trình duyệt chưa kịp lưu cookie mới. API thay refresh token
 * mỗi lần làm mới; nhiều lần gọi song song bằng token cũ thì chỉ một lần thành công, các lần còn lại bị từ chối và
 * người dùng bị đăng xuất. Lỗi không được giữ: lần sau gọi lại API.
 */
export function createRefreshDeduper<T>(
  keepMs: number = REFRESH_RESULT_KEEP_MS,
  now: () => number = Date.now,
): (refreshToken: string, refresh: () => Promise<T>) => Promise<T> {
  const entries = new Map<string, { promise: Promise<T>; until: number }>();
  return (refreshToken, refresh) => {
    const t = now();
    for (const [key, e] of entries) if (e.until <= t) entries.delete(key);
    const hit = entries.get(refreshToken);
    if (hit) return hit.promise;
    const promise = refresh();
    const entry = { promise, until: Number.POSITIVE_INFINITY };
    entries.set(refreshToken, entry);
    promise.then(
      () => {
        entry.until = now() + keepMs;
      },
      () => {
        if (entries.get(refreshToken) === entry) entries.delete(refreshToken);
      },
    );
    return promise;
  };
}
