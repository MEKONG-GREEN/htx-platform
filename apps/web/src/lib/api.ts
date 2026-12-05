import 'server-only';
import { configureApiClient } from '@htx/api-client';

/**
 * Web gọi API từ phía server (Server Components, Server Actions), không gọi từ trình duyệt,
 * để token nằm trong cookie httpOnly. Token truyền theo từng request qua `authHeaders`.
 */
configureApiClient({ baseUrl: process.env.WEB_API_URL ?? 'http://localhost:4000' });

export const ACCESS_COOKIE = 'htx_at';
export const REFRESH_COOKIE = 'htx_rt';

export function authHeaders(accessToken: string, htxId?: string): { headers: HeadersInit } {
  return {
    headers: { Authorization: `Bearer ${accessToken}`, ...(htxId ? { 'X-Htx-Id': htxId } : {}) },
  };
}
