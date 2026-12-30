import {
  ApiClientError,
  type Link,
  type LinkDataType,
  type LinkMonths,
  type LinkRow,
  type LinkValueKind,
} from '@htx/api-client';
import { formatArea, formatNumber, formatVnd, linkShownTypes, vi } from '@htx/shared';
import { loginErrorText } from './auth';
import { dm, dmy } from './production';
import { isoVn } from './task';

/**
 * Logic thuần của liên kết dữ liệu HTX (FN-26). Kiểm form giống máy chủ để báo lỗi ngay trên máy (LienKetLoi).
 */

type Errors = Record<string, string>;

export interface LinkForm {
  ownerHtxId: string | null;
  dataTypes: LinkDataType[];
  months: LinkMonths | null;
  reason: string;
}

export function checkLink(f: LinkForm): Errors {
  const e: Errors = {};
  if (!f.ownerHtxId) e.ownerHtxId = vi.link.err.htx;
  if (f.dataTypes.length === 0) e.dataTypes = vi.link.err.dataTypes;
  if (!f.months) e.months = vi.link.err.months;
  if ([...f.reason.trim()].length > 500) e.reason = vi.link.err.reasonLong;
  return e;
}

/** Bật/tắt một loại, giữ thứ tự danh mục. */
export function toggleType(
  all: readonly LinkDataType[],
  cur: readonly LinkDataType[],
  t: LinkDataType,
): LinkDataType[] {
  const next = cur.includes(t) ? cur.filter((x) => x !== t) : [...cur, t];
  return all.filter((x) => next.includes(x));
}

/** "Lịch vụ, giá vật tư": tên ngắn, từ thứ hai viết thường như artboard DSLienKet; giữa câu thì viết thường cả. */
export function typesText(types: readonly LinkDataType[], lead = true): string {
  return types
    .map((t, i) => {
      const s = vi.link.dataTypeShort[t];
      return lead && i === 0 ? s : s.charAt(0).toLowerCase() + s.slice(1);
    })
    .join(', ');
}

/** HTX ở đầu bên kia của liên kết. */
export const otherHtx = (l: Pick<Link, 'outgoing' | 'owner' | 'viewer'>) =>
  l.outgoing ? l.owner : l.viewer;

/** "2027-12-31" → "12/2027". */
export const monthYear = (iso: string) => dmy(iso).slice(3);

/** Tiêu đề dòng DSLienKet. */
export function linkTitle(l: Link): string {
  if (!l.outgoing && l.status === 'pending_owner') {
    return l.parentId ? vi.link.incomingMore(l.viewer.name) : vi.link.incomingTitle(l.viewer.name);
  }
  return otherHtx(l).name;
}

/** Dòng phụ trên DSLienKet theo chiều và trạng thái. */
export function linkSub(l: Link): string {
  const list = linkShownTypes(l);
  const types = typesText(list, false);
  const sent = dm(isoVn(l.requestedAt));
  if (l.status === 'active' && l.endsOn) {
    const until = monthYear(l.endsOn);
    return l.outgoing ? vi.link.rowView(types, until) : vi.link.rowShare(types, until);
  }
  if (!l.outgoing) return vi.link.rowSent(typesText(list), sent);
  const ask = l.parentId ? vi.link.rowAskMore(types) : vi.link.rowAsk(types);
  if (l.status === 'pending_admin') return `${ask} · ${vi.link.rowOwnerOk(l.owner.name)}`;
  if (l.status === 'rejected') return `${ask} · ${vi.link.rowRejected}`;
  if (l.status === 'revoked' && l.revokedAt)
    return `${ask} · ${vi.link.rowEnded(dmy(isoVn(l.revokedAt)))}`;
  if (l.status === 'expired' && l.endsOn) return `${ask} · ${vi.link.rowEnded(dmy(l.endsOn))}`;
  return `${ask} · ${vi.link.rowSentOn(sent)}`;
}

/** Nhãn trạng thái dòng: yêu cầu gửi mình chờ đồng ý là "Chờ duyệt" (đỏ) như artboard. */
export function linkBadge(l: Pick<Link, 'status' | 'outgoing'>): {
  text: string;
  tone: 'ok' | 'info' | 'danger' | 'neutral' | 'warn';
} {
  if (!l.outgoing && l.status === 'pending_owner')
    return { text: vi.link.waitingBadge, tone: 'danger' };
  const tone = {
    pending_owner: 'neutral',
    pending_admin: 'neutral',
    active: 'ok',
    expired: 'warn',
    revoked: 'warn',
    rejected: 'danger',
    merged: 'ok',
  } as const;
  return { text: vi.link.status[l.status], tone: tone[l.status] };
}

/** Màn mở khi bấm dòng: chiều mình xem và đang chạy sang XemLienKet, còn lại xem chi tiết hoặc duyệt. */
export function linkTarget(l: Pick<Link, 'actions'>): '/XemLienKet' | '/DuyetLienKet' {
  return l.actions.view ? '/XemLienKet' : '/DuyetLienKet';
}

/**
 * Tab đang xem trên XemLienKet: loại người dùng chọn nếu còn được phép, không thì loại đầu tiên được xem. Bản liên kết
 * lưu trên máy có thể là lúc chưa duyệt xong, còn cả loại sau đó bị từ chối.
 */
export function linkViewType(
  allowed: readonly LinkDataType[],
  picked: LinkDataType | null,
): LinkDataType | null {
  return picked !== null && allowed.includes(picked) ? picked : (allowed[0] ?? null);
}

const yieldUnits: Readonly<Record<string, string>> = vi.catalog.yieldUnit;

/** Sản lượng trả đơn vị dạng mã ("ton"); đổi sang chữ hiển thị ("tấn"). Mã lạ thì hiện nguyên văn. */
const yieldUnitText = (unit: string) => yieldUnits[unit]?.toLowerCase() ?? unit;

/** Hiện một ô số liệu theo kiểu giá trị (G7-12); chưa có thì "—". */
export function formatValue(
  v: string | undefined | null,
  kind: LinkValueKind,
  unit?: string | null,
): string {
  if (v === undefined || v === null || v === '') return '—';
  switch (kind) {
    case 'date':
      return dmy(v);
    case 'area':
      return formatArea(v);
    case 'percent':
      return `${v}%`;
    case 'money':
      return unit ? `${formatVnd(BigInt(v))}/${unit}` : formatVnd(BigInt(v));
    case 'quantity':
      return unit ? `${formatNumber(v)} ${yieldUnitText(unit)}` : formatNumber(v);
    case 'count':
      return formatNumber(v);
    default:
      return v;
  }
}

/** Nhãn dòng so sánh: giá và sản lượng dùng tên vật tư, sản phẩm, cây trồng; còn lại theo chỉ số. */
export function rowLabel(r: Pick<LinkRow, 'metric' | 'label'>): string {
  const m = vi.link.metric[r.metric];
  if (!r.label) return m;
  if (r.metric === 'expected_yield' || r.metric === 'harvested_yield')
    return `${r.label} · ${m.toLowerCase()}`;
  return r.label;
}

/**
 * Lỗi khi tải danh sách HTX ở TaoLienKet: báo đúng lý do thay vì để ô chọn trống. HTX chưa đồng ý điều khoản thì
 * mở màn điều khoản (Quản lý HTX đồng ý ở đó, Cán bộ HTX thấy lời nhắn chờ Quản lý); lỗi khác cho thử lại.
 */
export function linkOptionsError(err: unknown): { text: string; action: 'terms' | 'retry' } {
  const terms = err instanceof ApiClientError && err.code === 'TERMS_NOT_ACCEPTED';
  return { text: loginErrorText(err), action: terms ? 'terms' : 'retry' };
}
