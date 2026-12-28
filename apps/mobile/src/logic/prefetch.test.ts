import { describe, expect, it } from 'vitest';
import { ApiClientError, type CollectionTicket, type PlanSummary } from '@htx/api-client';
import {
  draftBatchIds,
  PREFETCH_CONCURRENCY,
  PREFETCH_MAX_FAILURES,
  PREFETCH_MAX_BATCHES,
  PREFETCH_MAX_PLANS,
  plansToPrefetch,
  prefetchDue,
  runPrefetch,
  waitAfter,
} from './prefetch';
import {
  collectionOptionsRead,
  collectionRead,
  collectionsRead,
  contractsRead,
  cropGroupsRead,
  diaryPlansRead,
  diarySeasonsRead,
  diaryStepRead,
  diaryStepsRead,
  harvestPlansRead,
  harvestRead,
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

const plan = (id: string, over: Partial<PlanSummary> = {}) =>
  ({ id, kind: 'crop', cropGroup: 'rice', status: 'running', ...over }) as PlanSummary;

const home = (levels: { diary?: string; sales?: string; inventory?: string }) => ({
  modules: (['diary', 'sales', 'inventory'] as const).map((module) => ({
    module,
    enabled: true,
    level: levels[module] ?? 'none',
  })),
});

/** Máy chủ giả: trả dữ liệu theo khóa, ghi lại thứ tự khóa đã đọc và số request cùng lúc cao nhất. */
function server(data: Record<string, unknown>, fail: Record<string, unknown> = {}) {
  const keys: string[] = [];
  let running = 0;
  let peak = 0;
  const get = async <T>(read: Read<T>): Promise<T> => {
    const k = JSON.stringify(read.key);
    keys.push(k);
    peak = Math.max(peak, ++running);
    await Promise.resolve();
    running--;
    if (k in fail) throw fail[k];
    return (data[k] ?? []) as T;
  };
  return { get, keys, peak: () => peak };
}
const k = (read: { key: readonly unknown[] }) => JSON.stringify(read.key);

const full = {
  [k(homeRead())]: home({ diary: 'edit', sales: 'edit', inventory: 'edit' }),
  [k(diarySeasonsRead(null))]: { items: [{ season: { seasonId: 'v1' } }] },
  [k(diaryPlansRead('v1'))]: [
    plan('p1'),
    plan('p2'),
    plan('p3', { kind: 'livestock', cropGroup: '' }),
  ],
  [k(harvestPlansRead())]: [plan('p1')],
  [k(collectionsRead('', null))]: { items: [{ id: 't1', batchId: 'b1', batchStatus: 'draft' }] },
};

describe('runPrefetch', () => {
  it('đủ quyền: tải mọi bản mà màn trên bốn đường đi cần, mỗi bản một lần', async () => {
    const s = server(full);
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('done');
    expect(new Set(s.keys)).toEqual(
      new Set(
        [
          homeRead(),
          cropGroupsRead(),
          materialsRead(),
          diarySeasonsRead(null),
          diaryPlansRead('v1'),
          machineTypesRead(plan('p1')),
          machineTypesRead({ kind: 'livestock', cropGroup: '' }),
          diaryStepsRead('p1'),
          diaryStepsRead('p2'),
          diaryStepsRead('p3'),
          harvestPlansRead(),
          harvestRead('p1'),
          contractsRead('', null),
          collectionOptionsRead(),
          collectionsRead('', null),
          weighBatchRead('b1'),
          stockRead(),
          suppliersRead(),
          receiptsRead('', null),
          issuesRead('', null),
          planOptionsRead(false),
          staffOptionsRead(),
        ].map(k),
      ),
    );
    expect(s.keys).toHaveLength(new Set(s.keys).size);
    expect(s.peak()).toBeLessThanOrEqual(PREFETCH_CONCURRENCY);
  });

  it('chi tiết bước, chi tiết phiếu dựng từ danh sách đã tải trước', () => {
    expect(diaryStepRead('s1').derive?.from).toEqual(diaryStepsRead('p1').key.slice(0, 2));
    expect(collectionRead('t1').derive?.from).toEqual(collectionsRead('', null).key.slice(0, 2));
  });

  it('chỉ tải module có quyền', async () => {
    const s = server({ ...full, [k(homeRead())]: home({ sales: 'view' }) });
    await runPrefetch({ get: s.get, keepGoing: () => true });
    expect(s.keys.some((x) => x.includes('diary') || x.includes('harvest'))).toBe(false);
    expect(s.keys).toContain(k(collectionsRead('', null)));
  });

  it('chỉ có quyền kho: tải tồn kho, danh mục vật tư, phiếu, nhà cung cấp', async () => {
    const s = server({ ...full, [k(homeRead())]: home({ inventory: 'edit' }) });
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('done');
    expect(new Set(s.keys)).toEqual(
      new Set(
        [
          homeRead(),
          materialsRead(),
          stockRead(),
          suppliersRead(),
          receiptsRead('', null),
          issuesRead('', null),
          planOptionsRead(false),
          staffOptionsRead(),
        ].map(k),
      ),
    );
  });

  it('mất mạng giữa chừng: dừng, báo chưa xong', async () => {
    const s = server(full, {
      [k(diarySeasonsRead(null))]: new TypeError('Network request failed'),
    });
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('stopped');
    expect(s.keys.at(-1)).toBe(k(diarySeasonsRead(null)));
  });

  it('một mục bị từ chối (404): bỏ qua mục đó, tải tiếp', async () => {
    const s = server(full, {
      [k(diaryStepsRead('p1'))]: new ApiClientError(404, 'NOT_FOUND', 'x'),
    });
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('done');
    expect(s.keys).toContain(k(weighBatchRead('b1')));
  });

  it('một mục máy chủ lỗi (500): vẫn tải các mục còn lại, báo tải thiếu', async () => {
    const s = server(full, { [k(diaryStepsRead('p1'))]: new ApiClientError(500, 'X', 'x') });
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('partial');
    expect(s.keys).toContain(k(harvestRead('p1')));
    expect(s.keys).toContain(k(weighBatchRead('b1')));
  });

  it('máy chủ lỗi liên tiếp hoặc quá tải (429): dừng lượt', async () => {
    const down = Object.fromEntries(
      ['p1', 'p2', 'p3'].map((p) => [k(diaryStepsRead(p)), new ApiClientError(503, 'X', 'x')]),
    );
    expect(Object.keys(down)).toHaveLength(PREFETCH_MAX_FAILURES);
    const s = server(full, down);
    await expect(runPrefetch({ get: s.get, keepGoing: () => true })).resolves.toBe('partial');
    expect(s.keys).not.toContain(k(harvestPlansRead()));
    const busy = server(full, { [k(materialsRead())]: new ApiClientError(429, 'X', 'x') });
    await expect(runPrefetch({ get: busy.get, keepGoing: () => true })).resolves.toBe('partial');
    expect(busy.keys).not.toContain(k(diarySeasonsRead(null)));
  });

  it('đổi tài khoản, HTX hoặc app xuống nền: không gửi thêm request', async () => {
    const s = server(full);
    const done = await runPrefetch({ get: s.get, keepGoing: () => s.keys.length < 1 });
    expect(done).toBe('stopped');
    expect(s.keys).toEqual([k(homeRead())]);
  });
});

describe('giới hạn và lịch tải', () => {
  it('kế hoạch: chưa chốt trước, không quá giới hạn', () => {
    const many = Array.from({ length: PREFETCH_MAX_PLANS }, (_, i) =>
      plan(`c${i}`, { status: 'closed' }),
    );
    const picked = plansToPrefetch([...many, plan('open')]);
    expect(picked).toHaveLength(PREFETCH_MAX_PLANS);
    expect(picked[0]?.id).toBe('open');
  });

  it('lô cân: chỉ lô Nháp, không trùng, không quá giới hạn', () => {
    const t = (batchId: string, batchStatus: string) =>
      ({ batchId, batchStatus }) as unknown as CollectionTicket;
    expect(draftBatchIds([t('b1', 'draft'), t('b1', 'draft'), t('b2', 'passed')])).toEqual(['b1']);
    const many = Array.from({ length: PREFETCH_MAX_BATCHES + 5 }, (_, i) => t(`b${i}`, 'draft'));
    expect(draftBatchIds(many)).toHaveLength(PREFETCH_MAX_BATCHES);
  });

  it('đến hạn khi chưa tải, đổi người hoặc HTX, hoặc đã tới giờ', () => {
    const next = { owner: 'u1|h1', at: 1000 };
    expect(prefetchDue(null, 'u1|h1', 0)).toBe(true);
    expect(prefetchDue(next, 'u1|h1', 999)).toBe(false);
    expect(prefetchDue(next, 'u1|h1', 1000)).toBe(true);
    expect(prefetchDue(next, 'u1|h2', 0)).toBe(true);
    expect(waitAfter('stopped')).toBe(0);
    expect(waitAfter('partial')).toBeLessThan(waitAfter('done'));
  });
});
