'use server';

import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authLogin, authLogout } from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { ACCESS_COOKIE, REFRESH_COOKIE, authHeaders } from '@/lib/api';
import { sessionCookies } from '@/lib/session';

export interface LoginState {
  error?: string;
  phone?: string;
}

export async function loginAction(_prev: LoginState, form: FormData): Promise<LoginState> {
  const phone = String(form.get('phone') ?? '');
  const parsed = LoginRequestSchema.safeParse({
    phone,
    password: form.get('password'),
    deviceId: 'web',
  });
  if (!parsed.success)
    return { error: parsed.error.issues[0]?.message ?? vi.error.VALIDATION_FAILED, phone };

  try {
    const { data } = await authLogin(parsed.data);
    const jar = await cookies();
    for (const c of sessionCookies(data)) jar.set(c);
  } catch (err) {
    if (err instanceof ApiClientError) return { error: err.message, phone };
    return { error: vi.error.INTERNAL_ERROR, phone };
  }
  redirect('/admin');
}

export async function logoutAction(): Promise<void> {
  const jar = await cookies();
  const accessToken = jar.get(ACCESS_COOKIE)?.value;
  const refreshToken = jar.get(REFRESH_COOKIE)?.value;
  if (accessToken && refreshToken) {
    // Thu hồi refresh token trên API; lỗi mạng hay token hết hạn vẫn đăng xuất ở trình duyệt.
    await authLogout({ refreshToken }, authHeaders(accessToken)).catch(() => undefined);
  }
  jar.delete(ACCESS_COOKIE);
  jar.delete(REFRESH_COOKIE);
  redirect('/admin/login');
}
