import { describe, expect, it, vi } from 'vitest';
import { RequestTimeoutError, withTimeout } from './timeout';

describe('withTimeout', () => {
  it('trả kết quả khi xong trước hạn', async () => {
    await expect(withTimeout(() => Promise.resolve(7), 1000)).resolves.toBe(7);
  });

  it('máy chủ không trả lời quá hạn: hủy request và ném RequestTimeoutError', async () => {
    vi.useFakeTimers();
    let aborted = false;
    const p = withTimeout(
      (signal) =>
        new Promise<number>((_, reject) => {
          signal.addEventListener('abort', () => {
            aborted = true;
            reject(new Error('aborted'));
          });
        }),
      10_000,
    );
    const check = expect(p).rejects.toBeInstanceOf(RequestTimeoutError);
    await vi.advanceTimersByTimeAsync(10_000);
    await check;
    expect(aborted).toBe(true);
    vi.useRealTimers();
  });

  it('lỗi của chính request trước hạn thì ném nguyên lỗi đó', async () => {
    const err = new TypeError('Network request failed');
    await expect(withTimeout(() => Promise.reject(err), 1000)).rejects.toBe(err);
  });

  it('việc ném lỗi ngay khi gọi thì trả đúng lỗi đó, không treo đến hết hạn', async () => {
    const boom = new Error('hỏng');
    await expect(
      withTimeout(() => {
        throw boom;
      }, 50),
    ).rejects.toBe(boom);
  });
});
