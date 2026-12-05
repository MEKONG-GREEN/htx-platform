'use server';

import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authLogin } from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { ACCESS_COOKIE, REFRESH_COOKIE } from '@/lib/api';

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
    const secure = process.env.NODE_ENV === 'production';
    jar.set(ACCESS_COOKIE, data.accessToken, {
      httpOnly: true,
      secure,
      sameSite: 'lax',
      path: '/',
      maxAge: data.expiresIn,
    });
    jar.set(REFRESH_COOKIE, data.refreshToken, {
      httpOnly: true,
      secure,
      sameSite: 'lax',
      path: '/',
      maxAge: 30 * 86_400,
    });
  } catch (err) {
    if (err instanceof ApiClientError) return { error: err.message, phone };
    return { error: vi.error.INTERNAL_ERROR, phone };
  }
  redirect('/admin');
}

export async function logoutAction(): Promise<void> {
  const jar = await cookies();
  jar.delete(ACCESS_COOKIE);
  jar.delete(REFRESH_COOKIE);
  redirect('/admin/login');
}
