import { useQuery, useQueryClient } from '@tanstack/react-query';
import type {
  CollectionStatus,
  DiaryStepDetail,
  DiaryStepList,
  IssuePurpose,
  ReceiptTab,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { localOps, waitingOpCount } from '@/lib/outbox';
import { waitingPhotoCount } from '@/lib/photos';
import { cached, offlineQuery } from '@/lib/readCache';
import { getHtxId, getUserId, getUserName } from '@/lib/session';
import {
  localTicket,
  needsMembers,
  needsNames,
  NO_NAMES,
  overlayCollections,
  overlayHarvest,
  overlayStepDetail,
  overlaySteps,
  overlayTicket,
  overlayWeigh,
  type TicketView,
  type WorkNames,
} from '@/logic/pending';
import type { PendingOp } from '@/logic/pendingOps';
import { isUnreachable } from '@/logic/offlineRead';
import {
  collectionOptionsRead,
  collectionRead,
  collectionsRead,
  diaryStepRead,
  diaryStepsRead,
  harvestRead,
  hasMachineTypes,
  machineTypesRead,
  materialsRead,
  planOptionsRead,
  staffOptionsRead,
  suppliersRead,
  weighBatchRead,
  type MachineScope,
} from '@/logic/reads';
import { ISSUE_PATH, RECEIPT_PATH } from '@/logic/failedOps';
import {
  waitingIssues,
  waitingReceipts,
  type WaitingIssue,
  type WaitingReceipt,
} from '@/logic/waitingSlips';

/**
 * Dữ liệu đọc kèm phần đang nằm trên máy (src/logic/pending.ts), cho bốn chức năng dùng được khi mất mạng. Khóa bắt đầu
 * bằng QUEUE_KEY được useOutboxSync làm mới mỗi khi hàng đợi đổi.
 */
export const QUEUE_KEY = ['outbox'] as const;

const NO_OPS: readonly PendingOp[] = [];

/**
 * Thao tác trên máy; `ready` false khi chưa đọc xong hàng đợi (màn chờ, để form không gợi ý theo dữ liệu thiếu). Đọc
 * hàng đợi lỗi thì vẫn mở được màn với dữ liệu máy chủ, chỉ thiếu phần "Chờ gửi".
 */
function useLocalOps(): { ops: readonly PendingOp[]; ready: boolean } {
  const q = useQuery({
    queryKey: [...QUEUE_KEY, 'ops', getUserId(), getHtxId()],
    queryFn: localOps,
    staleTime: Infinity,
    gcTime: Infinity,
    retry: false,
  });
  return { ops: q.data ?? NO_OPS, ready: !q.isPending };
}

/** Số thao tác và ảnh đang chờ gửi, cho trang chủ. */
export const useWaitingCount = () =>
  useQuery({
    queryKey: [...QUEUE_KEY, 'waiting', getUserId()],
    queryFn: async () => ({ ops: await waitingOpCount(), photos: await waitingPhotoCount() }),
    staleTime: 0,
  });

const me = () => getUserName() ?? '';

/** Tên vật tư, máy cho việc nhật ký đang chờ; không có việc nào chờ thì không tải. */
export function useWorkNames(
  plan: MachineScope | undefined,
  ops: readonly PendingOp[],
  wanted = needsNames(ops),
): WorkNames {
  const materials = useQuery({ ...offlineQuery(materialsRead()), enabled: wanted });
  const machines = useQuery({
    ...offlineQuery(machineTypesRead(plan)),
    enabled: wanted && hasMachineTypes(plan),
  });
  if (!wanted) return NO_NAMES;
  return { materials: materials.data ?? [], machines: machines.data ?? [] };
}

export function useSteps(planId: string | undefined) {
  const { ops, ready } = useLocalOps();
  const read = diaryStepsRead(planId ?? '');
  const plan = useQueryClient().getQueryData<DiaryStepList>(read.key)?.plan;
  const names = useWorkNames(plan, ops);
  return useQuery({
    ...offlineQuery(read),
    enabled: !!planId && ready,
    select: (d) => overlaySteps(d, ops, me(), names),
  });
}

export function useStep(id: string | undefined) {
  const { ops, ready } = useLocalOps();
  const read = diaryStepRead(id ?? '');
  const plan = useQueryClient().getQueryData<DiaryStepDetail>(read.key)?.plan;
  const names = useWorkNames(plan, ops);
  return useQuery({
    ...offlineQuery(read),
    enabled: !!id && ready,
    select: (d) => overlayStepDetail(d, ops, me(), names),
  });
}

export function useHarvest(planId: string | undefined) {
  const { ops, ready } = useLocalOps();
  return useQuery({
    ...offlineQuery(harvestRead(planId ?? '')),
    enabled: !!planId && ready,
    select: (d) => overlayHarvest(d, ops, me()),
  });
}

/** Thành viên để hiện tên trên phiếu tạo lúc mất mạng; không có phiếu nào chờ thì không tải. */
function useMembers(ops: readonly PendingOp[]) {
  const q = useQuery({ ...offlineQuery(collectionOptionsRead()), enabled: needsMembers(ops) });
  return q.data?.members ?? [];
}

export function useCollections(q: string, tab: CollectionStatus | null) {
  const { ops, ready } = useLocalOps();
  const members = useMembers(ops);
  return useQuery({
    ...offlineQuery(collectionsRead(q, tab)),
    enabled: ready,
    select: (d) => overlayCollections(d, ops, members, me(), { q, tab }),
  });
}

/** Phiếu thu gom; phiếu máy chủ chưa có (tạo lúc mất mạng) thì dựng từ hàng đợi. */
export function useCollection(id: string | undefined) {
  const { ops, ready } = useLocalOps();
  const members = useMembers(ops);
  const read = collectionRead(id ?? '');
  const local = id ? localTicket(id, ops, members, me()) : undefined;
  const onServer = !local?.waiting || local.waiting.state === 'sent';
  return useQuery({
    queryKey: onServer ? read.key : [...QUEUE_KEY, 'ticket', id, local],
    enabled: !!id && ready,
    queryFn: async () => {
      if (local && !onServer) return local;
      try {
        return await cached(read.key, read.load, read.derive);
      } catch (err) {
        // Vừa gửi xong phiếu thì mất mạng lại: chưa có bản lưu nào, hiện tạm bản trên máy.
        if (local && isUnreachable(err)) return local;
        throw err;
      }
    },
    select: (t): TicketView => (onServer ? overlayTicket(t, ops, me()) : t),
  });
}

export function useWeighBatch(id: string | undefined) {
  const { ops, ready } = useLocalOps();
  return useQuery({
    ...offlineQuery(weighBatchRead(id ?? '')),
    enabled: !!id && ready,
    select: (b) => overlayWeigh(b, ops),
  });
}

const NONE: readonly never[] = [];
const hasSlip = (ops: readonly PendingOp[], path: string) =>
  ops.some((op) => op.method === 'POST' && op.path === path);

/** Phiếu nhập lập trên máy mà máy chủ chưa có. */
export function useWaitingReceipts(q: string, tab: ReceiptTab | null): WaitingReceipt[] {
  const { ops } = useLocalOps();
  const enabled = hasSlip(ops, RECEIPT_PATH);
  const materials = useQuery({ ...offlineQuery(materialsRead()), enabled }).data ?? NONE;
  const suppliers = useQuery({ ...offlineQuery(suppliersRead()), enabled }).data ?? NONE;
  return waitingReceipts(ops, { materials, suppliers }, { q, tab });
}

/** Phiếu xuất lập trên máy mà máy chủ chưa có. */
export function useWaitingIssues(q: string, purpose: IssuePurpose | null): WaitingIssue[] {
  const { ops } = useLocalOps();
  const enabled = hasSlip(ops, ISSUE_PATH);
  const materials = useQuery({ ...offlineQuery(materialsRead()), enabled }).data ?? NONE;
  const plans = useQuery({ ...offlineQuery(planOptionsRead(false)), enabled }).data ?? NONE;
  const staff = useQuery({ ...offlineQuery(staffOptionsRead()), enabled }).data ?? NONE;
  const names = {
    materials,
    plans: plans.map((p) => ({ ...p, name: vi.plan.planRow(p.cropName, p.varietyName) })),
    staff: staff.map((p) => ({ id: p.id, name: p.fullName })),
  };
  return waitingIssues(ops, names, { q, purpose });
}
