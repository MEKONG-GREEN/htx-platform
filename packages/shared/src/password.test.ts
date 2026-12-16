import { describe, expect, it } from 'vitest';
import { vi } from './i18n/vi.js';
import { checkNewPassword } from './password.js';

describe('checkNewPassword', () => {
  it('nhận mật khẩu đủ 8 ký tự, có chữ và số, nhập lại khớp', () => {
    expect(checkNewPassword('matkhau1', 'matkhau1')).toEqual({});
  });

  it('nhận chữ có dấu tiếng Việt là chữ', () => {
    expect(checkNewPassword('đồngruộng9', 'đồngruộng9')).toEqual({});
  });

  it.each([
    ['ngắn hơn 8 ký tự', 'abc1234'],
    ['không có số', 'matkhauabc'],
    ['không có chữ', '12345678'],
  ])('báo mật khẩu yếu khi %s', (_, pw) => {
    expect(checkNewPassword(pw, pw)).toEqual({ password: vi.newPassword.weak });
  });

  it('báo hai mật khẩu chưa giống nhau', () => {
    expect(checkNewPassword('matkhau1', 'matkhau2')).toEqual({ confirm: vi.newPassword.mismatch });
  });
});
