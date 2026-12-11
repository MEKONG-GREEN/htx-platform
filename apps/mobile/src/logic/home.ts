import type { HomeInfo, ModuleAccess, ModuleKey } from '@htx/api-client';
import { formatLunarShort, lunarOf, vi } from '@htx/shared';

export interface Tile {
  module: ModuleKey;
  viewOnly: boolean;
}

/** Lưới module: chỉ module HTX đã bật và người dùng có quyền; quyền Xem gắn nhãn "Chỉ xem" (FN-28 B4, BR-01). */
export function homeTiles(modules: readonly ModuleAccess[]): Tile[] {
  return modules
    .filter((m) => m.enabled && m.level !== 'none')
    .map((m) => ({ module: m.module, viewOnly: m.level === 'view' }));
}

export type Access = 'ok' | 'disabled' | 'noPermission';

/** Mở module từ thông báo hoặc đường dẫn: không đủ quyền thì ra màn KhongCoQuyen, không gọi dữ liệu (FN-28 AC-02). */
export function moduleAccess(home: Pick<HomeInfo, 'modules'>, module: string): Access {
  const m = home.modules.find((x) => x.module === module);
  if (!m?.enabled) return 'disabled';
  return m.level === 'none' ? 'noPermission' : 'ok';
}

const pad = (n: number) => String(n).padStart(2, '0');

/** Ngày theo giờ Việt Nam: { y, m, d, weekday }. */
export function vnDate(at: Date): { y: number; m: number; d: number; weekday: number } {
  const v = new Date(at.getTime() + 7 * 3600 * 1000);
  return {
    y: v.getUTCFullYear(),
    m: v.getUTCMonth() + 1,
    d: v.getUTCDate(),
    weekday: v.getUTCDay(),
  };
}

/** "Thứ Ba, 01/12 (23/10 ÂL)" như đầu TrangChuDaiDien, ChiTietNgay (FN-28 B1). */
export function dayTitle(at: Date): string {
  const { m, d, weekday } = vnDate(at);
  return `${vi.home.weekday[weekday]}, ${pad(d)}/${pad(m)} (${formatLunarShort(lunarOf(at))})`;
}

/** Ngày dạng yyyy-MM-dd theo giờ Việt Nam. */
export function isoDay(at: Date): string {
  const { y, m, d } = vnDate(at);
  return `${y}-${pad(m)}-${pad(d)}`;
}
