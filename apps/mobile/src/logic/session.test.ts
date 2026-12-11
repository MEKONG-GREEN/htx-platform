import { describe, expect, it } from 'vitest';
import { ApiClientError } from '@htx/api-client';
import { shouldClearSessionOnRefreshError } from './auth';

describe('làm mới phiên lỗi: khi nào đăng xuất', () => {
  it('máy chủ từ chối refresh token (400, 401, 403) thì xóa phiên', () => {
    for (const status of [400, 401, 403]) {
      expect(shouldClearSessionOnRefreshError(new ApiClientError(status, 'X', 'x'))).toBe(true);
    }
  });

  it('mất mạng, 5xx, 429, trang HTML 502 thì giữ phiên để thử lại sau', () => {
    expect(shouldClearSessionOnRefreshError(new TypeError('Network request failed'))).toBe(false);
    for (const status of [429, 500, 502, 503, 504]) {
      expect(
        shouldClearSessionOnRefreshError(new ApiClientError(status, 'INTERNAL_ERROR', 'x')),
      ).toBe(false);
    }
    expect(shouldClearSessionOnRefreshError(new SyntaxError('Unexpected token <'))).toBe(false);
  });
});
