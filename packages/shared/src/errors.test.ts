import { describe, expect, it } from 'vitest';
import { fieldErrors, tempLoginExpired } from './errors.js';

describe('fieldErrors', () => {
  it('đổi details của API thành bảng ô → câu lỗi', () => {
    const details = [
      { path: 'newPassword', message: 'Mật khẩu mới phải khác mật khẩu hiện tại' },
      { path: 'phone', message: 'Số điện thoại chưa đúng' },
    ];
    expect(fieldErrors(details)).toEqual({
      newPassword: 'Mật khẩu mới phải khác mật khẩu hiện tại',
      phone: 'Số điện thoại chưa đúng',
    });
  });

  it('bỏ qua mục sai dạng', () => {
    expect(fieldErrors([null, 'x', { path: 1, message: 'a' }, { path: 'a' }])).toEqual({});
  });

  it('trả bảng rỗng khi details không phải mảng', () => {
    expect(fieldErrors(undefined)).toEqual({});
    expect(fieldErrors({ path: 'a', message: 'b' })).toEqual({});
  });
});

describe('tempLoginExpired', () => {
  it('đúng khi API đòi mật khẩu hiện tại (quá 30 phút sau khi đăng nhập bằng mật khẩu tạm)', () => {
    expect(
      tempLoginExpired([{ path: 'currentPassword', message: 'Chưa nhập mật khẩu hiện tại' }]),
    ).toBe(true);
  });

  it('sai với lỗi ở ô mật khẩu mới hoặc details không phải mảng', () => {
    expect(tempLoginExpired([{ path: 'newPassword', message: 'Mật khẩu yếu' }])).toBe(false);
    expect(tempLoginExpired(undefined)).toBe(false);
  });
});
