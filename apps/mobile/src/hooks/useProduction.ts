import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  catalogListLivestock,
  catalogListLivestockBreeds,
  catalogListVarieties,
  planCopySources,
  planGet,
  planLandFree,
  planMemberOptions,
  planProcessOption,
  planProcessOptions,
  planSeason,
  planYear,
  type ConfirmResult,
  type ConfirmSteps,
  type DiaryPhoto,
  type DiaryStep,
  type HarvestInput,
  type HarvestOverview,
  type HtxSeasonInput,
  type PhotoInput,
  type PlanDetail,
  type PlanInput,
  type PlanKind,
  type PlanSeasonSummary,
  type ProcessFeedbackInput,
  type ReasonInput,
  type Removed,
  type UpdateDiaryStep,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { getHtxId } from '@/lib/session';
import { submit, type LocalPhoto } from '@/lib/outbox';
import { editedByOther } from '@/logic/conflict';
import { confirmEach } from '@/logic/confirmEach';
import { CONFIRM_PATH } from '@/logic/outboxRefs';
import { offlineQuery } from '@/lib/readCache';
import {
  diaryPlansRead,
  diarySeasonsRead,
  harvestPlansRead,
  hasMachineTypes,
  machineTypesRead,
  materialsRead,
  type MachineScope,
} from '@/logic/reads';

/**
 * Kế hoạch, nhật ký, sản lượng (FN-14..16). Đọc qua @htx/api-client (react-query giữ bản đã tải khi mất mạng); ghi
 * qua outbox với Idempotency-Key, gửi lại khi có mạng không tạo bản trùng (FN-15 AC-05).
 */

/** Tham số truy vấn đã có (query chỉ chạy khi enabled). */
function need<T>(v: T | null): T {
  if (v === null) throw new Error(vi.form.loadFailed);
  return v;
}

export const usePlanYear = (year: number | null) =>
  useQuery({
    // Đổi năm: giữ bảng cũ trong lúc tải, tab năm không biến mất.
    placeholderData: keepPreviousData,
    queryKey: ['plan', 'year', year],
    queryFn: async () => (await planYear(year === null ? undefined : { year })).data,
  });

export const usePlanSeason = (id: string | undefined) =>
  useQuery({
    queryKey: ['plan', 'season', id],
    enabled: !!id,
    queryFn: async () => (await planSeason(id ?? '')).data,
  });

export const usePlan = (id: string | undefined) =>
  useQuery({
    queryKey: ['plan', 'detail', id],
    enabled: !!id,
    queryFn: async () => (await planGet(id ?? '')).data,
  });

export const useLandFree = (
  p: {
    seasonId: string;
    from: string;
    to: string;
    excludePlanId?: string;
  } | null,
) =>
  useQuery({
    queryKey: ['plan', 'land-free', p],
    enabled: p !== null && !!p.from && !!p.to,
    queryFn: async () => (await planLandFree(need(p))).data,
  });

/** Thành viên HTX đang tham gia để chọn ở KHBuoc2 (bỏ thửa 09/12). */
export const useMemberOptions = () =>
  useQuery({
    queryKey: ['plan', 'member-options'],
    queryFn: async () => (await planMemberOptions()).data.items,
  });

/** Quy trình để chọn ở KHBuoc3: theo giống cây (kế hoạch cây trồng) hoặc giống vật nuôi. */
export const useProcessOptions = (subject: { kind: PlanKind; breedId: string } | null) =>
  useQuery({
    queryKey: ['plan', 'process-options', subject?.kind, subject?.breedId],
    enabled: subject !== null,
    queryFn: async () =>
      (
        await planProcessOptions(
          subject?.kind === 'livestock'
            ? { livestockBreedId: subject.breedId }
            : { varietyId: subject?.breedId ?? '' },
        )
      ).data.items,
  });

export const useProcessOption = (id: string | undefined) =>
  useQuery({
    queryKey: ['plan', 'process-option', id],
    enabled: !!id,
    queryFn: async () => (await planProcessOption(id ?? '')).data,
  });

export const useCopySources = (seasonId: string | null, enabled: boolean) =>
  useQuery({
    queryKey: ['plan', 'copy-sources', seasonId],
    enabled: enabled && !!seasonId,
    queryFn: async () => (await planCopySources({ seasonId: seasonId ?? '' })).data.items,
  });

export const useDiarySeasons = (year: number | null) =>
  useQuery(offlineQuery(diarySeasonsRead(year)));

export const useDiaryPlans = (seasonId: string | undefined) =>
  useQuery({ ...offlineQuery(diaryPlansRead(seasonId ?? '')), enabled: !!seasonId });

export const useHarvestPlans = () => useQuery(offlineQuery(harvestPlansRead()));

export const useVarieties = () =>
  useQuery({
    queryKey: ['catalog', 'varieties', 'visible'],
    queryFn: async () => (await catalogListVarieties()).data.items,
  });

export const useMaterials = () => useQuery(offlineQuery(materialsRead()));

/** Loại máy chọn được cho kế hoạch (xem machineTypesRead). */
export const useMachineTypes = (plan: MachineScope | undefined) =>
  useQuery({ ...offlineQuery(machineTypesRead(plan)), enabled: hasMachineTypes(plan) });

/** Vật nuôi đang dùng (KHBuoc2 tab Vật nuôi). */
export const useLivestock = () =>
  useQuery({
    queryKey: ['catalog', 'livestock', 'visible'],
    queryFn: async () => (await catalogListLivestock()).data.items,
  });

/** Giống vật nuôi đang dùng (mọi vật nuôi; màn lọc theo vật nuôi đã chọn). */
export const useLivestockBreeds = () =>
  useQuery({
    queryKey: ['catalog', 'livestock-breeds', 'visible'],
    queryFn: async () => (await catalogListLivestockBreeds()).data.items,
  });

/** Đọc kèm phần đang chờ gửi trên máy. */
export { useHarvest, useStep, useSteps } from './usePending';

export function htx(): string {
  const id = getHtxId();
  if (!id) throw new Error(vi.error.FORBIDDEN);
  return id;
}

const ALL = [['plan'], ['diary'], ['harvest'], ['home']];

/** Bước đang xác nhận lại từ mục "Cần xem lại" `id`. */
interface ReviewedStep {
  id: string;
  stepId: string;
}

/** Mục "Cần xem lại" hay mục bị từ chối mà lần ghi này sửa lại. */
interface Replacing {
  replaces?: string | undefined;
}
const replacesOf = (i: Replacing) => i.replaces;

/** Ghi qua outbox rồi làm mới dữ liệu sản xuất. */
function useWrite<In, Out>(
  method: 'POST' | 'PUT',
  path: (input: In) => string,
  body: (input: In) => unknown,
  photo?: (input: In) => LocalPhoto | undefined,
  replaces?: (input: In) => string | undefined,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({
        htxId: htx(),
        method,
        path: path(input),
        body: body(input),
        photo: photo?.(input),
        replaces: replaces?.(input),
      }),
    onSuccess: async () => {
      await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
    // Bản ghi đã bị người khác sửa (EDITED_BY_OTHER): tải lại để màn hiện bản máy chủ và mốc mới, người dùng xem lại.
    onError: async (err) => {
      if (editedByOther(err))
        await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
}

export const useSaveSeason = () =>
  useWrite<{ id: string; body: HtxSeasonInput }, PlanSeasonSummary>(
    'PUT',
    (i) => `/v1/plans/seasons/${i.id}`,
    (i) => i.body,
  );

export const useCreatePlan = () =>
  useWrite<PlanInput, PlanDetail>(
    'POST',
    () => '/v1/plans',
    (b) => b,
  );

export const useUpdatePlan = () =>
  useWrite<{ id: string; body: PlanInput }, PlanDetail>(
    'PUT',
    (i) => `/v1/plans/${i.id}`,
    (i) => i.body,
  );

export const useRemovePlan = () =>
  useWrite<string, Removed>(
    'POST',
    (id) => `/v1/plans/${id}/remove`,
    () => ({}) satisfies ReasonInput,
  );

export const useClosePlan = () =>
  useWrite<string, PlanDetail>(
    'POST',
    (id) => `/v1/plans/${id}/close`,
    () => ({}) satisfies ReasonInput,
  );

export const useSendFeedback = () =>
  useWrite<ProcessFeedbackInput, Removed>(
    'POST',
    () => '/v1/process-feedback',
    (b) => b,
  );

/**
 * Xác nhận nhiều bước: mỗi bước là một thao tác riêng, nên một bước bị từ chối không làm hỏng các bước khác. Bước đầu
 * đã không gửi được vì mạng hay máy chủ thì các bước sau chỉ lưu trên máy, không bắt người dùng chờ từng bước.
 */
export function useConfirm() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ doneOn, items, review }: ConfirmSteps & { review?: ReviewedStep | undefined }) =>
      confirmEach(items, (item, saveOnly) =>
        submit<ConfirmResult>(
          {
            htxId: htx(),
            method: 'POST',
            path: CONFIRM_PATH,
            body: { doneOn, items: [item] } satisfies ConfirmSteps,
            replaces: review?.stepId === item.stepId ? review.id : undefined,
          },
          { saveOnly },
        ),
      ),
    onSettled: async () => {
      await Promise.all(ALL.map((k) => qc.invalidateQueries({ queryKey: k })));
    },
  });
}

export const useUpdateStep = () =>
  useWrite<{ id: string; body: UpdateDiaryStep } & Replacing, DiaryStep>(
    'PUT',
    (i) => `/v1/diary/steps/${i.id}`,
    (i) => i.body,
    undefined,
    replacesOf,
  );

/** baseUpdatedAt: updatedAt của bước đã tải về; máy chủ đã có bản người khác sửa sau mốc này thì trả EDITED_BY_OTHER. */
export const useUnconfirm = () =>
  useWrite<{ id: string; baseUpdatedAt: string; reason?: string } & Replacing, DiaryStep>(
    'POST',
    (i) => `/v1/diary/steps/${i.id}/unconfirm`,
    (i) => ({ baseUpdatedAt: i.baseUpdatedAt, reason: i.reason }) satisfies ReasonInput,
    undefined,
    replacesOf,
  );

export const useAddPhotoMeta = () =>
  useWrite<{ stepId: string; body: PhotoInput; photo: LocalPhoto }, DiaryPhoto>(
    'POST',
    (i) => `/v1/diary/steps/${i.stepId}/photos`,
    (i) => i.body,
    (i) => i.photo,
  );

export const useCreateHarvest = () =>
  useWrite<{ body: HarvestInput } & Replacing, HarvestOverview>(
    'POST',
    () => '/v1/harvests',
    (i) => i.body,
    undefined,
    replacesOf,
  );

export const useUpdateHarvest = () =>
  useWrite<{ id: string; body: HarvestInput } & Replacing, HarvestOverview>(
    'PUT',
    (i) => `/v1/harvests/${i.id}`,
    (i) => i.body,
    undefined,
    replacesOf,
  );

/** baseUpdatedAt: updatedAt của đợt thu đã tải về (xem useUnconfirm). */
export const useDeleteHarvest = () =>
  useWrite<{ id: string; baseUpdatedAt: string; reason?: string } & Replacing, HarvestOverview>(
    'POST',
    (i) => `/v1/harvests/${i.id}/delete`,
    (i) => ({ baseUpdatedAt: i.baseUpdatedAt, reason: i.reason }) satisfies ReasonInput,
    undefined,
    replacesOf,
  );

export const useFinishHarvest = () =>
  useWrite<string, HarvestOverview>(
    'POST',
    (id) => `/v1/harvests/plans/${id}/finish`,
    () => ({}),
  );
