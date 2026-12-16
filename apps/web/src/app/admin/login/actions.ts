'use server';

import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError, authLogin } from '@htx/api-client';
import { LoginRequestSchema, vi } from '@htx/shared';
import { NEW_PASSWORD_PATH, sessionCookies } from '@/lib/session';
import { endSession } from '@/lib/sign-out';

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
  await endSession();
  redirect('/admin/login');
}
