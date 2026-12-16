import { describe, expect, it } from 'vitest';
import { fieldErrors } from './errors.js';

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
