import { beforeEach, describe, expect, it, vi } from 'vitest';
import { newDevice, sessionModule, sqliteModule, type Device } from '@/test/device';

const box = vi.hoisted(() => ({ device: null as unknown, files: new Set<string>() }));
const device = () => box.device as Device;

vi.mock('expo-sqlite', () => sqliteModule(() => box.device as Device));
vi.mock('./session', () => sessionModule(() => box.device as Device));
vi.mock('expo-crypto', () => ({ randomUUID: () => globalThis.crypto.randomUUID() }));
vi.mock('expo-image-picker', () => ({}));
vi.mock('expo-image-manipulator', () => ({}));
vi.mock('expo-file-system', () => {
  class File {
    uri: string;
    constructor(a: { uri: string } | string, b?: string) {
      this.uri = typeof a === 'string' ? a : `${a.uri}/${b ?? ''}`;
    }
    get exists() {
      return box.files.has(this.uri);
    }
    delete() {
      if (!box.files.delete(this.uri)) throw new Error('missing');
    }
    upload() {
      return Promise.resolve({ status: 200 });
    }
  }
  class Directory {
    uri: string;
    constructor(root: string, name: string) {
      this.uri = `${root}/${name}`;
    }
    create() {
      return undefined;
    }
  }
  return { File, Directory, Paths: { document: 'file:///app' } };
});

interface Sent {
  method: string;
  path: string;
  key: string | null;
  body: string;
}
type Reply = 'ok' | 'offline' | 'lost' | 'edited' | number;

/** Bước 1 của phiếu đã được người khác xác nhận trên máy chủ. */
const EDITED = {
  entity: 'collection_step',
  entityId: 't1',
  updatedAt: '2026-12-20T04:00:00Z',
  updatedByName: 'Cán bộ B',
  deleted: false,
  stepNo: 1,
};

let sent: Sent[];
/** Máy chủ giả: nhớ Idempotency-Key; 'lost' là đã lưu nhưng câu trả lời không về tới máy. */
let stored: Map<string, string>;
let reply: (s: Sent) => Reply;

/** Giữ mọi câu trả lời của máy chủ tới khi gọi hàm trả về. */
let gate: Promise<void>;
function hold(): () => void {
  let open = () => undefined as void;
  gate = new Promise((r) => {
    open = r;
  });
  return () => open();
}

const json = (status: number, body: unknown) =>
  new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });

function serve() {
  vi.stubGlobal('fetch', async (url: string, init: RequestInit = {}) => {
    const s: Sent = {
      method: init.method ?? 'GET',
      path: new URL(url).pathname,
      key: new Headers(init.headers).get('Idempotency-Key'),
      body: typeof init.body === 'string' ? init.body : '',
    };
    const r = reply(s);
    if (r === 'offline') return Promise.reject(new TypeError('Network request failed'));
    sent.push(s);
    await gate;
    if (r === 'edited')
      return json(409, { code: 'EDITED_BY_OTHER', message: 'x', details: EDITED });
    if (typeof r === 'number') return Promise.resolve(json(r, { code: 'CONFLICT', message: 'x' }));
    if (s.key) stored.set(s.key, s.path);
    if (r === 'lost') return Promise.reject(new TypeError('Network request failed'));
    return Promise.resolve(json(200, { uploadUrl: 'http://kho.test/put', path: s.path }));
  });
}

/** Nạp lại module như khi tắt hẳn rồi mở lại app. */
async function startApp() {
  vi.resetModules();
  const client = await import('@htx/api-client');
  client.configureApiClient({ baseUrl: 'http://api.test' });
  const outbox = await import('./outbox');
  const photos = await import('./photos');
  const { settleSent } = await import('./settle');
  return { ...outbox, ...photos, settleSent };
}

const URI = 'file:///app/nhat-ky-anh/a1.jpg';
const count = (table: string) =>
  device().db.prepare(`SELECT count(*) AS n FROM ${table}`).get()?.n as number;

const photoOp = (step = 's1', id = 'a1') => ({
  htxId: 'h1',
  method: 'POST' as const,
  path: `/v1/diary/steps/${step}/photos`,
  body: { id },
  photo: { id, owner: step, uri: `file:///app/nhat-ky-anh/${id}.jpg` },
});
const confirmOp = (step = 's1') => ({
  htxId: 'h1',
  method: 'POST' as const,
  path: '/v1/diary/confirmations',
  body: { doneOn: '2026-12-20', items: [{ stepId: step, materials: [], machines: [] }] },
});
const ticketOp = (id: string) => ({
  htxId: 'h1',
  method: 'POST' as const,
  path: '/v1/sales/collections',
  body: { id, planId: 'p1' },
});
const ticketStepOp = (id: string, no: number) => ({
  htxId: 'h1',
  method: 'POST' as const,
  path: `/v1/sales/collections/${id}/steps/${no}`,
  body: { doneOn: '2026-12-20' },
});
const harvestOp = (id: string) => ({
  htxId: 'h1',
  method: 'POST' as const,
  path: '/v1/harvests',
  body: { id, planId: 'p1' },
});

const T1 = '11111111-1111-4111-8111-111111111111';
const T2 = '22222222-2222-4222-8222-222222222222';

beforeEach(() => {
  box.device = newDevice();
  box.files = new Set([URI]);
  sent = [];
  stored = new Map();
  gate = Promise.resolve();
  reply = () => 'ok';
  serve();
});

describe('thao tác và ảnh ghi trong một giao dịch', () => {
  it('mất mạng: cả hai nằm trên máy, mở lại app vẫn còn', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await expect(app.submit(photoOp())).resolves.toEqual({ status: 'queued', reason: 'offline' });

    const reopened = await startApp();
    await expect(reopened.queuedFor('s1')).resolves.toEqual([
      { id: 'a1', uri: URI, lastError: null, declared: false },
    ]);
    await expect(reopened.localOps()).resolves.toMatchObject([{ status: 'pending' }]);
  });

  it('ghi ảnh hỏng thì thao tác cũng không được ghi', async () => {
    const app = await startApp();
    await app.pendingCount();
    device().db.exec(
      "CREATE TRIGGER t BEFORE INSERT ON photo_queue BEGIN SELECT RAISE(ABORT, 'full'); END",
    );
    await expect(app.submit(photoOp())).rejects.toThrow('full');
    expect(count('outbox')).toBe(0);
    expect(sent).toHaveLength(0);
  });

  it('máy chủ từ chối ngay: bỏ cả hai dòng nhưng giữ tệp để gửi lại từ form', async () => {
    reply = () => 409;
    const app = await startApp();
    await expect(app.submit(photoOp())).rejects.toMatchObject({ status: 409 });
    expect([count('outbox'), count('photo_queue'), box.files.has(URI)]).toEqual([0, 0, true]);
  });
});

describe('mất mạng lâu', () => {
  it('thử lại nhiều lần vẫn nằm trong hàng chờ, có mạng là tự gửi', async () => {
    const app = await startApp();
    // fetch của Expo báo mất mạng bằng Error thường, không phải TypeError.
    vi.stubGlobal('fetch', () => Promise.reject(new Error('fetch failed: ConnectException')));
    await expect(app.submit(confirmOp())).resolves.toEqual({ status: 'queued', reason: 'offline' });
    for (let i = 0; i < 25; i++) await app.flush();
    await expect(app.failedItems()).resolves.toEqual([]);

    serve();
    await expect(app.flush()).resolves.toEqual({ sent: 1, failed: 0 });
    expect(sent).toHaveLength(1);
  });
});

describe('đổi tài khoản trên cùng máy', () => {
  it('người sau không thấy, không gửi thao tác và ảnh của người trước', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(photoOp());

    Object.assign(device(), { user: 'u2', generation: 1 });
    reply = () => 'ok';
    await expect(app.queuedFor('s1')).resolves.toEqual([]);
    await expect(app.localOps()).resolves.toEqual([]);
    await expect(app.waitingOpCount()).resolves.toBe(0);
    await expect(app.waitingPhotoCount()).resolves.toBe(0);
    await app.flush();
    await app.uploadPending();
    expect(sent).toHaveLength(0);

    Object.assign(device(), { user: 'u1', generation: 2 });
    await app.flush();
    await expect(app.uploadPending()).resolves.toBe(1);
    expect(count('photo_queue')).toBe(0);
  });
});

describe('đổi tài khoản trong lúc đang tải ảnh', () => {
  const sampleOf = (owner: string) => ({
    ...photoOp('s1', 'a1'),
    path: '/v1/sales/weigh-batches/b1/samples',
    body: { id: 'a1', rollNo: 5, photo: { id: 'a1' } },
    photo: { id: 'a1', owner, uri: URI },
  });

  it('404 trả về cho người sau không làm mất ảnh của người trước', async () => {
    const app = await startApp();
    await app.submit(sampleOf(app.sampleOwner('b1')));
    reply = () => {
      Object.assign(device(), { user: 'u2', generation: 1 });
      return 404;
    };
    await app.uploadPending();
    expect([count('photo_queue'), box.files.has(URI)]).toEqual([1, true]);
  });

  it('không báo "đã tải lên" bằng phiên của người sau', async () => {
    const app = await startApp();
    await app.submit(photoOp());
    sent = [];
    reply = () => {
      Object.assign(device(), { user: 'u2', generation: 1 });
      return 'ok';
    };
    await expect(app.uploadPending()).resolves.toBe(0);
    expect(sent).toHaveLength(1);
    expect(count('photo_queue')).toBe(1);
  });
});

describe('phiếu nhập kèm ảnh hóa đơn', () => {
  const receipt = {
    htxId: 'h1',
    method: 'POST' as const,
    path: '/v1/inventory/receipts',
    body: { id: T1 },
  };
  const invoice = (id: string) => ({
    ...photoOp('s1', id),
    path: `/v1/inventory/receipts/${T1}/photos`,
    photo: { id, owner: `receipt:${T1}`, uri: `file:///app/nhat-ky-anh/${id}.jpg` },
  });
  const followUps = [invoice('a1'), invoice('a2')];

  it('ảnh nằm trên máy ngay khi bấm Lưu: tắt app lúc phiếu đang gửi vẫn còn đủ', async () => {
    const release = hold();
    const app = await startApp();
    const saving = app.submit(receipt, { followUps });
    await vi.waitFor(() => expect(sent).toHaveLength(1));
    expect([count('outbox'), count('photo_queue')]).toEqual([3, 2]);

    const reopened = await startApp();
    release();
    await reopened.flush();
    expect(sent.slice(-2).map((s) => s.path)).toEqual(followUps.map((f) => f.path));
    await saving;
  });

  it('phiếu gửi xong: ảnh gửi ở lượt flush kế', async () => {
    const app = await startApp();
    await expect(app.submit(receipt, { followUps })).resolves.toMatchObject({ status: 'sent' });
    await expect(app.flush()).resolves.toEqual({ sent: 2, failed: 0 });
  });

  it('phiếu bị từ chối ngay trên form: bỏ cả ảnh trong hàng đợi, giữ tệp để lưu lại', async () => {
    reply = () => 409;
    const app = await startApp();
    await expect(app.submit(receipt, { followUps })).rejects.toMatchObject({ status: 409 });
    expect([count('outbox'), count('photo_queue'), box.files.has(URI)]).toEqual([0, 0, true]);
  });
});

describe('gửi lại không tạo trùng', () => {
  it('mất mạng sau khi máy chủ đã lưu: gửi lại cùng Idempotency-Key', async () => {
    reply = () => 'lost';
    const app = await startApp();
    await expect(app.submit(harvestOp(T1))).resolves.toMatchObject({ status: 'queued' });
    reply = () => 'ok';
    const reopened = await startApp();
    await expect(reopened.flush()).resolves.toEqual({ sent: 1, failed: 0 });
    expect(sent).toHaveLength(2);
    expect(stored.size).toBe(1);
  });

  it('gọi flush hai lần cùng lúc chỉ gửi một lần', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(harvestOp(T1));
    reply = () => 'ok';
    await Promise.all([app.flush(), app.flush()]);
    expect(sent).toHaveLength(1);
  });

  it('flush chạy trong lúc submit đang gửi thì bỏ qua mục đó', async () => {
    const app = await startApp();
    const saving = app.submit(harvestOp(T1));
    await vi.waitFor(() => expect(count('outbox')).toBe(1));
    await app.flush();
    await expect(saving).resolves.toMatchObject({ status: 'sent' });
    expect(sent).toHaveLength(1);
  });
});

describe('giữ mục phụ thuộc', () => {
  it('phiếu tạo hỏng: bước của phiếu đó bị giữ, phiếu khác vẫn gửi', async () => {
    reply = () => 'offline';
    const app = await startApp();
    for (const op of [ticketOp(T1), ticketStepOp(T1, 1), ticketOp(T2), ticketStepOp(T2, 1)])
      await app.submit(op);
    reply = (s) => (s.body.includes(T1) ? 409 : 'ok');
    await expect(app.flush()).resolves.toEqual({ sent: 2, failed: 1 });
    expect(sent.some((s) => s.path.includes(`${T1}/steps`))).toBe(false);
    // Bị giữ thì không buộc thao tác khác phải xếp hàng.
    await expect(app.submit(harvestOp(T1.replace(/1/g, '3')))).resolves.toMatchObject({
      status: 'sent',
    });
    await expect(app.submit(ticketStepOp(T1, 2))).resolves.toEqual({
      status: 'queued',
      reason: 'held',
    });

    reply = () => 'ok';
    await app.retryFailed();
    await expect(app.flush()).resolves.toEqual({ sent: 3, failed: 0 });
    expect(sent.slice(-3).map((s) => s.path)).toEqual([
      '/v1/sales/collections',
      `/v1/sales/collections/${T1}/steps/1`,
      `/v1/sales/collections/${T1}/steps/2`,
    ]);
  });

  it('bước phiếu đã được người khác xác nhận: báo lỗi kèm ai ghi, bước sau của phiếu vẫn gửi', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(ticketStepOp(T1, 1));
    await app.submit(ticketStepOp(T1, 2));
    reply = (s) => (s.path.endsWith('/steps/1') ? 'edited' : 'ok');
    await expect(app.flush()).resolves.toEqual({ sent: 1, failed: 1 });

    await expect(app.reviewItems()).resolves.toMatchObject([
      { path: `/v1/sales/collections/${T1}/steps/1`, conflict: EDITED },
    ]);
    await expect(app.failedItems()).resolves.toEqual([]);
  });

  it('mục cần xem lại: "Gửi lại", "Bỏ" chung không đụng tới; còn nguyên sau khi mở lại app', async () => {
    reply = (s) => (s.path.endsWith('/steps/1') ? 'edited' : 409);
    let app = await startApp();
    await app.enqueue(ticketStepOp(T1, 1));
    await app.enqueue(harvestOp(T2));
    await app.flush();
    await expect(app.failedItems()).resolves.toMatchObject([{ path: '/v1/harvests' }]);
    await app.retryFailed();
    await app.flush();
    await app.discardFailed();
    expect(count('outbox')).toBe(1);

    app = await startApp();
    await expect(app.reviewItems()).resolves.toHaveLength(1);
    await expect(app.flush()).resolves.toEqual({ sent: 0, failed: 0 });
    expect(sent.filter((s) => s.path.endsWith('/steps/1'))).toHaveLength(1);
  });

  it('mục cần xem lại: người khác đăng nhập không thấy, không bỏ được', async () => {
    reply = () => 'edited';
    const app = await startApp();
    const id = await app.enqueue(ticketStepOp(T1, 1));
    await app.flush();
    device().user = 'u2';
    await expect(app.reviewItems()).resolves.toEqual([]);
    await expect(app.discardReview(id)).resolves.toEqual([]);
    expect(count('outbox')).toBe(1);
  });

  it('dùng bản máy chủ cho một cuộn cân: bỏ đúng mục đó cùng ảnh, mục khác còn nguyên', async () => {
    const sample = (photoId: string, uri: string) => ({
      ...photoOp('s1', photoId),
      path: '/v1/sales/weigh-batches/b1/samples',
      body: { id: photoId, rollNo: 5, photo: { id: photoId } },
      photo: { id: photoId, owner: 'b1', uri },
    });
    reply = () => 'edited';
    const app = await startApp();
    const first = await app.enqueue(sample('a1', URI));
    const second = await app.enqueue(sample('a2', 'file:///app/a2.jpg'));
    await app.flush();
    await expect(app.discardReview(first)).resolves.toEqual([URI]);
    await expect(app.reviewItems()).resolves.toMatchObject([{ id: second }]);
    expect(count('photo_queue')).toBe(1);
  });

  it('dùng bản máy chủ cho bước nhật ký: bỏ ảnh máy chủ chưa biết, giữ ảnh đã khai báo và ảnh bước khác', async () => {
    const app = await startApp();
    await app.submit(photoOp('t1', 'a1'));
    reply = (s) => (s.path.endsWith('/photos') ? 409 : 'edited');
    await app.enqueue(photoOp('t1', 'a2'));
    await app.enqueue(photoOp('s2', 'a3'));
    const id = await app.enqueue(confirmOp('t1'));
    await app.flush();
    await expect(app.discardReview(id)).resolves.toHaveLength(1);
    const left = device().db.prepare('SELECT id FROM photo_queue ORDER BY id').all();
    expect(left.map((r) => r.id)).toEqual(['a1', 'a3']);
  });

  const editOp = (replaces?: string) => ({
    htxId: 'h1',
    method: 'PUT' as const,
    path: '/v1/diary/steps/s1',
    body: { doneOn: '2026-12-20', materials: [], machines: [] },
    replaces,
  });

  it('sửa lại từ bản máy chủ: mục cũ ẩn khi bản sửa chờ gửi (kể cả tắt app), bỏ hẳn khi máy chủ nhận', async () => {
    let app = await startApp();
    await app.submit(photoOp());
    reply = () => 'edited';
    const id = await app.enqueue(editOp());
    await app.flush();
    reply = () => 'offline';
    await app.submit(editOp(id));
    await expect(app.reviewItems()).resolves.toEqual([]);
    expect(count(`outbox WHERE id = '${id}'`)).toBe(1);

    app = await startApp();
    await expect(app.reviewItems()).resolves.toEqual([]);
    reply = () => 'ok';
    await app.flush();
    expect(count(`outbox WHERE id = '${id}'`)).toBe(0);
    expect(count('photo_queue')).toBe(1);
  });

  it('bản sửa lại bị từ chối ngay trên form, hoặc bị bỏ: mục cũ hiện lại, không mất', async () => {
    reply = () => 'edited';
    const app = await startApp();
    const id = await app.enqueue(editOp());
    await app.flush();
    await expect(app.reviewCount()).resolves.toBe(1);
    await expect(app.submit(editOp(id))).rejects.toThrow();
    await expect(app.reviewItems()).resolves.toMatchObject([{ id }]);

    reply = () => 409;
    await app.enqueue(editOp(id));
    await app.flush();
    await expect(app.reviewItems()).resolves.toEqual([]);
    await app.discardFailed();
    await expect(app.reviewItems()).resolves.toMatchObject([{ id }]);
  });

  it('bản sửa lại cũng bị người khác ghi trước: chỉ còn mục mới, dùng bản máy chủ thì hết cả hai', async () => {
    reply = () => 'edited';
    const app = await startApp();
    const id = await app.enqueue(editOp());
    await app.flush();
    const again = await app.enqueue(editOp(id));
    await app.flush();
    await expect(app.reviewItems()).resolves.toMatchObject([{ id: again }]);
    await app.discardReview(again);
    expect(count('outbox')).toBe(0);
  });

  it('gửi lại, bỏ riêng một mục lỗi: mục khác còn nguyên', async () => {
    reply = () => 409;
    const app = await startApp();
    const a = await app.enqueue(ticketOp(T1));
    const b = await app.enqueue(ticketOp(T2));
    await app.flush();
    await app.discardFailed(a);
    await expect(app.failedItems()).resolves.toMatchObject([{ id: b }]);

    const c = await app.enqueue(ticketOp(T1));
    await app.flush();
    reply = () => 'ok';
    await app.retryFailed(c);
    await expect(app.flush()).resolves.toEqual({ sent: 1, failed: 0 });
    await expect(app.failedItems()).resolves.toMatchObject([{ id: b }]);
  });

  // Lỗi đã sửa: bản sửa cũ bị từ chối vẫn nằm trong "Gửi lại" sau khi bản sửa mới hơn của cùng bản ghi đã gửi được;
  // gửi lại thì bản cũ đè bản mới trên máy chủ.
  it('bản sửa mới hơn đã gửi được: bản sửa cũ đang lỗi của cùng bản ghi bị bỏ, không gửi lại đè lên', async () => {
    const edit = (id: string, note: string) => ({
      htxId: 'h1',
      method: 'PUT' as const,
      path: `/v1/tasks/${id}`,
      body: { id, note },
    });
    reply = () => 422;
    const app = await startApp();
    await app.enqueue(edit(T1, 'bản cũ'));
    const other = await app.enqueue(edit(T2, 'việc khác'));
    await app.flush();
    expect(await app.failedItems()).toHaveLength(2);

    reply = () => 'ok';
    await app.enqueue(edit(T1, 'bản mới'));
    await app.flush();
    await expect(app.failedItems()).resolves.toMatchObject([{ id: other }]);
    sent = [];
    await app.retryFailed();
    await app.flush();
    expect(sent.map((x) => x.path)).toEqual([`/v1/tasks/${T2}`]);
  });

  it('sửa mục bị từ chối: chỉ hiện bản sửa, gửi được thì hết cả hai', async () => {
    reply = () => 409;
    const app = await startApp();
    const id = await app.enqueue(ticketOp(T1));
    await app.flush();
    reply = () => 'offline';
    const again = await app.enqueue({ ...ticketOp(T1), replaces: id });
    await expect(app.failedItems()).resolves.toEqual([]);
    await expect(app.localOps()).resolves.toMatchObject([{ id: again }]);
    reply = () => 'ok';
    await app.flush();
    await expect(app.failedItems()).resolves.toEqual([]);
    await expect(app.localOps()).resolves.toMatchObject([{ id: again, status: 'sent' }]);
  });

  it('bản sửa cũng bị từ chối rồi bỏ: bỏ cả bản cũ, không hiện lại', async () => {
    reply = () => 409;
    const app = await startApp();
    const id = await app.enqueue(ticketOp(T1));
    await app.flush();
    const again = await app.enqueue({ ...ticketOp(T1), replaces: id });
    await app.flush();
    await expect(app.failedItems()).resolves.toMatchObject([{ id: again }]);
    await app.discardFailed(again);
    expect(count('outbox')).toBe(0);
  });

  it('app bản cũ xác nhận nhiều bước một lần: chỉ bỏ bước bị xung đột, bước còn lại gửi tiếp', async () => {
    reply = () => 'edited';
    const app = await startApp();
    const items = ['t1', 's2'].map((stepId) => ({ stepId, materials: [], machines: [] }));
    const id = await app.enqueue({ ...confirmOp(), body: { doneOn: '2026-12-20', items } });
    await app.flush();
    await app.discardReview(id);
    reply = () => 'ok';
    await expect(app.flush()).resolves.toEqual({ sent: 1, failed: 0 });
    const last = sent.at(-1);
    expect(last?.key).not.toBe(id);
    expect(JSON.parse(last?.body ?? '')).toMatchObject({
      doneOn: '2026-12-20',
      items: [{ stepId: 's2' }],
    });
  });

  it('bỏ đợt thu lỗi: kết thúc thu hoạch đang chờ nó không tự gửi, chuyển sang chờ người dùng chọn', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(harvestOp(T1));
    await app.submit({ ...harvestOp(T1), path: '/v1/harvests/plans/p1/finish', body: {} });
    reply = (s) => (s.path === '/v1/harvests' ? 409 : 'ok');
    await app.flush();
    await app.discardFailed();
    await app.flush();
    expect(sent.map((s) => s.path)).toEqual(['/v1/harvests']);
    await expect(app.failedItems()).resolves.toMatchObject([
      { path: '/v1/harvests/plans/p1/finish', lastError: expect.stringContaining('đã bị bỏ') },
    ]);
  });

  it('thao tác mới chờ mục trước đang gửi dở; mục đang gửi vẫn hiện "Chờ gửi"', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(photoOp());
    reply = () => 'ok';
    const release = hold();
    const flushed = app.flush();
    await vi.waitFor(() => expect(sent).toHaveLength(1));
    await expect(app.localOps()).resolves.toMatchObject([{ status: 'pending' }]);
    const confirmed = app.submit(confirmOp());
    await new Promise((r) => setTimeout(r, 20));
    expect(sent).toHaveLength(1);
    release();
    await flushed;
    await expect(confirmed).resolves.toMatchObject({ status: 'sent' });
    expect(sent.map((s) => s.path)).toEqual([
      '/v1/diary/steps/s1/photos',
      '/v1/diary/confirmations',
    ]);
  });

  it('cân lại cuộn: ảnh của lần cân cũ máy chủ đã bỏ thì không chờ mãi', async () => {
    const app = await startApp();
    await app.submit({
      ...photoOp('s1', 'a1'),
      path: '/v1/sales/weigh-batches/b1/samples',
      body: { id: 'a1', rollNo: 5, photo: { id: 'a1' } },
      photo: { id: 'a1', owner: app.sampleOwner('b1'), uri: URI },
    });
    reply = () => 404;
    await app.uploadPending();
    expect([count('photo_queue'), box.files.has(URI)]).toEqual([0, false]);
  });

  it('khai báo ảnh gửi trước xác nhận bước, tệp chỉ tải sau khi khai báo tới máy chủ', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(photoOp());
    await app.submit(confirmOp());
    reply = () => 'ok';
    await expect(app.uploadPending()).resolves.toBe(0);
    await app.flush();
    expect(sent.map((s) => s.path)).toEqual([
      '/v1/diary/steps/s1/photos',
      '/v1/diary/confirmations',
    ]);
    await expect(app.uploadPending()).resolves.toBe(1);
  });

  it('bỏ mục lỗi thì bỏ luôn dòng ảnh và trả tệp cần xóa', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(photoOp());
    reply = () => 409;
    await app.flush();
    await expect(app.waitingPhotoCount()).resolves.toBe(0);
    const uris = await app.discardFailed();
    expect(uris).toEqual([URI]);
    app.deletePhotoFiles(uris);
    expect([count('outbox'), count('photo_queue'), box.files.size]).toEqual([0, 0, 0]);
  });
});

describe('mục đã gửi còn hiện tới khi tải được bản mới', () => {
  it('bản đọc bắt đầu trước lúc gửi không làm mất; bản đọc sau thì bỏ', async () => {
    const app = await startApp();
    const before = '2000-01-01T00:00:00.000Z';
    await app.submit(harvestOp(T1));
    await expect(app.localOps()).resolves.toMatchObject([{ status: 'sent' }]);
    const key = ['harvest', 'plan', 'p1'];
    await app.settleSent(key, { items: [] }, before);
    await expect(app.localOps()).resolves.toHaveLength(1);
    await app.settleSent(key, { items: [] }, new Date(Date.now() + 1000).toISOString());
    await expect(app.localOps()).resolves.toHaveLength(0);
  });

  it('đọc bản chi tiết thì danh sách đã lưu cũng đổi theo trước khi bỏ mục', async () => {
    const { readCacheKey } = await import('@/logic/readCache');
    const app = await startApp();
    await app.submit(confirmOp());
    const listKey = readCacheKey('u1', 'h1', ['diary', 'steps', 'p1']);
    const list = {
      plan: { id: 'p1', doneCount: 0 },
      steps: [{ id: 's1', status: 'pending' }, { id: 's2' }],
    };
    device()
      .db.prepare('INSERT INTO read_cache VALUES (?, ?, ?)')
      .run(listKey, JSON.stringify(list), 'T');
    const later = new Date(Date.now() + 1000).toISOString();
    const detail = { plan: { id: 'p1', doneCount: 1 }, step: { id: 's1', status: 'confirmed' } };
    await app.settleSent(['diary', 'step', 's1'], detail, later);
    await expect(app.localOps()).resolves.toHaveLength(0);
    const row = device().db.prepare('SELECT body FROM read_cache WHERE key = ?').get(listKey);
    expect(JSON.parse(String(row?.body))).toMatchObject({
      plan: { doneCount: 1 },
      steps: [{ status: 'confirmed' }, { id: 's2' }],
    });
  });

  it('đếm ở trang chủ: ảnh không tính thêm một thao tác, mục đã gửi không tính', async () => {
    const app = await startApp();
    await app.submit(harvestOp(T1));
    reply = () => 'offline';
    await app.submit(photoOp());
    await app.submit(confirmOp());
    await expect(app.waitingOpCount()).resolves.toBe(1);
    await expect(app.waitingPhotoCount()).resolves.toBe(1);
  });
});

describe('saveOnly và submitOnline', () => {
  it('saveOnly chỉ lưu, không gọi mạng', async () => {
    const app = await startApp();
    await expect(app.submit(confirmOp(), { saveOnly: true })).resolves.toMatchObject({
      status: 'queued',
    });
    expect(sent).toHaveLength(0);
    expect(count('outbox')).toBe(1);
  });

  it('hai lần lưu liền nhau khi mất mạng: lần sau không thử mạng lại', async () => {
    let tries = 0;
    reply = () => {
      tries++;
      return 'offline';
    };
    const app = await startApp();
    const both = await Promise.all([app.submit(harvestOp(T1)), app.submit(harvestOp(T2))]);
    expect(both.map((r) => r.status)).toEqual(['queued', 'queued']);
    expect(tries).toBe(1);
  });

  it('lập phiếu cân khi mất mạng: báo lỗi, không xếp hàng; bấm lại dùng cùng key', async () => {
    const batch = { ...ticketOp(T1), path: '/v1/sales/weigh-batches' };
    const app = await startApp();
    reply = () => 'lost';
    await expect(app.submitOnline(batch, 'k1')).rejects.toBeInstanceOf(app.NeedsNetworkError);
    expect(count('outbox')).toBe(0);
    reply = () => 'ok';
    await app.submitOnline(batch, 'k1');
    expect(stored.size).toBe(1);
  });

  it('lập phiếu cân khi hàng đợi chưa gửi hết: báo cần mạng', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(ticketStepOp(T1, 4));
    await expect(
      app.submitOnline({ ...ticketOp(T1), path: '/v1/sales/weigh-batches' }, 'k1'),
    ).rejects.toBeInstanceOf(app.NeedsNetworkError);
  });
});

describe('nâng cấp từ bản app trước', () => {
  it('ảnh cân mẫu cũ có thao tác chưa gửi được thì giữ lại, không coi là máy chủ đã bỏ', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit({
      ...photoOp(),
      path: '/v1/sales/weigh-batches/b1/samples',
      body: { id: 'a1', rollNo: 5, photo: { id: 'a1' } },
      photo: { id: 'a1', owner: app.sampleOwner('b1'), uri: URI },
    });
    device().db.exec('UPDATE photo_queue SET op_id = NULL');
    reply = () => 404;
    const upgraded = await startApp();
    await upgraded.uploadPending();
    expect([count('photo_queue'), box.files.has(URI), sent.length]).toEqual([1, true, 0]);
  });

  it('bảng cũ được thêm cột, mục và ảnh đang chờ vẫn gửi được', async () => {
    device().db.exec(`
      CREATE TABLE outbox (id TEXT PRIMARY KEY NOT NULL, htx_id TEXT NOT NULL, method TEXT NOT NULL,
        path TEXT NOT NULL, body TEXT NOT NULL, status TEXT NOT NULL DEFAULT 'pending',
        attempts INTEGER NOT NULL DEFAULT 0, last_error TEXT, created_at TEXT NOT NULL);
      CREATE TABLE photo_queue (id TEXT PRIMARY KEY NOT NULL, htx_id TEXT NOT NULL,
        step_id TEXT NOT NULL, uri TEXT NOT NULL, created_at TEXT NOT NULL);
      INSERT INTO outbox (id, htx_id, method, path, body, created_at)
        VALUES ('k0', 'h1', 'POST', '/v1/diary/steps/s1/photos', '{"id":"a1"}', '2026-12-01');
      INSERT INTO photo_queue VALUES ('a1', 'h1', 's1', '${URI}', '2026-12-01');
    `);
    const app = await startApp();
    await expect(app.queuedFor('s1')).resolves.toHaveLength(1);
    await expect(app.flush()).resolves.toEqual({ sent: 1, failed: 0 });
    await expect(app.uploadPending()).resolves.toBe(1);
  });

  it('ảnh cũ chưa ghi của ai: gắn cho người tạo thao tác, hoặc người đang đăng nhập khi thao tác đã gửi xong', async () => {
    reply = () => 'offline';
    const app = await startApp();
    await app.submit(photoOp('s1', 'a1'));
    await app.submit(photoOp('s2', 'a2'));
    device().db.exec(
      "DELETE FROM outbox WHERE body LIKE '%a2%'; UPDATE photo_queue SET op_id = NULL, user_id = NULL",
    );
    const upgraded = await startApp();
    await expect(upgraded.waitingPhotoCount()).resolves.toBe(2);

    Object.assign(device(), { user: 'u2', generation: 1 });
    await expect(upgraded.waitingPhotoCount()).resolves.toBe(0);
    reply = () => 'ok';
    await expect(upgraded.uploadPending()).resolves.toBe(0);
    expect(sent).toHaveLength(0);
  });

  it('ảnh công việc cũ không rõ ai chụp: người khác bị từ chối thì ẩn với họ, đúng người đăng nhập tải lên được', async () => {
    reply = () => 'offline';
    const app = await startApp();
    const op = photoOp();
    await app.submit({ ...op, photo: { ...op.photo, owner: 'task:t1' } });
    device().db.exec('DELETE FROM outbox; UPDATE photo_queue SET op_id = NULL, user_id = NULL');

    Object.assign(device(), { user: 'u2', generation: 1 });
    reply = () => (device().user === 'u1' ? 'ok' : 403);
    const upgraded = await startApp();
    await expect(upgraded.uploadPending()).resolves.toBe(0);
    await expect(upgraded.waitingPhotoCount()).resolves.toBe(0);
    expect([count('photo_queue'), box.files.has(URI)]).toEqual([1, true]);

    Object.assign(device(), { user: 'u1', generation: 2 });
    await expect(upgraded.queuedFor('task:t1')).resolves.toMatchObject([{ lastError: null }]);
    await expect(upgraded.uploadPending()).resolves.toBe(1);
    expect(count('photo_queue')).toBe(0);
  });
});
