import type {
  DiaryStep,
  HarvestBatch,
  MachineUse,
  PlanParcelInput,
  PlanParcelOption,
  PlanSummary,
  SeasonKind,
  SuggestedMaterial,
} from '@htx/api-client';
import { formatArea, formatDate, formatNumber, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';

/**
 * Logic thuần của kế hoạch, nhật ký, sản lượng (FN-14..16). Số nghiệp vụ là chuỗi tối đa 3 chữ số lẻ, tính bằng
 * số nguyên phần nghìn (bigint), không dùng số thực.
 */

const pad = (n: number) => String(n).padStart(2, '0');

/** Hôm nay theo giờ Việt Nam, dạng yyyy-MM-dd (bước đến hạn khi hôm nay ≥ ngày dự kiến, FN-15 BR-01). */
export function todayVn(now: Date = new Date()): string {
  const t = new Date(now.getTime() + 7 * 3600_000);
  return `${t.getUTCFullYear()}-${pad(t.getUTCMonth() + 1)}-${pad(t.getUTCDate())}`;
}

/** "2026-12-08" → "08/12/2026". */
export function dmy(iso: string): string {
  return formatDate(`${iso}T00:00:00+07:00`);
}

/** "2026-12-08" → "08/12". */
export function dm(iso: string): string {
  return dmy(iso).slice(0, 5);
}

/** Tên mùa vụ: "Đông Xuân 2026 – 2027". */
export function seasonName(kind: SeasonKind, year: number): string {
  return vi.catalog.season.name(vi.catalog.seasonKind[kind], year);
}

/** Đổi dấu phẩy thập phân người dùng gõ sang dấu chấm của API. */
export function normalizeQty(s: string): string {
  return s.trim().replace(',', '.');
}

/** Diện tích kế hoạch = tổng diện tích trồng trên các thửa (FN-14 B3, G4-01). Ô sai bỏ qua. */
export function sumParcels(parcels: readonly Pick<PlanParcelInput, 'areaHa'>[]): string {
  return formatThousandths(parcels.reduce((s, p) => s + (parseArea(p.areaHa) ?? 0n), 0n));
}

/** Số ha vượt đất còn trống; null khi không vượt (KHBuoc2Loi "Vượt X ha so với đất lúa còn trống"). */
export function overFree(area: string, free: string): string | null {
  const a = parseArea(area);
  const f = parseArea(free.startsWith('-') ? '0' : free) ?? 0n;
  if (a === null || a <= f) return null;
  return formatThousandths(a - f);
}

/**
 * Thửa chọn được cho kế hoạch: cùng loại đất với thửa đã chọn đầu tiên (G4-02); thửa đang thuộc kế hoạch khác chỉ
 * chọn được khi đánh dấu Xen canh (BR-03).
 */
export function selectableParcels(
  options: readonly PlanParcelOption[],
  chosen: readonly PlanParcelInput[],
  intercrop: boolean,
): { option: PlanParcelOption; disabled: boolean; note: string | null }[] {
  const first = options.find((o) => chosen.some((c) => c.parcelId === o.id));
  return options.map((o) => {
    const otherType = first !== undefined && o.landTypeId !== first.landTypeId;
    const busy = o.busyWith != null && !intercrop;
    return {
      option: o,
      disabled: otherType || busy,
      note: o.busyWith ? vi.plan.parcelBusy(o.busyWith) : null,
    };
  });
}

/** Bật/tắt chọn một thửa; mới chọn thì diện tích trồng mặc định là cả thửa. */
export function toggleParcel(
  chosen: readonly PlanParcelInput[],
  option: Pick<PlanParcelOption, 'id' | 'areaHa'>,
): PlanParcelInput[] {
  return chosen.some((c) => c.parcelId === option.id)
    ? chosen.filter((c) => c.parcelId !== option.id)
    : [...chosen, { parcelId: option.id, areaHa: option.areaHa }];
}

/**
 * Vị trí thanh kế hoạch trên dòng thời gian T11–T10 (KeHoachNam): phần đầu, độ dài theo tỷ lệ 0..1 của năm sản
 * xuất bắt đầu 01/11 năm `year`.
 */
export function timelineBar(
  year: number,
  startsOn: string,
  endsOn: string,
): { left: number; width: number } {
  const begin = Date.UTC(year, 10, 1);
  const end = Date.UTC(year + 1, 10, 1);
  const total = end - begin;
  const at = (iso: string) => Math.min(Math.max(Date.parse(`${iso}T00:00:00Z`), begin), end);
  const l = (at(startsOn) - begin) / total;
  const r = (at(endsOn) - begin) / total;
  return { left: l, width: Math.max(r - l, 0) };
}

/** Kế hoạch gom theo cây cho dòng thời gian. */
export function plansByCrop(
  plans: readonly PlanSummary[],
): { crop: string; plans: PlanSummary[] }[] {
  const out: { crop: string; plans: PlanSummary[] }[] = [];
  for (const p of plans) {
    const g = out.find((x) => x.crop === p.cropName);
    if (g) g.plans.push(p);
    else out.push({ crop: p.cropName, plans: [p] });
  }
  return out;
}

export interface StageGroup {
  index: number;
  name: string;
  steps: DiaryStep[];
}

/** Bước nhật ký gom theo giai đoạn, giữ thứ tự bước (NKVu "Giai đoạn 2 · Gieo sạ"). */
export function groupByStage(steps: readonly DiaryStep[]): StageGroup[] {
  const out: StageGroup[] = [];
  for (const s of [...steps].sort((a, b) => a.position - b.position)) {
    const last = out[out.length - 1];
    if (last && last.name === s.stageName) last.steps.push(s);
    else out.push({ index: out.length + 1, name: s.stageName, steps: [s] });
  }
  return out;
}

/** Bước đã qua ngày dự kiến mà chưa xác nhận: nhãn "Quá ngày", không chặn (FN-15 BR-01). */
export function isOverdue(step: Pick<DiaryStep, 'status' | 'dueOn'>, today: string): boolean {
  return step.status === 'pending' && step.dueOn < today;
}

/** Bước đến hạn: hôm nay ≥ ngày dự kiến (FN-15 BR-01). */
export function isDue(step: Pick<DiaryStep, 'status' | 'dueOn'>, today: string): boolean {
  return step.status === 'pending' && step.dueOn <= today;
}

/** Bước chọn xác nhận mà bắt buộc ảnh chưa có ảnh (FN-15 AC-02): trả câu lỗi của bước đầu tiên, null khi đủ. */
export function missingPhoto(
  steps: readonly Pick<DiaryStep, 'position' | 'photoRequired' | 'photoCount'>[],
): string | null {
  const s = steps.find((x) => x.photoRequired && x.photoCount === 0);
  return s ? vi.diary.missingPhoto(s.position) : null;
}

/** Số lượng vật tư gợi ý = định mức/ha × diện tích đã làm, làm tròn 3 chữ số lẻ (FN-15 B4b). */
export function suggestedQty(m: Pick<SuggestedMaterial, 'qtyPerHa'>, area: string): string {
  const q = parseArea(m.qtyPerHa);
  const a = parseArea(area);
  if (q === null || a === null) return '';
  return formatThousandths((q * a + 500n) / 1000n);
}

/** Dòng phụ của bước: vật tư gợi ý, có ghi chú thay đổi, cần chụp ảnh (NKVu). */
export function stepSub(s: DiaryStep): string {
  const parts: string[] = [];
  if (s.status === 'confirmed' && s.materials.length > 0) {
    parts.push(s.materials.map((m) => m.materialName ?? '').join(', '));
  } else if (s.suggestedMaterials.length > 0) {
    parts.push(s.suggestedMaterials.map((m) => m.materialName).join(', '));
  }
  if (s.machineTypeName) parts.push(s.machineTypeName);
  if (s.deviation) parts.push(vi.diary.hasNote);
  if (s.photoRequired && s.status === 'pending') parts.push(vi.diary.needPhoto);
  return parts.join(' · ');
}

/** Máy đã dùng, viết gọn cho dòng đợt thu ("Máy gặt · 2 máy"). */
export function machinesText(ms: readonly MachineUse[]): string {
  return ms.map((m) => `${m.machineTypeName} · ${m.machineCount} máy`).join(', ');
}

/** Diện tích còn chưa thu (cây thu một lần, FN-16 B2 "Còn 35 ha chưa gặt"). */
export function harvestLeft(planArea: string, harvested: string, editing?: string | null): string {
  const p = parseArea(planArea) ?? 0n;
  const h = (parseArea(harvested) ?? 0n) - (editing ? (parseArea(editing) ?? 0n) : 0n);
  return formatThousandths(p > h ? p - h : 0n);
}

/** Dòng đợt thu (DSSanLuong): "Thu 12,5 ha · Máy gặt · 2 máy · độ ẩm 23%". */
export function batchRow(b: HarvestBatch): string {
  return vi.harvest.row(
    b.areaHa ? formatArea(b.areaHa) : null,
    machinesText(b.machines),
    b.moisturePct ? formatNumber(b.moisturePct) : null,
  );
}

/** Sản lượng kèm đơn vị theo giống ("162 tấn"). */
export function qtyText(qty: string, unit: PlanSummary['yieldUnit']): string {
  return `${formatNumber(qty)} ${vi.catalog.yieldUnit[unit].toLowerCase()}`;
}

/** Độ ẩm chỉ hiện với lúa (FN-16 BR-05, AC-04). */
export function showMoisture(plan: Pick<PlanSummary, 'cropGroup'>): boolean {
  return plan.cropGroup === 'rice';
}

/** Nhãn ô sản lượng: lúa là "Sản lượng lúa tươi" (G4-14). */
export function quantityLabel(plan: Pick<PlanSummary, 'cropGroup'>): string {
  return plan.cropGroup === 'rice' ? vi.harvest.quantityRice : vi.harvest.quantity;
}

/** Lọc kế hoạch theo nhóm cây (NKCay chips Tất cả / Lúa / Hoa màu / Cây ăn trái, G4-14). */
export function filterByGroup(plans: readonly PlanSummary[], group: string | null): PlanSummary[] {
  return group === null ? [...plans] : plans.filter((p) => p.cropGroup === group);
}

/** Người dùng có quyền Nhập module (nút ghi chỉ hiện khi có, FN-07 ma trận quyền). */
export function canWrite(
  modules: readonly { module: string; enabled: boolean; level: string }[] | undefined,
  module: string,
): boolean {
  const m = modules?.find((x) => x.module === module);
  return m?.enabled === true && m.level === 'edit';
}

/** Lỗi trường của một bước trong lần xác nhận nhiều bước: bỏ tiền tố "items[i]." (FN-15 B4). */
export function itemErrors(errs: Record<string, string>, i: number): Record<string, string> {
  const prefix = `items[${i}].`;
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(errs))
    if (k.startsWith(prefix)) out[k.slice(prefix.length)] = v;
  return out;
}

/** Người dùng là Quản lý HTX (chốt vụ, sửa sau chốt bằng phiếu điều chỉnh có lý do, G4-08). */
export function isManager(home: { role: string } | undefined): boolean {
  return home?.role === 'manager';
}

/** Sửa được việc, đợt thu: có quyền Nhập; kế hoạch đã chốt thì chỉ Quản lý HTX (cần lý do). */
export function canAdjust(
  plan: Pick<PlanSummary, 'status'>,
  write: boolean,
  manager: boolean,
): boolean {
  return write && (plan.status !== 'closed' || manager);
}
