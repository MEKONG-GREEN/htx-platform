import type {
  CollectionList,
  CollectionTicket,
  DiaryStepDetail,
  DiaryStepList,
} from '@htx/api-client';

export interface ListPatch {
  /** Khóa truy vấn của danh sách chứa bản ghi. */
  key: readonly unknown[];
  apply: (list: unknown) => unknown;
}

function withStep(list: DiaryStepList, { plan, step }: DiaryStepDetail): DiaryStepList {
  return {
    ...list,
    plan: { ...list.plan, doneCount: plan.doneCount },
    steps: list.steps.map((s) => (s.id === step.id ? step : s)),
  };
}

function withTicket(list: CollectionList, t: CollectionTicket): CollectionList {
  if (list.items.some((x) => x.id === t.id))
    return { ...list, items: list.items.map((x) => (x.id === t.id ? t : x)) };
  return {
    ...list,
    items: [t, ...list.items],
    total: list.total + 1,
    counts: {
      ...list.counts,
      all: list.counts.all + 1,
      waitingWeigh: list.counts.waitingWeigh + (t.status === 'waiting_weigh' ? 1 : 0),
    },
  };
}

/**
 * Đọc được bản chi tiết mới thì danh sách đã lưu chứa bản ghi đó cũng phải đổi theo, trước khi bỏ thao tác giữ trên máy;
 * không thì mất mạng lại là danh sách hiện như chưa làm. null: khóa này không phải bản chi tiết.
 */
export function listPatchOf(key: readonly unknown[], data: unknown): ListPatch | null {
  const [area, name] = key;
  if (area === 'diary' && name === 'step') {
    const d = data as DiaryStepDetail;
    return {
      key: ['diary', 'steps', d.plan.id],
      apply: (list) => withStep(list as DiaryStepList, d),
    };
  }
  if (area === 'sales' && name === 'collection')
    return {
      key: ['sales', 'collections', '', null],
      apply: (list) => withTicket(list as CollectionList, data as CollectionTicket),
    };
  return null;
}
