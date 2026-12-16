import 'server-only';
import type { LoginResponse, SessionUser } from '@htx/shared';

export const ACCESS_COOKIE = 'htx_at';
export const REFRESH_COOKIE = 'htx_rt';
/**
 * Tên, vai trò người đăng nhập và cờ phải đổi mật khẩu tạm (đọc bằng parseSessionUser của @htx/shared). Chỉ để hiện ô
 * người dùng và điều hướng; không dùng để phân quyền.
 */
export const USER_COOKIE = 'htx_user';

/** Màn đặt mật khẩu mới khi đăng nhập bằng mật khẩu tạm (FN-09 B3, AC-03). */
export const NEW_PASSWORD_PATH = '/admin/login/new-password';

/** Trang đăng nhập kèm lời nhắc: quá thời gian đặt mật khẩu mới bằng mật khẩu tạm, phải đăng nhập lại. */
export const TEMP_EXPIRED_REASON = 'temp-expired';
export const TEMP_EXPIRED_LOGIN_PATH = `/admin/login?reason=${TEMP_EXPIRED_REASON}`;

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

/** Cookie httpOnly sau khi đăng nhập hoặc làm mới: hai token và người dùng; trình duyệt không đọc được. */
export function sessionCookies(
  data: Pick<LoginResponse, 'accessToken' | 'refreshToken' | 'expiresIn' | 'user'>,
): CookieSpec[] {
  const user: SessionUser = {
    fullName: data.user.fullName,
    isPlatformAdmin: data.user.isPlatformAdmin,
    mustChangePassword: data.user.mustChangePassword,
  };
  const base = {
    httpOnly: true,
    secure: process.env.NODE_ENV === 'production',
    sameSite: 'lax',
    path: '/',
  } as const;
  return [
    { ...base, name: ACCESS_COOKIE, value: data.accessToken, maxAge: data.expiresIn },
    { ...base, name: REFRESH_COOKIE, value: data.refreshToken, maxAge: REFRESH_MAX_AGE },
    { ...base, name: USER_COOKIE, value: JSON.stringify(user), maxAge: REFRESH_MAX_AGE },
  ];
}
