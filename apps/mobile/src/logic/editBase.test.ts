import { describe, expect, it } from 'vitest';
import { followOnce } from './editBase';

describe('followOnce', () => {
  it('giữ mốc lúc mở form dù dữ liệu tự làm mới', () => {
    const s = { base: 'v1', rebase: false };
    expect(followOnce(s, 'v2')).toBe(s);
  });

  it('sau xung đột: chờ bản mới, nhận một lần rồi giữ lại', () => {
    const waiting = { base: 'v1', rebase: true };
    expect(followOnce(waiting, 'v1')).toBe(waiting);
    const next = followOnce(waiting, 'v2');
    expect(next).toEqual({ base: 'v2', rebase: false });
    expect(followOnce(next, 'v3').base).toBe('v2');
  });
});
