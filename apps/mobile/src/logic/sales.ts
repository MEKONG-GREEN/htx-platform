import type {
  CollectionParcelOption,
  CollectionTicket,
  CollectionVehicle,
  ContractProductOption,
  MachineSource,
  PaymentStatus,
  PricePoint,
  ServiceKind,
  ServiceTicket,
  StockItem,
  WeighBatch,
} from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';
import { parseMoney } from './inventory';
import { dm } from './production';

/**
 * Logic thuần của dịch vụ, hợp đồng, thu gom, bảng giá (FN-20..24). Số lượng tính bằng số nguyên phần nghìn (bigint),
 * tiền bằng bigint đồng; không dùng số thực cho số nghiệp vụ. Kiểm form ở đây giống máy chủ để báo lỗi ngay trên máy.
 */

type Errors = Record<string, string>;

// ---------- FN-20 Dịch vụ ----------

/** Dịch vụ thuê máy (cày, bơm, gặt, loại tự tạo) cần loại máy và nguồn máy (G6-01); bán vật tư thì không. */
export const isMachineKind = (k: ServiceKind | null) => k !== null && k !== 'material';

/** Tiền dịch vụ (BR-01): số ngày công × giá mỗi ngày công, hoặc số lượng × đơn giá; làm tròn nửa lên tới đồng. */
export function serviceAmount(kind: ServiceKind | null, amountQty: string, price: string): bigint {
  if (!kind) return 0n;
  const q = parseArea(amountQty);
  const p = parseMoney(price);
  if (q === null || p === null) return 0n;
  return (q * p + 500n) / 1000n;
}

/** Số ngày công: lớn hơn 0, lẻ tới 0,1 (máy chủ kiểm cùng luật). */
export function validWorkDays(s: string): boolean {
  const d = parseArea(s);
  return d !== null && d > 0n && d % 100n === 0n;
}

export interface ServiceForm {
  kind: ServiceKind | null;
  customName: string;
  staffId: string | null;
  teamId: string | null;
  workOn: string | null;
  machineTypeId: string | null;
  machineSource: Extract<MachineSource, 'own' | 'rented'> | null;
  materialId: string | null;
  qty: string;
  workDays: string;
  unitPrice: string;
  payment: PaymentStatus | null;
}

/** Kiểm form PhieuDichVu / SuaDichVu (FN-20 B2, ngoại lệ). Bán vật tư không quá tồn (G6-05). */
export function checkService(f: ServiceForm, stock: readonly StockItem[]): Errors {
  const e: Errors = {};
  const err = vi.service.err;
  if (!f.kind) e.kind = err.kind;
  if (f.kind === 'custom' && !f.customName.trim()) e.customName = err.customName;
  if ((!f.staffId && !f.teamId) || (f.kind === 'material' && !f.staffId)) e.staffId = err.recipient;
  if (!f.workOn) e.workOn = err.workOn;
  if (parseMoney(f.unitPrice) === null) e.unitPrice = err.price;
  if (!f.payment) e.payment = err.payment;
  else if (f.teamId && !f.staffId && f.payment !== 'paid') e.payment = err.teamPaid;
  if (f.kind === 'material') {
    if (!f.materialId) e.materialId = err.material;
    const q = parseArea(f.qty);
    if (q === null || q <= 0n) e.qty = err.qty;
    else {
      const it = stock.find((x) => x.materialId === f.materialId);
      const left = it ? parseArea(it.qty) : null;
      if (it && left !== null && q > left) e.qty = err.stock(formatNumber(it.qty), it.unit);
    }
  } else if (f.kind) {
    if (!validWorkDays(f.workDays)) e.workDays = err.workDays;
    if (!f.machineTypeId) e.machineTypeId = err.machineType;
    if (!f.machineSource) e.machineSource = err.machineSource;
  }
  return e;
}

/** Tên dịch vụ trên dòng danh sách: loại tự tạo dùng tên đã gõ. */
export const serviceName = (t: Pick<ServiceTicket, 'kind' | 'customName'>) =>
  t.kind === 'custom' && t.customName ? t.customName : vi.service.kind[t.kind];

/** Dòng phụ DSDichVu theo thiết kế: cán bộ · diện tích · ngày công · ngày; tổ; bán vật tư trừ kho. */
export function serviceRow(t: ServiceTicket, warehouse: string | null): string {
  const days = t.workDays ? formatNumber(t.workDays) : '0';
  if (t.kind === 'material') {
    return vi.service.rowMaterial(
      t.recipientName,
      formatNumber(t.qty ?? '0'),
      t.materialUnit ?? '',
      warehouse,
    );
  }
  if (t.teamId) return vi.service.rowTeam(t.recipientName, t.teamMemberCount ?? 0, days);
  return vi.service.rowDays(t.recipientName, null, days, dm(t.workOn));
}

/** Tiền gọn trên dòng danh sách: "1,8 tr", "96,5 triệu" ở ô tổng; dưới 1 triệu ghi đủ. */
export function shortMoney(amount: string | bigint, long = false): string {
  const n = typeof amount === 'bigint' ? amount : BigInt(amount);
  if (n < 1_000_000n && n > -1_000_000n) return `${formatNumber(n.toString())} đ`;
  // Một chữ số lẻ, làm tròn nửa lên, bằng bigint.
  const tenths = (n * 10n + (n >= 0n ? 500_000n : -500_000n)) / 1_000_000n;
  const text = formatNumber(formatThousandths(tenths * 100n));
  return long ? `${text} triệu đ` : `${text} tr`;
}

/** Phiếu Ghi nợ đã ghi thu thì không sửa được (G6-23). */
export const serviceLocked = (t: Pick<ServiceTicket, 'payment' | 'paid' | 'cancelled'>) =>
  t.cancelled || (t.payment === 'debt' && BigInt(t.paid) > 0n);

/** Tỷ lệ thuê ngoài trên báo cáo máy, làm tròn tới phần trăm. */
export function percent(part: number, total: number): number {
  if (total <= 0) return 0;
  return Math.round((part * 100) / total);
}

// ---------- FN-21 Hợp đồng ----------

/** Thành tiền hợp đồng = số lượng × hệ số × giá; tấn bán theo đ/kg nên hệ số 1000 (như máy chủ). */
export function contractFactor(unit: string, priceUnit: string): bigint {
  return unit === 'tấn' && priceUnit === 'đ/kg' ? 1000n : 1n;
}

export function contractAmount(
  opt: Pick<ContractProductOption, 'unit' | 'priceUnit'> | undefined,
  quantity: string,
  price: string,
): bigint {
  if (!opt) return 0n;
  const q = parseArea(quantity);
  const p = parseMoney(price);
  if (q === null || p === null) return 0n;
  return (q * p * contractFactor(opt.unit, opt.priceUnit) + 500n) / 1000n;
}

/**
 * Số còn bán được của sản phẩm (BR-02): available của máy chủ đã trừ hợp đồng chưa hủy; khi sửa, cộng lại số lượng cũ
 * của chính hợp đồng này (máy chủ đọc với excludeContractId nên đã cộng).
 */
export const productKey = (o: Pick<ContractProductOption, 'planId' | 'product'>) =>
  `${o.planId}:${o.product}`;

const EMAIL_RE = /^[^\s@]+@[^\s@]+\.[^\s@]+$/;

export interface ContractForm {
  buyerName: string;
  buyerEmail: string;
  product: string | null;
  qty: string;
  price: string;
  deliverFrom: string | null;
  deliverTo: string | null;
}

/** Kiểm form TaoDonBan / SuaDonBan (FN-21 B2, AC-01): vượt số còn bán thì chặn với câu theo thiết kế. */
export function checkContract(f: ContractForm, options: readonly ContractProductOption[]): Errors {
  const e: Errors = {};
  const err = vi.contract.err;
  if (!f.buyerName.trim()) e.buyerName = err.buyer;
  if (!f.buyerEmail.trim()) e.buyerEmail = err.email;
  else if (!EMAIL_RE.test(f.buyerEmail.trim())) e.buyerEmail = err.emailFormat;
  const opt = options.find((o) => productKey(o) === f.product);
  if (!opt) e.product = err.product;
  const q = parseArea(f.qty);
  if (q === null || q <= 0n) e.qty = err.qty;
  else if (opt) {
    if (opt.product === 'straw' && q % 1000n !== 0n) e.qty = err.rolls;
    else {
      const left = parseArea(opt.available.startsWith('-') ? '0' : opt.available) ?? 0n;
      if (q > left) e.qty = err.left(formatNumber(opt.available), opt.unit);
    }
  }
  const p = parseMoney(f.price);
  if (p === null || p <= 0n) e.price = err.price;
  if (!f.deliverFrom || !f.deliverTo) e.deliverFrom = err.deliver;
  return e;
}

/** Nét ký hợp lệ khi có ít nhất một nét (máy chủ kiểm lại số nét, số điểm). */
export const hasSignature = (strokes: readonly (readonly number[][])[]) =>
  strokes.some((s) => s.length > 0);

/** Đổi điểm chạm trong khung (px) sang tọa độ chuẩn hóa 0..1, kẹp trong khung. */
export function normPoint(x: number, y: number, w: number, h: number): number[] {
  const clamp = (v: number) => Math.min(1, Math.max(0, v));
  const r = (v: number) => Math.round(v * 10_000) / 10_000;
  return [r(clamp(w > 0 ? x / w : 0)), r(clamp(h > 0 ? y / h : 0))];
}

// ---------- FN-23 Thu gom rơm ----------

export interface CollectionForm {
  parcelId: string | null;
  expectedRolls: string;
  appointmentOn: string | null;
  vehicle: CollectionVehicle | null;
}

/** Kiểm form thu gom (FN-23 B2): vượt dự báo của thửa thì báo lỗi như thiết kế (BR-03). */
export function checkCollection(
  f: CollectionForm,
  parcels: readonly CollectionParcelOption[],
): Errors {
  const e: Errors = {};
  const err = vi.collection.err;
  const p = parcels.find((x) => x.parcelId === f.parcelId);
  if (!p) e.parcelId = err.parcel;
  const n = /^\d{1,9}$/.test(f.expectedRolls.trim()) ? Number(f.expectedRolls.trim()) : 0;
  if (n <= 0) e.expectedRolls = err.expected;
  else if (p?.forecastRolls !== undefined && n > p.forecastRolls) {
    e.expectedRolls = err.over(formatNumber(p.forecastRolls), formatArea(p.areaHa));
  }
  if (!f.appointmentOn) e.appointmentOn = err.appointment;
  if (!f.vehicle) e.vehicle = err.vehicle;
  return e;
}

/** Tỷ lệ bước đã xong của phiếu (6 bước) cho thanh tiến độ. */
export const ticketProgress = (t: Pick<CollectionTicket, 'doneCount'>) => t.doneCount / 6;

/** Trạng thái bước trên PhieuThuGom: bước 5 tự Xong theo lô, bước 6 khóa tới khi bước 5 Xong (AC-01). */
export function stepState(
  t: Pick<CollectionTicket, 'steps' | 'status'>,
  no: number,
): 'done' | 'auto' | 'locked' | 'open' | 'closed' {
  const st = t.steps.find((x) => x.no === no);
  if (st?.done) return 'done';
  if (t.status === 'done' || t.status === 'ended') return 'closed';
  if (no === 5) return 'auto';
  if (no === 6 && !t.steps.find((x) => x.no === 5)?.done) return 'locked';
  return 'open';
}

/** Dòng phụ DSThuGom theo trạng thái. */
export function collectionRow(t: CollectionTicket): string {
  const rolls = formatNumber(t.receivedRolls ?? t.expectedRolls);
  if (t.status === 'done') {
    return vi.collection.rowDone(rolls, t.forecastTon ? formatNumber(t.forecastTon) : null);
  }
  if (t.status === 'waiting_review' && t.weighedOn)
    return vi.collection.rowWeighed(rolls, dm(t.weighedOn));
  return vi.collection.rowAppointment(rolls, dm(t.appointmentOn));
}

// ---------- Cân mẫu (FN-23 BR-01) ----------

/** Kết quả cuộn (BR-01): bó chặt và khối lượng trong [min, max] kg thì Đạt; 14,6 kg với 15–25 kg là Không chuẩn. */
export function samplePassed(
  weightKg: string,
  minKg: string,
  maxKg: string,
  tight: boolean,
): boolean {
  const w = parseArea(weightKg);
  const lo = parseArea(minKg);
  const hi = parseArea(maxKg);
  if (w === null || lo === null || hi === null) return false;
  return tight && w >= lo && w <= hi;
}

/** Khối lượng cân: lớn hơn 0, lẻ tới 0,1 kg. */
export function validWeight(s: string): boolean {
  return validWorkDays(s);
}

/** Nút ± 0,1 kg; không xuống dưới 0. */
export function stepWeight(s: string, delta: 1 | -1): string {
  const v = parseArea(s) ?? 0n;
  const next = v + BigInt(delta) * 100n;
  return formatThousandths(next < 0n ? 0n : next);
}

/** Cuộn gợi ý tiếp theo: số gợi ý đầu tiên chưa cân. */
export function nextRoll(b: Pick<WeighBatch, 'suggestedRolls' | 'samples'>): number | null {
  const done = new Set(b.samples.map((x) => x.rollNo));
  return b.suggestedRolls.find((n) => !done.has(n)) ?? null;
}

/** Kiểm duyệt lô (AC-03): có cuộn không chuẩn mà Đạt/Không đạt đều phải có ý kiến. */
export function checkReview(
  result: 'passed' | 'failed' | null,
  note: string,
  b: Pick<WeighBatch, 'samples'>,
): Errors {
  const e: Errors = {};
  if (!result) e.result = vi.weigh.err.result;
  if (b.samples.some((x) => !x.passed) && !note.trim()) e.note = vi.weigh.err.note;
  return e;
}

// ---------- FN-24 Bảng giá ----------

/** Điểm cho đường 12 lần giá: x đều nhau 0..w, y theo giá (cao ở trên), vẽ bằng SVG. */
export function sparkline(points: readonly PricePoint[], w: number, h: number): string {
  if (points.length === 0) return '';
  const vals = points.map((p) => BigInt(p.price));
  const min = vals.reduce((a, b) => (b < a ? b : a));
  const max = vals.reduce((a, b) => (b > a ? b : a));
  const span = max - min;
  return vals
    .map((v, i) => {
      const x = points.length === 1 ? w / 2 : (i * w) / (points.length - 1);
      const y = span === 0n ? h / 2 : h - Number(((v - min) * 1000n) / span) * (h / 1000);
      return `${Math.round(x * 10) / 10},${Math.round(y * 10) / 10}`;
    })
    .join(' ');
}

/** Giá có dấu chấm ngăn nghìn, không kèm đơn vị: "1.200". */
export const priceText = (p: string) => formatNumber(p);
