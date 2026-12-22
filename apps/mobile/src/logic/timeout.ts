import { vi } from '@htx/shared';

/** Lỗi khi việc gọi mạng quá hạn (máy chủ không trả lời, sóng quá yếu). */
export class RequestTimeoutError extends Error {
  constructor(message: string = vi.outbox.timeout) {
    super(message);
    this.name = 'RequestTimeoutError';
  }
}

/**
 * Chạy việc có hạn: quá ms thì hủy qua AbortSignal và ném RequestTimeoutError, để việc treo không giữ màn hình hay hàng
 * đợi mãi.
 */
export async function withTimeout<T>(
  run: (signal: AbortSignal) => Promise<T>,
  ms: number,
): Promise<T> {
  const ctrl = new AbortController();
  let timer: ReturnType<typeof setTimeout> | undefined;
  const expired = new Promise<never>((_, reject) => {
    timer = setTimeout(() => {
      // Báo quá hạn trước rồi mới hủy: hủy làm fetch ném AbortError ngay, phải để RequestTimeoutError thắng cuộc đua.
      reject(new RequestTimeoutError());
      ctrl.abort();
    }, ms);
  });
  // Gọi qua promise: run ném lỗi ngay (chưa kịp trả promise) thì vẫn thành reject của task, timer được dọn ở finally.
  const task = Promise.resolve().then(() => run(ctrl.signal));
  // Quá hạn thì task bị hủy và reject sau: bắt sẵn để không thành lỗi không ai xử lý.
  task.catch(() => undefined);
  try {
    return await Promise.race([task, expired]);
  } finally {
    clearTimeout(timer);
  }
}
