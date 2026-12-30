import { describe, expect, it, vi } from 'vitest';
import { ApiClientError } from '@htx/api-client';
import { RequestTimeoutError } from './timeout';
import {
  drainPhotoQueue,
  photoFailureText,
  waitingReason,
  withTimeout,
  type PhotoQueueDeps,
  type QueuedPhoto,
} from './photoQueue';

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
    keepGoing: () => true,
    exists: () => true,
    isGone: () => false,
    uploadUrl: async (it) => `https://kho.test/put/${it.id}`,
    put: async () => 200,
    markUploaded: async () => undefined,
    deleteFile: (it) => {
      deleted.push(it.id);
    },
    remove: async (it) => {
      removed.push(it.id);
    },
    failed: async () => undefined,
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

describe('lý do ảnh chưa tải lên được', () => {
  const noStorage = new ApiClientError(503, 'PHOTO_STORAGE_UNAVAILABLE', 'Chưa lưu được ảnh');

  // Lỗi đã sửa: máy chủ không có kho ảnh, ảnh nằm mãi ở "Chờ tải lên" mà không nói lý do.
  it('máy chủ trả lỗi kho ảnh thì ghi lý do, giữ ảnh và đi tiếp ảnh sau', async () => {
    const failed = vi.fn(async () => undefined);
    const d = deps({
      failed,
      uploadUrl: async (it) => {
        if (it.id === 'a') throw noStorage;
        return 'https://kho.test/b';
      },
    });

    expect(await drainPhotoQueue([item('a'), item('b')], d)).toBe(1);
    expect(d.removed).toEqual(['b']);
    expect(failed.mock.calls).toEqual([[item('a'), 'Chưa lưu được ảnh']]);
  });

  it('kho từ chối tệp (không phải 2xx) cũng ghi lý do', async () => {
    const failed = vi.fn(async (_it: QueuedPhoto, _reason: string | null) => undefined);
    await drainPhotoQueue([item('a')], deps({ failed, put: async () => 403 }));
    expect(failed.mock.calls[0]?.[1]).toBeTruthy();
  });

  it('không ghi được lý do thì vẫn đi tiếp ảnh sau', async () => {
    const d = deps({
      put: async (it) => (it.id === 'a' ? 500 : 200),
      failed: async () => {
        throw new Error('SQLite lỗi');
      },
    });
    expect(await drainPhotoQueue([item('a'), item('b')], d)).toBe(1);
  });

  it('mất mạng, quá hạn, 401, khai báo chưa tới máy chủ (404): chỉ cần chờ, không báo lỗi', () => {
    for (const err of [
      new TypeError('Network request failed'),
      new RequestTimeoutError(),
      new ApiClientError(401, 'UNAUTHENTICATED', 'x'),
      new ApiClientError(404, 'NOT_FOUND', 'x'),
    ]) {
      expect(photoFailureText(err)).toBeNull();
    }
    expect(photoFailureText(new ApiClientError(502, 'INTERNAL_ERROR', ''))).toBeTruthy();
  });

  it('màn hiện lý do của ảnh lỗi đầu tiên', () => {
    expect(waitingReason([{ lastError: null }, { lastError: 'a' }, { lastError: 'b' }])).toBe('a');
    expect(waitingReason([{ lastError: null }])).toBeNull();
  });
});
