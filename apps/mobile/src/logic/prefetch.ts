import {
  ApiClientError,
  type CollectionTicket,
  type HomeInfo,
  type PlanSummary,
} from '@htx/api-client';
import { moduleAccess } from './home';
import { RequestTimeoutError } from './timeout';
import { isOffline, SessionChangedError } from './offlineRead';
import {
  collectionOptionsRead,
  collectionsRead,
  contractsRead,
  cropGroupsRead,
  diaryPlansRead,
  diarySeasonsRead,
  diaryStepsRead,
  harvestPlansRead,
  harvestRead,
  hasMachineTypes,
  homeRead,
  issuesRead,
  machineTypesRead,
  materialsRead,
  planOptionsRead,
  receiptsRead,
  staffOptionsRead,
  stockRead,
  suppliersRead,
  weighBatchRead,
  type Read,
} from './reads';

/** Tải xong một lượt thì chừng này sau mới tải lại (khi app đang mở). */
export const PREFETCH_EVERY_MS = 15 * 60_000;
/** Máy chủ lỗi hoặc quá tải ở một số mục: chờ lâu hơn nhịp kiểm tra rồi mới tải lại. */
export const PREFETCH_RETRY_MS = 5 * 60_000;
/** Lỗi máy chủ liên tiếp chừng này mục thì dừng lượt. */
export const PREFETCH_MAX_FAILURES = 3;
/** Nhịp kiểm tra đã đến lúc tải chưa; lượt trước dở vì mất mạng thì thử lại ở nhịp sau. */
export const PREFETCH_CHECK_MS = 30_000;
export const PREFETCH_MAX_PLANS = 30;
export const PREFETCH_MAX_BATCHES = 20;
export const PREFETCH_CONCURRENCY = 3;

export interface PrefetchDeps {
  /** Đọc từ máy chủ và lưu trên máy; ném lỗi khi không đọc được. */
  get: <T>(read: Read<T>) => Promise<T>;
  /** Còn được tải tiếp: app đang mở, vẫn là người dùng và HTX lúc bắt đầu. */
  keepGoing: () => boolean;
}

/** `done`: tải hết; `partial`: máy chủ lỗi ở một số mục; `stopped`: mất mạng, đổi phiên, app xuống nền. */
export type PrefetchResult = 'done' | 'partial' | 'stopped';

/** Dừng cả lượt. */
class PrefetchStopped extends Error {
  constructor(readonly result: PrefetchResult) {
    super(result);
  }
}

/** Lượt kế tiếp: cho người, HTX nào và sớm nhất lúc nào (ms). */
export interface PrefetchNext {
  owner: string;
  at: number;
}

export function prefetchDue(next: PrefetchNext | null, owner: string, now: number): boolean {
  return next === null || next.owner !== owner || now >= next.at;
}

/** Mất mạng thì thử lại ngay nhịp sau; máy chủ lỗi thì giãn ra. */
export const waitAfter = (result: PrefetchResult): number =>
  ({ done: PREFETCH_EVERY_MS, partial: PREFETCH_RETRY_MS, stopped: 0 })[result];

/** Kế hoạch tải trước: chưa chốt trước (đang còn ghi nhật ký), tối đa PREFETCH_MAX_PLANS. */
export function plansToPrefetch(plans: readonly PlanSummary[]): PlanSummary[] {
  const open = plans.filter((p) => p.status !== 'closed');
  const closed = plans.filter((p) => p.status === 'closed');
  return [...open, ...closed].slice(0, PREFETCH_MAX_PLANS);
}

/** Lô cân Nháp (còn cân tiếp được) của các phiếu thu gom, mỗi lô một lần, tối đa PREFETCH_MAX_BATCHES. */
export function draftBatchIds(tickets: readonly CollectionTicket[]): string[] {
  const ids = tickets.flatMap((t) => (t.batchId && t.batchStatus === 'draft' ? [t.batchId] : []));
  return [...new Set(ids)].slice(0, PREFETCH_MAX_BATCHES);
}

/** Mỗi phạm vi loại máy (lĩnh vực, nhóm cây) của các kế hoạch một lần. */
function machineReads(plans: readonly PlanSummary[]) {
  const reads = plans.filter(hasMachineTypes).map((p) => machineTypesRead(p));
  return [...new Map(reads.map((r) => [JSON.stringify(r.key), r])).values()];
}

/** Chạy lần lượt với tối đa PREFETCH_CONCURRENCY việc cùng lúc; một việc ném lỗi thì không nhận việc mới. */
async function inPool<T>(items: readonly T[], run: (item: T) => Promise<unknown>): Promise<void> {
  const queue = [...items];
  let stopped = false;
  const worker = async () => {
    for (let item = queue.shift(); item !== undefined && !stopped; item = queue.shift()) {
      try {
        await run(item);
      } catch (err) {
        stopped = true;
        throw err;
      }
    }
  };
  await Promise.all(Array.from({ length: PREFETCH_CONCURRENCY }, worker));
}

/**
 * Tải sẵn dữ liệu để vào được trang chủ và các form nhập khi mất mạng, kể cả màn chưa từng mở: trang chủ, danh mục, nhật
 * ký, sản lượng, thu gom, lô cân Nháp, kho vật tư (tồn, danh sách phiếu, form phiếu nhập và xuất). Chỉ tải module người dùng có quyền. Một mục lỗi thì bỏ qua, tải tiếp mục khác.
 */
export async function runPrefetch(deps: PrefetchDeps): Promise<PrefetchResult> {
  let failures = 0;
  let partial = false;
  const get = async <T>(read: Read<T>): Promise<T | undefined> => {
    if (!deps.keepGoing()) throw new PrefetchStopped('stopped');
    try {
      const data = await deps.get(read);
      failures = 0;
      return data;
    } catch (err) {
      const kind = failureKind(err);
      if (kind === 'stop') throw new PrefetchStopped('stopped');
      // 403, 404: mục này không có cho người dùng, không phải lỗi.
      if (kind === 'skip') return undefined;
      partial = true;
      if (kind === 'busy' || ++failures >= PREFETCH_MAX_FAILURES) {
        throw new PrefetchStopped('partial');
      }
      return undefined;
    }
  };
  try {
    const home = await get(homeRead());
    if (!home) return 'partial';
    const diary = canOpen(home, 'diary');
    const inventory = canOpen(home, 'inventory');
    // Danh mục vật tư dùng ở cả nhật ký và phiếu kho: tải một lần.
    if (diary || inventory) await get(materialsRead());
    if (diary) await prefetchDiary(get);
    if (canOpen(home, 'sales')) await prefetchSales(get);
    if (inventory) await prefetchInventory(get);
    return partial ? 'partial' : 'done';
  } catch (err) {
    if (err instanceof PrefetchStopped) return err.result;
    throw err;
  }
}

/** Mất mạng, hết phiên thì dừng; quá tải (429) thì dừng và giãn; máy chủ lỗi hay quá hạn thì tính là hỏng một mục. */
function failureKind(err: unknown): 'stop' | 'busy' | 'fail' | 'skip' {
  if (err instanceof RequestTimeoutError) return 'fail';
  if (err instanceof SessionChangedError || isOffline(err)) return 'stop';
  const status = err instanceof ApiClientError ? err.status : 0;
  if (status === 401) return 'stop';
  if (status === 429) return 'busy';
  return status >= 500 || status === 408 ? 'fail' : 'skip';
}

type Get = <T>(read: Read<T>) => Promise<T | undefined>;

const canOpen = (home: HomeInfo, module: 'diary' | 'sales' | 'inventory') =>
  moduleAccess(home, module) === 'ok';

async function prefetchDiary(get: Get): Promise<void> {
  await get(cropGroupsRead());
  const seasons = (await get(diarySeasonsRead(null)))?.items ?? [];
  const bySeason: PlanSummary[][] = [];
  await inPool(seasons, async (s) => {
    bySeason.push((await get(diaryPlansRead(s.season.seasonId))) ?? []);
  });
  const plans = plansToPrefetch(bySeason.flat());
  await inPool(machineReads(plans), get);
  await inPool(plans, (p) => get(diaryStepsRead(p.id)));
  const harvest = plansToPrefetch((await get(harvestPlansRead())) ?? []);
  await inPool(harvest, (p) => get(harvestRead(p.id)));
}

async function prefetchSales(get: Get): Promise<void> {
  await inPool([contractsRead('', null), collectionOptionsRead()] as Read<unknown>[], get);
  const list = await get(collectionsRead('', null));
  await inPool(draftBatchIds(list?.items ?? []), (id) => get(weighBatchRead(id)));
}

async function prefetchInventory(get: Get): Promise<void> {
  const reads = [
    stockRead(),
    suppliersRead(),
    receiptsRead('', null),
    issuesRead('', null),
    planOptionsRead(false),
    staffOptionsRead(),
  ];
  await inPool(reads as Read<unknown>[], get);
}
