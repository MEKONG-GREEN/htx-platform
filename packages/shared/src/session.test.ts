import { describe, expect, it } from 'vitest';
import { refreshRejected } from './session';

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
