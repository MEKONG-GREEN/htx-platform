import type { DiaryStepList, HarvestOverview, IssueInput, ReceiptInput } from '@htx/api-client';
import { vi } from '@htx/shared';
import { parseBody, type QueuedOp } from './outboxRefs';
import { changesOf, type Change } from './pendingOps';
import { dmy } from './production';
import { openTarget, type OpenTarget } from './review';

/** Màn "Chưa gửi được": thao tác máy chủ từ chối; xem lý do, mở lại form để sửa, gửi lại hoặc bỏ từng mục. */
export type FailedOp = Pick<QueuedOp, 'id' | 'method' | 'path' | 'body'>;

export const RECEIPT_PATH = '/v1/inventory/receipts';
export const ISSUE_PATH = '/v1/inventory/issues';

/** Tên thao tác theo đường dẫn, cho các chức năng không có trong Change. */
const BY_PATH: readonly (readonly [RegExp, string])[] = [
  [/\/photos$/, vi.failedOps.kind.photo],
  [/^\/v1\/inventory\/receipts/, vi.failedOps.kind.receipt],
  [/^\/v1\/inventory\/issues/, vi.failedOps.kind.issue],
  [/^\/v1\/inventory/, vi.failedOps.kind.inventory],
  [/^\/v1\/tasks/, vi.failedOps.kind.task],
  [/^\/v1\/links/, vi.failedOps.kind.link],
  [/^\/v1\/services/, vi.failedOps.kind.service],
  [/^\/v1\/sales\/contracts/, vi.failedOps.kind.contract],
  [/^\/v1\/sales\/weigh-batches/, vi.failedOps.kind.weigh],
  [/^\/v1\/staff/, vi.failedOps.kind.staff],
  [/^\/v1\/plans/, vi.failedOps.kind.plan],
];

function changeTitle(c: Change): string | null {
  const t = vi.review.kind;
  switch (c.kind) {
    case 'stepDone':
      return t.stepDone;
    case 'stepEdit':
      return t.stepEdit;
    case 'stepUndo':
      return t.stepUndo;
    case 'harvestNew':
      return vi.failedOps.kind.harvestNew(dmy(c.body.harvestedOn));
    case 'harvestEdit':
      return t.harvestEdit(dmy(c.body.harvestedOn));
    case 'harvestDelete':
      return t.harvestDelete;
    case 'harvestFinish':
      return vi.harvest.finish;
    case 'ticketNew':
      return vi.failedOps.kind.ticketNew(dmy(c.body.appointmentOn));
    case 'ticketStep':
      return t.ticketStep(vi.collection.steps[c.no - 1] ?? String(c.no));
    case 'sample':
      return t.sample(c.body.rollNo);
    case 'stepPhoto':
      return null;
  }
}

export function failedTitle(op: FailedOp): string {
  const change = changesOf(op)[0];
  const own = change ? changeTitle(change) : null;
  return own ?? BY_PATH.find(([p]) => p.test(op.path))?.[1] ?? vi.review.kind.other;
}

/** Form mở lại với nội dung đã nhập; `redo` là mục mà lần lưu này thay thế. */
export type RedoTarget =
  | { pathname: '/NKVu'; params: { planId: string; step: string; redo: string } }
  | { pathname: '/SuaNhatKy'; params: { id: string; redo: string } }
  | { pathname: '/KhaiBaoSanLuong'; params: { planId: string; redo: string } }
  | { pathname: '/SuaSanLuong'; params: { planId: string; id: string; redo: string } }
  | { pathname: '/ThuGom' | '/PhieuNhap' | '/PhieuXuat'; params: { redo: string } };

/** Bản đọc đã lưu trên máy, để biết bước, đợt thu thuộc kế hoạch nào. */
export interface SavedPlans {
  steps: readonly DiaryStepList[];
  harvests: readonly HarvestOverview[];
}

/**
 * Form để sửa lại mục bị từ chối; null là loại không có form sửa (bước thu gom, cuộn cân, ảnh...) hoặc máy không còn dữ
 * liệu của kế hoạch. App bản cũ xác nhận nhiều bước một lần: không mở lại được trên form từng bước.
 */
export function redoTarget(op: FailedOp, saved: SavedPlans): RedoTarget | null {
  const redo = op.id;
  if (op.method === 'POST' && op.path === RECEIPT_PATH)
    return { pathname: '/PhieuNhap', params: { redo } };
  if (op.method === 'POST' && op.path === ISSUE_PATH)
    return { pathname: '/PhieuXuat', params: { redo } };
  const [c, ...more] = changesOf(op);
  if (!c || more.length > 0) return null;
  switch (c.kind) {
    case 'stepDone': {
      const list = saved.steps.find((l) => l.steps.some((s) => s.id === c.stepId));
      return list
        ? { pathname: '/NKVu', params: { planId: list.plan.id, step: c.stepId, redo } }
        : null;
    }
    case 'stepEdit':
      return { pathname: '/SuaNhatKy', params: { id: c.stepId, redo } };
    case 'harvestNew':
      return { pathname: '/KhaiBaoSanLuong', params: { planId: c.planId, redo } };
    case 'harvestEdit': {
      const o = saved.harvests.find((h) => h.items.some((b) => b.id === c.id));
      return o ? { pathname: '/SuaSanLuong', params: { planId: o.plan.id, id: c.id, redo } } : null;
    }
    case 'ticketNew':
      return { pathname: '/ThuGom', params: { redo } };
    default:
      return null;
  }
}

/** Màn xem bản ghi của mục không có form sửa. */
export function failedOpenTarget(op: FailedOp): OpenTarget | null {
  const c = changesOf(op)[0];
  return c ? openTarget(c) : null;
}

/** Nội dung đã nhập của mục cần sửa, đúng loại `kind`. */
export function redoChange<K extends Change['kind']>(
  op: FailedOp | undefined,
  kind: K,
): Extract<Change, { kind: K }> | undefined {
  const c = op ? changesOf(op)[0] : undefined;
  return c?.kind === kind ? (c as Extract<Change, { kind: K }>) : undefined;
}

/** Nội dung phiếu nhập, phiếu xuất do chính app ghi ra nên lấy theo kiểu của request. */
export const redoReceipt = (op: FailedOp | undefined): ReceiptInput | undefined =>
  op?.path === RECEIPT_PATH ? (parseBody(op.body) as unknown as ReceiptInput) : undefined;
export const redoIssue = (op: FailedOp | undefined): IssueInput | undefined =>
  op?.path === ISSUE_PATH ? (parseBody(op.body) as unknown as IssueInput) : undefined;
