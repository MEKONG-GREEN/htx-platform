import type { ProcessStage, ProcessStep } from '@htx/api-client';

/**
 * Thao tác thuần trên nội dung SOP (giai đoạn, việc) của trình sửa; luôn trả mảng mới, không sửa đầu vào.
 */

/** Bỏ các trường chỉ có trong response trước khi gửi lại nội dung. */
export function cleanStages(stages: readonly ProcessStage[]): ProcessStage[] {
  return stages.map((st) => ({
    name: st.name,
    dayFrom: st.dayFrom,
    dayTo: st.dayTo,
    steps: st.steps.map((s) => ({
      name: s.name,
      kind: s.kind,
      dayRef: s.dayRef,
      dayOffset: s.dayOffset,
      dayTo: s.dayTo,
      machineTypeId: s.machineTypeId,
      photoRequired: s.photoRequired,
      guide: s.guide,
      materials: s.materials.map((m) => ({ materialId: m.materialId, qtyPerHa: m.qtyPerHa })),
    })),
  }));
}

/**
 * Khóa React ổn định cho giai đoạn, việc (API không có id): gắn theo object, không thêm trường vào dữ liệu nên
 * cleanStages không gửi gì thêm. Thao tác tạo object mới phải mang khóa cũ sang bằng `carryKey`.
 */
const keys = new WeakMap<object, string>();
let nextKey = 0;

export function keyOf(item: object): string {
  const known = keys.get(item);
  if (known) return known;
  nextKey += 1;
  const key = `k${nextKey}`;
  keys.set(item, key);
  return key;
}

function carryKey<T extends object>(from: object, to: T): T {
  keys.set(to, keyOf(from));
  return to;
}

/** Mang khóa từ nội dung vừa gửi sang nội dung máy chủ trả về (cùng thứ tự, cùng số phần tử). */
export function carryKeys(sent: readonly ProcessStage[], got: readonly ProcessStage[]): void {
  got.forEach((st, i) => {
    const prev = sent[i];
    if (!prev) return;
    carryKey(prev, st);
    st.steps.forEach((step, j) => {
      const prevStep = prev.steps[j];
      if (prevStep) carryKey(prevStep, step);
    });
  });
}

function swap<T>(list: readonly T[], i: number, j: number): T[] {
  const out = [...list];
  const a = out[i];
  const b = out[j];
  if (a === undefined || b === undefined) return out;
  out[i] = b;
  out[j] = a;
  return out;
}

/** Đổi chỗ giai đoạn với giai đoạn kề (dir -1 lên, 1 xuống); ở đầu, cuối thì giữ nguyên. */
export function moveStage(stages: readonly ProcessStage[], i: number, dir: -1 | 1): ProcessStage[] {
  return swap(stages, i, i + dir);
}

/**
 * Đưa việc lên, xuống trong giai đoạn; việc đầu giai đoạn đưa lên thì sang cuối giai đoạn trước, việc cuối đưa xuống
 * thì sang đầu giai đoạn sau (Thư viện SOP).
 */
export function moveStep(
  stages: readonly ProcessStage[],
  si: number,
  sj: number,
  dir: -1 | 1,
): ProcessStage[] {
  const st = stages[si];
  const step = st?.steps[sj];
  if (!st || !step) return [...stages];
  const target = sj + dir;
  if (target >= 0 && target < st.steps.length) {
    return stages.map((x, i) =>
      i === si ? carryKey(x, { ...x, steps: swap(x.steps, sj, target) }) : x,
    );
  }
  const ni = si + dir;
  if (ni < 0 || ni >= stages.length) return [...stages];
  return stages.map((x, i) => {
    if (i === si) return carryKey(x, { ...x, steps: x.steps.filter((_, j) => j !== sj) });
    if (i === ni) {
      return carryKey(x, { ...x, steps: dir < 0 ? [...x.steps, step] : [step, ...x.steps] });
    }
    return x;
  });
}

/** Thêm việc vào cuối giai đoạn si, hoặc thay việc sj. */
export function putStep(
  stages: readonly ProcessStage[],
  si: number,
  sj: number | undefined,
  step: ProcessStep,
): ProcessStage[] {
  return stages.map((x, i) => {
    if (i !== si) return x;
    if (sj === undefined) return carryKey(x, { ...x, steps: [...x.steps, step] });
    return carryKey(x, { ...x, steps: x.steps.map((s, j) => (j === sj ? carryKey(s, step) : s)) });
  });
}

export function removeStep(
  stages: readonly ProcessStage[],
  si: number,
  sj: number,
): ProcessStage[] {
  return stages.map((x, i) =>
    i === si ? carryKey(x, { ...x, steps: x.steps.filter((_, j) => j !== sj) }) : x,
  );
}

/** Thêm giai đoạn ở cuối, hoặc sửa tên, khoảng ngày của giai đoạn si (giữ các việc). */
export function putStage(
  stages: readonly ProcessStage[],
  si: number | undefined,
  stage: Pick<ProcessStage, 'name' | 'dayFrom' | 'dayTo'>,
): ProcessStage[] {
  if (si === undefined) return [...stages, { ...stage, steps: [] }];
  return stages.map((x, i) => (i === si ? carryKey(x, { ...x, ...stage }) : x));
}

export function removeStage(stages: readonly ProcessStage[], si: number): ProcessStage[] {
  return stages.filter((_, i) => i !== si);
}

/** Lỗi API của một việc hay giai đoạn: bỏ tiền tố `stages[i].steps[j].`; lỗi vật tư gom về khóa `materials`. */
export function scopedErrors(
  errors: Record<string, string> | undefined,
  prefix: string,
): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(errors ?? {})) {
    if (!k.startsWith(prefix)) continue;
    const rest = k.slice(prefix.length);
    out[rest.startsWith('materials') ? 'materials' : rest] = v;
  }
  return out;
}

/** Số nguyên từ ô nhập ("", "-3", "+5"); rỗng là undefined, không phải số nguyên là NaN. */
export function parseDay(raw: string): number | undefined {
  const t = raw.trim().replace(/^\+/, '');
  if (t === '') return undefined;
  return /^-?\d+$/.test(t) ? Number(t) : Number.NaN;
}
