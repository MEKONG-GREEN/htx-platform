import 'server-only';
import type { LoginResponse } from '@htx/shared';

export const ACCESS_COOKIE = 'htx_at';
export const REFRESH_COOKIE = 'htx_rt';

/** Refresh token sống 30 ngày ở API (API_REFRESH_TOKEN_TTL_DAYS); cookie giữ cùng thời hạn. */
const REFRESH_MAX_AGE = 30 * 86_400;

interface CookieSpec {
  name: string;
  value: string;
  httpOnly: true;
  secure: boolean;
  sameSite: 'lax';
  path: '/';
  maxAge: number;
}

/** Hai cookie httpOnly chứa token sau khi đăng nhập hoặc làm mới; trình duyệt không đọc được token. */
export function sessionCookies(
  data: Pick<LoginResponse, 'accessToken' | 'refreshToken' | 'expiresIn'>,
): CookieSpec[] {
  const base = {
    httpOnly: true,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax',
    path: '/',
  } as const;
  return [
    { ...base, name: ACCESS_COOKIE, value: data.accessToken, maxAge: data.expiresIn },
    { ...base, name: REFRESH_COOKIE, value: data.refreshToken, maxAge: REFRESH_MAX_AGE },
  ];
}
