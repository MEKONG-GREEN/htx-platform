import type {
  DiaryStep,
  HarvestBatch,
  MachineUse,
  PlanKind,
  PlanSummary,
  SeasonKind,
  SuggestedMaterial,
} from '@htx/api-client';
import { formatArea, formatDate, formatNumber, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';
import { LIVESTOCK, parseHeads } from './livestock';

/**
 * Logic thuần của kế hoạch, nhật ký, sản lượng (FN-14..16). Số nghiệp vụ là chuỗi tối đa 3 chữ số lẻ, tính bằng
 * số nguyên phần nghìn (bigint), không dùng số thực.
 */

/** Hôm nay theo giờ Việt Nam, dạng yyyy-MM-dd (bước đến hạn khi hôm nay ≥ ngày dự kiến, FN-15 BR-01). */
export { todayVn } from '@htx/shared';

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

/**
 * Thành viên tham gia trong bản nháp: diện tích (kế hoạch cây trồng) hoặc số con (kế hoạch vật nuôi) là chuỗi người
 * dùng gõ; đổi sang PlanMemberInput khi lưu.
 */
export interface DraftMember {
  staffId: string;
  areaHa: string;
  headCount?: string;
}

/** Diện tích kế hoạch = tổng diện tích của các thành viên tham gia (bỏ thửa 09/12). Ô sai bỏ qua. */
export function sumMembers(members: readonly Pick<DraftMember, 'areaHa'>[]): string {
  return formatThousandths(members.reduce((s, m) => s + (parseArea(m.areaHa) ?? 0n), 0n));
}

/** Số ha vượt đất còn trống; null khi không vượt (KHBuoc2Loi "Vượt X ha so với đất lúa còn trống"). */
export function overFree(area: string, free: string): string | null {
  const a = parseArea(area);
  const f = parseArea(free.startsWith('-') ? '0' : free) ?? 0n;
  if (a === null || a <= f) return null;
  return formatThousandths(a - f);
}

/** Bật/tắt chọn một thành viên tham gia; mới chọn thì diện tích để trống cho người dùng nhập. */
export function toggleMember(chosen: readonly DraftMember[], staffId: string): DraftMember[] {
  return chosen.some((c) => c.staffId === staffId)
    ? chosen.filter((c) => c.staffId !== staffId)
    : [...chosen, { staffId, areaHa: '' }];
}

/** Đổi diện tích của một thành viên đã chọn. */
export function setMemberArea(
  chosen: readonly DraftMember[],
  staffId: string,
  areaHa: string,
): DraftMember[] {
  return chosen.map((c) => (c.staffId === staffId ? { ...c, areaHa } : c));
}

/**
 * Lỗi theo thành viên: chưa chọn ai, diện tích (cây trồng) hoặc số con (vật nuôi) không lớn hơn 0. Khóa là staffId,
 * '' là lỗi chung.
 */
export function memberErrors(
  chosen: readonly DraftMember[],
  kind: PlanKind = 'crop',
): Record<string, string> {
  if (chosen.length === 0) return { '': vi.plan.err.members };
  const out: Record<string, string> = {};
  for (const c of chosen) {
    if (kind === 'livestock') {
      if (parseHeads(c.headCount ?? '') === null) out[c.staffId] = vi.plan.err.memberHeads;
      continue;
    }
    const a = parseArea(normalizeQty(c.areaHa));
    if (a === null || a <= 0n) out[c.staffId] = vi.plan.err.memberArea;
  }
  return out;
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

export interface StageGroup<T extends DiaryStep = DiaryStep> {
  index: number;
  name: string;
  steps: T[];
}

/** Bước nhật ký gom theo giai đoạn, giữ thứ tự bước (NKVu "Giai đoạn 2 · Gieo sạ"). */
export function groupByStage<T extends DiaryStep>(steps: readonly T[]): StageGroup<T>[] {
  const out: StageGroup<T>[] = [];
  for (const s of [...steps].sort((a, b) => a.position - b.position)) {
    const last = out[out.length - 1];
    if (last && last.name === s.stageName) last.steps.push(s);
    else out.push({ index: out.length + 1, name: s.stageName, steps: [s] });
  }
  return out;
}

/**
 * Bước đã qua hạn cuối mà chưa xác nhận: nhãn "Quá ngày", không chặn (FN-15 BR-01). Bước không có hạn cuối (quy trình
 * để "Đến" trống, Không ngày, hay theo ngày thu hoạch thực tế khi chưa thu) không bao giờ quá ngày.
 */
export function isOverdue(step: Pick<DiaryStep, 'status' | 'dueUntil'>, today: string): boolean {
  return step.status === 'pending' && step.dueUntil !== undefined && step.dueUntil < today;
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

/**
 * Dòng đợt thu (DSSanLuong): "Thu 12,5 ha · Máy gặt · 2 máy · độ ẩm 23%"; đợt xuất chuồng: "12 con · 3,5 tấn ·
 * Máy trộn · 1 máy".
 */
export function batchRow(b: HarvestBatch): string {
  if (b.headCount !== undefined) {
    return vi.harvest.outRow(
      vi.plan.heads(formatNumber(String(b.headCount))),
      qtyText(b.quantity, b.unit),
      machinesText(b.machines),
    );
  }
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

/**
 * Lọc kế hoạch theo nhóm cây (NKCay chips Tất cả / Lúa / Hoa màu / Cây ăn trái, G4-14); chip LIVESTOCK lọc kế hoạch
 * vật nuôi.
 */
export function filterByGroup(plans: readonly PlanSummary[], group: string | null): PlanSummary[] {
  if (group === null) return [...plans];
  if (group === LIVESTOCK) return plans.filter((p) => p.kind === 'livestock');
  return plans.filter((p) => p.kind !== 'livestock' && p.cropGroup === group);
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
