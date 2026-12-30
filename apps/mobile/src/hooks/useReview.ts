import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type {
  DiaryStepDetail,
  HarvestOverview,
  MachineUse,
  MaterialUse,
  PlanSummary,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { discardReview, reviewItems } from '@/lib/outbox';
import { deletePhotoFiles } from '@/lib/photos';
import { download, offlineQuery, savedUnder } from '@/lib/readCache';
import { getHtxId, getUserId } from '@/lib/session';
import type { Change } from '@/logic/pendingOps';
import { needsNames } from '@/logic/pending';
import {
  collectionRead,
  diaryStepRead,
  diaryStepsRead,
  harvestRead,
  weighBatchRead,
} from '@/logic/reads';
import {
  batchRecord,
  mineFields,
  reviewChange,
  sampleRecord,
  type Fields,
  type ReviewItem,
  type ServerRecord,
} from '@/logic/review';
import { QUEUE_KEY, useWorkNames } from './usePending';

/** Các mục cần xem lại của người và HTX đang làm việc; làm mới mỗi khi hàng đợi đổi. */
export const useReviewItems = () =>
  useQuery({
    queryKey: [...QUEUE_KEY, 'review', getUserId(), getHtxId()],
    queryFn: reviewItems,
    staleTime: 0,
  });

export function useReviewItem(id: string | undefined): {
  item: ReviewItem | undefined;
  isPending: boolean;
} {
  const q = useReviewItems();
  return { item: q.data?.find((x) => x.id === id), isPending: q.isPending };
}

/** Kế hoạch của đợt thu: thao tác sửa không mang theo, tìm trong các bản đọc đã lưu trên máy. */
async function planOfBatch(id: string): Promise<string> {
  const saved = await savedUnder<HarvestOverview>(['harvest', 'plan']);
  const found = saved.find((o) => o.items.some((b) => b.id === id));
  if (!found) throw new Error(vi.review.unknownPlan);
  return found.plan.id;
}

/** Bước đã bị bỏ xác nhận thì tải cả danh sách bước: màn xác nhận đọc danh sách đó. */
async function loadStep(id: string): Promise<DiaryStepDetail> {
  const detail = await download(diaryStepRead(id));
  if (detail.step.status === 'pending') await download(diaryStepsRead(detail.plan.id));
  return detail;
}

/** Tải bản mới nhất từ máy chủ; không dùng bản lưu, để không so hay sửa trên số liệu cũ. */
async function loadServer(item: ReviewItem, c: Change): Promise<ServerRecord> {
  if (item.conflict.deleted) return { kind: 'gone' };
  switch (c.kind) {
    case 'stepDone':
    case 'stepEdit':
    case 'stepUndo':
      return { kind: 'step', detail: await loadStep(c.stepId) };
    case 'harvestEdit':
    case 'harvestDelete':
      return batchRecord(await download(harvestRead(await planOfBatch(c.id))), c.id);
    case 'ticketStep':
      return { kind: 'ticket', ticket: await download(collectionRead(c.id)), no: c.no };
    case 'sample':
      return sampleRecord(await download(weighBatchRead(c.batchId)), c.body.rollNo);
    default:
      return { kind: 'gone' };
  }
}

export function useServerRecord(item: ReviewItem | undefined) {
  const change = item ? reviewChange(item) : null;
  return useQuery({
    queryKey: ['review-server', getUserId(), getHtxId(), item?.id],
    enabled: item !== undefined && change !== null,
    queryFn: () =>
      item && change ? loadServer(item, change) : Promise.reject(new Error(vi.review.resolved)),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  });
}

interface MineOptions {
  plan?: PlanSummary | undefined;
  /** Vật tư, máy của bản máy chủ, để có tên cả khi danh mục trên máy thiếu. */
  materials?: readonly MaterialUse[] | undefined;
  machines?: readonly MachineUse[] | undefined;
}

/** Nội dung đã nhập trên máy, kèm tên vật tư và máy (dùng được khi mất mạng). */
export function useMineFields(item: ReviewItem | undefined, options: MineOptions = {}): Fields {
  const change = item ? reviewChange(item) : null;
  const stepId = change && 'stepId' in change ? change.stepId : '';
  const ops = item ? [{ ...item, conflict: null, status: 'failed' as const }] : [];
  const step = useQuery({
    ...offlineQuery(diaryStepRead(stepId)),
    enabled: stepId !== '' && needsNames(ops),
  });
  const plan = options.plan ?? step.data?.plan;
  const names = useWorkNames(plan, ops, needsNames(ops) || change?.kind === 'harvestEdit');
  if (!change) return [];
  return mineFields(change, {
    names,
    unit: plan?.yieldUnit,
    materials: options.materials ?? step.data?.step.materials,
    machines: options.machines ?? step.data?.step.machines,
  });
}

/**
 * Dùng bản máy chủ: bỏ một mục trên máy cùng ảnh đang chờ của nó. `onDone` đặt ở đây, không ở mutate(): mục vừa bỏ thì
 * phần màn gọi mutate() đã gỡ xuống, callback của nó không chạy.
 */
export function useResolveReview(onDone: () => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: async (id: string) => deletePhotoFiles(await discardReview(id)),
    onSuccess: onDone,
    onSettled: () => qc.invalidateQueries({ queryKey: QUEUE_KEY }),
  });
}
