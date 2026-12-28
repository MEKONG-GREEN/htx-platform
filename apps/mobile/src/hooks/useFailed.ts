import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import type { DiaryStepList, HarvestOverview } from '@htx/api-client';
import type { OutboxItem } from '@/lib/outbox';
import { savedUnder } from '@/lib/readCache';
import { getHtxId, getUserId } from '@/lib/session';
import { redoTarget, type RedoTarget } from '@/logic/failedOps';
import { useOutboxFailed } from './useOutbox';

/**
 * Mục bị từ chối mà form `redo` mở lại. Giữ bản lúc mở form: lưu xong thì mục rời danh sách nhưng form vẫn đang hiện.
 */
export function useRedo(id: string | undefined): { op: OutboxItem | undefined; ready: boolean } {
  const q = useOutboxFailed();
  const [kept, setKept] = useState<OutboxItem>();
  const found = id ? q.data?.find((x) => x.id === id) : undefined;
  if (found && !kept) setKept(found);
  return { op: kept ?? found, ready: !id || !q.isPending };
}

/** Form sửa của từng mục bị từ chối; mục của HTX khác thì phải đổi sang HTX đó trước nên không mở. */
export function useRedoTargets(items: readonly OutboxItem[]): Map<string, RedoTarget> {
  const saved = useQuery({
    queryKey: ['outbox', 'redo-plans', getUserId(), getHtxId()],
    queryFn: async () => ({
      steps: await savedUnder<DiaryStepList>(['diary', 'steps']),
      harvests: await savedUnder<HarvestOverview>(['harvest', 'plan']),
    }),
    staleTime: 0,
  }).data ?? { steps: [], harvests: [] };
  const mine = items.filter((x) => x.htxId === getHtxId());
  return new Map(
    mine.flatMap((x) => {
      const t = redoTarget(x, saved);
      return t ? [[x.id, t] as const] : [];
    }),
  );
}
