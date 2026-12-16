import { vi } from './i18n/vi.js';

/** Lỗi theo ô khi đặt mật khẩu mới: ô mật khẩu, ô nhập lại. */
export interface NewPasswordErrors {
  password?: string;
  confirm?: string;
}

/**
 * Kiểm mật khẩu mới trên máy trước khi gửi (FN-10 BR-01: ít nhất 8 ký tự, có chữ và số; ngoại lệ "Hai mật khẩu chưa
 * giống nhau"). Dùng chung cho màn DoiMatKhau (mobile) và màn đặt mật khẩu mới của web Admin; API vẫn kiểm lại.
 */
export function checkNewPassword(password: string, confirm: string): NewPasswordErrors {
  const out: NewPasswordErrors = {};
  if (password.length < 8 || !/\p{L}/u.test(password) || !/\d/.test(password))
    out.password = vi.newPassword.weak;
  if (confirm !== password) out.confirm = vi.newPassword.mismatch;
  return out;
}
