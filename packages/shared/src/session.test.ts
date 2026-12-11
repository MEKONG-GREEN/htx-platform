import { describe, expect, it, vi } from 'vitest';
import { createRefreshDeduper, refreshRejected } from './session';

describe('refreshRejected', () => {
  it('xóa phiên khi API từ chối refresh token', () => {
    expect([400, 401, 403].map(refreshRejected)).toEqual([true, true, true]);
  });

  it('giữ phiên khi API trục trặc tạm thời hoặc mất mạng', () => {
    expect([null, undefined, 0, 404, 408, 429, 500, 502, 503, 504].map(refreshRejected)).toEqual(
      Array(10).fill(false),
    );
  });
});

describe('createRefreshDeduper', () => {
  const deferred = <T>() => {
    let resolve!: (v: T) => void;
    let reject!: (e: unknown) => void;
    const promise = new Promise<T>((res, rej) => {
      resolve = res;
      reject = rej;
    });
    return { promise, resolve, reject };
  };

  it('các lần làm mới song song cùng refresh token chỉ gọi API một lần', async () => {
    const dedupe = createRefreshDeduper<string>();
    const call = deferred<string>();
    const refresh = vi.fn(() => call.promise);
    const all = Promise.all([
      dedupe('rt-1', refresh),
      dedupe('rt-1', refresh),
      dedupe('rt-1', refresh),
    ]);
    call.resolve('cap-moi');
    expect(await all).toEqual(['cap-moi', 'cap-moi', 'cap-moi']);
    expect(refresh).toHaveBeenCalledTimes(1);
  });

  it('giữ kết quả thành công trong keepMs rồi bỏ', async () => {
    let t = 0;
    const dedupe = createRefreshDeduper<string>(1_000, () => t);
    const refresh = vi.fn(async () => `cap-${refresh.mock.calls.length}`);
    expect(await dedupe('rt-1', refresh)).toBe('cap-1');
    t = 999;
    expect(await dedupe('rt-1', refresh)).toBe('cap-1');
    t = 2_000;
    expect(await dedupe('rt-1', refresh)).toBe('cap-2');
    expect(refresh).toHaveBeenCalledTimes(2);
  });

  it('không giữ lỗi, token khác gọi riêng', async () => {
    const dedupe = createRefreshDeduper<string>();
    const fail = vi.fn(() => Promise.reject(new Error('mat mang')));
    await expect(dedupe('rt-1', fail)).rejects.toThrow('mat mang');
    const ok = vi.fn(async () => 'cap-moi');
    expect(await dedupe('rt-1', ok)).toBe('cap-moi');
    expect(await dedupe('rt-2', ok)).toBe('cap-moi');
    expect(ok).toHaveBeenCalledTimes(2);
  });
});
