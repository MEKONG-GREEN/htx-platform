import { ApiClientError, type HtxProfile, type LandType } from '@htx/api-client';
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

/** Tổng diện tích = tổng các loại; ô trống hoặc sai bỏ qua (FN-12 BR-01, AC-01). */
export function totalArea(values: readonly string[]): string {
  return formatThousandths(values.reduce((sum, v) => sum + (parseArea(v) ?? 0n), 0n));
}

export interface AreaRow {
  landTypeId: string;
  name: string;
  areaHa: string;
}

/** Dòng diện tích ban đầu: đã khai thì theo hồ sơ; lần đầu thì mọi loại đất đang hiện (artboard KhaiBaoHTX). */
export function initialRows(
  profile: Pick<HtxProfile, 'landAreas'>,
  types: readonly LandType[],
): AreaRow[] {
  if (profile.landAreas.length > 0) {
    return profile.landAreas.map((a) => ({
      landTypeId: a.landTypeId,
      name: a.landTypeName,
      areaHa: a.areaHa,
    }));
  }
  return types
    .filter((t) => !t.hidden)
    .map((t) => ({ landTypeId: t.id, name: t.name, areaHa: '' }));
}

/** Loại đất còn thêm được ("+ Thêm loại"). */
export function addableTypes(rows: readonly AreaRow[], types: readonly LandType[]): LandType[] {
  return types.filter((t) => !t.hidden && !rows.some((r) => r.landTypeId === t.id));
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

/** Kiểm trên máy trước khi gửi: diện tích từng loại (FN-12 ngoại lệ "Loại đất đã thêm nhưng chưa nhập diện tích"). */
export function checkAreas(rows: readonly AreaRow[]): FieldErrors {
  const out: FieldErrors = {};
  rows.forEach((r, i) => {
    const v = parseArea(r.areaHa);
    if (v === null || v === 0n) out[`landAreas.${i}.areaHa`] = vi.declare.missingArea(r.name);
  });
  return out;
}

/** Số chỗ cần sửa cho banner "Còn N chỗ cần sửa". */
export function errorCount(errs: FieldErrors): number {
  return Object.keys(errs).length;
}
