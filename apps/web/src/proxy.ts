import { NextResponse, type NextRequest } from 'next/server';
import { authRefresh } from '@htx/api-client';
import { ACCESS_COOKIE, REFRESH_COOKIE } from '@/lib/api';
import { sessionCookies } from '@/lib/session';

/**
 * Access token sống ngắn (15 phút). Khi cookie access đã hết mà còn refresh token, proxy đổi lấy cặp token mới
 * trước khi trang Admin render, để người dùng không phải đăng nhập lại. Refresh lỗi thì xóa cookie; trang
 * tự chuyển về /admin/login.
 */
export async function proxy(request: NextRequest) {
  const refreshToken = request.cookies.get(REFRESH_COOKIE)?.value;
  if (request.cookies.has(ACCESS_COOKIE) || !refreshToken) return NextResponse.next();

  try {
    const { data } = await authRefresh({ refreshToken });
    const cookies = sessionCookies(data);
    // Đặt vào request để trang render ngay trong lần này thấy token mới; đặt vào response để trình duyệt lưu.
    for (const c of cookies) request.cookies.set(c.name, c.value);
    const response = NextResponse.next({ request: { headers: request.headers } });
    for (const c of cookies) response.cookies.set(c);
    return response;
  } catch {
    request.cookies.delete(REFRESH_COOKIE);
    const response = NextResponse.next({ request: { headers: request.headers } });
    response.cookies.delete(REFRESH_COOKIE);
    return response;
  }
}

export const config = {
  matcher: ['/admin', '/admin/((?!login).*)'],
};
