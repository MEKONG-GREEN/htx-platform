import { NextResponse, type NextRequest } from 'next/server';
import { ApiClientError, authRefresh } from '@htx/api-client';
import { clientIpFromHeaders, createRefreshDeduper, refreshRejected } from '@htx/shared';
import { ACCESS_COOKIE, REFRESH_COOKIE } from '@/lib/api';
import { USER_COOKIE, sessionCookies } from '@/lib/session';

/**
 * Access token sống ngắn (15 phút). Khi cookie access đã hết mà còn refresh token, proxy đổi lấy cặp token mới
 * trước khi trang Admin render, để người dùng không phải đăng nhập lại. API từ chối refresh token (400, 401, 403)
 * thì xóa cookie, trang tự chuyển về /admin/login. Lỗi tạm thời (mất mạng, 5xx, 429) thì giữ refresh token: trang
 * báo lỗi kèm nút Thử lại (app/admin/error.tsx), người dùng không bị đăng xuất.
 *
 * Phiên đăng nhập trước khi có cookie tên người dùng (USER_COOKIE) cũng làm mới một lần, để ô người dùng góc phải có
 * tên và vai trò mà không phải đăng nhập lại.
 *
 * Một trang Admin gửi nhiều request cùng lúc (trang, RSC, prefetch), đều mang refresh token cũ: gộp lại một lần làm mới
 * (`refreshOnce`), nếu không chỉ một request thắng, các request còn lại bị API từ chối và xóa cookie.
 */
const refreshOnce = createRefreshDeduper<Awaited<ReturnType<typeof authRefresh>>>();

export async function proxy(request: NextRequest) {
  const refreshToken = request.cookies.get(REFRESH_COOKIE)?.value;
  const sessionComplete = request.cookies.has(ACCESS_COOKIE) && request.cookies.has(USER_COOKIE);
  if (sessionComplete || !refreshToken) return NextResponse.next();

  try {
    // Proxy không có headers() của next/headers: gửi IP trình duyệt tường minh (xem lib/api.ts).
    const ip = clientIpFromHeaders(request.headers);
    const { data } = await refreshOnce(refreshToken, () =>
      authRefresh({ refreshToken }, ip ? { headers: { 'X-Forwarded-For': ip } } : undefined),
    );
    const cookies = sessionCookies(data);
    // Đặt vào request để trang render ngay trong lần này thấy token mới; đặt vào response để trình duyệt lưu.
    for (const c of cookies) request.cookies.set(c.name, c.value);
    const response = NextResponse.next({ request: { headers: request.headers } });
    for (const c of cookies) response.cookies.set(c);
    return response;
  } catch (err) {
    if (!(err instanceof ApiClientError) || !refreshRejected(err.status))
      return NextResponse.next();
    request.cookies.delete(REFRESH_COOKIE);
    request.cookies.delete(USER_COOKIE);
    const response = NextResponse.next({ request: { headers: request.headers } });
    response.cookies.delete(REFRESH_COOKIE);
    response.cookies.delete(USER_COOKIE);
    return response;
  }
}

export const config = {
  matcher: ['/admin', '/admin/((?!login).*)'],
};
