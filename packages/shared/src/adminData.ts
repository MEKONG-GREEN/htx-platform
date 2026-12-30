/**
 * Hiển thị dữ liệu theo module của Admin (FN-31, FN-32). API trả ô dạng chuỗi kèm loại cột; web định dạng ở đây.
 */
import { formatArea, formatDate, formatDateTime, formatNumber, formatVnd } from './format.js';
import { vi } from './i18n/vi.js';

export const ADMIN_DATA_SECTIONS = [
  'plans',
  'diary',
  'contracts',
  'inventory',
  'services',
  'tasks',
  'staff',
] as const;
export type AdminDataSection = (typeof ADMIN_DATA_SECTIONS)[number];

export function isAdminDataSection(s: string | undefined): s is AdminDataSection {
  return (ADMIN_DATA_SECTIONS as readonly string[]).includes(s ?? '');
}

export type AdminCellKind =
  'text' | 'money' | 'qty' | 'date' | 'count' | 'ratio' | 'status' | 'masked';

const t = vi.adminData;

/** Nhãn của một giá trị trạng thái theo khóa cột; không có nhãn thì giữ nguyên. */
export function adminValue(col: string, value: string): string {
  return t.value[col]?.[value] ?? value;
}

/** Chữ hiển thị của một ô; rỗng là undefined (bảng hiện "—"). */
export function adminCell(
  kind: AdminCellKind,
  col: string,
  value: string | undefined,
): string | undefined {
  if (value === undefined || value === '') return undefined;
  switch (kind) {
    case 'money':
      return /^-?\d+$/.test(value) ? formatVnd(BigInt(value)) : value;
    case 'qty':
      return col.endsWith('_ha') ? formatArea(value) : formatNumber(value);
    case 'date':
      return formatDate(value);
    case 'status':
      return adminValue(col, value);
    default:
      return value;
  }
}

/** Tiêu đề cột theo mục. */
export function adminColLabel(section: string, col: string): string {
  return t.colBySection[section]?.[col] ?? (t.col as Record<string, string>)[col] ?? col;
}

/** "18/11 → 25/11" từ hai ngày yyyy-MM-dd. */
export function shortRange(from: string, to: string): string {
  const d = (s: string) => (s ? formatDate(s).slice(0, 5) : '');
  return `${d(from)} → ${d(to)}`;
}

/** Thời điểm hoạt động: giờ nếu hôm nay, "Hôm qua", không thì dd/MM (giờ Việt Nam). */
export function activityTime(at: string, now: Date = new Date()): string {
  const day = (d: Date | string) => formatDate(d);
  if (day(at) === day(now)) return formatDateTime(at).slice(0, 5);
  if (day(at) === day(new Date(now.getTime() - 86_400_000))) return t.yesterday;
  return day(at).slice(0, 5);
}

/** Câu hoạt động từ mã audit_log ("plan.create" → "HTX A · Lê B tạo kế hoạch"). */
export function activityText(a: { action: string; htxName?: string; userName?: string }): string {
  const [ent = '', verb = ''] = a.action.split('.');
  const what =
    t.activity[a.action] ?? `${t.verb[verb] ?? t.verbOther} ${t.entity[ent] ?? t.entityOther}`;
  const parts = [a.htxName, a.userName].filter(Boolean);
  const who = parts.length ? parts.join(' · ') : t.actorAdmin;
  return `${who} ${what}`;
}

/** Điểm 0–1 dạng chuỗi → phần trăm nguyên ("0.67" → 67). */
export function scorePct(score: string): number {
  return Math.round(Number(score) * 100);
}
