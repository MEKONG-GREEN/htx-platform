import Link from 'next/link';
import type { ReactNode } from 'react';
import type { AdminDataColumn, AdminDataRow } from '@htx/api-client';
import {
  type AdminCellKind,
  type AdminDataSection,
  type ModuleKey,
  adminCell,
  adminColLabel,
  adminValue,
  shortRange,
  vi,
} from '@htx/shared';
import { Badge, type Tone } from '@/components/admin/ui';
import { href } from '@/lib/admin';

const t = vi.adminData;

/** Module của từng mục (dòng của HTX tắt module hiện nhãn "Module … tắt"). */
export const SECTION_MODULE: Record<AdminDataSection, ModuleKey> = {
  plans: 'plan',
  diary: 'diary',
  contracts: 'sales',
  inventory: 'inventory',
  services: 'service',
  tasks: 'task',
  staff: 'staff',
};

const TONE: Record<string, Tone> = {
  ok: 'ok',
  signed: 'ok',
  completed: 'ok',
  paid: 'ok',
  done: 'ok',
  approved: 'ok',
  active: 'ok',
  closed: 'neu',
  cancelled: 'neu',
  none: 'neu',
  module_off: 'neu',
  deviation: 'err',
  missing_photo: 'err',
  late: 'err',
  out: 'err',
  unpaid: 'err',
  overdue: 'err',
  adjusted: 'info',
  pending: 'info',
  submitted: 'info',
  low: 'info',
  starting: 'info',
  in_progress: 'info',
  new: 'info',
  received: 'info',
};

function status(col: string, v: string | undefined): ReactNode {
  if (!v) return undefined;
  return <Badge tone={TONE[v] ?? 'neu'}>{adminValue(col, v)}</Badge>;
}

/** Cột hiển thị: tiêu đề và cách dựng ô từ các ô API của dòng. */
export interface ViewCol {
  key: string;
  label: string;
  render: (c: Record<string, string>) => ReactNode;
}

type Override = Partial<Record<string, ((c: Record<string, string>) => ReactNode) | null>>;

const qtyUnit = (q: string | undefined, u: string | undefined) =>
  q ? `${adminCell('qty', '', q)} ${adminValue('unit', u ?? '')}`.trim() : undefined;

/** Kế hoạch, đợt xuất chuồng của vật nuôi có số con thay diện tích. */
const areaOrHeads = (c: Record<string, string>) =>
  c.head_count
    ? t.heads(adminCell('qty', '', c.head_count) ?? c.head_count)
    : adminCell('qty', 'area_ha', c.area_ha);

// Ghép, đổi cách hiện cột theo thiết kế WebDL*; null là ẩn cột (vẫn có trong file xuất).
const OVERRIDES: Record<string, Override> = {
  plans: {
    crop: (c) => [c.crop, c.variety].filter(Boolean).join(' '),
    variety: null,
    area_ha: areaOrHeads,
    head_count: null,
    starts_on: (c) => shortRange(c.starts_on ?? '', c.ends_on ?? ''),
    ends_on: null,
    process: (c) =>
      c.process?.replace(/^(.*) · (\d+)$/, (_m, name: string, v: string) =>
        t.processVersion(name, v),
      ),
    expected_yield: (c) => qtyUnit(c.expected_yield, c.yield_unit),
    yield_unit: null,
    diary: (c) => (
      <>
        {t.steps((c.diary ?? '').replace('/', ' / '))}
        {c.progress === 'late' ? <> {status('progress', 'late')}</> : null}
      </>
    ),
    progress: null,
  },
  steps: {
    photos: (c) => (c.photos && c.photos !== '0' ? t.photos(c.photos) : undefined),
    plan_id: null,
  },
  harvest: {
    area_ha: areaOrHeads,
    head_count: null,
    quantity: (c) => qtyUnit(c.quantity, c.unit),
    unit: null,
    plan_id: null,
  },
  contracts: {
    product: (c) => [c.product, qtyUnit(c.qty, c.unit)].filter(Boolean).join(' · '),
    qty: null,
    unit: null,
    qr: (c) => (c.qr && /^\d+$/.test(c.qr) ? t.scans(c.qr) : status('qr', c.qr)),
  },
  stock: {
    on_hand: (c) => qtyUnit(c.on_hand, c.unit),
    received: (c) => qtyUnit(c.received, c.unit),
    issued: (c) => qtyUnit(c.issued, c.unit),
    unit: null,
  },
  consumption: {
    issued: (c) => qtyUnit(c.issued, c.unit),
    used: (c) => qtyUnit(c.used, c.unit),
    unit: null,
  },
};

const LABEL: Record<string, Record<string, string>> = {
  plans: { crop: t.col.crop_variety, starts_on: t.col.sowing, area_ha: t.col.area_heads },
  harvest: { area_ha: t.col.area_heads },
  consumption: { issued: t.col.plan_issued },
};

/** Tên khung nhìn của tab (mục Nhật ký, Kho có nhiều khung). */
export function viewOf(section: AdminDataSection, tab: string): string {
  if (section === 'diary') return tab === 'harvest' ? 'harvest' : 'steps';
  if (section === 'inventory') return tab;
  return section;
}

export function viewCols(
  section: AdminDataSection,
  tab: string,
  cols: AdminDataColumn[],
): ViewCol[] {
  const view = viewOf(section, tab);
  const ov = OVERRIDES[view] ?? {};
  const out: ViewCol[] = [];
  for (const col of cols) {
    const o = ov[col.key];
    if (o === null) continue;
    out.push({
      key: col.key,
      label: LABEL[view]?.[col.key] ?? adminColLabel(section, col.key),
      render:
        o ??
        (col.kind === 'status'
          ? (c) => status(col.key, c[col.key])
          : (c) => adminCell(col.kind as AdminCellKind, col.key, c[col.key])),
    });
  }
  return out;
}

/** Thao tác của dòng (chỉ xem): Kế hoạch → Xem nhật ký; bước nhật ký → Xem chi tiết. */
export function rowAction(
  section: AdminDataSection,
  tab: string,
  row: AdminDataRow,
  stepHref: (id: string) => string,
): ReactNode {
  if (section === 'plans')
    return (
      <Link
        href={href('/admin/data/diary', { htxId: row.htxId, planId: row.id })}
        className="adm-link"
      >
        {t.viewDiary}
      </Link>
    );
  if (section === 'diary' && viewOf(section, tab) === 'steps')
    return (
      <Link href={stepHref(row.id)} className="adm-link">
        {t.viewDetail}
      </Link>
    );
  return null;
}
