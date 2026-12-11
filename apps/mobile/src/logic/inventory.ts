import type {
  Receipt,
  ReceiptSummary,
  IssueLineInput,
  IssuePurpose,
  PaymentStatus,
  PlanKind,
  PlanOption,
  PlanStepOption,
  ReceiptLineInput,
  StockItem,
  StockSource,
  StocktakeLine,
  StocktakeReason,
} from '@htx/api-client';
import { formatNumber, isMaterialGroupAllowed, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';
import { money, parseMoney } from './money';
import { normalizeQty } from './production';

/**
 * Logic thuần kho vật tư (FN-17..19). Số lượng là chuỗi tối đa 3 chữ số lẻ, tính bằng bigint phần nghìn; tiền là số
 * nguyên đồng (bigint). Máy chủ kiểm lại mọi thứ (tồn kho, hạn dùng) trong transaction.
 */

export function formatSigned(n: bigint): string {
  return n < 0n ? `-${formatThousandths(-n)}` : formatThousandths(n);
}

/** Số lượng hiển thị kiểu Việt Nam ("10.5" → "10,5"). */
export const qty = (s: string) => formatNumber(s);

export { money, parseMoney };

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

/**
 * Lựa chọn HSD (ô chọn "11/2027 ▾" của thiết kế): từ tháng của ngày nhập đến `months` tháng sau, dạng "MM/yyyy";
 * giá trị đang có ngoài khoảng đó (phiếu cũ) vẫn giữ ở đầu danh sách.
 */
export function expiryOptions(receivedOn: string, current: string, months = 72): string[] {
  const y0 = Number(receivedOn.slice(0, 4));
  const m0 = Number(receivedOn.slice(5, 7)) - 1;
  const out: string[] = [];
  for (let i = 0; i < months; i++) {
    const t = y0 * 12 + m0 + i;
    out.push(`${String((t % 12) + 1).padStart(2, '0')}/${Math.floor(t / 12)}`);
  }
  const cur = parseExpiry(current);
  const curText = cur ? expiryText(cur) : null;
  return curText && !out.includes(curText) ? [curText, ...out] : out;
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
 * Lỗi khi vật tư thuộc nhóm không dùng cho loại kế hoạch (Thức ăn, Vắc-xin/Thuốc chỉ cho vật nuôi); nhóm lấy từ tồn
 * kho, vật tư không có trong tồn thì bỏ qua (đã báo lỗi tồn kho).
 */
export function materialKindError(
  materialId: string | null,
  kind: PlanKind,
  stock: readonly Pick<StockItem, 'materialId' | 'group'>[],
): string | null {
  const group = stock.find((s) => s.materialId === materialId)?.group;
  if (!group || isMaterialGroupAllowed(kind, group)) return null;
  return vi.issue.err.materialKind(vi.catalog.materialGroup[group], vi.catalog.planKind[kind]);
}

/**
 * Đổi kế hoạch ở phiếu xuất: bỏ vật tư của các dòng không dùng được cho loại kế hoạch mới (giữ số lượng), kèm lỗi
 * theo từng dòng để người dùng chọn lại.
 */
export function dropDisallowedMaterials(
  lines: readonly IssueLineForm[],
  kind: PlanKind,
  stock: readonly Pick<StockItem, 'materialId' | 'group'>[],
): { lines: IssueLineForm[]; errors: Record<string, string> } {
  const errors: Record<string, string> = {};
  const next = lines.map((l, i) => {
    const err = materialKindError(l.materialId, kind, stock);
    if (!err) return l;
    errors[`lines.${i}.materialId`] = err;
    return { ...l, materialId: null };
  });
  return { lines: next, errors };
}

/**
 * Kiểm phiếu xuất trên máy (FN-19 B2–B4, ngoại lệ): không xuất quá tồn (cộng mọi dòng cùng vật tư, AC-01), thiếu người
 * nhận, kế hoạch, bước, lý do, giá bán, Đã thu / Ghi nợ; xuất cho kế hoạch thì vật tư phải thuộc nhóm dùng được cho
 * loại kế hoạch (planKind).
 */
export function checkIssue(
  v: {
    purpose: IssuePurpose | null;
    planId: string | null;
    stepId: string | null;
    staffId: string | null;
    reason: string;
    payment: PaymentStatus | null;
    planKind?: PlanKind | null;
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
    else if (v.purpose === 'plan' && v.planKind) {
      const kindErr = materialKindError(l.materialId, v.planKind, stock);
      if (kindErr) e[`${p}materialId`] = kindErr;
    }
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

/**
 * Dòng gợi ý khi chọn bước quy trình: vật tư của bước với số định mức (G5-10). Kế hoạch vật nuôi không có định mức
 * theo ha nên để trống số lượng.
 */
export function stepLines(
  step: PlanStepOption,
  key: () => string,
  plan?: Pick<PlanOption, 'kind'>,
): IssueLineForm[] {
  const livestock = plan?.kind === 'livestock';
  return step.materials.map((m) => ({
    key: key(),
    materialId: m.materialId,
    qty: livestock ? '' : m.norm,
    price: '',
  }));
}

/** Kế hoạch có định mức vật tư theo ha: chỉ kế hoạch cây trồng. */
export const hasNorm = (plan: Pick<PlanOption, 'kind'> | undefined) =>
  plan !== undefined && plan.kind !== 'livestock';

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

/** Dòng phụ của một vật tư trong phiếu nhập (thiết kế PhieuNhap): "40 bao × 850.000 đ · lô 2611 · HSD 11/2027". */
export function receiptLineText(
  l: Pick<ReceiptLineForm, 'qty' | 'price' | 'lot' | 'expiry'>,
  unit: string,
): string {
  const q = parseArea(normalizeQty(l.qty));
  const p = l.price.trim() ? parseMoney(l.price) : null;
  const ym = l.expiry.trim() ? parseExpiry(l.expiry) : null;
  return vi.receipt.lineSummary(
    q === null ? l.qty.trim() || '?' : qty(formatThousandths(q)),
    unit,
    p !== null && p > 0n ? money(p) : null,
    l.lot.trim() || null,
    ym ? expiryText(ym) : l.expiry.trim() || null,
  );
}

/**
 * Dòng phụ ở DSPhieuNhap: phiếu Mua ghi tên vật tư và tổng tiền; phiếu được cấp, hỗ trợ ghi số lượng
 * ("Giống OM18 8,6 tấn") vì không có tiền.
 */
export function receiptRowText(
  r: Pick<ReceiptSummary, 'source' | 'materials' | 'lines' | 'total'>,
): {
  materials: string;
  total: string | null;
} {
  if (r.source === 'purchase') return { materials: r.materials.join(', '), total: money(r.total) };
  return {
    materials: r.lines.map((l) => `${l.materialName} ${qty(l.qty)} ${l.unit}`).join(', '),
    total: null,
  };
}

/**
 * "Tiếp theo hệ thống sẽ" ở PhieuNhapXong: tồn mới từng vật tư; dòng chi phí chỉ với phiếu Mua có tiền; dòng ảnh chỉ
 * khi phiếu có ảnh hóa đơn.
 */
export function receiptDoneNext(
  r: Pick<Receipt, 'lines' | 'stock' | 'source' | 'total' | 'photos'>,
): string[] {
  const stock = r.lines.flatMap((l) => {
    const st = r.stock.find((x) => x.materialId === l.materialId);
    return st ? [vi.receipt.doneStock(st.name, qty(st.qty), st.unit)] : [];
  });
  return [
    ...new Set(stock),
    ...(r.source === 'purchase' && r.total !== '0' ? [vi.receipt.doneCost] : []),
    ...(r.photos.length > 0 ? [vi.receipt.donePhotos] : []),
  ];
}

/** Số thực tế ban đầu = số đã đếm, chưa đếm thì bằng số hệ thống (KiemKe: lệch 0 cho tới khi bấm −/+). */
export function countForm(lines: readonly StocktakeLine[]): Record<string, CountForm> {
  const out: Record<string, CountForm> = {};
  for (const l of lines)
    out[l.materialId] = {
      actual: l.actualQty ?? l.systemQty,
      reason: l.reason,
      note: l.note ?? '',
    };
  return out;
}

/** Nút −/+ của ô Thực tế: cộng trừ 1 đơn vị, giữ phần lẻ, không âm; ô đang sai thì tính từ 0. */
export function stepQty(value: string, delta: 1 | -1): string {
  const cur = parseArea(normalizeQty(value)) ?? 0n;
  const next = cur + BigInt(delta) * 1000n;
  return formatThousandths(next < 0n ? 0n : next);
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
