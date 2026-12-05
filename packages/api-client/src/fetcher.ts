/**
 * Hàm fetch dùng cho client sinh tự động. App cấu hình một lần lúc khởi động:
 *   configureApiClient({ baseUrl, getAccessToken, getHtxId })
 * File này viết tay; mọi file trong src/generated do Orval sinh ra.
 */
export interface ApiClientConfig {
  baseUrl: string;
  getAccessToken?: () => string | null | undefined | Promise<string | null | undefined>;
  getHtxId?: () => string | null | undefined;
}

let config: ApiClientConfig = { baseUrl: '' };

export function configureApiClient(next: ApiClientConfig): void {
  config = next;
}

export class ApiClientError extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    message: string,
    readonly details?: unknown,
  ) {
    super(message);
  }
}

export async function htxFetch<T>(url: string, options: RequestInit = {}): Promise<T> {
  const headers = new Headers(options.headers);
  const token = await config.getAccessToken?.();
  if (token) headers.set('Authorization', `Bearer ${token}`);
  const htxId = config.getHtxId?.();
  if (htxId && !headers.has('X-Htx-Id')) headers.set('X-Htx-Id', htxId);
  if (options.body && !headers.has('Content-Type')) headers.set('Content-Type', 'application/json');

  const res = await fetch(`${config.baseUrl}${url}`, { ...options, headers });
  const text = await res.text();
  const data: unknown = text ? JSON.parse(text) : undefined;

  if (!res.ok) {
    const err = (data ?? {}) as { code?: string; message?: string; details?: unknown };
    throw new ApiClientError(
      res.status,
      err.code ?? 'INTERNAL_ERROR',
      err.message ?? res.statusText,
      err.details,
    );
  }
  return { data, status: res.status, headers: res.headers } as T;
}
