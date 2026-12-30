import 'server-only';
import { cookies } from 'next/headers';
import { redirect } from 'next/navigation';
import { ApiClientError } from '@htx/api-client';
import { fieldErrors, readDecimalInput, vi } from '@htx/shared';
import { ACCESS_COOKIE, REFRESH_COOKIE, authHeaders } from './api';
import { NEW_PASSWORD_PATH } from './session';

/** Lỗi trả về form: câu theo trường (path của API, ví dụ "seasons[1].startsOn") và câu chung. */
export interface FormState {
  errors?: Record<string, string>;
  message?: string;
}

/** Header Authorization của Admin đang đăng nhập; chưa đăng nhập thì về trang đăng nhập. */
export async function adminAuth(): Promise<{ headers: HeadersInit }> {
  const jar = await cookies();
  const token = jar.get(ACCESS_COOKIE)?.value;
  // Còn refresh token mà không có access token: proxy chưa làm mới được vì API trục trặc tạm thời. Báo lỗi để
  // người dùng thử lại (app/admin/error.tsx), không đưa về trang đăng nhập.
  if (!token && jar.has(REFRESH_COOKIE)) throw new Error(vi.form.offline);
  if (!token) redirect('/admin/login');
  return authHeaders(token);
}

/** Gọi API đọc dữ liệu cho trang; 401 thì về trang đăng nhập. */
export async function load<T>(
  call: (opts: { headers: HeadersInit }) => Promise<{ data: T }>,
): Promise<T> {
  const opts = await adminAuth();
  try {
    return (await call(opts)).data;
  } catch (err) {
    authRedirect(err);
    throw err;
  }
}

/**
 * Lỗi API cần chuyển trang: 401 về đăng nhập; PASSWORD_CHANGE_REQUIRED (tài khoản còn dùng mật khẩu tạm, FN-09 AC-03)
 * sang đặt mật khẩu mới, không báo "Không kết nối được máy chủ". Lỗi khác không làm gì, nơi gọi tự xử lý.
 */
export function authRedirect(err: unknown): void {
  if (!(err instanceof ApiClientError)) return;
  if (err.status === 401) redirect('/admin/login');
  if (err.code === 'PASSWORD_CHANGE_REQUIRED') redirect(NEW_PASSWORD_PATH);
}

/** Đổi lỗi API thành trạng thái form. Lỗi khác ApiClientError ném tiếp để Next hiện trang lỗi. */
export function formError(err: unknown): FormState {
  if (!(err instanceof ApiClientError)) throw err;
  authRedirect(err);
  return { errors: fieldErrors(err.details), message: err.message || vi.error.INTERNAL_ERROR };
}

/** Gọi API ghi; thành công thì chuyển về `next`, lỗi thì trả trạng thái form. */
export async function mutate(
  call: (opts: { headers: HeadersInit }) => Promise<unknown>,
  next: string,
): Promise<FormState> {
  const opts = await adminAuth();
  try {
    await call(opts);
  } catch (err) {
    return formError(err);
  }
  redirect(next);
}

/** Giá trị chuỗi của một ô form; rỗng là undefined. */
export function field(form: FormData, name: string): string | undefined {
  const v = form.get(name);
  if (typeof v !== 'string') return undefined;
  const t = v.trim();
  return t === '' ? undefined : t;
}

/**
 * Đường dẫn quay về lấy từ ô ẩn của form: chỉ nhận trang trong /admin/ (không nhận "//", "\" để tránh
 * chuyển hướng ra ngoài); sai thì dùng `fallback`.
 */
export function safeAdminPath(raw: string | undefined, fallback: string): string {
  if (!raw || !raw.startsWith('/admin/') || raw.includes('//') || raw.includes('\\'))
    return fallback;
  return raw;
}

/** Số nhập kiểu Việt (dấu phẩy thập phân, dấu chấm hàng nghìn) đổi về chuỗi API ("15,5" → "15.5"; không có dấu phẩy thì giữ nguyên). */
/** Số thập phân trong ô form (xem readDecimalInput); số không rõ cách đọc trả undefined, kiểm bằng decimalErrors. */
export function decimalField(form: FormData, name: string): string | undefined {
  return readDecimalInput(field(form, name)).value;
}

/** Lỗi của các ô số thập phân không rõ cách đọc ("12.500"); không có thì undefined. */
export function decimalErrors(form: FormData, names: string[]): Record<string, string> | undefined {
  const bad = names.filter((n) => readDecimalInput(field(form, n)).ambiguous);
  return bad.length ? Object.fromEntries(bad.map((n) => [n, vi.form.ambiguousNumber])) : undefined;
}

/** Tiền nhập "850.000" đổi về "850000". */
export function moneyField(form: FormData, name: string): string | undefined {
  const v = field(form, name);
  return v === undefined ? undefined : v.replace(/[\s.]/g, '');
}

/** Số nguyên; sai dạng giữ NaN để API báo lỗi đúng trường. */
export function intField(form: FormData, name: string): number | undefined {
  const v = field(form, name);
  return v === undefined ? undefined : Number(v);
}

/** Dựng URL kèm query, bỏ giá trị rỗng. */
export function href(path: string, query: Record<string, string | number | undefined>): string {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(query)) if (v !== undefined && v !== '') q.set(k, String(v));
  const s = q.toString();
  return s ? `${path}?${s}` : path;
}

/** Chuỗi query của bộ lọc hiện tại (để form quay lại đúng trang sau khi lưu). */
export function queryString(query: Record<string, string | number | undefined>): string {
  return href('', query).replace(/^\?/, '');
}

/** URL danh sách sau khi lưu: giữ bộ lọc trong `back`, bỏ tham số mở drawer, thêm done và tên. */
export function backTo(path: string, form: FormData, done: string, name?: string): string {
  const q = new URLSearchParams(field(form, 'back') ?? '');
  for (const k of ['new', 'edit', 'params', 'newPrice']) q.delete(k);
  q.set('done', done);
  if (name) q.set('n', name);
  return `${path}?${q}`;
}
