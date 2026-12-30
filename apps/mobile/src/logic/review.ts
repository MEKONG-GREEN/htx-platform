import type {
  CollectionTicket,
  DiaryStepDetail,
  EditedByOther,
  HarvestBatch,
  HarvestOverview,
  MachineUse,
  MaterialUse,
  PlanSummary,
  WeighBatch,
  WeighSample,
} from '@htx/api-client';
import { formatArea, formatDateTime, formatNumber, vi } from '@htx/shared';
import { parseArea } from './area';
import { parseBody, textOf } from './outboxRefs';
import { machinesOf, materialsOf, type WorkNames } from './pending';
import { changesOf, type Change, type PendingOp } from './pendingOps';
import { canAdjust, dmy, qtyText } from './production';

/**
 * Màn "Cần xem lại": thao tác máy chủ từ chối vì người khác đã ghi trước. Đặt bản trên máy cạnh bản máy chủ để người
 * dùng chọn; app không tự ghi đè.
 */
export type ReviewItem = Pick<PendingOp, 'id' | 'method' | 'path' | 'body' | 'createdAt'> & {
  conflict: EditedByOther;
};

/** Nhãn ô và giá trị đã định dạng để hiện. */
export type Fields = readonly (readonly [label: string, value: string])[];

export interface CompareRow {
  label: string;
  mine: string;
  server: string;
  differs: boolean;
}

/** Bản máy chủ vừa tải; 'gone' là bản ghi đã bị xóa. */
export type ServerRecord =
  | { kind: 'step'; detail: DiaryStepDetail }
  | { kind: 'batch'; plan: PlanSummary; batch: HarvestBatch }
  | { kind: 'ticket'; ticket: CollectionTicket; no: number }
  | { kind: 'sample'; batchId: string; sample: WeighSample }
  | { kind: 'gone' };

/** Phần của thao tác bị xung đột (thao tác xác nhận nhiều bước thì là bước máy chủ báo). */
export function reviewChange(item: ReviewItem): Change | null {
  const all = changesOf(item);
  return (
    all.find((c) => 'stepId' in c && c.stepId === item.conflict.entityId) ??
    all.find((c) => !('stepId' in c)) ??
    all[0] ??
    null
  );
}

const ticketStepName = (no: number): string => vi.collection.steps[no - 1] ?? String(no);

export function reviewTitle(item: ReviewItem): string {
  const c = reviewChange(item);
  const t = vi.review.kind;
  switch (c?.kind) {
    case 'stepDone': {
      const no = item.conflict.stepNo;
      return no === undefined ? t.stepDone : t.stepDoneNo(no);
    }
    case 'stepEdit':
      return t.stepEdit;
    case 'stepUndo':
      return t.stepUndo;
    case 'harvestEdit':
      return t.harvestEdit(dmy(c.body.harvestedOn));
    case 'harvestDelete':
      return t.harvestDelete;
    case 'ticketStep':
      return t.ticketStep(ticketStepName(c.no));
    case 'sample':
      return t.sample(c.body.rollNo);
    default:
      return t.other;
  }
}

/** Ai đã ghi (hoặc xóa) bản trên máy chủ, lúc nào. */
export function serverByText({ updatedByName, updatedAt, deleted }: EditedByOther): string {
  const who = updatedByName ?? vi.conflict.someone;
  const at = formatDateTime(updatedAt);
  return deleted ? vi.review.deletedAt(who, at) : vi.review.serverAt(who, at);
}

// ---------- Nội dung từng loại ----------

/** Thứ tự dòng không mang nghĩa: xếp theo tên để hai bản giống nhau không bị báo khác. */
const joined = (parts: readonly string[]) =>
  [...parts].sort((a, b) => a.localeCompare(b, 'vi')).join('\n');

const materialsText = (list: readonly MaterialUse[]) =>
  joined(
    list.map((m) =>
      [m.materialName || vi.review.unknownMaterial, formatNumber(m.qty), m.unit]
        .filter(Boolean)
        .join(' '),
    ),
  );

const machineText = (m: MachineUse) =>
  [
    m.machineTypeName || vi.review.unknownMachine,
    vi.review.machineCount(m.machineCount),
    vi.diary.source[m.source],
    ...(m.workload ? [`${formatNumber(m.workload)} ${vi.catalog.workUnit[m.workUnit]}`] : []),
  ].join(' · ');

const machinesList = (list: readonly MachineUse[]) =>
  list.length > 0 ? joined(list.map(machineText)) : vi.diary.kvNoMachines;

const hasArea = (area: string | undefined): area is string =>
  area !== undefined && (parseArea(area) ?? 0n) > 0n;

interface StepContent {
  doneOn?: string;
  areaHa?: string;
  materials: readonly MaterialUse[];
  machines: readonly MachineUse[];
  deviation: boolean;
  note?: string;
}

const stepFields = (s: StepContent): Fields => [
  ...(s.doneOn ? [[vi.diary.doneOn, dmy(s.doneOn)] as const] : []),
  ...(hasArea(s.areaHa) ? [[vi.diary.kvArea, formatArea(s.areaHa)] as const] : []),
  ...(s.materials.length > 0 ? [[vi.diary.kvMaterials, materialsText(s.materials)] as const] : []),
  [vi.diary.kvMachines, machinesList(s.machines)],
  [vi.diary.compare, s.deviation ? vi.diary.changed : vi.diary.sameProcess],
  ...(s.note ? [[vi.diary.note, s.note] as const] : []),
];

type BatchContent = Pick<
  HarvestBatch,
  'harvestedOn' | 'areaHa' | 'headCount' | 'quantity' | 'moisturePct' | 'note' | 'machines'
>;

const batchFields = (b: BatchContent, unit: PlanSummary['yieldUnit'] | undefined): Fields => [
  [vi.harvest.date, dmy(b.harvestedOn)],
  ...(hasArea(b.areaHa) ? [[vi.harvest.area, formatArea(b.areaHa)] as const] : []),
  ...(b.headCount !== undefined
    ? [[vi.harvest.out.heads, formatNumber(b.headCount)] as const]
    : []),
  [vi.harvest.quantity, unit ? qtyText(b.quantity, unit) : formatNumber(b.quantity)],
  ...(b.moisturePct ? [[vi.harvest.moisture, `${formatNumber(b.moisturePct)}%`] as const] : []),
  [vi.harvest.machines, machinesList(b.machines)],
  ...(b.note ? [[vi.harvest.note, b.note] as const] : []),
];

const ticketFields = (doneOn: string | undefined, rolls: number | undefined): Fields => [
  ...(doneOn ? [[vi.diary.doneOn, dmy(doneOn)] as const] : []),
  ...(rolls !== undefined ? [[vi.collection.received, formatNumber(rolls)] as const] : []),
];

const sampleFields = (s: Pick<WeighSample, 'weightKg' | 'tight'>): Fields => [
  [vi.weigh.weight, `${formatNumber(s.weightKg)} ${vi.weigh.kg}`],
  [vi.weigh.tight, s.tight ? vi.weigh.yes : vi.weigh.no],
];

export interface MineContext {
  names: WorkNames;
  /** Đơn vị sản lượng của kế hoạch, khi biết. */
  unit?: PlanSummary['yieldUnit'] | undefined;
  /** Vật tư, máy của bản máy chủ, để có tên mà không cần danh mục. */
  materials?: readonly MaterialUse[] | undefined;
  machines?: readonly MachineUse[] | undefined;
}

/** Nội dung người dùng đã nhập trên máy; bỏ xác nhận hay xóa thì không có ô nào (xem mineAction). */
export function mineFields(
  c: Change,
  { names, unit, materials = [], machines = [] }: MineContext,
): Fields {
  const known = [
    ...machines,
    ...names.machines.map((m) => ({
      machineTypeId: m.id,
      machineTypeName: m.name,
      workUnit: m.workUnit,
    })),
  ];
  switch (c.kind) {
    case 'stepDone':
    case 'stepEdit': {
      const [work, doneOn] = c.kind === 'stepDone' ? [c.work, c.doneOn] : [c.body, c.body.doneOn];
      return stepFields({
        ...work,
        doneOn,
        materials: materialsOf({ ...work, stepId: c.stepId }, names).map((m) => ({
          ...materials.find((x) => x.materialId === m.materialId),
          ...m,
        })),
        machines: machinesOf(work.machines, known),
      });
    }
    case 'harvestEdit':
      return batchFields({ ...c.body, machines: machinesOf(c.body.machines, known) }, unit);
    case 'ticketStep':
      return ticketFields(c.body.doneOn, c.body.receivedRolls);
    case 'sample':
      return sampleFields(c.body);
    default:
      return [];
  }
}

/** Việc không có nội dung để so: bỏ xác nhận, xóa. */
export function mineAction(c: Change): string | null {
  if (c.kind === 'stepUndo') return vi.review.undo;
  return c.kind === 'harvestDelete' ? vi.review.remove : null;
}

/** Lý do điều chỉnh đã nhập (kế hoạch đã chốt), để người dùng khỏi nhớ lại. */
export const mineReason = (item: Pick<ReviewItem, 'body'>): string | null =>
  textOf(parseBody(item.body).reason);

/** Nội dung bản máy chủ; null khi không còn bản ghi hay bước chưa được xác nhận. */
export function serverFields(r: ServerRecord): Fields | null {
  switch (r.kind) {
    case 'step':
      return r.detail.step.status === 'confirmed' ? stepFields(r.detail.step) : null;
    case 'batch':
      return batchFields(r.batch, r.batch.unit);
    case 'ticket':
      return ticketFields(
        r.ticket.steps.find((s) => s.no === r.no)?.doneOn,
        r.no === RECEIVE_STEP ? r.ticket.receivedRolls : undefined,
      );
    case 'sample':
      return sampleFields(r.sample);
    case 'gone':
      return null;
  }
}

/** Bước Nhập kho của phiếu thu gom, bước duy nhất ghi số cuộn. */
const RECEIVE_STEP = 6;

/** Ghép hai bản theo nhãn ô, giữ thứ tự; ô chỉ một bên có thì bên kia là "—". */
export function compareFields(mine: Fields, server: Fields): CompareRow[] {
  const labels = [...new Set([...mine, ...server].map(([label]) => label))];
  const valueIn = (list: Fields, label: string) =>
    list.find(([l]) => l === label)?.[1] ?? vi.review.none;
  return labels.map((label) => {
    const a = valueIn(mine, label);
    const b = valueIn(server, label);
    return { label, mine: a, server: b, differs: a !== b };
  });
}

// ---------- Tìm bản máy chủ, chọn màn sửa ----------

export function batchRecord(o: HarvestOverview | undefined, id: string): ServerRecord {
  const batch = o?.items.find((b) => b.id === id);
  return o && batch ? { kind: 'batch', plan: o.plan, batch } : { kind: 'gone' };
}

export function sampleRecord(b: WeighBatch, rollNo: number): ServerRecord {
  const sample = b.samples.find((s) => s.rollNo === rollNo);
  return sample ? { kind: 'sample', batchId: b.id, sample } : { kind: 'gone' };
}

export type EditTarget =
  | { pathname: '/SuaNhatKy'; params: { id: string; review: string } }
  | { pathname: '/NKVu'; params: { planId: string; step: string; review: string } }
  | { pathname: '/SuaSanLuong'; params: { planId: string; id: string; review: string } };

/**
 * Màn sửa bắt đầu từ bản máy chủ; null là không sửa được: bước thu gom và cuộn cân không có thao tác sửa, đợt đã xóa,
 * hoặc người dùng không có quyền. Bước đã bị bỏ xác nhận thì mở màn xác nhận.
 */
export function editTarget(
  reviewId: string,
  r: ServerRecord,
  { write, manager }: { write: boolean; manager: boolean },
): EditTarget | null {
  if (r.kind === 'batch') {
    if (!canAdjust(r.plan, write, manager)) return null;
    const params = { planId: r.plan.id, id: r.batch.id, review: reviewId };
    return { pathname: '/SuaSanLuong', params };
  }
  if (r.kind !== 'step') return null;
  const { plan, step } = r.detail;
  if (step.status === 'confirmed')
    return canAdjust(plan, write, manager)
      ? { pathname: '/SuaNhatKy', params: { id: step.id, review: reviewId } }
      : null;
  if (!write || plan.status === 'closed' || step.isHarvest) return null;
  return { pathname: '/NKVu', params: { planId: plan.id, step: step.id, review: reviewId } };
}

/** Loại mục có thể sửa lại; hai loại kia chỉ mở phiếu, lô để xem. */
export const isEditable = (r: ServerRecord): boolean => r.kind === 'step' || r.kind === 'batch';

/** Màn xem bản ghi của mục không sửa được. */
export type OpenTarget =
  | { pathname: '/PhieuThuGom'; params: { id: string } }
  | { pathname: '/CanMau'; params: { id: string } };

export function openTarget(c: Change): OpenTarget | null {
  if (c.kind === 'ticketStep') return { pathname: '/PhieuThuGom', params: { id: c.id } };
  return c.kind === 'sample' ? { pathname: '/CanMau', params: { id: c.batchId } } : null;
}
