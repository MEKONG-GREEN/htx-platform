import type {
  IssueInput,
  IssueLine,
  IssuePurpose,
  IssueSummary,
  ReceiptInput,
  ReceiptSummary,
  ReceiptTab,
} from '@htx/api-client';
import { ISSUE_PATH, RECEIPT_PATH } from './failedOps';
import { lineAmount } from './inventory';
import { parseBody, type OpStatus } from './outboxRefs';
import type { Waiting } from './pending';
import type { PendingOp } from './pendingOps';
import { fold } from './report';

/** Phiếu nhập, phiếu xuất lập lúc mất mạng, để hiện ở đầu danh sách phiếu kèm nhãn "Chờ gửi". */
interface Material {
  id: string;
  name: string;
  unit: string;
}
interface Named {
  id: string;
  name: string;
}

export type WaitingReceipt = ReceiptSummary & { waiting: Waiting };
export type WaitingIssue = IssueSummary & { waiting: Waiting };

const STATE: Record<OpStatus, Waiting['state']> = {
  pending: 'waiting',
  failed: 'failed',
  sent: 'sent',
};
const waitingOf = (op: PendingOp): Waiting => ({ state: STATE[op.status], locked: true });

/** Mới lập trước, như danh sách của máy chủ. */
const createdBy = (ops: readonly PendingOp[], path: string) =>
  ops.filter((op) => op.method === 'POST' && op.path === path).reverse();

const matches = (q: string, text: string) => fold(text).includes(fold(q.trim()));

const total = (lines: readonly { qty: string; unitPrice?: string }[]) =>
  lines.reduce((sum, l) => sum + lineAmount(l.qty, l.unitPrice ?? ''), 0n).toString();

function toReceipt(op: PendingOp, materials: readonly Material[], suppliers: readonly Named[]) {
  const b = parseBody(op.body) as unknown as ReceiptInput;
  const lines = b.lines.map((l) => {
    const m = materials.find((x) => x.id === l.materialId);
    return { materialName: m?.name ?? '', qty: l.qty, unit: m?.unit ?? '' };
  });
  return {
    id: b.id ?? op.id,
    code: '',
    receivedOn: b.receivedOn,
    source: b.source,
    supplierName: b.supplierName ?? suppliers.find((s) => s.id === b.supplierId)?.name ?? null,
    materials: lines.map((l) => l.materialName),
    lines,
    total: total(b.lines),
    cancelled: false,
    waiting: waitingOf(op),
  } satisfies WaitingReceipt;
}

export function waitingReceipts(
  ops: readonly PendingOp[],
  { materials, suppliers }: { materials: readonly Material[]; suppliers: readonly Named[] },
  { q, tab }: { q: string; tab: ReceiptTab | null },
): WaitingReceipt[] {
  return createdBy(ops, RECEIPT_PATH)
    .map((op) => toReceipt(op, materials, suppliers))
    .filter((r) => tab === null || (r.source === 'purchase') === (tab === 'purchase'))
    .filter((r) => matches(q, r.supplierName ?? ''));
}

export interface IssueNames {
  materials: readonly Material[];
  plans: readonly { id: string; name: string; steps: readonly Named[] }[];
  staff: readonly Named[];
}

function toIssue(op: PendingOp, names: IssueNames): WaitingIssue {
  const b = parseBody(op.body) as unknown as IssueInput;
  const plan = names.plans.find((p) => p.id === b.planId);
  const lines: IssueLine[] = b.lines.map((l, i) => {
    const m = names.materials.find((x) => x.id === l.materialId);
    return {
      id: `${op.id}-${i}`,
      materialId: l.materialId,
      materialName: m?.name ?? '',
      unit: m?.unit ?? '',
      qty: l.qty,
      unitPrice: l.unitPrice ?? null,
      amount: l.unitPrice ? lineAmount(l.qty, l.unitPrice).toString() : null,
    };
  });
  return {
    id: b.id ?? op.id,
    code: '',
    issuedOn: b.issuedOn,
    purpose: b.purpose,
    target: plan?.name ?? names.staff.find((s) => s.id === b.staffId)?.name ?? '',
    stepName: plan?.steps.find((s) => s.id === b.stepId)?.name ?? null,
    lines,
    total: b.purpose === 'sale' ? total(b.lines) : null,
    payment: b.payment ?? null,
    cancelled: false,
    waiting: waitingOf(op),
  };
}

export function waitingIssues(
  ops: readonly PendingOp[],
  names: IssueNames,
  { q, purpose }: { q: string; purpose: IssuePurpose | null },
): WaitingIssue[] {
  return createdBy(ops, ISSUE_PATH)
    .map((op) => toIssue(op, names))
    .filter((x) => purpose === null || x.purpose === purpose)
    .filter((x) => matches(q, x.target));
}
