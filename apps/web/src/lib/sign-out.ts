import 'server-only';
import { cookies } from 'next/headers';
import { authLogout, authRefresh } from '@htx/api-client';
import { ACCESS_COOKIE, REFRESH_COOKIE, authHeaders } from './api';
import { USER_COOKIE } from './session';

/** Kết thúc phiên web Admin: thu hồi refresh token trên API rồi xóa cookie. Lỗi mạng hay token hết hạn vẫn xóa cookie. */
export async function endSession(): Promise<void> {
  const jar = await cookies();
  const accessToken = jar.get(ACCESS_COOKIE)?.value;
  const refreshToken = jar.get(REFRESH_COOKIE)?.value;
  if (refreshToken) await revoke(accessToken, refreshToken).catch(() => undefined);
  jar.delete(ACCESS_COOKIE);
  jar.delete(REFRESH_COOKIE);
  jar.delete(USER_COOKIE);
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
