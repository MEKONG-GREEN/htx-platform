/**
 * Hàm fetch dùng cho client sinh tự động. App cấu hình một lần lúc khởi động:
 *   configureApiClient({ baseUrl, getAccessToken, getHtxId, refreshSession })
 * File này viết tay; mọi file trong src/generated do Orval sinh ra.
 */
export interface ApiClientConfig {
  baseUrl: string;
  getAccessToken?: () => string | null | undefined | Promise<string | null | undefined>;
  getHtxId?: () => string | null | undefined;
  /**
   * Gọi khi API trả 401 cho request có token (access token hết hạn). Trả true nếu đã có token mới:
   * request được gửi lại một lần. Không gọi cho các đường /v1/auth/*.
   */
  refreshSession?: () => Promise<boolean>;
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

async function send(url: string, options: RequestInit): Promise<Response> {
  const headers = new Headers(options.headers);
  const token = await config.getAccessToken?.();
  if (token && !headers.has('Authorization')) headers.set('Authorization', `Bearer ${token}`);
  const htxId = config.getHtxId?.();
  if (htxId && !headers.has('X-Htx-Id')) headers.set('X-Htx-Id', htxId);
  // FormData (tải file lên) để fetch tự đặt multipart/form-data kèm boundary.
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  return fetch(`${config.baseUrl}${url}`, { ...options, headers });
}

export async function htxFetch<T>(url: string, options: RequestInit = {}): Promise<T> {
  let res = await send(url, options);
  if (
    res.status === 401 &&
    config.refreshSession &&
    !url.startsWith('/v1/auth/') &&
    !new Headers(options.headers).has('Authorization') &&
    (await config.refreshSession())
  ) {
    res = await send(url, options);
  }
  // Response không phải JSON (file Excel mẫu) trả nguyên Blob.
  const type = res.headers.get('Content-Type') ?? '';
  if (res.ok && type !== '' && !type.includes('json')) {
    return { data: await res.blob(), status: res.status, headers: res.headers } as T;
  }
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
