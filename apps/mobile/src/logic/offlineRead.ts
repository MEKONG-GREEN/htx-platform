import { ApiClientError } from '@htx/api-client';
import { vi } from '@htx/shared';
import { withTimeout } from './timeout';

/** Có bản lưu trên máy mà máy chủ chưa trả lời sau chừng này thì mở bản lưu, không để người dùng chờ (sóng yếu). */
export const SLOW_READ_MS = 3_000;

/** Chưa có bản lưu thì chờ máy chủ tối đa chừng này rồi báo. */
export const READ_TIMEOUT_MS = 10_000;

/** Mất mạng và máy chưa từng tải dữ liệu này. */
export class NoOfflineCopyError extends Error {
  constructor(message: string = vi.offline.noCopy) {
    super(message);
    this.name = 'NoOfflineCopyError';
  }
}

/** Người dùng hoặc HTX đã đổi trong lúc chờ: bỏ kết quả, lần đọc sau lấy theo phiên mới. */
export class SessionChangedError extends Error {
  constructor() {
    super('session changed while reading');
    this.name = 'SessionChangedError';
  }
}

/** Mạng trả về thứ không phải dữ liệu của API (trang đăng nhập Wi-Fi công cộng, trang lỗi của proxy). */
class NotApiDataError extends Error {}

/**
 * Lỗi mà bản lưu trên máy dùng thay được: không gọi được máy chủ, máy chủ lỗi hay quá tải, phản hồi không phải JSON, và
 * 401 khi phiên còn trên máy (làm mới token không được vì mạng). Lỗi nghiệp vụ (403, 404, 422...) thì không.
 */
export function isUnreachable(err: unknown): boolean {
  if (!(err instanceof ApiClientError)) return true;
  return err.status < 400 || err.status >= 500 || [401, 408, 429].includes(err.status);
}

/** Máy chủ không trả lời gì (khác với trả lời là đang lỗi). */
export const isOffline = (err: unknown) => !(err instanceof ApiClientError) || err.status < 400;

/** Câu báo khi không tải được màn: thiếu bản lưu thì nói cách khắc phục, còn lại báo chung. */
export function loadErrorText(err: unknown): string {
  return err instanceof NoOfflineCopyError ? err.message : vi.form.loadFailed;
}

/** Như trên, cho màn mà câu báo của máy chủ có ích (thời tiết); lỗi mạng thì không đưa câu lỗi kỹ thuật ra màn hình. */
export const readErrorText = (err: unknown): string =>
  err instanceof ApiClientError && !isOffline(err) ? err.message : loadErrorText(err);

/** Không thử lại khi đã biết là mất mạng mà không có bản lưu; lỗi khác thử lại một lần. */
export function shouldRetryRead(failureCount: number, err: unknown): boolean {
  return !(err instanceof NoOfflineCopyError) && failureCount < 1;
}

/** Phản hồi không phải JSON được api-client trả nguyên Blob (hoặc undefined khi đọc trường của Blob). */
function assertApiData<T>(data: T): T {
  const blob = typeof Blob !== 'undefined' && data instanceof Blob;
  if (data === undefined || blob) throw new NotApiDataError('response is not API data');
  return data;
}

export interface NetworkReadDeps<T> {
  load: (signal: AbortSignal) => Promise<T>;
  save: (data: T) => Promise<void>;
  /** Vẫn là người dùng và HTX lúc bắt đầu đọc. */
  isCurrent: () => boolean;
}

/** Đọc từ máy chủ rồi lưu trên máy; quá READ_TIMEOUT_MS thì ném RequestTimeoutError. */
export async function readFromNetwork<T>(deps: NetworkReadDeps<T>): Promise<T> {
  const data = assertApiData(await withTimeout(deps.load, READ_TIMEOUT_MS));
  if (!deps.isCurrent()) throw new SessionChangedError();
  await deps.save(data);
  return data;
}

export interface OfflineReadDeps<T> extends NetworkReadDeps<T> {
  /** Bản lưu trên máy; undefined khi chưa có. */
  stored: () => Promise<T | undefined>;
  /**
   * Màn đang có dữ liệu (tải lại sau khi ghi, tải lại định kỳ): chờ máy chủ tới hạn, không lấy bản lưu sau SLOW_READ_MS,
   * kẻo bản lưu trước khi ghi bị coi là bản mới.
   */
  shown: boolean;
  /** Máy chủ trả lời sau khi đã mở bản lưu: đưa bản mới lên màn hình. */
  onLate: (data: T) => void;
}

/** Ưu tiên bản mới từ máy chủ; máy chủ trả lời chậm hoặc không gọi được thì dùng bản lưu trên máy. */
export async function readWithFallback<T>(deps: OfflineReadDeps<T>): Promise<T> {
  const request = readFromNetwork(deps);
  // Trả bản lưu rồi thì request có thể lỗi về sau: bắt sẵn để không thành lỗi không ai xử lý.
  let settled = false;
  const settle = () => {
    settled = true;
  };
  request.then(settle, settle);
  try {
    if (deps.shown) return await request;
    const first = await firstWithin(request, SLOW_READ_MS);
    if (first.done) return first.data;
    const copy = await deps.stored();
    // Máy chủ trả lời đúng lúc đang đọc bản lưu: dùng bản của máy chủ.
    if (copy === undefined || settled) return await request;
    if (!deps.isCurrent()) throw new SessionChangedError();
    // Lùi một nhịp để bản lưu lên màn trước, bản mới thay vào sau.
    void request.then((data) => setTimeout(() => deps.onLate(data), 0)).catch(() => undefined);
    return copy;
  } catch (err) {
    if (err instanceof SessionChangedError || !isUnreachable(err)) throw err;
    if (!deps.isCurrent()) throw new SessionChangedError();
    const copy = await deps.stored();
    if (copy !== undefined) return copy;
    throw isOffline(err) ? new NoOfflineCopyError() : err;
  }
}

async function firstWithin<T>(
  request: Promise<T>,
  ms: number,
): Promise<{ done: true; data: T } | { done: false }> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  const slow = new Promise<{ done: false }>((resolve) => {
    timer = setTimeout(() => resolve({ done: false }), ms);
  });
  try {
    return await Promise.race([request.then((data) => ({ done: true as const, data })), slow]);
  } finally {
    clearTimeout(timer);
  }
}
