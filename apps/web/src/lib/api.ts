import 'server-only';
import { headers } from 'next/headers';
import { configureApiClient } from '@htx/api-client';
import { clientIpFromHeaders } from '@htx/shared';

/**
 * Web gọi API từ phía server (Server Components, Server Actions, proxy), không gọi từ trình duyệt,
 * để token nằm trong cookie httpOnly. Token truyền theo từng request qua `authHeaders`.
 *
 * Mọi lượt gọi gửi kèm IP trình duyệt qua X-Forwarded-For để API giới hạn lượt theo từng người dùng.
 * Production BẮT BUỘC đặt web sau reverse proxy ghi đè (không nối thêm) X-Forwarded-For/X-Real-IP,
 * nếu không người dùng tự đặt header này để né giới hạn; API chỉ tin header từ API_TRUSTED_PROXIES.
 */
configureApiClient({
  baseUrl: process.env.WEB_API_URL ?? 'http://localhost:4000',
  getClientIp: browserIp,
});

/** IP trình duyệt của request đang xử lý; ngoài phạm vi request (build, script) thì không có. */
async function browserIp(): Promise<string | undefined> {
  let incoming: Awaited<ReturnType<typeof headers>>;
  try {
    incoming = await headers();
  } catch {
    // headers() ném lỗi khi gọi ngoài request (vd lúc build): không có IP người dùng để gửi.
    return undefined;
  }
  return clientIpFromHeaders(incoming);
}

export { ACCESS_COOKIE, REFRESH_COOKIE } from './session';

export function authHeaders(accessToken: string, htxId?: string): { headers: HeadersInit } {
  return {
    headers: { Authorization: `Bearer ${accessToken}`, ...(htxId ? { 'X-Htx-Id': htxId } : {}) },
  };
}
