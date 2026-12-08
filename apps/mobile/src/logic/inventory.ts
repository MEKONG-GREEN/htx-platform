import type {
  IssueLineInput,
  IssuePurpose,
  PaymentStatus,
  PlanStepOption,
  ReceiptLineInput,
  StockItem,
  StockSource,
  StocktakeLine,
  StocktakeReason,
} from '@htx/api-client';
import { formatNumber, formatVnd, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';
import { normalizeQty } from './production';

/**
 * Logic thuần kho vật tư (FN-17..19). Số lượng là chuỗi tối đa 3 chữ số lẻ, tính bằng bigint phần nghìn; tiền là số
 * nguyên đồng (bigint). Máy chủ kiểm lại mọi thứ (tồn kho, hạn dùng) trong transaction.
 */

/** Số lượng có thể âm (lệch kiểm kê) → phần nghìn. */
export function parseSigned(s: string): bigint | null {
  const v = s.trim();
  if (v.startsWith('-')) {
    const n = parseArea(v.slice(1));
    return n === null ? null : -n;
  }
  return parseArea(v);
}

export function formatSigned(n: bigint): string {
  return n < 0n ? `-${formatThousandths(-n)}` : formatThousandths(n);
}

/** Số lượng hiển thị kiểu Việt Nam ("10.5" → "10,5"). */
export const qty = (s: string) => formatNumber(s);

/** Tiền gõ tay: chỉ chữ số, bỏ dấu chấm phân cách ("850.000" → 850000n). */
export function parseMoney(s: string): bigint | null {
  const v = s.trim().replace(/[.\s]/g, '');
  return /^\d{1,15}$/.test(v) ? BigInt(v) : null;
}

export const money = (s: string | bigint) => formatVnd(typeof s === 'bigint' ? s : BigInt(s));

/** Thành tiền = số lượng × đơn giá, làm tròn nửa lên tới đồng (FN-18 BR-01, FN-19 BR-02; như máy chủ). */
export function lineAmount(quantity: string, price: string): bigint {
  const q = parseArea(quantity);
  const p = parseMoney(price);
  if (q === null || p === null) return 0n;
  return (q * p + 500n) / 1000n;
}

export const sumAmounts = (lines: readonly { qty: string; price: string }[]) =>
  lines.reduce((s, l) => s + lineAmount(l.qty, l.price), 0n);

/** HSD gõ "11/2027" → "2027-11" (G5-12); sai thì null. */
export function parseExpiry(s: string): string | null {
  const m = /^(\d{1,2})\s*\/\s*(\d{4})$/.exec(s.trim());
  if (!m?.[1] || !m[2]) return null;
  const mo = Number(m[1]);
  if (mo < 1 || mo > 12) return null;
  return `${m[2]}-${String(mo).padStart(2, '0')}`;
}

/** "2027-11" → "11/2027". */
export function expiryText(ym: string): string {
  const [y, m] = ym.split('-');
  return `${m}/${y}`;
}

/** Quá hạn khi tháng HSD trước tháng của ngày nhập (FN-18 AC-02, G5-12). */
export function isExpired(ym: string, receivedOn: string): boolean {
  return ym < receivedOn.slice(0, 7);
}

export interface ReceiptLineForm {
  key: string;
  materialId: string | null;
  qty: string;
  price: string;
  lot: string;
  expiry: string;
}

/** Kiểm phiếu nhập trên máy (FN-18 B3, ngoại lệ); khóa lỗi như API ("lines.0.qty"). */
export function checkReceipt(
  source: StockSource | null,
  receivedOn: string,
  lines: readonly ReceiptLineForm[],
  reason: string | null,
): Record<string, string> {
  const e: Record<string, string> = {};
  if (!source) e.source = vi.common.required;
  if (reason !== null && !reason.trim()) e.reason = vi.receipt.err.reason;
  if (lines.length === 0) e.lines = vi.receipt.err.lines;
  lines.forEach((l, i) => {
    const p = `lines.${i}.`;
    if (!l.materialId) e[`${p}materialId`] = vi.receipt.err.material;
    const q = parseArea(l.qty);
    if (q === null || q <= 0n) e[`${p}qty`] = vi.receipt.err.qty;
    if (source === 'purchase') {
      const price = parseMoney(l.price);
      if (!l.price.trim()) e[`${p}unitPrice`] = vi.receipt.err.price;
      else if (price === null || price <= 0n) e[`${p}unitPrice`] = vi.receipt.err.priceZero;
    } else if (l.price.trim() && parseMoney(l.price) === null) {
      e[`${p}unitPrice`] = vi.receipt.err.price;
    }
    if (l.expiry.trim()) {
      const ym = parseExpiry(l.expiry);
      if (ym === null) e[`${p}expiry`] = vi.receipt.err.expiry;
      else if (isExpired(ym, receivedOn)) e[`${p}expiry`] = vi.receipt.err.expired;
    }
  });
  return e;
}

export function receiptLines(lines: readonly ReceiptLineForm[]): ReceiptLineInput[] {
  return lines.map((l) => {
    const out: ReceiptLineInput = { materialId: l.materialId ?? '', qty: normalizeQty(l.qty) };
    const price = parseMoney(l.price);
    if (price !== null) out.unitPrice = price.toString();
    if (l.lot.trim()) out.lotNo = l.lot.trim();
    const ym = parseExpiry(l.expiry);
    if (ym) out.expiry = ym;
    return out;
  });
}

export interface IssueLineForm {
  key: string;
  materialId: string | null;
  qty: string;
  price: string;
}

/** Tồn theo vật tư (phần nghìn). */
export function balances(items: readonly StockItem[]): Map<string, bigint> {
  return new Map(items.map((i) => [i.materialId, parseArea(i.qty) ?? 0n]));
}

/**
 * Kiểm phiếu xuất trên máy (FN-19 B2–B4, ngoại lệ): không xuất quá tồn (cộng mọi dòng cùng vật tư, AC-01), thiếu người
 * nhận, kế hoạch, bước, lý do, giá bán, Đã thu / Ghi nợ.
 */
export function checkIssue(
  v: {
    purpose: IssuePurpose | null;
    planId: string | null;
    stepId: string | null;
    staffId: string | null;
    reason: string;
    payment: PaymentStatus | null;
  },
  lines: readonly IssueLineForm[],
  stock: readonly StockItem[],
): Record<string, string> {
  const e: Record<string, string> = {};
  if (!v.purpose) e.purpose = vi.common.required;
  if (!v.staffId) e.staffId = v.purpose === 'sale' ? vi.issue.err.buyer : vi.issue.err.receiver;
  if (v.purpose === 'plan') {
    if (!v.planId) e.planId = vi.issue.err.plan;
    else if (!v.stepId) e.stepId = vi.issue.err.step;
  }
  if (v.purpose === 'sale' && !v.payment) e.payment = vi.issue.err.payment;
  if (v.purpose === 'other' && !v.reason.trim()) e.reason = vi.issue.err.reason;
  if (lines.length === 0) e.lines = vi.issue.err.lines;
  const need = new Map<string, bigint>();
  lines.forEach((l) => {
    const q = parseArea(l.qty);
    if (l.materialId && q !== null) need.set(l.materialId, (need.get(l.materialId) ?? 0n) + q);
  });
  const bal = balances(stock);
  lines.forEach((l, i) => {
    const p = `lines.${i}.`;
    if (!l.materialId) e[`${p}materialId`] = vi.issue.err.material;
    const q = parseArea(l.qty);
    if (q === null || q <= 0n) e[`${p}qty`] = vi.issue.err.qty;
    else if (l.materialId) {
      const have = bal.get(l.materialId) ?? 0n;
      if ((need.get(l.materialId) ?? 0n) > have) {
        const unit = stock.find((s) => s.materialId === l.materialId)?.unit ?? '';
        e[`${p}qty`] = vi.issue.err.stock(qty(formatThousandths(have)), unit);
      }
    }
    if (v.purpose === 'sale' && parseMoney(l.price) === null)
      e[`${p}unitPrice`] = vi.issue.err.price;
  });
  return e;
}

export function issueLines(
  purpose: IssuePurpose,
  lines: readonly IssueLineForm[],
): IssueLineInput[] {
  return lines.map((l) => {
    const out: IssueLineInput = { materialId: l.materialId ?? '', qty: normalizeQty(l.qty) };
    const price = parseMoney(l.price);
    if (purpose === 'sale' && price !== null) out.unitPrice = price.toString();
    return out;
  });
}

/** Dòng gợi ý khi chọn bước quy trình: vật tư của bước với số định mức (G5-10). */
export function stepLines(step: PlanStepOption, key: () => string): IssueLineForm[] {
  return step.materials.map((m) => ({
    key: key(),
    materialId: m.materialId,
    qty: m.norm,
    price: '',
  }));
}

/** Vật tư sắp hết: tồn < mức tối thiểu (FN-17 BR-02). */
export const lowItems = (items: readonly StockItem[]) => items.filter((i) => i.low);

/** Thanh tồn so với mức tối thiểu (0..1), đầy khi gấp đôi mức tối thiểu hoặc không có mức. */
export function stockBar(i: StockItem): number {
  const q = parseArea(i.qty) ?? 0n;
  const min = i.minQty === null ? null : parseArea(i.minQty);
  if (min === null || min === 0n) return q > 0n ? 1 : 0;
  const r = Number((q * 1000n) / (min * 2n)) / 1000;
  return Math.max(0, Math.min(1, r));
}

// --- Kiểm kê (FN-17 B2–B4) ---

export interface CountForm {
  actual: string;
  reason: StocktakeReason | null;
  note: string;
}

/** Lệch = thực tế − hệ thống; chưa nhập hoặc sai thì null. */
export function diffOf(system: string, actual: string): bigint | null {
  if (!actual.trim()) return null;
  const a = parseArea(normalizeQty(actual));
  const s = parseArea(system);
  if (a === null || s === null) return null;
  return a - s;
}

export interface CountSummary {
  counted: number;
  diffs: number;
  missingReason: string[];
}

/** Đếm dòng đã nhập, dòng lệch, dòng lệch chưa có lý do ("Còn N dòng lệch chưa chọn lý do", AC-02). */
export function countSummary(
  lines: readonly Pick<StocktakeLine, 'materialId' | 'systemQty'>[],
  form: Readonly<Record<string, CountForm>>,
): CountSummary {
  let counted = 0;
  let diffs = 0;
  const missingReason: string[] = [];
  for (const l of lines) {
    const f = form[l.materialId];
    const d = f ? diffOf(l.systemQty, f.actual) : null;
    if (d === null) continue;
    counted++;
    if (d !== 0n) {
      diffs++;
      if (!f?.reason) missingReason.push(l.materialId);
    }
  }
  return { counted, diffs, missingReason };
}

export function countForm(lines: readonly StocktakeLine[]): Record<string, CountForm> {
  const out: Record<string, CountForm> = {};
  for (const l of lines)
    out[l.materialId] = { actual: l.actualQty ?? '', reason: l.reason, note: l.note ?? '' };
  return out;
}

/** Lý do hiển thị ở màn xong ("Hao hụt tự nhiên, Hư hỏng do mưa"). */
export function reasonsText(lines: readonly Pick<StocktakeLine, 'reason'>[]): string {
  const set = new Set<StocktakeReason>();
  for (const l of lines) if (l.reason) set.add(l.reason);
  return [...set].map((r) => vi.stocktake.reasonLabel[r]).join(', ');
}

/** Còn nợ của phiếu bán sau khi thu một khoản: không âm. */
export function canPay(remaining: string, amount: string): boolean {
  const a = parseMoney(amount);
  return a !== null && a > 0n && a <= BigInt(remaining);
}
