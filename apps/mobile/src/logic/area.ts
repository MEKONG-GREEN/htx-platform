import { ApiClientError } from '@htx/api-client';
import { vi } from '@htx/shared';

/**
 * Diện tích (ha) truyền dạng chuỗi tối đa 3 chữ số lẻ; cộng bằng số nguyên phần nghìn, không dùng số thực cho số
 * nghiệp vụ (CLAUDE.md).
 */
const AREA_RE = /^\d{1,9}(\.\d{1,3})?$/;

export function parseArea(s: string): bigint | null {
  const v = s.trim().replace(',', '.');
  if (!AREA_RE.test(v)) return null;
  const [int = '0', frac = ''] = v.split('.');
  return BigInt(int) * 1000n + BigInt(frac.padEnd(3, '0'));
}

export function formatThousandths(n: bigint): string {
  const int = n / 1000n;
  const frac = (n % 1000n).toString().padStart(3, '0').replace(/0+$/, '');
  return frac ? `${int}.${frac}` : `${int}`;
}

export type FieldErrors = Record<string, string>;

/** Lỗi trường từ API ({ details: [{ path, message }] }) để tô đỏ dưới ô (KhaiBaoHTXLoi). */
export function fieldErrors(err: unknown): FieldErrors {
  if (!(err instanceof ApiClientError) || !Array.isArray(err.details)) return {};
  const out: FieldErrors = {};
  for (const d of err.details as { path?: unknown; message?: unknown }[]) {
    if (typeof d.path === 'string' && typeof d.message === 'string') out[d.path] ??= d.message;
  }
  return out;
}

/** Một dòng diện tích sản xuất theo cây trồng trên màn KhaiBaoHTX. */
export interface LandUseRow {
  cropId: string;
  areaHa: string;
}

/**
 * Kiểm diện tích theo cây trồng trước khi gửi (FN-12 ngoại lệ "chưa nhập diện tích"); khóa lỗi và câu cùng với API:
 * `areas` khi chưa có dòng nào, `areas.{i}.areaHa` cho từng dòng.
 */
export function checkAreas(rows: readonly LandUseRow[]): FieldErrors {
  if (rows.length === 0) return { areas: vi.declare.missingArea };
  const out: FieldErrors = {};
  rows.forEach((r, i) => {
    const key = `areas.${i}.areaHa`;
    if (r.areaHa.trim() === '') out[key] = vi.declare.missingRowArea;
    else if ((parseArea(r.areaHa) ?? 0n) === 0n) out[key] = vi.declare.badArea;
  });
  return out;
}

/** Tổng diện tích các dòng hợp lệ (ha, chuỗi); dòng trống hoặc sai bỏ qua để tổng cập nhật khi đang gõ. */
export function sumAreas(rows: readonly LandUseRow[]): string {
  return formatThousandths(rows.reduce((s, r) => s + (parseArea(r.areaHa) ?? 0n), 0n));
}

/** Số chỗ cần sửa cho banner "Còn N chỗ cần sửa". */
export function errorCount(errs: FieldErrors): number {
  return Object.keys(errs).length;
}

/**
 * Banner lỗi khi lưu: câu đếm số chỗ cần sửa kèm từng câu lỗi. Máy chủ có thể trả lỗi cho trường không có ô trên màn
 * (vd. planId "Kế hoạch chưa tới bước Thu hoạch"), nên banner phải ghi rõ câu lỗi chứ không chỉ "đã tô đỏ".
 */
export function errorListText(errs: FieldErrors, head?: string): string {
  const msgs = [...new Set(Object.values(errs))];
  return [head ?? vi.form.errorListHead(errorCount(errs)), ...msgs.map((m) => `• ${m}`)].join('\n');
}

/** Câu lỗi đầu tiên của lỗi theo trường (ô nhập lẻ trong khung nhỏ). */
export const firstError = (errs: FieldErrors): string | undefined => Object.values(errs)[0];
