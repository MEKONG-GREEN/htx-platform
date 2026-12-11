import type {
  LivestockBreed,
  PlanInput,
  PlanKind,
  PlanMemberInput,
  PlanMemberOption,
  PlanSummary,
  Variety,
  YieldUnit,
} from '@htx/api-client';
import { formatArea, formatNumber, vi } from '@htx/shared';
import { formatThousandths, parseArea } from './area';
import type { DraftMember } from './production';

/**
 * Logic thuần của kế hoạch vật nuôi (Diệu chốt 10/12): thành viên nhập số con, số con kế hoạch là tổng; xuất chuồng
 * theo số con. Số con là số nguyên dương.
 */

/** Mã chip "Vật nuôi" ở NKCay (lọc kế hoạch vật nuôi, không phải nhóm cây). */
export const LIVESTOCK = 'livestock';

/** Số con tối đa của một thành viên và của cả kế hoạch (khớp backend). */
export const MAX_HEADS = 10_000_000;

/** Số nguyên trơn ("1500") hoặc có dấu chấm phân cách hàng nghìn đúng nhóm 3 chữ số ("1.500"). */
const HEADS_PATTERN = /^(?:\d{1,8}|\d{1,3}(?:\.\d{3}){1,2})$/;

/** "12", "1.500" → số con; trống, số lẻ ("1.5", "1,5"), sai nhóm hàng nghìn, 0, quá giới hạn → null. */
export function parseHeads(s: string): number | null {
  const t = s.trim();
  if (!HEADS_PATTERN.test(t)) return null;
  const n = Number(t.replace(/\./g, ''));
  return n > 0 && n <= MAX_HEADS ? n : null;
}

/** Tổng số con của các thành viên đã chọn (ô sai bỏ qua). */
export function sumHeads(members: readonly Pick<DraftMember, 'headCount'>[]): number {
  return members.reduce((s, m) => s + (parseHeads(m.headCount ?? '') ?? 0), 0);
}

/** Đổi số con của một thành viên đã chọn (chỉ giữ chữ số). */
export function setMemberHeads(
  chosen: readonly DraftMember[],
  staffId: string,
  headCount: string,
): DraftMember[] {
  const digits = headCount.replace(/\D/g, '');
  return chosen.map((c) => (c.staffId === staffId ? { ...c, headCount: digits } : c));
}

/** Thành viên để gửi lên API theo loại kế hoạch: diện tích (cây trồng) hoặc số con (vật nuôi). */
export function toMemberInputs(kind: PlanKind, members: readonly DraftMember[]): PlanMemberInput[] {
  return members.map((m) =>
    kind === 'livestock'
      ? { staffId: m.staffId, headCount: parseHeads(m.headCount ?? '') ?? 0 }
      : { staffId: m.staffId, areaHa: m.areaHa },
  );
}

/**
 * Tổng diện tích chuồng trại các thành viên đã chọn đã khai trong hồ sơ (gợi ý dưới ô số con, không chặn); null khi
 * chưa ai khai.
 */
export function barnArea(
  members: readonly Pick<DraftMember, 'staffId'>[],
  options: readonly Pick<PlanMemberOption, 'id' | 'livestockAreaHa'>[],
): string | null {
  let total = 0n;
  let any = false;
  for (const m of members) {
    const a = options.find((o) => o.id === m.staffId)?.livestockAreaHa;
    const v = a === undefined ? null : parseArea(a);
    if (v !== null) {
      total += v;
      any = true;
    }
  }
  return any ? formatThousandths(total) : null;
}

/** Kế hoạch là vật nuôi. */
export function isLivestock(p: Pick<PlanSummary, 'kind'>): boolean {
  return p.kind === 'livestock';
}

/** Quy mô của kế hoạch: "50 con" với vật nuôi, "12,5 ha" với cây trồng. */
export function planAmount(p: Pick<PlanSummary, 'kind' | 'areaHa' | 'headCount'>): string {
  return isLivestock(p)
    ? vi.plan.heads(formatNumber(String(p.headCount ?? 0)))
    : formatArea(p.areaHa);
}

/** Số con còn chưa xuất chuồng; editing là số con của đợt đang sửa (không tính vào đã xuất). */
export function headsLeft(planned: number, out: number, editing?: number | null): number {
  return Math.max(planned - (out - (editing ?? 0)), 0);
}

/** Tên màn sản lượng theo loại kế hoạch: "Xuất chuồng" với vật nuôi. */
export function harvestTitle(p: Pick<PlanSummary, 'kind'>): string {
  return isLivestock(p) ? vi.harvest.out.title : vi.harvest.title;
}

/** Loài, giống của bản nháp kế hoạch: giống cây (cây trồng) hoặc giống vật nuôi. */
export interface DraftSubject {
  kind: PlanKind;
  breedId: string;
  /** Tên cây hoặc tên vật nuôi. */
  name: string;
  breedName: string;
  yieldUnit: YieldUnit;
}

export function draftSubject(d: {
  kind: PlanKind;
  variety: Pick<Variety, 'id' | 'cropName' | 'name' | 'yieldUnit'> | null;
  breed: Pick<LivestockBreed, 'id' | 'livestockName' | 'name' | 'yieldUnit'> | null;
}): DraftSubject | null {
  if (d.kind === 'livestock') {
    return d.breed
      ? {
          kind: 'livestock',
          breedId: d.breed.id,
          name: d.breed.livestockName,
          breedName: d.breed.name,
          yieldUnit: d.breed.yieldUnit,
        }
      : null;
  }
  return d.variety
    ? {
        kind: 'crop',
        breedId: d.variety.id,
        name: d.variety.cropName,
        breedName: d.variety.name,
        yieldUnit: d.variety.yieldUnit,
      }
    : null;
}

/** Phần bản nháp kế hoạch phụ thuộc loại kế hoạch (cây trồng hay vật nuôi). */
export interface KindDependentDraft {
  kind: PlanKind;
  variety: Pick<Variety, 'id'> | null;
  breed: Pick<LivestockBreed, 'id'> | null;
  processId: string | null;
  members: readonly DraftMember[];
  expectedYield: string;
  copiedFromId: string | null;
}

/**
 * Bản nháp sau khi đổi Cây trồng ↔ Vật nuôi ở KHBuoc2: bỏ giống cây, giống vật nuôi, quy trình, diện tích và số con
 * của thành viên (giữ người đã chọn), sản lượng dự kiến và kế hoạch gốc đã sao chép (không còn cùng loại). Giữ khung
 * vụ, lịch. Cùng loại thì trả nguyên bản nháp.
 */
export function switchDraftKind<D extends KindDependentDraft>(draft: D, kind: PlanKind): D {
  if (kind === draft.kind) return draft;
  return {
    ...draft,
    kind,
    variety: null,
    breed: null,
    processId: null,
    members: draft.members.map((m) => ({ staffId: m.staffId, areaHa: '' })),
    expectedYield: '',
    copiedFromId: null,
  };
}

/** PlanInput gửi lên khi lưu kế hoạch (KHBuoc3) từ bản nháp đã kiểm. */
export function toPlanInput(
  d: {
    id: string;
    seasonId: string;
    kind: PlanKind;
    members: readonly DraftMember[];
    startsOn: string;
    endsOn: string;
    expectedYield: string;
    copiedFromId: string | null;
  },
  subject: DraftSubject,
  processId: string,
): PlanInput {
  return {
    id: d.id,
    seasonId: d.seasonId,
    kind: d.kind,
    ...(d.kind === 'livestock'
      ? { livestockBreedId: subject.breedId }
      : { varietyId: subject.breedId }),
    processId,
    members: toMemberInputs(d.kind, d.members),
    startsOn: d.startsOn,
    endsOn: d.endsOn,
    expectedYield: d.expectedYield,
    ...(d.copiedFromId ? { copiedFromId: d.copiedFromId } : {}),
  };
}
