import type {
  CollectionList,
  CollectionMemberOption,
  CollectionStatus,
  CollectionStep,
  CollectionTicket,
  DiaryStep,
  DiaryStepDetail,
  DiaryStepList,
  DiaryWorkInput,
  HarvestBatch,
  HarvestInput,
  HarvestOverview,
  MachineUse,
  MaterialUse,
  WeighBatch,
  WeighSample,
  WeighSampleInput,
  WorkUnit,
} from '@htx/api-client';
import { formatThousandths, parseArea } from './area';
import type { OpStatus } from './outboxRefs';
import { changesOf, type Change, type PendingOp } from './pendingOps';
import { fold } from './report';
import { samplePassed } from './sales';

/**
 * Đặt các thao tác đang nằm trên máy lên dữ liệu đọc từ máy chủ (hoặc bản lưu), để người dùng thấy ngay việc vừa nhập
 * kể cả khi mất mạng, tắt hẳn rồi mở lại app. Chỉ để hiện: mốc updatedAt vẫn là của máy chủ.
 */
export interface Waiting {
  /** 'sent': máy chủ đã nhận, đang chờ tải bản mới. */
  state: 'waiting' | 'failed' | 'sent';
  /** Bản ghi máy chủ chưa có (hoặc sắp bị xóa, bỏ xác nhận): chỉ xem, chưa sửa được. */
  locked: boolean;
}
export type MaybeWaiting<T> = T & { waiting?: Waiting };

const STATE: Record<OpStatus, Waiting['state']> = {
  pending: 'waiting',
  failed: 'failed',
  sent: 'sent',
};
const RANK = { sent: 0, waiting: 1, failed: 2 } as const;

const mark = (op: PendingOp, locked: boolean): Waiting => ({ state: STATE[op.status], locked });

function mergeWaiting(a: Waiting | undefined, b: Waiting): Waiting {
  if (!a) return b;
  return {
    state: RANK[a.state] >= RANK[b.state] ? a.state : b.state,
    locked: a.locked || b.locked,
  };
}

/** Lần nhập sau của cùng bản ghi thay cho lần trước đã bị từ chối. */
const nextWaiting = (a: Waiting | undefined, b: Waiting): Waiting =>
  a?.state === 'failed' ? b : mergeWaiting(a, b);

interface OpChange {
  op: PendingOp;
  change: Change;
}

const expand = (ops: readonly PendingOp[]): OpChange[] =>
  ops.flatMap((op) => changesOf(op).map((change) => ({ op, change })));

// ---------- Nhật ký ----------

/** Tên vật tư, loại máy để hiện: thao tác trên máy chỉ có id. */
export interface WorkNames {
  materials: readonly { id: string; name: string; unit: string }[];
  machines: readonly { id: string; name: string; workUnit: WorkUnit }[];
}
export const NO_NAMES: WorkNames = { materials: [], machines: [] };

/** Có thao tác nào cần tra tên vật tư, máy không. */
export const needsNames = (ops: readonly PendingOp[]): boolean =>
  expand(ops).some(({ change: c }) => c.kind === 'stepDone' || c.kind === 'stepEdit');

export const materialsOf = (work: DiaryWorkInput, names: WorkNames): MaterialUse[] =>
  work.materials.map((m) => {
    const known = names.materials.find((x) => x.id === m.materialId);
    return known ? { ...m, materialName: known.name, unit: known.unit } : m;
  });

export const machinesOf = (
  machines: HarvestInput['machines'],
  known: readonly Pick<MachineUse, 'machineTypeId' | 'machineTypeName' | 'workUnit'>[],
): MachineUse[] =>
  machines.map((m) => {
    const type = known.find((x) => x.machineTypeId === m.machineTypeId);
    return { ...m, machineTypeName: type?.machineTypeName ?? '', workUnit: type?.workUnit ?? 'ha' };
  });

function withWork(
  s: DiaryStep,
  work: Omit<DiaryWorkInput, 'stepId'>,
  doneOn: string,
  names: WorkNames,
): DiaryStep {
  const { note: _old, ...rest } = s;
  const known = [
    ...s.machines,
    ...names.machines.map((m) => ({
      machineTypeId: m.id,
      machineTypeName: m.name,
      workUnit: m.workUnit,
    })),
  ];
  return {
    ...rest,
    status: 'confirmed',
    doneOn,
    areaHa: work.areaHa,
    materials: materialsOf({ ...work, stepId: s.id }, names),
    machines: machinesOf(work.machines, known),
    deviation: work.deviation,
    ...(work.note ? { note: work.note } : {}),
  };
}

/** Bước sau khi máy chủ đã bỏ xác nhận: về chưa làm, xóa nội dung đã nhập; ảnh giữ nguyên như máy chủ. */
function withoutWork(s: DiaryStep): DiaryStep {
  const {
    doneOn: _on,
    areaHa: _area,
    note: _note,
    confirmedByName: _by,
    confirmedAt: _at,
    ...rest
  } = s;
  return { ...rest, status: 'pending', materials: [], machines: [], deviation: false };
}

interface StepContext {
  me: string;
  names: WorkNames;
  /** Danh sách bước chỉ có số ảnh nên cộng ảnh trên máy; màn chi tiết tự đếm ảnh đang chờ. */
  countPhotos: boolean;
}

function applyToStep(
  s: MaybeWaiting<DiaryStep>,
  { op, change: c }: OpChange,
  ctx: StepContext,
): MaybeWaiting<DiaryStep> {
  const rejected = op.status === 'failed';
  const marked = (step: DiaryStep, locked: boolean): MaybeWaiting<DiaryStep> => ({
    ...step,
    waiting: nextWaiting(s.waiting, mark(op, locked)),
  });
  switch (c.kind) {
    case 'stepDone': {
      if (s.status !== 'pending') return s;
      // Bị từ chối: bước vẫn chưa xác nhận, để người dùng nhập lại được.
      if (rejected) return marked(s, false);
      const done = withWork(s, c.work, c.doneOn, ctx.names);
      return marked({ ...done, confirmedByName: ctx.me, confirmedAt: op.createdAt }, true);
    }
    case 'stepEdit':
      if (s.status !== 'confirmed') return s;
      return marked(rejected ? s : withWork(s, c.body, c.body.doneOn, ctx.names), false);
    case 'stepUndo':
      if (s.status !== 'confirmed') return s;
      if (op.status === 'sent') return { ...withoutWork(s), waiting: mark(op, false) };
      return marked(s, !rejected);
    case 'stepPhoto':
      return rejected || !ctx.countPhotos ? s : { ...s, photoCount: s.photoCount + 1 };
    default:
      return s;
  }
}

const stepIdOf = (c: Change) => ('stepId' in c ? c.stepId : null);

function overlayStep(s: DiaryStep, changes: readonly OpChange[], ctx: StepContext) {
  return changes
    .filter((x) => stepIdOf(x.change) === s.id)
    .reduce<MaybeWaiting<DiaryStep>>((acc, x) => applyToStep(acc, x, ctx), s);
}

export type StepListView = Omit<DiaryStepList, 'steps'> & { steps: MaybeWaiting<DiaryStep>[] };
export type StepDetailView = Omit<DiaryStepDetail, 'step'> & { step: MaybeWaiting<DiaryStep> };

export function overlaySteps(
  list: DiaryStepList,
  ops: readonly PendingOp[],
  me: string,
  names: WorkNames,
): StepListView {
  const changes = expand(ops);
  const steps = list.steps.map((s) => overlayStep(s, changes, { me, names, countPhotos: true }));
  const done = (all: readonly DiaryStep[]) => all.filter((s) => s.status === 'confirmed').length;
  const doneCount = list.plan.doneCount + done(steps) - done(list.steps);
  return { ...list, plan: { ...list.plan, doneCount }, steps };
}

export function overlayStepDetail(
  d: DiaryStepDetail,
  ops: readonly PendingOp[],
  me: string,
  names: WorkNames,
): StepDetailView {
  const ctx = { me, names, countPhotos: false };
  return { ...d, step: overlayStep(d.step, expand(ops), ctx) };
}

// ---------- Sản lượng ----------

export type HarvestView = Omit<HarvestOverview, 'items'> & {
  items: MaybeWaiting<HarvestBatch>[];
  /** Đã bấm Kết thúc thu hoạch, đang chờ gửi. */
  finishing: boolean;
};

function harvestContent(input: HarvestInput, known: readonly MachineUse[]) {
  return {
    harvestedOn: input.harvestedOn,
    quantity: input.quantity,
    machines: machinesOf(input.machines, known),
    ...(input.areaHa ? { areaHa: input.areaHa } : {}),
    ...(input.headCount !== undefined ? { headCount: input.headCount } : {}),
    ...(input.moisturePct ? { moisturePct: input.moisturePct } : {}),
    ...(input.note ? { note: input.note } : {}),
  };
}

function newBatch(
  c: Extract<Change, { kind: 'harvestNew' }>,
  op: PendingOp,
  o: HarvestOverview,
  me: string,
): MaybeWaiting<HarvestBatch> {
  return {
    id: c.id,
    updatedAt: op.createdAt,
    planId: c.planId,
    unit: o.plan.yieldUnit,
    createdByName: me,
    createdAt: op.createdAt,
    adjustedAfterClose: false,
    ...harvestContent(c.body, []),
    waiting: mark(op, true),
  };
}

function applyToBatch(b: MaybeWaiting<HarvestBatch>, { op, change: c }: OpChange) {
  if (c.kind === 'harvestDelete')
    return { ...b, waiting: nextWaiting(b.waiting, mark(op, op.status !== 'failed')) };
  if (c.kind !== 'harvestEdit') return b;
  const waiting = nextWaiting(b.waiting, mark(op, false));
  if (op.status === 'failed') return { ...b, waiting };
  return {
    id: b.id,
    updatedAt: b.updatedAt,
    planId: b.planId,
    unit: b.unit,
    createdByName: b.createdByName,
    createdAt: b.createdAt,
    adjustedAfterClose: b.adjustedAfterClose,
    ...harvestContent(c.body, b.machines),
    waiting,
  };
}

/** Tổng máy chủ cộng phần chênh do các đợt trên máy (không tính đợt bị từ chối). */
function addTotal(
  total: string,
  before: readonly HarvestBatch[],
  after: readonly HarvestBatch[],
  value: (b: HarvestBatch) => string | undefined,
): string {
  const sum = (items: readonly HarvestBatch[]) =>
    items.reduce((n, b) => n + (parseArea(value(b) ?? '0') ?? 0n), 0n);
  const change = sum(after) - sum(before);
  const base = parseArea(total);
  return change === 0n || base === null ? total : formatThousandths(base + change);
}

const newestFirst = (a: HarvestBatch, b: HarvestBatch) =>
  b.harvestedOn.localeCompare(a.harvestedOn) || b.createdAt.localeCompare(a.createdAt);

export function overlayHarvest(
  o: HarvestOverview,
  ops: readonly PendingOp[],
  me: string,
): HarvestView {
  const changes = expand(ops);
  const finish = (status: OpStatus) =>
    changes.some(
      ({ op, change: c }) =>
        c.kind === 'harvestFinish' && c.planId === o.plan.id && op.status === status,
    );
  const deleted = new Set(
    changes.flatMap(({ op, change: c }) =>
      c.kind === 'harvestDelete' && op.status === 'sent' ? [c.id] : [],
    ),
  );
  const created = changes.flatMap(({ op, change: c }) =>
    c.kind === 'harvestNew' &&
    c.planId === o.plan.id &&
    !deleted.has(c.id) &&
    !o.items.some((b) => b.id === c.id)
      ? [newBatch(c, op, o, me)]
      : [],
  );
  const kept = o.items
    .filter((b) => !deleted.has(b.id))
    .map((b) =>
      changes
        .filter(({ change: c }) => 'id' in c && c.id === b.id)
        .reduce<MaybeWaiting<HarvestBatch>>(applyToBatch, b),
    );
  const items = created.length > 0 ? [...created, ...kept].sort(newestFirst) : kept;
  // Đợt đang chờ xóa còn hiện trên danh sách nhưng không tính vào tổng: lệnh xóa gửi trước, nên ghi lại đợt đúng được ngay.
  const removing = new Set(
    changes.flatMap(({ op, change: c }) =>
      c.kind === 'harvestDelete' && op.status === 'pending' ? [c.id] : [],
    ),
  );
  const counted = [...created.filter((b) => b.waiting?.state !== 'failed'), ...kept].filter(
    (b) => !removing.has(b.id),
  );
  const heads = (list: readonly HarvestBatch[]) => list.reduce((n, b) => n + (b.headCount ?? 0), 0);
  const headChange = heads(counted) - heads(o.items);
  return {
    ...o,
    items,
    finished: o.finished || finish('sent'),
    finishing: finish('pending'),
    harvestedHa: addTotal(o.harvestedHa, o.items, counted, (b) => b.areaHa),
    totalQuantity: addTotal(o.totalQuantity, o.items, counted, (b) => b.quantity),
    ...(headChange !== 0 ? { headOut: (o.headOut ?? 0) + headChange } : {}),
  };
}

// ---------- Thu gom ----------

export type TicketView = Omit<CollectionTicket, 'steps'> & {
  steps: MaybeWaiting<CollectionStep>[];
  waiting?: Waiting;
};
export type TicketListView = Omit<CollectionList, 'items'> & { items: TicketView[] };

const TICKET_STEPS = [1, 2, 3, 4, 5, 6];

/** Có phiếu tạo trên máy, cần danh sách thành viên để hiện tên. */
export const needsMembers = (ops: readonly PendingOp[]): boolean =>
  expand(ops).some(({ change: c }) => c.kind === 'ticketNew');

function newTicket(
  c: Extract<Change, { kind: 'ticketNew' }>,
  op: PendingOp,
  members: readonly CollectionMemberOption[],
): TicketView {
  const m = members.find((x) => x.planId === c.body.planId && x.staffId === c.body.staffId);
  return {
    ...c.body,
    code: '',
    planName: m?.planName ?? '',
    seasonKind: m?.seasonKind ?? 'winter_spring',
    seasonYear: m?.seasonYear ?? Number(c.body.appointmentOn.slice(0, 4)),
    staffName: m?.staffName ?? '',
    areaHa: m?.areaHa ?? '0',
    ...(m?.harvestedOn ? { harvestedOn: m.harvestedOn } : {}),
    ...(m?.forecastTon ? { forecastTon: m.forecastTon } : {}),
    ...(m?.forecastRolls !== undefined ? { forecastRolls: m.forecastRolls } : {}),
    status: 'waiting_weigh',
    steps: TICKET_STEPS.map((no) => ({ no, done: false })),
    doneCount: 0,
    createdAt: op.createdAt,
    waiting: mark(op, true),
  };
}

function applyToTicket(t: TicketView, { op, change: c }: OpChange, me: string): TicketView {
  if (c.kind !== 'ticketStep' || c.id !== t.id) return t;
  const step = t.steps.find((s) => s.no === c.no);
  if (!step || step.done) return t;
  const waiting = mark(op, true);
  const rejected = op.status === 'failed';
  const next: MaybeWaiting<CollectionStep> = rejected
    ? { ...step, waiting }
    : { ...step, done: true, doneOn: c.body.doneOn, doneByName: me, waiting };
  return {
    ...t,
    steps: t.steps.map((s) => (s.no === c.no ? next : s)),
    doneCount: t.doneCount + (rejected ? 0 : 1),
    ...(!rejected && c.body.receivedRolls !== undefined
      ? { receivedRolls: c.body.receivedRolls }
      : {}),
    // Phiếu đã có trên máy chủ, chỉ bước đang chờ: phiếu vẫn làm tiếp các bước khác.
    waiting: mergeWaiting(t.waiting, { ...waiting, locked: false }),
  };
}

export function overlayTicket(
  t: CollectionTicket | TicketView,
  ops: readonly PendingOp[],
  me: string,
): TicketView {
  return expand(ops).reduce<TicketView>((acc, x) => applyToTicket(acc, x, me), t);
}

/** Phiếu tạo trên máy, dựng từ thao tác tạo và các bước đã xác nhận trên máy. */
export function localTicket(
  id: string,
  ops: readonly PendingOp[],
  members: readonly CollectionMemberOption[],
  me: string,
): TicketView | undefined {
  for (const { op, change: c } of expand(ops)) {
    if (c.kind === 'ticketNew' && c.id === id)
      return overlayTicket(newTicket(c, op, members), ops, me);
  }
  return undefined;
}

export function overlayCollections(
  list: CollectionList,
  ops: readonly PendingOp[],
  members: readonly CollectionMemberOption[],
  me: string,
  filter: { q: string; tab: CollectionStatus | null },
): TicketListView {
  const needle = fold(filter.q.trim());
  const created = expand(ops).flatMap(({ op, change: c }) =>
    c.kind === 'ticketNew' && !list.items.some((t) => t.id === c.id)
      ? [newTicket(c, op, members)]
      : [],
  );
  const found = created
    .filter((t) => needle === '' || fold(t.staffName).includes(needle))
    .sort((a, b) => b.createdAt.localeCompare(a.createdAt));
  const shown = filter.tab === null || filter.tab === 'waiting_weigh';
  const inTab = shown ? found : [];
  // Tab khác không cho biết máy chủ đã đếm phiếu vừa gửi chưa: coi như đã đếm.
  const added = shown ? found : found.filter((t) => t.waiting?.state !== 'sent');
  return {
    ...list,
    items: [...inTab, ...list.items].map((t) => overlayTicket(t, ops, me)),
    total: list.total + inTab.length,
    counts: {
      ...list.counts,
      all: list.counts.all + added.length,
      waitingWeigh: list.counts.waitingWeigh + added.length,
    },
  };
}

// ---------- Cân mẫu ----------

export type WeighView = Omit<WeighBatch, 'samples'> & { samples: MaybeWaiting<WeighSample>[] };

const localSample = (
  b: WeighBatch,
  body: WeighSampleInput,
  op: PendingOp,
): MaybeWaiting<WeighSample> => ({
  id: body.id,
  rollNo: body.rollNo,
  weightKg: body.weightKg,
  tight: body.tight,
  passed: samplePassed(body.weightKg, b.minKg, b.maxKg, body.tight),
  photo: { id: body.id, uploaded: false },
  waiting: mark(op, true),
});

/** Cân lại cùng số cuộn thì thay lần cân trước, như máy chủ; cuộn bị từ chối chỉ thêm vào để báo, không thay. */
export function overlayWeigh(b: WeighBatch, ops: readonly PendingOp[]): WeighView {
  const samples = expand(ops).reduce<MaybeWaiting<WeighSample>[]>((acc, { op, change: c }) => {
    if (c.kind !== 'sample' || c.batchId !== b.id) return acc;
    if (b.samples.some((s) => s.id === c.body.id)) return acc;
    const next = localSample(b, c.body, op);
    if (op.status === 'failed') return [...acc, next];
    const at = acc.findIndex((s) => s.rollNo === next.rollNo && s.waiting?.state !== 'failed');
    return at < 0 ? [...acc, next] : acc.map((s, i) => (i === at ? next : s));
  }, b.samples);
  return { ...b, samples, passedCount: countedSamples({ samples }).filter((s) => s.passed).length };
}

/** Cuộn tính vào số cuộn kiểm: đã trên máy chủ hoặc đang chờ gửi, không kể cuộn bị từ chối. */
export const countedSamples = (b: Pick<WeighView, 'samples'>): MaybeWaiting<WeighSample>[] =>
  b.samples.filter((s) => s.waiting?.state !== 'failed');

/**
 * Lô Nháp đã đủ cuộn kiểm (kể cả cuộn đang chờ gửi): dừng cân, máy chủ chuyển lô sang Chờ duyệt khi nhận cuộn cuối. Lô
 * được Quản lý trả lại để sửa thì vốn đã đủ cuộn: còn cân lại được cho tới khi có một cuộn cân lại chờ gửi.
 */
export function enoughSamples(
  b: Pick<WeighView, 'status' | 'reviewedAt' | 'minSamples' | 'samples'>,
): boolean {
  const counted = countedSamples(b);
  if (b.status !== 'draft' || counted.length < b.minSamples) return false;
  return !b.reviewedAt || counted.some((s) => s.waiting !== undefined);
}
