import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  catalogListLivestock,
  catalogListLivestockBreeds,
  catalogListMachineTypes,
  catalogListMaterials,
  catalogListVarieties,
  diaryPlans,
  diarySeasons,
  diaryStep,
  diarySteps,
  harvestOverview,
  harvestPlans,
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
  type PlanSummary,
  type PlanSeasonSummary,
  type ProcessFeedbackInput,
  type ReasonInput,
  type Removed,
  type UpdateDiaryStep,
} from '@htx/api-client';
import { vi } from '@htx/shared';
import { getHtxId } from '@/lib/session';
import { submit } from '@/lib/outbox';
import { editedByOther } from '@/logic/conflict';
import { cached } from '@/lib/readCache';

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
  useQuery({
    queryKey: ['diary', 'seasons', year],
    queryFn: () =>
      cached(
        ['diary', 'seasons', year],
        async () => (await diarySeasons(year === null ? undefined : { year })).data,
      ),
  });

export const useDiaryPlans = (seasonId: string | undefined) =>
  useQuery({
    queryKey: ['diary', 'plans', seasonId],
    enabled: !!seasonId,
    queryFn: () =>
      cached(
        ['diary', 'plans', seasonId],
        async () => (await diaryPlans({ seasonId: seasonId ?? '' })).data.items,
      ),
  });

export const useSteps = (planId: string | undefined) =>
  useQuery({
    queryKey: ['diary', 'steps', planId],
    enabled: !!planId,
    queryFn: () =>
      cached(['diary', 'steps', planId], async () => (await diarySteps(planId ?? '')).data),
  });

export const useStep = (id: string | undefined) =>
  useQuery({
    queryKey: ['diary', 'step', id],
    enabled: !!id,
    queryFn: () => cached(['diary', 'step', id], async () => (await diaryStep(id ?? '')).data),
  });

export const useHarvestPlans = () =>
  useQuery({
    queryKey: ['harvest', 'plans'],
    queryFn: () => cached(['harvest', 'plans'], async () => (await harvestPlans()).data.items),
  });

export const useHarvest = (planId: string | undefined) =>
  useQuery({
    queryKey: ['harvest', 'plan', planId],
    enabled: !!planId,
    queryFn: () =>
      cached(['harvest', 'plan', planId], async () => (await harvestOverview(planId ?? '')).data),
  });

export const useVarieties = () =>
  useQuery({
    queryKey: ['catalog', 'varieties', 'visible'],
    queryFn: async () => (await catalogListVarieties()).data.items,
  });

export const useMaterials = () =>
  useQuery({
    queryKey: ['catalog', 'materials', 'visible'],
    queryFn: async () => (await catalogListMaterials()).data.items,
  });

/** Kế hoạch lưu mã nhóm cây lúc lưu; mã rỗng thì chưa hỏi loại máy. */
const isCropGroup = (g: string | undefined): g is string => g !== undefined && g !== '';

/**
 * Loại máy chọn được cho kế hoạch: kế hoạch vật nuôi chỉ máy lĩnh vực Chăn nuôi; kế hoạch cây trồng chỉ máy Trồng trọt
 * áp dụng cho nhóm cây của kế hoạch.
 */
export const useMachineTypes = (plan: Pick<PlanSummary, 'kind' | 'cropGroup'> | undefined) => {
  const livestock = plan?.kind === 'livestock';
  const cropGroup = plan?.cropGroup;
  return useQuery({
    queryKey: ['catalog', 'machine-types', livestock ? 'livestock' : 'crop', cropGroup],
    enabled: livestock || isCropGroup(cropGroup),
    queryFn: async () =>
      (
        await catalogListMachineTypes(
          livestock
            ? { domain: 'livestock' }
            : isCropGroup(cropGroup)
              ? { domain: 'crop', cropGroup }
              : { domain: 'crop' },
        )
      ).data.items,
  });
};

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

export function htx(): string {
  const id = getHtxId();
  if (!id) throw new Error(vi.error.FORBIDDEN);
  return id;
}

const ALL = [['plan'], ['diary'], ['harvest'], ['home']];

/** Ghi qua outbox rồi làm mới dữ liệu sản xuất. */
function useWrite<In, Out>(
  method: 'POST' | 'PUT',
  path: (input: In) => string,
  body: (input: In) => unknown,
) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: In) =>
      submit<Out>({ htxId: htx(), method, path: path(input), body: body(input) }),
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

export const useConfirm = () =>
  useWrite<ConfirmSteps, ConfirmResult>(
    'POST',
    () => '/v1/diary/confirmations',
    (b) => b,
  );

export const useUpdateStep = () =>
  useWrite<{ id: string; body: UpdateDiaryStep }, DiaryStep>(
    'PUT',
    (i) => `/v1/diary/steps/${i.id}`,
    (i) => i.body,
  );

/** baseUpdatedAt: updatedAt của bước đã tải về; máy chủ đã có bản người khác sửa sau mốc này thì trả EDITED_BY_OTHER. */
export const useUnconfirm = () =>
  useWrite<{ id: string; baseUpdatedAt: string; reason?: string }, DiaryStep>(
    'POST',
    (i) => `/v1/diary/steps/${i.id}/unconfirm`,
    (i) => ({ baseUpdatedAt: i.baseUpdatedAt, reason: i.reason }) satisfies ReasonInput,
  );

export const useAddPhotoMeta = () =>
  useWrite<{ stepId: string; body: PhotoInput }, DiaryPhoto>(
    'POST',
    (i) => `/v1/diary/steps/${i.stepId}/photos`,
    (i) => i.body,
  );

export const useCreateHarvest = () =>
  useWrite<HarvestInput, HarvestOverview>(
    'POST',
    () => '/v1/harvests',
    (b) => b,
  );

export const useUpdateHarvest = () =>
  useWrite<{ id: string; body: HarvestInput }, HarvestOverview>(
    'PUT',
    (i) => `/v1/harvests/${i.id}`,
    (i) => i.body,
  );

/** baseUpdatedAt: updatedAt của đợt thu đã tải về (xem useUnconfirm). */
export const useDeleteHarvest = () =>
  useWrite<{ id: string; baseUpdatedAt: string; reason?: string }, HarvestOverview>(
    'POST',
    (i) => `/v1/harvests/${i.id}/delete`,
    (i) => ({ baseUpdatedAt: i.baseUpdatedAt, reason: i.reason }) satisfies ReasonInput,
  );

export const useFinishHarvest = () =>
  useWrite<string, HarvestOverview>(
    'POST',
    (id) => `/v1/harvests/plans/${id}/finish`,
    () => ({}),
  );
