import { describe, expect, it } from 'vitest';
import { confirmEach } from './confirmEach';

const items = ['a', 'b', 'c'].map((stepId) => ({ stepId }));

describe('confirmEach', () => {
  it('một bước bị từ chối không làm hỏng các bước khác', async () => {
    const out = await confirmEach(items, (x) =>
      x.stepId === 'b' ? Promise.reject(new Error('no')) : Promise.resolve({ status: 'sent' }),
    );
    expect(out).toMatchObject({ sent: ['a', 'c'], queued: [], reason: null });
    expect(out.failed.map((f) => f.stepId)).toEqual(['b']);
  });

  it('bước đầu mất mạng thì các bước sau chỉ lưu, không chờ từng bước', async () => {
    const calls: boolean[] = [];
    const out = await confirmEach(items, (_x, saveOnly) => {
      calls.push(saveOnly);
      return Promise.resolve({ status: 'queued', reason: 'offline' });
    });
    expect(calls).toEqual([false, true, true]);
    expect(out).toMatchObject({ queued: ['a', 'b', 'c'], reason: 'offline' });
  });

  it('bước bị giữ không có nghĩa là mất mạng: bước sau vẫn thử gửi', async () => {
    const calls: boolean[] = [];
    await confirmEach(items, (_x, saveOnly) => {
      calls.push(saveOnly);
      return Promise.resolve({ status: 'queued', reason: 'held' });
    });
    expect(calls).toEqual([false, false, false]);
  });
});
