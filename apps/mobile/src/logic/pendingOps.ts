import type {
  CollectionInput,
  CollectionList,
  DiaryStepList,
  DiaryWorkInput,
  HarvestInput,
  HarvestOverview,
  StepConfirmInput,
  UpdateDiaryStep,
  WeighSampleInput,
} from '@htx/api-client';
import {
  CONFIRM_PATH,
  confirmedSteps,
  HARVEST_PATH,
  parseBody,
  pathId,
  type QueuedOp,
} from './outboxRefs';

/** Thao tác trên máy đọc từ hàng đợi ghi, để màn hiện phần chưa có trên máy chủ. */
export interface PendingOp extends QueuedOp {
  createdAt: string;
}

/** Thao tác làm đổi bản ghi nào trên bốn chức năng dùng được khi mất mạng. */
export type Change =
  | { kind: 'stepDone'; stepId: string; doneOn: string; work: DiaryWorkInput }
  | { kind: 'stepEdit'; stepId: string; body: UpdateDiaryStep }
  | { kind: 'stepUndo'; stepId: string }
  | { kind: 'stepPhoto'; stepId: string }
  | { kind: 'harvestNew'; id: string; planId: string; body: HarvestInput }
  | { kind: 'harvestEdit'; id: string; body: HarvestInput }
  | { kind: 'harvestDelete'; id: string }
  | { kind: 'harvestFinish'; planId: string }
  | { kind: 'ticketNew'; id: string; body: CollectionInput }
  | { kind: 'ticketStep'; id: string; no: number; body: StepConfirmInput }
  | { kind: 'sample'; batchId: string; body: WeighSampleInput };

const COLLECTION_PATH = '/v1/sales/collections';
const TICKET_STEP = /^\/v1\/sales\/collections\/([^/]+)\/steps\/(\d+)$/;

/** Đường dẫn có một id ở giữa. */
const BY_ID: readonly {
  method: string;
  path: RegExp;
  make: (id: string, body: unknown) => Change;
}[] = [
  {
    method: 'PUT',
    path: /^\/v1\/diary\/steps\/([^/]+)$/,
    make: (stepId, body) => ({ kind: 'stepEdit', stepId, body: body as UpdateDiaryStep }),
  },
  {
    method: 'POST',
    path: /^\/v1\/diary\/steps\/([^/]+)\/unconfirm$/,
    make: (stepId) => ({ kind: 'stepUndo', stepId }),
  },
  {
    method: 'POST',
    path: /^\/v1\/diary\/steps\/([^/]+)\/photos$/,
    make: (stepId) => ({ kind: 'stepPhoto', stepId }),
  },
  {
    method: 'PUT',
    path: /^\/v1\/harvests\/([^/]+)$/,
    make: (id, body) => ({ kind: 'harvestEdit', id, body: body as HarvestInput }),
  },
  {
    method: 'POST',
    path: /^\/v1\/harvests\/([^/]+)\/delete$/,
    make: (id) => ({ kind: 'harvestDelete', id }),
  },
  {
    method: 'POST',
    path: /^\/v1\/harvests\/plans\/([^/]+)\/finish$/,
    make: (planId) => ({ kind: 'harvestFinish', planId }),
  },
  {
    method: 'POST',
    path: /^\/v1\/sales\/weigh-batches\/([^/]+)\/samples$/,
    make: (batchId, body) => ({ kind: 'sample', batchId, body: body as WeighSampleInput }),
  },
];

/** Nội dung các thao tác do chính app ghi ra (src/hooks), nên lấy theo kiểu của request. */
export function changesOf(op: Pick<QueuedOp, 'method' | 'path' | 'body'>): Change[] {
  const body = parseBody(op.body);
  if (op.path === CONFIRM_PATH) {
    const doneOn = String(body.doneOn ?? '');
    return confirmedSteps(body).map((x) => {
      const work = x as unknown as DiaryWorkInput;
      return { kind: 'stepDone', stepId: work.stepId, doneOn, work };
    });
  }
  if (op.method === 'POST' && op.path === HARVEST_PATH) {
    const input = body as unknown as HarvestInput;
    if (!input.id || !input.planId) return [];
    return [{ kind: 'harvestNew', id: input.id, planId: input.planId, body: input }];
  }
  if (op.method === 'POST' && op.path === COLLECTION_PATH) {
    const input = body as unknown as CollectionInput;
    return [{ kind: 'ticketNew', id: input.id, body: input }];
  }
  const step = TICKET_STEP.exec(op.path);
  if (step?.[1]) {
    const input = body as unknown as StepConfirmInput;
    return [{ kind: 'ticketStep', id: step[1], no: Number(step[2]), body: input }];
  }
  for (const m of BY_ID) {
    const id = op.method === m.method ? pathId(op.path, m.path) : null;
    if (id) return [m.make(id, body)];
  }
  return [];
}

/**
 * Thao tác gửi xong vẫn phải áp lên bản lưu cho tới khi tải được bản mới, kẻo mất mạng ngay sau đó thì bản ghi vừa nhập
 * biến mất, bản ghi vừa xóa hiện lại.
 */
export const keptAfterSend = (op: Pick<QueuedOp, 'method' | 'path' | 'body'>): boolean =>
  changesOf(op).length > 0;

/**
 * Bản đọc `data` (khóa `key`) vừa tải từ máy chủ đã gồm kết quả của thao tác chưa: có rồi thì bỏ bản giữ trên máy. Lần
 * đọc phải bắt đầu sau khi thao tác được gửi (src/lib/settle.ts kiểm).
 */
export function covers(
  key: readonly unknown[],
  data: unknown,
  op: Pick<QueuedOp, 'method' | 'path' | 'body'>,
): boolean {
  return changesOf(op).some((c) => coversChange(key, data, c));
}

function coversChange(key: readonly unknown[], data: unknown, c: Change): boolean {
  const [area, name, id, tab] = key;
  switch (c.kind) {
    case 'stepDone':
    case 'stepEdit':
    case 'stepPhoto':
    case 'stepUndo':
      if (area !== 'diary') return false;
      if (name === 'step') return id === c.stepId;
      return name === 'steps' && (data as DiaryStepList).steps.some((s) => s.id === c.stepId);
    case 'harvestNew':
    case 'harvestFinish':
      return area === 'harvest' && name === 'plan' && id === c.planId;
    case 'harvestEdit':
      return (
        area === 'harvest' &&
        name === 'plan' &&
        (data as HarvestOverview).items.some((b) => b.id === c.id)
      );
    case 'ticketNew':
    case 'ticketStep':
      if (area !== 'sales') return false;
      if (name === 'collection') return id === c.id;
      // Danh sách đầy đủ (không tìm kiếm, không chọn tab).
      if (name !== 'collections' || id !== '' || tab !== null) return false;
      // Danh sách chỉ có các phiếu mới nhất: phiếu cũ hơn thì chờ đọc bản chi tiết.
      return c.kind === 'ticketNew' || (data as CollectionList).items.some((t) => t.id === c.id);
    case 'sample':
      return area === 'sales' && name === 'weigh' && id === c.batchId;
    // Đợt đã xóa không bao giờ có lại, và đường dẫn không cho biết kế hoạch nào: giữ tới hạn OUTBOX_KEEP_SENT_MS.
    case 'harvestDelete':
      return false;
  }
}
