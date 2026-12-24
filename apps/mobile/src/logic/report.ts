import type {
  ConsumptionReport,
  LivestockBreed,
  LivestockOutput,
  PlanKind,
  Variety,
  YieldRow,
  YieldUnit,
  Contract,
  DiaryReport,
  LedgerReport,
  ReportStaffRef,
  SeasonWindow,
  SowingReport,
} from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { formatThousandths } from './area';
import { seasonName } from './production';

/**
 * Logic hiển thị báo cáo HTX (FN-30, kế hoạch G8). Số nghiệp vụ tính bằng số nguyên phần nghìn (bigint); chỉ tọa độ
 * vẽ biểu đồ mới đổi sang số thực.
 */

/**
 * Câu nêu giống, phân chưa cộng được vào số kg (chưa khai số kg mỗi đơn vị); null khi tính đủ. Máy chủ bản cũ chưa trả
 * danh sách này thì coi như không có.
 */
export function unconvertedText(names: readonly string[] | undefined): string | null {
  return names && names.length > 0 ? vi.report.unconverted(names.join(', ')) : null;
}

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

/** Tên thành viên HTX tham gia kế hoạch; dòng chưa gắn thành viên thì ghi "Chưa phân công". */
export const staffLabel = (r: ReportStaffRef) => r.name ?? vi.report.unassigned;

/** Số gọn có dấu phẩy thập phân kiểu Việt Nam. */
export const num = (s: string) => formatNumber(s);

/** Tiền có dấu (lãi/lỗ): "-1.200.000 đ". */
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

// ---------- Vật nuôi (Diệu chốt 10/12) ----------

/** Lượng của kế hoạch: diện tích với cây trồng, số con với vật nuôi. */
export function planAmount(p: { kind?: PlanKind; areaHa: string; headCount?: number }): string {
  return p.kind === 'livestock'
    ? vi.plan.heads(formatNumber(p.headCount ?? 0))
    : formatArea(p.areaHa);
}

/** Bộ lọc giống của báo cáo: giống cây, rồi giống vật nuôi kèm tên vật nuôi. */
export function breedFilterOptions(
  varieties: readonly Pick<Variety, 'id' | 'name'>[],
  breeds: readonly Pick<LivestockBreed, 'id' | 'name' | 'livestockName'>[],
): { value: string; label: string }[] {
  return [
    ...varieties.map((v) => ({ value: v.id, label: v.name })),
    ...breeds.map((b) => ({ value: b.id, label: vi.report.breedLabel(b.livestockName, b.name) })),
  ];
}

const unitText = (u: YieldUnit) => vi.catalog.yieldUnit[u].toLowerCase();

/**
 * Một dòng năng suất (DDNangSuat): cây trồng theo ha (đơn vị/ha, sản lượng · diện tích); vật nuôi theo con (đơn vị/con,
 * sản lượng · số con xuất chuồng), nhãn kèm tên vật nuôi. per là số vẽ thanh, chỉ so được giữa các dòng cùng loại.
 */
export function yieldLine(r: YieldRow, who: string) {
  const u = unitText(r.unit);
  if (r.kind === 'livestock') {
    const per = r.perHead ?? '0';
    return {
      label: vi.report.yield.livestockLabel(who, r.name ?? ''),
      per,
      text: `${num(per)} ${vi.report.yield.perHead(u)}`,
      sub: vi.report.yield.rowHeads(num(r.quantity), u, num(r.headOut ?? '0')),
    };
  }
  const per = r.perHa ?? '0';
  return {
    label: who,
    per,
    text: `${num(per)} ${vi.report.yield.perHa(u)}`,
    sub: vi.report.yield.row(num(r.quantity), u, num(r.areaHa ?? '0')),
  };
}

/** Xuất chuồng của một vật nuôi: "8 tấn · 20 / 40 con" (đã xuất / số con của kế hoạch). */
export const livestockValue = (x: LivestockOutput) =>
  vi.report.stats.livestockValue(
    num(x.quantity),
    unitText(x.unit),
    num(x.headOut),
    num(x.headCount),
  );

/** Xuất chuồng theo vật nuôi (ThongKeVu): "Bò 8 tấn · 20 / 40 con". */
export function livestockText(l: readonly LivestockOutput[]): string {
  return l.map((x) => vi.report.stats.livestockRow(x.name, livestockValue(x))).join(' · ');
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

// ---------- BCTieuThu ----------

/**
 * Số liệu vẽ BCTieuThu theo vụ: thanh mỗi vật tư (đã xuất) với vạch định mức đến hạn, cùng thang lớn nhất của dòng đó;
 * dòng phụ "So với định mức" theo % chênh; cột theo tháng theo giá trị.
 */
export function consumptionView(r: ConsumptionReport) {
  const t = vi.report.consumption;
  const pct = r.deviationPct;
  const devSub =
    pct === undefined
      ? t.noNorm
      : pct > 0
        ? r.topOver
          ? t.over(r.topOver)
          : t.deviationValue(pct)
        : pct < 0
          ? t.under
          : t.even;
  const items = r.items.map((m) => {
    const max = maxOf([m.issued, m.normDue]);
    return {
      id: m.materialId,
      name: m.materialName,
      value: share(m.issued, max),
      marker: m.normDue === '0' ? undefined : share(m.normDue, max),
      text: `${num(m.issued)} ${m.unit}`,
      sub: t.materialSub(num(m.normDue), num(m.norm), m.unit),
    };
  });
  const monthMax = maxOf(r.byMonth.map((m) => m.value));
  const months = r.byMonth.map((m) => ({ month: m.month, value: share(m.value, monthMax) }));
  return { over: pct !== undefined && pct > 0, devSub, items, months };
}
