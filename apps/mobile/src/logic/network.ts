import { ApiClientError } from '@htx/api-client';

/** Đầu câu lỗi mà `fetch` của Expo (expo/fetch, là fetch toàn cục từ SDK 58) đặt cho mọi lỗi mạng. */
const EXPO_FETCH_FAILED = 'fetch failed: ';

/**
 * Lỗi do không gọi được máy chủ. fetch chuẩn ném TypeError; fetch của Expo ném FetchError, kế thừa thẳng Error và không
 * được xuất ra để so bằng instanceof, nên nhận bằng đầu câu lỗi.
 */
export function isNetworkError(err: unknown): boolean {
  if (err instanceof TypeError) return true;
  return (
    err instanceof Error &&
    !(err instanceof ApiClientError) &&
    err.message.startsWith(EXPO_FETCH_FAILED)
  );
}
