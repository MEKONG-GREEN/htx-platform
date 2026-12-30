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
  /**
   * Phiên đăng nhập hiện tại (giá trị bất kỳ, đổi khi đăng xuất). Đổi trong lúc chờ thì không gửi lại request sau 401,
   * để không gửi việc của người trước bằng token của người sau.
   */
  sessionId?: () => unknown;
  /**
   * IP người dùng gửi kèm qua X-Forwarded-For (web gọi API từ máy chủ Next.js). Trả undefined thì không gửi.
   * Giá trị phải đã kiểm là IP hợp lệ (clientIpFromHeaders của @htx/shared).
   */
  getClientIp?: () => string | null | undefined | Promise<string | null | undefined>;
}

let config: ApiClientConfig = { baseUrl: '' };

/** Mã lỗi chung khi API không trả mã (lỗi không có thân JSON, thân JSON hỏng). */
const GENERIC_ERROR_CODE = 'INTERNAL_ERROR';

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
  const clientIp = await config.getClientIp?.();
  if (clientIp && !headers.has('X-Forwarded-For')) headers.set('X-Forwarded-For', clientIp);
  // FormData (tải file lên) để fetch tự đặt multipart/form-data kèm boundary.
  if (options.body && !(options.body instanceof FormData) && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json');
  }
  return fetch(`${config.baseUrl}${url}`, { ...options, headers });
}

export async function htxFetch<T>(url: string, options: RequestInit = {}): Promise<T> {
  const session = config.sessionId?.();
  let res = await send(url, options);
  if (
    res.status === 401 &&
    config.refreshSession &&
    !url.startsWith('/v1/auth/') &&
    !new Headers(options.headers).has('Authorization') &&
    session === config.sessionId?.() &&
    (await config.refreshSession()) &&
    session === config.sessionId?.()
  ) {
    res = await send(url, options);
  }
  // Response không phải JSON (file Excel mẫu) trả nguyên Blob.
  const type = res.headers.get('Content-Type') ?? '';
  if (res.ok && type !== '' && !type.includes('json')) {
    return {
      data: await readBody(() => res.blob()),
      status: res.status,
      headers: res.headers,
    } as T;
  }
  const text = await readBody(() => res.text());
  const parsed = parseJson(text);

  if (!res.ok) {
    // Thân không phải JSON (trang HTML 502/503/504 của proxy): vẫn ném ApiClientError kèm mã HTTP.
    const body = parsed.ok ? parsed.value : undefined;
    const err = (body ?? {}) as { code?: string; message?: string; details?: unknown };
    throw new ApiClientError(
      res.status,
      err.code ?? GENERIC_ERROR_CODE,
      err.message ?? res.statusText,
      err.details,
    );
  }
  if (!parsed.ok) {
    throw new ApiClientError(res.status, GENERIC_ERROR_CODE, 'Invalid JSON in API response');
  }
  return { data: parsed.value, status: res.status, headers: res.headers } as T;
}

/**
 * Đọc thân response. Mạng đứt giữa chừng thì ném TypeError như fetch chuẩn: fetch của Expo ném lỗi thô của hệ điều hành,
 * nơi gọi không nhận ra là mất mạng.
 */
async function readBody<T>(read: () => Promise<T>): Promise<T> {
  try {
    return await read();
  } catch (cause) {
    throw new TypeError('Network request failed', { cause });
  }
}

type ParsedBody = { ok: true; value: unknown } | { ok: false };

function parseJson(text: string): ParsedBody {
  if (!text) return { ok: true, value: undefined };
  try {
    return { ok: true, value: JSON.parse(text) as unknown };
  } catch {
    return { ok: false };
  }
}
