import {
  catalogListCropGroups,
  catalogListMachineTypes,
  catalogListMaterials,
  collectionGet,
  collectionList,
  collectionOptions,
  contractList,
  diaryPlans,
  diarySeasons,
  diaryStep,
  diarySteps,
  harvestOverview,
  harvestPlans,
  inventoryOverview,
  inventoryPlanOptions,
  inventoryStaffOptions,
  inventorySuppliers,
  issueList,
  meHome,
  receiptList,
  weighGet,
  type CollectionList,
  type CollectionStatus,
  type CollectionTicket,
  type ContractList,
  type ContractTab,
  type DiarySeasonList,
  type DiaryStepDetail,
  type DiaryStepList,
  type IssuePurpose,
  type PlanSummary,
  type ReceiptTab,
} from '@htx/api-client';
import {
  filterCollections,
  filterContracts,
  stepDetailFrom,
  ticketFrom,
  type Stored,
} from './offlineLists';

/**
 * Các lần đọc dùng được khi mất mạng. Màn hình (src/hooks) và tải trước (src/logic/prefetch.ts) dùng chung khai báo này,
 * để bản tải trước đúng khóa mà màn hình sẽ tìm.
 */
export interface Read<T> {
  /** Khóa react-query, cũng là khóa bản lưu trên máy. */
  key: readonly unknown[];
  load: (signal: AbortSignal) => Promise<T>;
  /** Dựng từ các bản lưu khác khi chưa có bản lưu riêng, hoặc bản lưu riêng cũ hơn. */
  derive?: {
    /** Lấy mọi bản lưu có khóa bắt đầu bằng khóa này. */
    from: readonly unknown[];
    pick: (own: Stored<T> | undefined, others: readonly Stored<unknown>[]) => T | undefined;
  };
}

const PAGE_SIZE = 100;

export const homeRead = () => ({
  key: ['home'],
  load: async (signal: AbortSignal) => (await meHome({ signal })).data,
});

export const cropGroupsRead = () => ({
  key: ['catalog', 'crop-groups'],
  load: async (signal: AbortSignal) => (await catalogListCropGroups({ signal })).data.items,
});

export const materialsRead = () => ({
  key: ['catalog', 'materials', 'visible'],
  load: async (signal: AbortSignal) => (await catalogListMaterials({ signal })).data.items,
});

/** Phần kế hoạch quyết định loại máy chọn được: lĩnh vực (cây trồng / vật nuôi) và nhóm cây. */
export type MachineScope = Pick<PlanSummary, 'kind' | 'cropGroup'>;

/**
 * Loại máy chọn được cho kế hoạch: kế hoạch vật nuôi chỉ máy lĩnh vực Chăn nuôi; kế hoạch cây trồng chỉ máy Trồng trọt
 * áp dụng cho nhóm cây của kế hoạch.
 */
export const machineTypesRead = (scope: MachineScope | undefined) => {
  const livestock = scope?.kind === 'livestock';
  const cropGroup = scope?.cropGroup;
  return {
    key: ['catalog', 'machine-types', livestock ? 'livestock' : 'crop', cropGroup],
    load: async (signal: AbortSignal) =>
      (
        await catalogListMachineTypes(
          livestock
            ? { domain: 'livestock' }
            : { domain: 'crop', ...(cropGroup ? { cropGroup } : {}) },
          { signal },
        )
      ).data.items,
  };
};

/** Kế hoạch lưu mã nhóm cây lúc lưu; mã rỗng thì chưa hỏi loại máy. */
export const hasMachineTypes = (scope: MachineScope | undefined): boolean =>
  scope !== undefined && (scope.kind === 'livestock' || Boolean(scope.cropGroup));

export const diarySeasonsRead = (year: number | null): Read<DiarySeasonList> => ({
  key: ['diary', 'seasons', year],
  load: async (signal) =>
    (await diarySeasons(year === null ? undefined : { year }, { signal })).data,
  // Bấm đúng năm đang mở: dùng bản năm mặc định đã tải trước.
  derive: {
    from: ['diary', 'seasons', null],
    pick: (own, lists) => {
      const current = (lists as readonly Stored<DiarySeasonList>[])[0];
      if (current?.data.year !== year) return own?.data;
      return own && own.savedAt >= current.savedAt ? own.data : current.data;
    },
  },
});

export const diaryPlansRead = (seasonId: string) => ({
  key: ['diary', 'plans', seasonId],
  load: async (signal: AbortSignal) => (await diaryPlans({ seasonId }, { signal })).data.items,
});

export const diaryStepsRead = (planId: string) => ({
  key: ['diary', 'steps', planId],
  load: async (signal: AbortSignal) => (await diarySteps(planId, { signal })).data,
});

export const diaryStepRead = (id: string): Read<DiaryStepDetail> => ({
  key: ['diary', 'step', id],
  load: async (signal) => (await diaryStep(id, { signal })).data,
  derive: {
    from: ['diary', 'steps'],
    pick: (own, lists) => stepDetailFrom(own, lists as readonly Stored<DiaryStepList>[], id),
  },
});

export const harvestPlansRead = () => ({
  key: ['harvest', 'plans'],
  load: async (signal: AbortSignal) => (await harvestPlans({ signal })).data.items,
});

export const harvestRead = (planId: string) => ({
  key: ['harvest', 'plan', planId],
  load: async (signal: AbortSignal) => (await harvestOverview(planId, { signal })).data,
});

/** Tham số danh sách: 100 dòng đầu, chỉ gửi ô tìm kiếm và tab khi có. */
const listParams = <Tab>(q: string, tab: Tab | null) => ({
  pageSize: PAGE_SIZE,
  ...(q.trim() ? { q: q.trim() } : {}),
  ...(tab ? { tab } : {}),
});

const contractsKey = (q: string, tab: ContractTab | null) => ['sales', 'contracts', q, tab];

export const contractsRead = (q: string, tab: ContractTab | null): Read<ContractList> => ({
  key: contractsKey(q, tab),
  load: async (signal) => (await contractList(listParams(q, tab), { signal })).data,
  derive: {
    from: contractsKey('', null),
    pick: (own, lists) => {
      const all = (lists as readonly Stored<ContractList>[])[0];
      if (!all || (own && own.savedAt >= all.savedAt)) return own?.data;
      return filterContracts(all.data, q, tab);
    },
  },
});

const collectionsKey = (q: string, tab: CollectionStatus | null) => [
  'sales',
  'collections',
  q,
  tab,
];

export const collectionsRead = (q: string, tab: CollectionStatus | null): Read<CollectionList> => ({
  key: collectionsKey(q, tab),
  load: async (signal) => (await collectionList(listParams(q, tab), { signal })).data,
  derive: {
    from: collectionsKey('', null),
    pick: (own, lists) => {
      const all = (lists as readonly Stored<CollectionList>[])[0];
      if (!all || (own && own.savedAt >= all.savedAt)) return own?.data;
      return filterCollections(all.data, q, tab);
    },
  },
});

export const collectionRead = (id: string): Read<CollectionTicket> => ({
  key: ['sales', 'collection', id],
  load: async (signal) => (await collectionGet(id, { signal })).data,
  derive: {
    from: ['sales', 'collections'],
    pick: (own, lists) => ticketFrom(own, lists as readonly Stored<CollectionList>[], id),
  },
});

export const collectionOptionsRead = () => ({
  key: ['sales', 'collection-options'],
  load: async (signal: AbortSignal) => (await collectionOptions({ signal })).data,
});

export const weighBatchRead = (id: string) => ({
  key: ['sales', 'weigh', id],
  load: async (signal: AbortSignal) => (await weighGet(id, { signal })).data,
});

export const stockRead = () => ({
  key: ['inventory', 'overview'],
  load: async (signal: AbortSignal) => (await inventoryOverview({ signal })).data,
});

export const suppliersRead = () => ({
  key: ['inventory', 'suppliers'],
  load: async (signal: AbortSignal) => (await inventorySuppliers(undefined, { signal })).data.items,
});

/** Kế hoạch và các bước để chọn ở phiếu xuất. */
export const planOptionsRead = (includeClosed: boolean) => ({
  key: ['inventory', 'plan-options', includeClosed],
  load: async (signal: AbortSignal) =>
    (await inventoryPlanOptions(includeClosed ? { includeClosed } : undefined, { signal })).data
      .items,
});

/** Người nhận, người mua ở phiếu xuất. */
export const staffOptionsRead = () => ({
  key: ['inventory', 'staff-options'],
  load: async (signal: AbortSignal) => (await inventoryStaffOptions({ signal })).data.items,
});

export const receiptsRead = (q: string, source: ReceiptTab | null) => ({
  key: ['inventory', 'receipts', q, source],
  load: async (signal: AbortSignal) =>
    (await receiptList({ ...listParams(q, null), ...(source ? { source } : {}) }, { signal })).data,
});

export const issuesRead = (q: string, purpose: IssuePurpose | null) => ({
  key: ['inventory', 'issues', q, purpose],
  load: async (signal: AbortSignal) =>
    (await issueList({ ...listParams(q, null), ...(purpose ? { purpose } : {}) }, { signal })).data,
});
