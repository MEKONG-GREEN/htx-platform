import type {
  DiaryWorkInput,
  MachineUseInput,
  MaterialUse,
  PlanSummary,
  SuggestedMaterial,
} from '@htx/api-client';
import { formatNumber, vi } from '@htx/shared';
import { parseArea } from './area';
import { suggestedQty } from './production';

/** Nội dung một việc đã làm (FN-15 B4 a–c, So với quy trình, ghi chú): dùng ở xác nhận (NKVu) và SuaNhatKy. */
export interface WorkValue {
  areaHa: string;
  materials: MaterialUse[];
  machines: MachineUseInput[];
  deviation: boolean;
  note: string;
}

/** Giá trị mặc định: diện tích kế hoạch, vật tư gợi ý theo định mức, loại máy gợi ý của bước. */
export function defaultWork(
  area: string,
  suggested: readonly SuggestedMaterial[],
  machineTypeId: string | null | undefined,
): WorkValue {
  return {
    areaHa: area,
    materials: suggested.map((m) => ({ materialId: m.materialId, qty: suggestedQty(m, area) })),
    machines: machineTypeId
      ? [{ machineTypeId, machineCount: 1, source: 'own', workload: '' }]
      : [],
    deviation: false,
    note: '',
  };
}

/** Nội dung đã nhập trong một thao tác trên máy, để mở lại form mà không phải nhập lại. */
export const workOf = (w: Omit<DiaryWorkInput, 'stepId'>): WorkValue => ({
  areaHa: w.areaHa,
  materials: w.materials,
  machines: w.machines,
  deviation: w.deviation,
  note: w.note ?? '',
});

const positive = (s: string) => (parseArea(s) ?? 0n) > 0n;

function areaError(area: string, plan: Pick<PlanSummary, 'kind' | 'areaHa'>): string | null {
  if (plan.kind === 'livestock') return null;
  if (!positive(area)) return vi.diary.err.area;
  return (parseArea(area) ?? 0n) > (parseArea(plan.areaHa) ?? 0n)
    ? vi.diary.err.areaOver(formatNumber(plan.areaHa))
    : null;
}

/**
 * Kiểm nội dung việc trước khi lưu, cùng luật và câu báo với máy chủ (production.checkWork): lúc mất mạng người dùng
 * phải biết ngay, không đợi tới khi có mạng mới bị từ chối. Khóa theo ô như lỗi máy chủ; rỗng là hợp lệ.
 */
export function workErrors(
  v: WorkValue,
  plan: Pick<PlanSummary, 'kind' | 'areaHa'>,
): Record<string, string> {
  const out: Record<string, string> = {};
  const area = areaError(v.areaHa, plan);
  if (area) out.areaHa = area;
  if (v.deviation && !v.note.trim()) out.note = vi.diary.err.note;
  v.materials.forEach((m, i) => {
    const key = `materials[${i}]`;
    if (!m.materialId) out[`${key}.materialId`] = vi.diary.pickMaterial;
    else if (v.materials.findIndex((x) => x.materialId === m.materialId) < i)
      out[`${key}.materialId`] = vi.diary.err.materialTwice;
    else if (!positive(m.qty)) out[`${key}.qty`] = vi.diary.err.qty;
  });
  v.machines.forEach((m, i) => {
    const key = `machines[${i}]`;
    if (!m.machineTypeId) out[`${key}.machineTypeId`] = vi.diary.pickMachine;
    if (m.machineCount < 1) out[`${key}.machineCount`] = vi.diary.err.machineCount;
    if (!positive(m.workload)) out[`${key}.workload`] = vi.diary.err.workload;
  });
  return out;
}

/** Ngày làm không được sau hôm nay. */
export const doneOnError = (doneOn: string, today: string): string | null =>
  doneOn > today ? vi.diary.err.future : null;

/** Chuẩn hóa nội dung trước khi gửi (dấu phẩy thập phân → dấu chấm, bỏ dòng trống). */
export function workBody(v: WorkValue) {
  const n = (s: string) => s.trim().replace(',', '.');
  return {
    areaHa: n(v.areaHa),
    deviation: v.deviation,
    note: v.note.trim() ? v.note.trim() : undefined,
    materials: v.materials
      .filter((m) => m.materialId)
      .map((m) => ({ materialId: m.materialId, qty: n(m.qty) })),
    machines: v.machines
      .filter((m) => m.machineTypeId)
      .map((m) => ({ ...m, workload: n(m.workload) })),
  };
}
