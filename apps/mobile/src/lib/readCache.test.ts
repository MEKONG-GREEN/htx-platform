import { DatabaseSync, type SQLInputValue } from 'node:sqlite';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Read } from '@/logic/reads';

/** SQLite thật trong bộ nhớ thay expo-sqlite; giữ nguyên qua "khởi động lại app" (nạp lại module). */
const device = vi.hoisted(() => ({
  db: null as unknown,
  user: 'u1',
  htx: 'h1',
  generation: 0,
}));

vi.mock('expo-sqlite', () => ({
  openDatabaseAsync: () => {
    const d = device.db as DatabaseSync;
    return Promise.resolve({
      execAsync: (sql: string) => Promise.resolve(d.exec(sql)),
      runAsync: (sql: string, ...p: SQLInputValue[]) => Promise.resolve(d.prepare(sql).run(...p)),
      getFirstAsync: (sql: string, ...p: SQLInputValue[]) =>
        Promise.resolve(d.prepare(sql).get(...p) ?? null),
      getAllAsync: (sql: string, ...p: SQLInputValue[]) =>
        Promise.resolve(d.prepare(sql).all(...p)),
      runSync: (sql: string, ...p: SQLInputValue[]) => d.prepare(sql).run(...p),
      getAllSync: (sql: string, ...p: SQLInputValue[]) => d.prepare(sql).all(...p),
      withTransactionSync: (task: () => void) => task(),
    });
  },
}));
vi.mock('./session', () => ({
  getUserId: () => device.user,
  getHtxId: () => device.htx,
  sessionGeneration: () => device.generation,
}));

const plan = { id: 'p1', kind: 'crop', cropGroup: 'rice', status: 'running' };
const ticket = {
  id: 't1',
  code: 'CT-TG-2026-0001',
  staffName: 'Lê Thị Hoa',
  status: 'waiting_weigh',
  batchId: 'b1',
  batchStatus: 'draft',
};
const responses: Record<string, unknown> = {
  '/v1/me/home': {
    htxName: 'HTX A',
    role: 'manager',
    modules: [
      { module: 'diary', enabled: true, level: 'edit' },
      { module: 'sales', enabled: true, level: 'edit' },
      { module: 'inventory', enabled: true, level: 'edit' },
    ],
  },
  '/v1/catalog/crop-groups': { items: [{ code: 'rice' }] },
  '/v1/catalog/materials': { items: [{ id: 'm1' }] },
  '/v1/catalog/machine-types': { items: [{ id: 'k1' }] },
  '/v1/diary/seasons': { year: 2026, years: [2026], items: [{ season: { seasonId: 'v1' } }] },
  '/v1/diary/plans': { items: [plan] },
  '/v1/diary/plans/p1/steps': { plan, steps: [{ id: 's1', updatedAt: 'T' }] },
  '/v1/harvests/plans': { items: [plan] },
  '/v1/harvests/plans/p1': { plan, items: [] },
  '/v1/sales/contracts': { items: [], counts: {} },
  '/v1/sales/collection-options': { members: [{ staffId: 'n1' }], strawReady: true },
  '/v1/sales/collections': { items: [ticket], counts: { all: 1 } },
  '/v1/inventory': { warehouseName: 'Kho A', items: [] },
  '/v1/inventory/suppliers': { items: [{ id: 'n1' }] },
  '/v1/inventory/receipts': { items: [] },
  '/v1/inventory/issues': { items: [] },
  '/v1/sales/weigh-batches/b1': { id: 'b1', status: 'draft', samples: [] },
};

const online = () =>
  vi.stubGlobal('fetch', (url: string) => {
    const body = responses[new URL(url).pathname];
    return Promise.resolve(
      new Response(JSON.stringify(body ?? { code: 'NOT_FOUND', message: 'x' }), {
        status: body ? 200 : 404,
        headers: { 'Content-Type': 'application/json' },
      }),
    );
  });
const offline = () =>
  vi.stubGlobal('fetch', () => Promise.reject(new TypeError('Network request failed')));

/** Nạp lại module như khi tắt hẳn rồi mở lại app: chỉ còn dữ liệu trong SQLite. */
async function startApp() {
  vi.resetModules();
  const client = await import('@htx/api-client');
  client.configureApiClient({ baseUrl: 'http://api.test' });
  const cache = await import('./readCache');
  const reads = await import('@/logic/reads');
  const { runPrefetch } = await import('@/logic/prefetch');
  const open = <T>(read: Read<T>) => cache.offlineQuery(read).queryFn();
  return { cache, reads, runPrefetch, open };
}

beforeEach(() => {
  device.db = new DatabaseSync(':memory:');
  Object.assign(device, { user: 'u1', htx: 'h1', generation: 0 });
});

async function prefetched() {
  online();
  const app = await startApp();
  const done = await app.runPrefetch({ get: app.cache.download, keepGoing: () => true });
  expect(done).toBe('done');
  offline();
}

describe('mở lại app khi mất mạng sau khi đứng ở trang chủ chờ tải xong', () => {
  it('trang chủ và mọi màn trên bốn đường đi đều có dữ liệu', async () => {
    await prefetched();
    const { reads: r, open } = await startApp();
    await expect(open(r.homeRead())).resolves.toEqual(responses['/v1/me/home']);
    // Nhật ký: NKNam > NKCay > NKVu > NKChiTiet, form nhập vật tư, máy.
    await expect(open(r.diarySeasonsRead(null))).resolves.toMatchObject({ year: 2026 });
    await expect(open(r.diarySeasonsRead(2026))).resolves.toMatchObject({ year: 2026 });
    await expect(open(r.diaryPlansRead('v1'))).resolves.toHaveLength(1);
    await expect(open(r.cropGroupsRead())).resolves.toHaveLength(1);
    await expect(open(r.diaryStepsRead('p1'))).resolves.toMatchObject({ plan: { id: 'p1' } });
    await expect(open(r.diaryStepRead('s1'))).resolves.toMatchObject({
      plan: { id: 'p1' },
      step: { id: 's1' },
      photos: [],
    });
    await expect(open(r.materialsRead())).resolves.toEqual([{ id: 'm1' }]);
    await expect(open(r.machineTypesRead({ kind: 'crop', cropGroup: 'rice' }))).resolves.toEqual([
      { id: 'k1' },
    ]);
    // Sản lượng: DSSanLuong > KhaiBaoSanLuong.
    await expect(open(r.harvestPlansRead())).resolves.toHaveLength(1);
    await expect(open(r.harvestRead('p1'))).resolves.toMatchObject({ plan: { id: 'p1' } });
    // Thu gom: DSSanPham > DSThuGom > ThuGom, PhieuThuGom, CanMau.
    await expect(open(r.contractsRead('', null))).resolves.toMatchObject({ items: [] });
    await expect(open(r.collectionsRead('', null))).resolves.toMatchObject({ counts: { all: 1 } });
    await expect(open(r.collectionOptionsRead())).resolves.toMatchObject({ strawReady: true });
    await expect(open(r.collectionRead('t1'))).resolves.toMatchObject({ id: 't1' });
    await expect(open(r.weighBatchRead('b1'))).resolves.toMatchObject({ id: 'b1' });
    // Kho: TonVatTu > DSPhieuNhap, DSPhieuXuat, PhieuNhap.
    await expect(open(r.stockRead())).resolves.toMatchObject({ warehouseName: 'Kho A' });
    await expect(open(r.suppliersRead())).resolves.toEqual([{ id: 'n1' }]);
    await expect(open(r.receiptsRead('', null))).resolves.toMatchObject({ items: [] });
    await expect(open(r.issuesRead('', null))).resolves.toMatchObject({ items: [] });
  });

  it('tải trước hỏng giữa chừng không làm mất bản mới của lần đọc trên màn', async () => {
    online();
    const app = await startApp();
    const update = vi.fn();
    app.cache.setScreenData({ has: () => false, update });
    let answer = (_: string) => undefined as void;
    const read = {
      key: ['x'],
      load: () => new Promise<string>((resolve) => (answer = resolve)),
    };
    const opened = app.cache.cached(read.key, read.load);
    await expect(
      app.cache.download({ key: ['x'], load: () => Promise.reject(new TypeError('mất mạng')) }),
    ).rejects.toBeInstanceOf(TypeError);
    answer('mới');
    await expect(opened).resolves.toBe('mới');
    await expect(
      app.cache.cached(read.key, () => Promise.reject(new TypeError('mất mạng'))),
    ).resolves.toBe('mới');
    // Tải trước xong thì đưa bản mới lên màn đang mở.
    await app.cache.download({ key: ['x'], load: () => Promise.resolve('mới hơn') });
    expect(update).toHaveBeenCalledWith(['x'], 'mới hơn');
  });

  it('tab và ô tìm kiếm chưa từng dùng lọc trên danh sách đã lưu', async () => {
    await prefetched();
    const { reads: r, open } = await startApp();
    expect((await open(r.collectionsRead('hoa', 'waiting_weigh'))).items).toHaveLength(1);
    expect((await open(r.collectionsRead('', 'done'))).items).toHaveLength(0);
  });

  it('tài khoản khác, HTX khác trên cùng máy không đọc được bản lưu', async () => {
    await prefetched();
    device.user = 'u2';
    let app = await startApp();
    await expect(app.open(app.reads.homeRead())).rejects.toMatchObject({
      name: 'NoOfflineCopyError',
    });
    await expect(app.open(app.reads.diaryStepRead('s1'))).rejects.toMatchObject({
      name: 'NoOfflineCopyError',
    });
    Object.assign(device, { user: 'u1', htx: 'h2' });
    app = await startApp();
    await expect(app.open(app.reads.collectionRead('t1'))).rejects.toMatchObject({
      name: 'NoOfflineCopyError',
    });
  });

  it('Wi-Fi trả trang đăng nhập HTML: vẫn mở bản lưu và không ghi đè bản lưu', async () => {
    await prefetched();
    vi.stubGlobal('fetch', () =>
      Promise.resolve(
        new Response('<html></html>', { status: 200, headers: { 'Content-Type': 'text/html' } }),
      ),
    );
    let app = await startApp();
    await expect(app.open(app.reads.materialsRead())).resolves.toEqual([{ id: 'm1' }]);
    await expect(app.open(app.reads.homeRead())).resolves.toMatchObject({ htxName: 'HTX A' });
    offline();
    app = await startApp();
    await expect(app.open(app.reads.homeRead())).resolves.toMatchObject({ htxName: 'HTX A' });
  });

  it('máy không lưu được bản mới: giữ thao tác đã gửi để còn hiện khi mất mạng', async () => {
    online();
    const app = await startApp();
    await app.open(app.reads.homeRead());
    const d = device.db as DatabaseSync;
    d.exec(`INSERT INTO outbox (id, user_id, htx_id, method, path, body, status, sent_at, created_at)
      VALUES ('k1', 'u1', 'h1', 'POST', '/v1/harvests', '{"id":"x1","planId":"p1"}', 'sent',
        '2026-12-01T00:00:00.000Z', '2026-12-01')`);
    const left = () => d.prepare('SELECT id FROM outbox').all().length;
    d.exec("CREATE TRIGGER t BEFORE INSERT ON read_cache BEGIN SELECT RAISE(ABORT, 'full'); END");
    await expect(app.open(app.reads.harvestRead('p1'))).resolves.toMatchObject({ items: [] });
    expect(left()).toBe(1);
    d.exec('DROP TRIGGER t');
    await app.open(app.reads.harvestRead('p1'));
    expect(left()).toBe(0);
  });
});
