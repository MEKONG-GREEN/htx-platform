import type { QueuedReason } from './outbox';

export interface ConfirmOutcome {
  sent: string[];
  queued: string[];
  /** Vì sao có bước chỉ nằm trên máy; null khi mọi bước đã gửi. */
  reason: QueuedReason | null;
  failed: { stepId: string; error: unknown }[];
}

type StepResult = { status: 'sent' } | { status: 'queued'; reason: QueuedReason };

/**
 * Ghi lần lượt từng bước. `save(item, saveOnly)` với saveOnly khi một bước trước vừa không gửi được vì mạng hoặc máy
 * chủ. Bước lỗi (máy chủ từ chối) được trả lại kèm lỗi, các bước khác vẫn ghi tiếp.
 */
export async function confirmEach<T extends { stepId: string }>(
  items: readonly T[],
  save: (item: T, saveOnly: boolean) => Promise<StepResult>,
): Promise<ConfirmOutcome> {
  const out: ConfirmOutcome = { sent: [], queued: [], reason: null, failed: [] };
  let unreachable = false;
  for (const item of items) {
    try {
      const r = await save(item, unreachable);
      if (r.status === 'sent') {
        out.sent.push(item.stepId);
        continue;
      }
      out.queued.push(item.stepId);
      out.reason ??= r.reason;
      if (r.reason !== 'held') unreachable = true;
    } catch (error) {
      out.failed.push({ stepId: item.stepId, error });
    }
  }
  return out;
}
