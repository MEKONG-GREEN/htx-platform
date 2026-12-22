import { describe, expect, it } from 'vitest';
import { READ_CACHE_KEY_PREFIX, READ_CACHE_VERSION, readCacheKey } from './readCache';

describe('bản đọc lưu trên máy: phiên bản dạng dữ liệu', () => {
  it('khóa gồm phiên bản, người, HTX, khóa truy vấn', () => {
    expect(readCacheKey('u1', 'h1', ['diary', 'step', 's1'])).toBe(
      JSON.stringify([READ_CACHE_VERSION, 'u1', 'h1', 'diary', 'step', 's1']),
    );
  });

  it('khóa phiên bản hiện tại bắt đầu bằng tiền tố; khóa của app cũ (không có phiên bản) thì không', () => {
    expect(readCacheKey('u1', 'h1', ['diary']).startsWith(READ_CACHE_KEY_PREFIX)).toBe(true);
    const old = JSON.stringify(['u1', 'h1', 'diary', 'step', 's1']);
    expect(old.startsWith(READ_CACHE_KEY_PREFIX)).toBe(false);
    const previous = JSON.stringify([READ_CACHE_VERSION - 1, 'u1', 'h1', 'diary']);
    expect(previous.startsWith(READ_CACHE_KEY_PREFIX)).toBe(false);
  });

  it('chưa đăng nhập vẫn ra khóa hợp lệ', () => {
    expect(readCacheKey(undefined, null, ['x'])).toBe(
      JSON.stringify([READ_CACHE_VERSION, null, null, 'x']),
    );
  });
});
