import { ApiClientError } from '@htx/api-client';
import { vi, type ErrorCode } from '@htx/shared';
import { isNetworkError } from './network';
import { RequestTimeoutError } from './timeout';

/**
 * Luật thuần của hàng đợi ghi (src/lib/outbox.ts), tách ra để test không cần SQLite.
 */

/**
 * Thời gian chờ tối đa mỗi lần gửi một thao tác ghi. Máy chủ không trả lời trong khoảng này (sóng yếu, máy chủ treo)
 * thì coi như mất mạng: giữ trong hàng đợi, báo "đã lưu trên máy", gửi lại sau cùng Idempotency-Key nên không trùng.
 */
export const OUTBOX_SEND_TIMEOUT_MS = 10_000;

/** Khoảng tự gửi lại hàng đợi khi app đang mở (mất mạng rồi có lại thì lần kế tiếp sẽ gửi được). */
export const OUTBOX_RETRY_MS = 30_000;

/**
 * Số lần gửi tối đa khi máy chủ lỗi 5xx. Quá số này mục chuyển sang 'failed' để không chặn các mục sau mãi; mất mạng
 * thì không tính, vì có mạng lại là gửi được.
 */
export const OUTBOX_MAX_SERVER_TRIES = 5;

/** Số lần gửi tối đa khi lỗi không rõ (không phải mất mạng, không có mã HTTP), ví dụ app lỗi khi đọc response. */
export const OUTBOX_MAX_UNKNOWN_TRIES = 20;

/**
 * Mục hỏng liên tục (401, 429, lỗi không rõ; không kể mất mạng, hết thời gian chờ) quá khoảng này thì chuyển sang 'failed': hàng đợi gửi theo
 * thứ tự nên mục đứng đầu hỏng sẽ giữ mọi thao tác sau mãi, người dùng không biết.
 */
export const OUTBOX_STUCK_AFTER_MS = 24 * 60 * 60 * 1000;

/** Lỗi 4xx gửi lại sau là được: hết phiên, máy chủ hết hạn chờ, quá nhiều yêu cầu. */
const RETRYABLE_STATUS: readonly number[] = [401, 408, 429];

/** Lỗi 4xx còn lại là dữ liệu sai hoặc không có quyền: gửi lại cũng hỏng, không giữ trong hàng đợi. */
export const isPermanentStatus = (status: number) =>
  status >= 400 && status < 500 && !RETRYABLE_STATUS.includes(status);

/** Mã lỗi 409 khi máy chủ còn đang xử lý lần gửi trước cùng Idempotency-Key: gửi lại sau là được, không phải lỗi hẳn. */
const IN_PROGRESS: ErrorCode = 'REQUEST_IN_PROGRESS';

/**
 * Mã lỗi 503 khi kho ảnh của máy chủ không dùng được (ký hợp đồng cần lưu ảnh chữ ký). Máy chủ chưa ghi gì, và kho
 * thường hỏng lâu: báo ngay cho người dùng, không giữ trong hàng đợi để khỏi chặn các thao tác sau.
 */
const NO_STORAGE: ErrorCode = 'PHOTO_STORAGE_UNAVAILABLE';

/**
 * Lỗi phải báo ngay cho người dùng (dữ liệu sai, không có quyền, kho ảnh hỏng): bỏ khỏi hàng đợi hoặc chuyển 'failed'.
 * 409 "đang xử lý" thì không tính, vì lần gửi trước có thể vẫn đang lưu trên máy chủ.
 */
export const isPermanentError = (err: unknown): err is ApiClientError =>
  err instanceof ApiClientError &&
  err.code !== IN_PROGRESS &&
  (err.code === NO_STORAGE || isPermanentStatus(err.status));

/**
 * Loại lỗi khi gửi: mất mạng thật (isNetworkError), máy chủ đang xử lý lần gửi trước (busy), kho ảnh của máy chủ
 * hỏng (storage), API trả mã HTTP, hoặc lỗi khác không rõ.
 */
export type OutboxFailure =
  | { kind: 'offline' }
  | { kind: 'timeout' }
  | { kind: 'busy' }
  | { kind: 'storage' }
  | { kind: 'http'; status: number }
  | { kind: 'unknown' };

export function classifyFailure(err: unknown): OutboxFailure {
  if (err instanceof ApiClientError && err.code === IN_PROGRESS) return { kind: 'busy' };
  if (err instanceof ApiClientError && err.code === NO_STORAGE) return { kind: 'storage' };
  // 408: proxy hoặc máy chủ không nhận hết yêu cầu kịp (sóng yếu, gửi chậm). Cùng loại với hết thời gian chờ trên máy:
  // không tính lần gửi, không chuyển 'failed' sau OUTBOX_STUCK_AFTER_MS khi người dùng ở chỗ sóng yếu lâu.
  if (err instanceof ApiClientError && err.status === 408) return { kind: 'timeout' };
  if (err instanceof ApiClientError) return { kind: 'http', status: err.status };
  if (err instanceof RequestTimeoutError) return { kind: 'timeout' };
  if (isNetworkError(err)) return { kind: 'offline' };
  return { kind: 'unknown' };
}

/**
 * Lỗi do mạng (mất mạng, quá thời gian chờ vì sóng yếu): không phải lỗi của mục, có sóng tốt lại là gửi được.
 */
export const isNetworkFailure = (failure: OutboxFailure) =>
  failure.kind === 'offline' || failure.kind === 'timeout';

/**
 * Vì sao thao tác còn nằm trên máy: do mạng, máy chủ trả lỗi dù mạng bình thường, hay một mục trước của cùng bản ghi
 * chưa gửi được (src/logic/outboxRefs.ts).
 */
export type QueuedReason = 'offline' | 'server' | 'held';

export const queuedReason = (failure: OutboxFailure): QueuedReason =>
  isNetworkFailure(failure) ? 'offline' : 'server';

/** Câu báo thao tác đã xếp hàng chờ, nói đúng nguyên nhân. */
export const queuedText = (reason: QueuedReason): string =>
  ({ offline: vi.form.queued, server: vi.form.queuedServer, held: vi.form.queuedHeld })[reason];

/** Mục đã gửi giữ lại để hiện tối đa bấy lâu nếu không có bản đọc nào thay được nó. */
export const OUTBOX_KEEP_SENT_MS = 7 * 24 * 60 * 60 * 1000;

/** Lần thử được tính vào giới hạn: lỗi do mạng không tính. */
export const countsAsAttempt = (failure: OutboxFailure) => !isNetworkFailure(failure);

/**
 * Mốc mục bắt đầu hỏng (ISO, lỗi không do mạng đầu tiên); giữ mốc cũ nếu đã có. Lỗi do mạng (kể cả quá thời gian
 * chờ) không đặt mốc: sóng yếu nhiều ngày không được làm mục chuyển 'failed' rồi các thao tác sau gửi trước nó. Máy chủ
 * treo khi xử lý mục thì lần gửi lại cùng Idempotency-Key nhận 409 REQUEST_IN_PROGRESS (busy), lỗi đó vẫn đặt mốc.
 */
export function stuckSinceAfter(
  failure: OutboxFailure,
  prev: string | null,
  now: Date,
): string | null {
  if (prev !== null || isNetworkFailure(failure)) return prev;
  return now.toISOString();
}

/**
 * Trạng thái của mục sau một lần gửi lỗi. `item.attempts` là số lần đã thử (không kể lỗi do mạng) trước lần này,
 * `item.stuckSince` là mốc bắt đầu hỏng trước lần này.
 */
export function afterFailure(
  failure: OutboxFailure,
  item: { attempts: number; stuckSince: string | null },
  now: Date,
): 'pending' | 'failed' {
  if (isNetworkFailure(failure)) return 'pending';
  if (failure.kind === 'storage') return 'failed';
  const tries = item.attempts + 1;
  if (failure.kind === 'http') {
    if (isPermanentStatus(failure.status)) return 'failed';
    if (failure.status >= 500 && tries >= OUTBOX_MAX_SERVER_TRIES) return 'failed';
  }
  if (failure.kind === 'unknown' && tries >= OUTBOX_MAX_UNKNOWN_TRIES) return 'failed';
  const since = stuckSinceAfter(failure, item.stuckSince, now);
  if (since !== null && now.getTime() - Date.parse(since) >= OUTBOX_STUCK_AFTER_MS) return 'failed';
  return 'pending';
}

export interface OutboxOwner {
  userId: string;
  htxIds: readonly string[];
}

/**
 * Mục thuộc người đang đăng nhập. Mục ghi trước khi hàng đợi lưu người tạo (userId null) chỉ nhận khi HTX của mục là
 * HTX của người này, để không gửi thao tác của người khác bằng tài khoản đang đăng nhập.
 */
export function ownedBy(
  item: { userId: string | null; htxId: string },
  owner: OutboxOwner,
): boolean {
  if (item.userId !== null) return item.userId === owner.userId;
  return owner.htxIds.includes(item.htxId);
}

/**
 * Vòng flush() gửi tiếp mục kế được không: phiên vẫn là phiên lúc bắt đầu vòng gửi (không đăng xuất, đăng nhập lại
 * giữa chừng) và mục thuộc người đang đăng nhập. Không thì dừng, để không gửi mục của A bằng token của B.
 */
export function canSendNext(
  item: { userId: string | null; htxId: string },
  current: OutboxOwner | null,
  startGeneration: number,
  currentGeneration: number,
): boolean {
  return current !== null && startGeneration === currentGeneration && ownedBy(item, current);
}
