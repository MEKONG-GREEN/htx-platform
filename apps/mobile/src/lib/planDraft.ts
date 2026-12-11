import { useSyncExternalStore } from 'react';
import type { LivestockBreed, PlanKind, Variety } from '@htx/api-client';
import type { DraftMember } from '@/logic/production';

/**
 * Bản nháp kế hoạch đang lập qua 3 bước (KHBuoc1 → KHBuoc2 → KHBuoc3). Giữ trong bộ nhớ khi chuyển màn; lưu kế
 * hoạch ở Bước 3 mới gửi lên server (qua outbox).
 */
export interface PlanDraft {
  id: string;
  seasonId: string;
  /** Khung vụ HTX (Bước 1). */
  frameFrom: string;
  frameTo: string;
  /** Kế hoạch cây trồng hay vật nuôi (KHBuoc2 thanh chọn Cây trồng / Vật nuôi). */
  kind: PlanKind;
  variety: Variety | null;
  /** Giống vật nuôi (kế hoạch vật nuôi). */
  breed: LivestockBreed | null;
  /** Thành viên HTX tham gia và diện tích (cây trồng) hoặc số con (vật nuôi) của từng người. */
  members: DraftMember[];
  startsOn: string;
  endsOn: string;
  expectedYield: string;
  processId: string | null;
  copiedFromId: string | null;
}

let draft: PlanDraft | null = null;
const listeners = new Set<() => void>();

export function setDraft(next: PlanDraft | null) {
  draft = next;
  listeners.forEach((l) => l());
}

export function patchDraft(patch: Partial<PlanDraft>) {
  if (draft) setDraft({ ...draft, ...patch });
}

export function usePlanDraft(): PlanDraft | null {
  return useSyncExternalStore(
    (l) => {
      listeners.add(l);
      return () => listeners.delete(l);
    },
    () => draft,
  );
}
