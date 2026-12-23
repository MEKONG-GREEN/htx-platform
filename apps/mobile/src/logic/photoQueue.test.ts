import { describe, expect, it, vi } from 'vitest';
import { RequestTimeoutError } from './timeout';
import { drainPhotoQueue, withTimeout, type PhotoQueueDeps, type QueuedPhoto } from './photoQueue';

const item = (id: string): QueuedPhoto => ({
  id,
  htxId: 'h',
  owner: `task:${id}`,
  uri: `file://${id}.jpg`,
});

function deps(
  over: Partial<PhotoQueueDeps> = {},
): PhotoQueueDeps & { removed: string[]; deleted: string[] } {
  const removed: string[] = [];
  const deleted: string[] = [];
  return {
    removed,
    deleted,
    exists: () => true,
    uploadUrl: async (it) => `https://kho.test/put/${it.id}`,
    put: async () => 200,
    markUploaded: async () => undefined,
    deleteFile: (it) => {
      deleted.push(it.id);
    },
    remove: async (it) => {
      removed.push(it.id);
    },
    ...over,
  };
}

describe('drainPhotoQueue', () => {
  it('tải xong thì báo đã lên, xóa tệp và bỏ khỏi hàng đợi', async () => {
    const d = deps();
    const marked: string[] = [];
    d.markUploaded = async (it) => {
      marked.push(it.id);
    };

    const done = await drainPhotoQueue([item('a'), item('b')], d);

    expect(done).toBe(2);
    expect(marked).toEqual(['a', 'b']);
    expect(d.deleted).toEqual(['a', 'b']);
    expect(d.removed).toEqual(['a', 'b']);
  });

  it('ảnh đầu lỗi không chặn các ảnh sau, ảnh lỗi giữ lại để lần sau', async () => {
    const d = deps({
      uploadUrl: async (it) => {
        if (it.id === 'a') throw new Error('mất mạng');
        return `https://kho.test/put/${it.id}`;
      },
    });

    const done = await drainPhotoQueue([item('a'), item('b')], d);

    expect(done).toBe(1);
    expect(d.removed).toEqual(['b']);
  });

  it('kho trả mã không phải 2xx thì giữ lại, không báo đã lên', async () => {
    const markUploaded = vi.fn(async () => undefined);
    const d = deps({ put: async () => 403, markUploaded });

    const done = await drainPhotoQueue([item('a')], d);

    expect(done).toBe(0);
    expect(markUploaded).not.toHaveBeenCalled();
    expect(d.removed).toEqual([]);
  });

  it('ảnh đã lên kho mà không xóa được bản trên máy thì vẫn bỏ khỏi hàng đợi', async () => {
    const d = deps({
      deleteFile: () => {
        throw new Error('không xóa được');
      },
    });

    const done = await drainPhotoQueue([item('a')], d);

    expect(done).toBe(1);
    expect(d.removed).toEqual(['a']);
  });

  it('tệp trên máy không còn thì bỏ khỏi hàng đợi, không gọi máy chủ', async () => {
    const uploadUrl = vi.fn(async () => 'x');
    const d = deps({ exists: () => false, uploadUrl });

    const done = await drainPhotoQueue([item('a')], d);

    expect(done).toBe(1);
    expect(uploadUrl).not.toHaveBeenCalled();
    expect(d.removed).toEqual(['a']);
  });
});

describe('withTimeout', () => {
  it('trả kết quả khi xong trước hạn', async () => {
    await expect(withTimeout(() => Promise.resolve(7), 1000)).resolves.toBe(7);
  });

  it('quá hạn thì hủy và báo lỗi, không treo mãi', async () => {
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
      1000,
    );
    const check = expect(p).rejects.toThrow();
    await vi.advanceTimersByTimeAsync(1000);
    await check;
    expect(aborted).toBe(true);
    vi.useRealTimers();
  });
});

describe('drainPhotoQueue khi máy chủ không trả lời kịp', () => {
  it('xin link quá hạn thì giữ ảnh đó lại và đi tiếp ảnh sau', async () => {
    const d = deps({
      uploadUrl: async (it) => {
        if (it.id === 'a') throw new RequestTimeoutError();
        return `https://kho.test/put/${it.id}`;
      },
    });

    const done = await drainPhotoQueue([item('a'), item('b')], d);

    expect(done).toBe(1);
    expect(d.removed).toEqual(['b']);
  });

  it('báo đã lên quá hạn thì giữ ảnh lại, không xóa tệp', async () => {
    const d = deps({
      markUploaded: async () => {
        throw new RequestTimeoutError();
      },
    });

    const done = await drainPhotoQueue([item('a')], d);

    expect(done).toBe(0);
    expect(d.removed).toEqual([]);
    expect(d.deleted).toEqual([]);
  });
});
