'use server';

import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authChangePassword } from '@htx/api-client';
import { checkNewPassword, fieldErrors, vi } from '@htx/shared';
import { ACCESS_COOKIE, authHeaders } from '@/lib/api';
import { sessionCookies } from '@/lib/session';

export interface NewPasswordState {
  password?: string;
  confirm?: string;
  /** Lỗi không thuộc ô nào (mất mạng, tài khoản bị khóa…). */
  form?: string;
}

/**
 * Đặt mật khẩu mới lần đầu đăng nhập bằng mật khẩu tạm (FN-09 B3, AC-03; FN-10): không cần mật khẩu hiện tại. API thu
 * hồi mọi phiên cũ và trả cặp token mới; lưu vào cookie rồi vào trang Admin.
 */
export async function newPasswordAction(
  _prev: NewPasswordState,
  form: FormData,
): Promise<NewPasswordState> {
  const password = String(form.get('password') ?? '');
  const confirm = String(form.get('confirm') ?? '');
  const local = checkNewPassword(password, confirm);
  if (local.password || local.confirm) return local;

  const jar = await cookies();
  const token = jar.get(ACCESS_COOKIE)?.value;
  // Access token mật khẩu tạm sống 15 phút: hết thì đăng nhập lại bằng mật khẩu tạm.
  if (!token) redirect('/admin/login');
  try {
    const { data } = await authChangePassword(
      { newPassword: password, deviceId: `web-${crypto.randomUUID()}` },
      authHeaders(token),
    );
    for (const c of sessionCookies(data)) jar.set(c);
  } catch (err) {
    if (!(err instanceof ApiClientError)) return { form: vi.form.offline };
    if (err.status === 401) redirect('/admin/login');
    // Lỗi ô mật khẩu mới từ API (vd trùng mật khẩu tạm) hiện dưới ô đó.
    const field = fieldErrors(err.details).newPassword;
    return field ? { password: field } : { form: err.message };
  }
  redirect('/admin');
}
