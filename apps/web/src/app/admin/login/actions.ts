'use server';

import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authLogin, authLogout, authRefresh } from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { ACCESS_COOKIE, REFRESH_COOKIE, authHeaders } from '@/lib/api';
import { NEW_PASSWORD_PATH, USER_COOKIE, sessionCookies } from '@/lib/session';

export interface LoginState {
  error?: string;
  phone?: string;
}

export async function loginAction(_prev: LoginState, form: FormData): Promise<LoginState> {
  const phone = String(form.get('phone') ?? '');
  const parsed = LoginRequestSchema.safeParse({
    phone,
    password: form.get('password'),
    // Mỗi lần đăng nhập là một máy riêng: API phát hiện refresh token bị lộ thì chỉ thu hồi phiên của trình duyệt này,
    // không đăng xuất mọi trình duyệt khác của người dùng.
    deviceId: `web-${crypto.randomUUID()}`,
  });
  if (!parsed.success)
    return { error: parsed.error.issues[0]?.message ?? vi.error.VALIDATION_FAILED, phone };

  let mustChange: boolean;
  try {
    const { data } = await authLogin(parsed.data);
    const jar = await cookies();
    for (const c of sessionCookies(data)) jar.set(c);
    mustChange = data.user.mustChangePassword;
  } catch (err) {
    if (err instanceof ApiClientError) return { error: err.message, phone };
    return { error: vi.error.INTERNAL_ERROR, phone };
  }
  // Đăng nhập bằng mật khẩu tạm gửi qua email: đặt mật khẩu mới trước (FN-09 B3, AC-03).
  redirect(mustChange ? NEW_PASSWORD_PATH : '/admin');
}

export async function logoutAction(): Promise<void> {
  const jar = await cookies();
  const accessToken = jar.get(ACCESS_COOKIE)?.value;
  const refreshToken = jar.get(REFRESH_COOKIE)?.value;
  if (refreshToken) {
    // Thu hồi refresh token trên API; lỗi mạng hay token hết hạn vẫn đăng xuất ở trình duyệt.
    await revoke(accessToken, refreshToken).catch(() => undefined);
  }
  jar.delete(ACCESS_COOKIE);
  jar.delete(REFRESH_COOKIE);
  jar.delete(USER_COOKIE);
  redirect('/admin/login');
}

/**
 * API chỉ cho đăng xuất khi có access token. Access cookie sống 15 phút còn refresh token 30 ngày, nên khi access đã
 * hết hạn thì đổi refresh lấy cặp token mới rồi thu hồi cặp mới; nếu không, refresh token cũ vẫn dùng được trên API.
 */
async function revoke(accessToken: string | undefined, refreshToken: string): Promise<void> {
  if (accessToken) {
    await authLogout({ refreshToken }, authHeaders(accessToken));
    return;
  }
  const { data } = await authRefresh({ refreshToken });
  await authLogout({ refreshToken: data.refreshToken }, authHeaders(data.accessToken));
}
