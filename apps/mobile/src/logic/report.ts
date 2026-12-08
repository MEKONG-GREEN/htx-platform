import type {
  Contract,
  DiaryReport,
  LedgerReport,
  ReportStaffRef,
  SeasonWindow,
  SowingReport,
} from '@htx/api-client';
import { formatNumber, formatVnd, vi } from '@htx/shared';
import { formatThousandths } from './area';
import { seasonName } from './production';

/**
 * Logic hiển thị báo cáo HTX (FN-30, kế hoạch G8). Số nghiệp vụ tính bằng số nguyên phần nghìn (bigint); chỉ tọa độ
 * vẽ biểu đồ mới đổi sang số thực.
 */

/** Chuỗi thập phân (có thể âm) → số nguyên phần nghìn; chuỗi sai là 0. */
export function milli(s: string | undefined | null): bigint {
  if (!s) return 0n;
  const m = /^(-?)(\d+)(?:\.(\d{1,3}))?$/.exec(s.trim());
  if (!m) return 0n;
  const v = BigInt(m[2] ?? '0') * 1000n + BigInt((m[3] ?? '').padEnd(3, '0'));
  return m[1] === '-' ? -v : v;
}

/** Phần trăm làm tròn xuống của a/b (chuỗi thập phân); b = 0 thì 0. */
export function pctOf(a: string, b: string): number {
  const d = milli(b);
  if (d <= 0n) return 0;
  return Number((milli(a) * 100n) / d);
}

/** Phần trăm làm tròn xuống của hai số đếm. */
export function pctCount(a: number, b: number): number {
  if (b <= 0) return 0;
  return Math.floor((a * 100) / b);
}

/** Hiệu a − b dạng chuỗi thập phân. */
export function minus(a: string, b: string): string {
  const d = milli(a) - milli(b);
  return d < 0n ? `-${formatThousandths(-d)}` : formatThousandths(d);
}

export const seasonLabel = (w: Pick<SeasonWindow, 'kind' | 'year'>) => seasonName(w.kind, w.year);

/** Tên Cán bộ HTX phụ trách; thửa chưa có người phụ trách thì ghi "Chưa phân công". */
export const staffLabel = (r: ReportStaffRef) => r.name ?? vi.report.unassigned;

/** Số gọn có dấu phẩy thập phân kiểu Việt Nam. */
export const num = (s: string) => formatNumber(s);

/** Tiền có dấu (lãi/lỗ): "-1.200.000 đ". */
export const signedMoney = (s: string) => formatVnd(BigInt(s));

/** Tiền gọn cho thẻ, cột: "1,2 tỷ", "96,5 tr", dưới 1 triệu ghi đủ. */
export function compactMoney(s: string | bigint): string {
  const n = typeof s === 'bigint' ? s : BigInt(s);
  const abs = n < 0n ? -n : n;
  const sign = n < 0n ? '-' : '';
  const one = (unit: bigint) => {
    const tenths = (abs * 10n + unit / 2n) / unit;
    const t = `${tenths / 10n}${tenths % 10n === 0n ? '' : `,${tenths % 10n}`}`;
    return `${sign}${t}`;
  };
  if (abs >= 1_000_000_000n) return vi.report.billion(one(1_000_000_000n));
  if (abs >= 1_000_000n) return vi.report.million(one(1_000_000n));
  return formatVnd(n);
}

/** Điểm polyline cho biểu đồ đường: x đều nhau, y theo giá trị (cao ở trên); giá trị null bỏ qua. */
export function linePoints(
  values: readonly (string | null)[],
  max: bigint,
  w: number,
  h: number,
): string {
  if (values.length === 0) return '';
  const top = max > 0n ? max : 1n;
  return values
    .map((v, i) => {
      if (v === null) return null;
      const x = values.length === 1 ? w / 2 : (i * w) / (values.length - 1);
      const y = h - (Number((milli(v) * 1000n) / top) / 1000) * h;
      return `${Math.round(x * 10) / 10},${Math.round(Math.max(0, Math.min(h, y)) * 10) / 10}`;
    })
    .filter((p): p is string => p !== null)
    .join(' ');
}

/** Giá trị lớn nhất (phần nghìn) của các chuỗi số. */
export const maxOf = (values: readonly (string | null | undefined)[]) =>
  values.reduce<bigint>((m, v) => (v && milli(v) > m ? milli(v) : m), 0n);

/** Tỷ lệ 0..1 để vẽ thanh. */
export function share(a: string, max: bigint): number {
  if (max <= 0n) return 0;
  return Number((milli(a) * 1000n) / max) / 1000;
}

// ---------- DDXuongGiong ----------

/** "▲ 7 ha so với hôm qua" và hai đường cộng dồn Thực tế / Kế hoạch HTX (G8-01). */
export function sowingSummary(r: SowingReport) {
  const delta = minus(r.sownHa, r.sownYesterdayHa);
  const max = maxOf(r.points.flatMap((p) => [p.planHa, p.actualHa]));
  const today = r.points.findIndex((p) => p.date === r.asOf);
  return {
    pct: pctOf(r.sownHa, r.planHa),
    delta,
    max,
    plan: r.points.map((p) => p.planHa),
    actual: r.points.map((p) => p.actualHa ?? null),
    todayIndex: today,
    sownStaff: r.byStaff.filter((b) => milli(b.sownHa) > 0n).length,
    notSown: r.byStaff.filter((b) => b.staff.staffId && milli(b.sownHa) < milli(b.planHa)).length,
  };
}

// ---------- DDNhatKy ----------

/** % việc xong đúng hạn và chênh lệch điểm so với 8 tuần trước (tuần đầu của chuỗi 8 tuần). */
export function diarySummary(r: DiaryReport) {
  const weekly = r.weeks.map((w) => (w.due > 0 ? pctCount(w.onTime, w.due) : null));
  const known = weekly.filter((v): v is number => v !== null);
  const first = known[0];
  const last = known[known.length - 1];
  return {
    pct: pctCount(r.onTime, r.due),
    deltaPoints:
      first !== undefined && last !== undefined && known.length > 1 ? last - first : null,
    weekly,
  };
}

/** Thanh xếp chồng Đúng hạn / Xong trễ / Chưa ghi của một cán bộ: tỷ lệ 0..1 mỗi phần. */
export function stack(onTime: number, late: number, missing: number): [number, number, number] {
  const t = onTime + late + missing;
  if (t === 0) return [0, 0, 0];
  return [onTime / t, late / t, missing / t];
}

// ---------- SoSachVu ----------

/** Bước chỉnh giá bán mô phỏng (G8-10). */
export const PRICE_STEP = 100n;

/**
 * Sổ sách vụ (G8-10, G8-16): mặc định số thật (BR-02). Bấm ± 100 đ thì dòng Bán lúa = sản lượng (kg) × giá mô phỏng,
 * không lưu; lãi tính lại theo dòng đó.
 */
export function ledgerView(r: LedgerReport, price: bigint | null) {
  const material = BigInt(r.materialCost);
  const service = BigInt(r.serviceCost);
  const simulated = price !== null && r.mainKg !== undefined;
  const revenue = simulated ? (milli(r.mainKg) * price + 500n) / 1000n : BigInt(r.salesRevenue);
  const profit = revenue - material - service;
  const area = milli(r.areaHa);
  const perHa = area > 0n ? (profit * 1000n) / area : 0n;
  return { simulated, revenue, material, service, cost: material + service, profit, perHa };
}

/** Giá khởi đầu = giá bình quân các hợp đồng của vụ (G8-10); chưa có thì 0. */
export const startPrice = (r: LedgerReport) => (r.avgPrice ? BigInt(r.avgPrice) : 0n);

/** Giá sau một lần bấm ±, không âm. */
export const stepPrice = (p: bigint, dir: 1 | -1) => {
  const v = p + PRICE_STEP * BigInt(dir);
  return v < 0n ? 0n : v;
};

// ---------- BaoCaoMenu ----------

export type ReportTab = 'production' | 'business' | 'stock';

export type ReportKey =
  | 'sowing'
  | 'diary'
  | 'yield'
  | 'straw'
  | 'stats'
  | 'mechanization'
  | 'consumption'
  | 'sales'
  | 'ledger';

/** Dòng menu theo thiết kế, cộng 3 dòng G8-03 (Thu gom rơm, Thống kê vụ, Cơ giới hóa) ở tab Sản xuất. */
export const REPORT_MENU: readonly { key: ReportKey; tab: ReportTab; path: string }[] = [
  { key: 'sowing', tab: 'production', path: '/DDXuongGiong' },
  { key: 'diary', tab: 'production', path: '/DDNhatKy' },
  { key: 'yield', tab: 'production', path: '/DDNangSuat' },
  { key: 'straw', tab: 'production', path: '/DDThuGom' },
  { key: 'stats', tab: 'production', path: '/ThongKeVu' },
  { key: 'mechanization', tab: 'production', path: '/CoGioiHoa' },
  { key: 'consumption', tab: 'stock', path: '/BCTieuThu' },
  { key: 'sales', tab: 'business', path: '/BCBanHang' },
  { key: 'ledger', tab: 'business', path: '/SoSachVu' },
];

/** Bỏ dấu tiếng Việt, chữ thường để tìm không phân biệt dấu. */
export function fold(s: string): string {
  return s.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/đ/g, 'd').replace(/Đ/g, 'D').toLowerCase();
}

/** Ô "Tìm báo cáo": có chữ thì tìm ở mọi tab theo tên và mô tả; trống thì lọc theo tab. */
export function menuRows(tab: ReportTab, query: string) {
  const q = fold(query.trim());
  return REPORT_MENU.filter((m) =>
    q
      ? fold(`${vi.report.menu[m.key].title} ${vi.report.menu[m.key].sub}`).includes(q)
      : m.tab === tab,
  );
}

/** Tuần "dd/MM" cho trục biểu đồ. */
export const weekLabel = (iso: string) => `${iso.slice(8, 10)}/${iso.slice(5, 7)}`;

// ---------- Ghi đã thu hợp đồng (G8-15) ----------

/** Khách còn nợ = giá trị hợp đồng − đã thu, không âm. */
export function contractRemaining(c: Pick<Contract, 'amount' | 'paid'>): bigint {
  const r = BigInt(c.amount) - BigInt(c.paid);
  return r > 0n ? r : 0n;
}

/** Hợp đồng ghi đã thu được khi đã ký hoặc đã hoàn thành (máy chủ chặn trạng thái khác). */
export const canRecordPayment = (c: Pick<Contract, 'status'>) =>
  c.status === 'signed' || c.status === 'completed';
