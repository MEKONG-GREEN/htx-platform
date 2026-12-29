import * as Crypto from 'expo-crypto';
import type { SQLiteDatabase } from 'expo-sqlite';
import { htxFetch } from '@htx/api-client';
import { vi } from '@htx/shared';
import {
  afterFailure,
  canSendNext,
  classifyFailure,
  countsAsAttempt,
  isNetworkFailure,
  isPermanentError,
  OUTBOX_KEEP_SENT_MS,
  OUTBOX_SEND_TIMEOUT_MS,
  queuedReason,
  ownedBy,
  stuckSinceAfter,
  type OutboxFailure,
  type OutboxOwner,
  type QueuedReason,
} from '@/logic/outbox';
import { editedByOther, savedConflict, writeErrorText } from '@/logic/conflict';
import {
  heldIds,
  isPhotoOp,
  photoIdOf,
  photoStepOf,
  stepsConfirmedBy,
  withoutStep,
  type OpStatus,
} from '@/logic/outboxRefs';
import { keptAfterSend, type PendingOp } from '@/logic/pendingOps';
import type { ReviewItem } from '@/logic/review';
import { withTimeout } from '@/logic/timeout';
import { localDb } from './db';
import { emitQueueChange } from './queueEvents';
import { getHtxId, loadSession, sessionGeneration } from './session';

/**
 * Hàng đợi ghi offline. Mọi thao tác ghi từ màn hình đi qua đây, không gọi API ghi trực tiếp:
 *  1. Lưu request vào SQLite với id = UUID tạo trên máy (dùng làm Idempotency-Key), người tạo, và ảnh kèm theo (nếu có)
 *     trong cùng một giao dịch.
 *  2. flush() gửi lần lượt khi có mạng (useOutboxSync gọi lúc mở app, quay lại app và mỗi 30 giây); gửi lại cùng key
 *     thì server trả lại kết quả cũ, không tạo trùng. Chỉ gửi mục của người đang đăng nhập.
 *  3. Lỗi 4xx (dữ liệu sai, không có quyền), 5xx hoặc lỗi không rõ quá số lần thử, hay mục hỏng liên tục quá
 *     OUTBOX_STUCK_AFTER_MS (src/logic/outbox.ts) chuyển sang 'failed'; trang chủ hiện các mục này để người dùng gửi
 *     lại hoặc bỏ (useOutboxFailed). Mục sau cần tới mục lỗi thì giữ lại (src/logic/outboxRefs.ts), mục khác vẫn gửi.
 *     Mục lỗi vì người khác đã ghi trước (có chi tiết xung đột) tách riêng vào màn "Cần xem lại" (reviewItems), xử lý
 *     từng mục, không gửi lại hay bỏ chung.
 *     Mất mạng thật thì giữ lại để thử lần sau, không tính lần thử.
 *  4. Gửi xong: mục mà màn hình đang hiện "Chờ gửi" chuyển 'sent', giữ tới khi tải được bản mới từ máy chủ
 *     (src/lib/settle.ts); mục khác thì xóa.
 */
export interface OutboxItem {
  id: string;
  htxId: string;
  method: 'POST' | 'PUT' | 'PATCH';
  path: string;
  body: string;
  status: 'pending' | 'failed';
  attempts: number;
  lastError: string | null;
  createdAt: string;
}

/** Ảnh vừa chụp của một thao tác: tệp đã nằm trong thư mục app, `owner` xem src/lib/photos.ts. */
export interface LocalPhoto {
  id: string;
  owner: string;
  uri: string;
}

export interface WriteInput {
  htxId: string;
  method: OutboxItem['method'];
  path: string;
  body: unknown;
  /** Ghi cùng giao dịch với thao tác, để không bao giờ có thao tác mà mất ảnh hay ngược lại. */
  photo?: LocalPhoto | undefined;
  /**
   * Mục "Cần xem lại" hay mục bị từ chối mà lần ghi này sửa lại: lưu cùng thao tác, nên app bị tắt giữa chừng vẫn khớp.
   */
  replaces?: string | undefined;
}

interface Row {
  id: string;
  user_id: string | null;
  htx_id: string;
  method: string;
  path: string;
  body: string;
  status: OpStatus;
  attempts: number;
  last_error: string | null;
  created_at: string;
  stuck_since: string | null;
  conflict: string | null;
  replaces: string | null;
}

/** Mục của form đang chờ kết quả submit(): flush() bỏ qua, các màn chưa hiện vì có thể bị từ chối ngay trên form. */
const drafts = new Set<string>();

let lane: Promise<unknown> = Promise.resolve();

/**
 * Mọi lần gửi đi lần lượt qua đây (vòng flush, từng submit, submitOnline), để mục sau không vượt mục trước đang gửi dở:
 * xác nhận bước không tới trước ảnh bắt buộc, kết thúc thu hoạch không tới trước đợt thu cuối.
 */
function inOrder<T>(task: () => Promise<T>): Promise<T> {
  const run = lane.then(task);
  lane = run.catch(() => undefined);
  return run;
}

async function owner(): Promise<OutboxOwner | null> {
  const s = await loadSession();
  return s ? { userId: s.user.id, htxIds: s.memberships.map((m) => m.htxId) } : null;
}

const toRow = (r: Row) => ({ ...r, userId: r.user_id, htxId: r.htx_id });
type OwnRow = ReturnType<typeof toRow>;

/** Mọi mục của người đang đăng nhập theo thứ tự tạo (rowid tăng dần, không phụ thuộc đồng hồ máy). */
async function mine(): Promise<OwnRow[]> {
  const who = await owner();
  if (!who) return [];
  const d = await localDb();
  const rows = await d.getAllAsync<Row>(
    'SELECT id, user_id, htx_id, method, path, body, status, attempts, last_error, created_at, stuck_since, conflict, replaces FROM outbox ORDER BY rowid',
  );
  return rows.map(toRow).filter((r) => ownedBy(r, who));
}

/** Mục gửi được ngay: đang chờ, không bị giữ vì mục trước lỗi, không phải mục của form đang gửi. */
async function ready(): Promise<OwnRow[]> {
  const rows = await mine();
  const held = heldIds(rows);
  return rows.filter((r) => r.status === 'pending' && !held.has(r.id) && !drafts.has(r.id));
}

const needsReview = (r: OwnRow) => r.status === 'failed' && savedConflict(r.conflict) !== null;
/** Mục lỗi thường, gửi lại hay bỏ được. */
const isFailed = (r: OwnRow) => r.status === 'failed' && !needsReview(r);

/** Mục đang có thao tác sửa lại nằm trên máy; thao tác đó bị bỏ thì mục hiện lại, không mất. */
const replacedIds = (all: readonly OwnRow[]) =>
  new Set(all.filter((r) => !drafts.has(r.id)).map((r) => r.replaces));

/** Mục lỗi thường chưa được sửa lại; `id` thì chỉ mục đó. */
function failedIn(all: readonly OwnRow[], id?: string): OwnRow[] {
  const replaced = replacedIds(all);
  return all.filter((r) => isFailed(r) && !replaced.has(r.id) && (id === undefined || r.id === id));
}

interface NewOp {
  id: string;
  input: WriteInput;
}

function insertOp(
  d: SQLiteDatabase,
  { id, input }: NewOp,
  userId: string | null,
  now: string,
): void {
  d.runSync(
    'INSERT INTO outbox (id, user_id, htx_id, method, path, body, created_at, replaces) VALUES (?, ?, ?, ?, ?, ?, ?, ?)',
    id,
    userId,
    input.htxId,
    input.method,
    input.path,
    JSON.stringify(input.body),
    now,
    input.replaces ?? null,
  );
  const { photo } = input;
  if (!photo) return;
  d.runSync(
    'INSERT OR REPLACE INTO photo_queue (id, user_id, htx_id, step_id, uri, op_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)',
    photo.id,
    userId,
    input.htxId,
    photo.owner,
    photo.uri,
    id,
    now,
  );
}

/** Lưu các thao tác và ảnh của chúng. Giao dịch đồng bộ: không câu lệnh nào khác của app chen vào giữa. */
async function store(ops: readonly NewOp[]): Promise<void> {
  const userId = (await owner())?.userId ?? null;
  const d = await localDb();
  const now = new Date().toISOString();
  d.withTransactionSync(() => {
    for (const op of ops) insertOp(d, op, userId, now);
  });
}

export async function enqueue(input: WriteInput): Promise<string> {
  const id = Crypto.randomUUID();
  await store([{ id, input }]);
  emitQueueChange();
  return id;
}

/** Số mục đang chờ gửi được ngay của người đang đăng nhập. */
export async function pendingCount(): Promise<number> {
  return (await ready()).length;
}

/** Số thao tác đang chờ gửi để hiện ở trang chủ, kể cả mục bị giữ; ảnh riêng đếm ở waitingPhotoCount. */
export async function waitingOpCount(): Promise<number> {
  return (await mine()).filter((r) => r.status === 'pending' && !drafts.has(r.id) && !isPhotoOp(r))
    .length;
}

/** Thao tác trên máy của người và HTX đang làm việc, để hiện cùng dữ liệu đọc (src/logic/pending.ts). */
export async function localOps(): Promise<PendingOp[]> {
  const htxId = getHtxId();
  const all = await mine();
  const replaced = replacedIds(all);
  return all
    .filter((r) => r.htxId === htxId && !drafts.has(r.id) && !replaced.has(r.id))
    .map((r) => ({
      id: r.id,
      method: r.method,
      path: r.path,
      body: r.body,
      status: r.status,
      createdAt: r.created_at,
    }));
}

/** Vì sao vòng gửi gần nhất dừng giữa chừng; submit() dùng để báo đúng khi phải xếp mục mới sau các mục cũ. */
let stoppedBy: QueuedReason = 'offline';
/** Số lần gửi phải dừng vì mạng hay máy chủ, để lần gửi đang xếp sau biết vừa có lần thử hỏng. */
let stops = 0;

function noteStop(failure: OutboxFailure): QueuedReason {
  stoppedBy = queuedReason(failure);
  stops++;
  return stoppedBy;
}

let flushing: Promise<{ sent: number; failed: number }> | null = null;

/** Gửi lại hàng đợi; đang gửi dở thì trả về lần đang chạy, không chạy song song. */
export function flush(): Promise<{ sent: number; failed: number }> {
  flushing ??= inOrder(flushOnce).finally(() => {
    flushing = null;
  });
  return flushing;
}

const errText = writeErrorText;

type Sending = {
  id: string;
  htxId: string;
  method: string;
  path: string;
  body: string;
  replaces?: string | null | undefined;
};

const send = <T>(op: Sending): Promise<T> =>
  withTimeout(
    (signal) =>
      htxFetch<T>(op.path, {
        method: op.method,
        body: op.body,
        headers: { 'Idempotency-Key': op.id, 'X-Htx-Id': op.htxId },
        signal,
      }),
    OUTBOX_SEND_TIMEOUT_MS,
  );

/**
 * Máy chủ đã nhận: giữ lại để hiện tiếp, hoặc xóa; mục "Cần xem lại" mà nó sửa lại thì xong. Bản sửa (PUT, gửi đủ nội
 * dung) đã nhận thì các bản sửa trước của cùng bản ghi, cùng người, đang lỗi bị bỏ: "Gửi lại" chúng sẽ đè bản mới hơn
 * trên máy chủ. Mục "Cần xem lại" (người khác ghi trước) không bỏ ở đây, người dùng tự chọn.
 */
function markSent(d: SQLiteDatabase, op: Sending): void {
  d.withTransactionSync(() => {
    if (op.method === 'PUT')
      d.runSync(
        `DELETE FROM outbox WHERE status = 'failed' AND conflict IS NULL AND method = 'PUT' AND path = ? AND htx_id = ?
           AND rowid < (SELECT rowid FROM outbox WHERE id = ?) AND user_id IS (SELECT user_id FROM outbox WHERE id = ?)`,
        op.path,
        op.htxId,
        op.id,
        op.id,
      );
    if (keptAfterSend(op))
      d.runSync(
        "UPDATE outbox SET status = 'sent', sent_at = ?, last_error = NULL WHERE id = ?",
        new Date().toISOString(),
        op.id,
      );
    else d.runSync('DELETE FROM outbox WHERE id = ?', op.id);
    closeReview(d, op.replaces);
  });
}

/**
 * Bỏ mục "Cần xem lại" đã xử lý xong, cùng các mục nó từng sửa lại; chạy trong giao dịch. App bản cũ xác nhận nhiều bước
 * trong một thao tác: chỉ bỏ bước bị xung đột, các bước còn lại gửi tiếp thành thao tác mới (khóa Idempotency-Key mới).
 */
function closeReview(d: SQLiteDatabase, id: string | null | undefined): void {
  if (!id) return;
  const [row] = d.getAllSync<Pick<Row, 'path' | 'body' | 'conflict' | 'replaces'>>(
    'SELECT path, body, conflict, replaces FROM outbox WHERE id = ?',
    id,
  );
  if (!row) return;
  const conflictStep = savedConflict(row.conflict)?.entityId;
  const rest = conflictStep ? withoutStep(row, conflictStep) : null;
  if (rest)
    d.runSync(
      "UPDATE outbox SET id = ?, body = ?, status = 'pending', attempts = 0, last_error = NULL, stuck_since = NULL, conflict = NULL, replaces = NULL WHERE id = ?",
      Crypto.randomUUID(),
      rest,
      id,
    );
  else d.runSync('DELETE FROM outbox WHERE id = ?', id);
  closeReview(d, row.replaces);
}

/**
 * Ghi lần gửi lỗi vào mục: số lần thử (mất mạng không tính), câu lỗi, chi tiết xung đột (nếu có), mốc bắt đầu hỏng,
 * trạng thái. Trả trạng thái mới.
 */
async function recordFailure(
  d: SQLiteDatabase,
  item: { id: string; attempts: number; stuck_since: string | null },
  err: unknown,
): Promise<'pending' | 'failed'> {
  const failure = classifyFailure(err);
  const conflict = editedByOther(err);
  const now = new Date();
  const next = afterFailure(
    failure,
    { attempts: item.attempts, stuckSince: item.stuck_since },
    now,
  );
  await d.runAsync(
    'UPDATE outbox SET attempts = ?, last_error = ?, conflict = ?, status = ?, stuck_since = ? WHERE id = ?',
    item.attempts + (countsAsAttempt(failure) ? 1 : 0),
    errText(err),
    conflict && JSON.stringify(conflict),
    next,
    stuckSinceAfter(failure, item.stuck_since, now),
    item.id,
  );
  return next;
}

/** Phiên lúc này còn cho vòng gửi bắt đầu ở `startGeneration` gửi mục này không (xem canSendNext). */
async function stillSendable(
  item: { userId: string | null; htxId: string },
  startGeneration: number,
): Promise<boolean> {
  return canSendNext(item, await owner(), startGeneration, sessionGeneration());
}

/** Mục đã gửi mà quá lâu không có bản đọc nào thay (bản ghi đã bị xóa trên máy chủ): thôi hiện. */
const dropOldSent = (d: SQLiteDatabase) =>
  d.runAsync(
    "DELETE FROM outbox WHERE status = 'sent' AND sent_at < ?",
    new Date(Date.now() - OUTBOX_KEEP_SENT_MS).toISOString(),
  );

type Outcome = 'sent' | 'failed' | 'stop';

async function sendQueued(
  d: SQLiteDatabase,
  item: OwnRow,
  startGeneration: number,
): Promise<Outcome> {
  try {
    await send(item);
    markSent(d, item);
    return 'sent';
  } catch (err) {
    // Phiên bị xóa trong lúc gửi (refresh token bị từ chối, đăng xuất): không tính lần thử cho mục, dừng.
    if (!(await stillSendable(item, startGeneration))) return 'stop';
    if ((await recordFailure(d, item, err)) === 'failed') return 'failed';
    // Mất mạng, máy chủ lỗi: dừng, giữ thứ tự cho lần sau.
    noteStop(classifyFailure(err));
    return 'stop';
  }
}

async function flushOnce(): Promise<{ sent: number; failed: number }> {
  const startGeneration = sessionGeneration();
  const d = await localDb();
  await dropOldSent(d);
  const tried = new Set<string>();
  let sent = 0;
  let failed = 0;
  try {
    // Đọc lại hàng đợi sau mỗi mục: mục vừa lỗi có thể giữ các mục phụ thuộc phía sau.
    for (;;) {
      const item = (await ready())[0];
      // Người dùng vừa bấm gửi lại mục đã lỗi trong vòng này: để vòng sau, không gửi vượt nó.
      if (item && tried.has(item.id)) break;
      // Đăng xuất hoặc đổi tài khoản giữa vòng gửi: dừng, không gửi mục của người cũ bằng token của người mới.
      if (!item || !(await stillSendable(item, startGeneration))) break;
      tried.add(item.id);
      const outcome = await sendQueued(d, item, startGeneration);
      if (outcome === 'stop') break;
      if (outcome === 'sent') sent++;
      else failed++;
    }
  } finally {
    if (tried.size > 0) emitQueueChange();
  }
  return { sent, failed };
}

/** Mục không gửi được (4xx, 5xx quá số lần thử) của người đang đăng nhập, cũ trước. */
export async function failedItems(): Promise<OutboxItem[]> {
  return failedIn(await mine()).map((r) => ({
    id: r.id,
    htxId: r.htx_id,
    method: r.method as OutboxItem['method'],
    path: r.path,
    body: r.body,
    status: 'failed',
    attempts: r.attempts,
    lastError: r.last_error,
    createdAt: r.created_at,
  }));
}

/** Số mục "Cần xem lại" ở mọi HTX của người đang đăng nhập (reviewItems chỉ lấy HTX đang làm việc). */
export async function reviewCount(): Promise<number> {
  const all = await mine();
  const replaced = replacedIds(all);
  return all.filter((r) => needsReview(r) && !replaced.has(r.id)).length;
}

/** Đưa các mục lỗi (hoặc riêng mục `only`) về hàng chờ để gửi lại (cùng Idempotency-Key). */
export async function retryFailed(only?: string): Promise<void> {
  const rows = failedIn(await mine(), only);
  const d = await localDb();
  for (const { id } of rows) {
    await d.runAsync(
      "UPDATE outbox SET status = 'pending', attempts = 0, stuck_since = NULL, conflict = NULL WHERE id = ?",
      id,
    );
  }
  emitQueueChange();
}

/** Xóa dòng ảnh của một mục, chạy trong giao dịch; trả đường dẫn các tệp ảnh. */
function removePhotos(d: SQLiteDatabase, r: OwnRow): string[] {
  // Ảnh từ bản app trước không có op_id: tìm theo id ảnh trong nội dung thao tác.
  const match = [r.id, photoIdOf(r) ?? ''];
  const photos = d.getAllSync<{ uri: string }>(
    'SELECT uri FROM photo_queue WHERE op_id = ? OR id = ?',
    ...match,
  );
  d.runSync('DELETE FROM photo_queue WHERE op_id = ? OR id = ?', ...match);
  return photos.map((p) => p.uri);
}

/** Xóa một mục cùng dòng ảnh của nó, chạy trong giao dịch; trả đường dẫn các tệp ảnh. */
function removeOp(d: SQLiteDatabase, r: OwnRow): string[] {
  const uris = removePhotos(d, r);
  d.runSync('DELETE FROM outbox WHERE id = ?', r.id);
  return uris;
}

/**
 * Mục người khác đã ghi trước trên máy chủ, của người và HTX đang làm việc, cũ trước (màn "Cần xem lại"). Mục đang có
 * thao tác sửa lại nằm trên máy thì ẩn; thao tác đó bị bỏ thì mục hiện lại, không mất.
 */
export async function reviewItems(): Promise<ReviewItem[]> {
  const htxId = getHtxId();
  const all = await mine();
  const replaced = replacedIds(all);
  return all.flatMap((r) => {
    const shown = r.status === 'failed' && r.htxId === htxId && !replaced.has(r.id);
    const conflict = shown ? savedConflict(r.conflict) : null;
    if (!conflict) return [];
    const { id, method, path, body, created_at: createdAt } = r;
    return [{ id, method, path, body, createdAt, conflict }];
  });
}

/**
 * Dùng bản máy chủ: bỏ đúng một mục cần xem lại cùng ảnh chụp cho lần xác nhận bước đó mà máy chủ chưa biết; trả đường
 * dẫn các tệp ảnh cần xóa. Ảnh máy chủ đã nhận khai báo thì vẫn tải lên, kẻo bước nhật ký còn dòng ảnh không bao giờ có
 * tệp. Xếp trong inOrder để không xóa mục ảnh đang gửi dở.
 */
export function discardReview(id: string): Promise<string[]> {
  return inOrder(async () => {
    const all = await mine();
    const at = all.findIndex((r) => r.id === id && needsReview(r));
    const item = all[at];
    if (!item) return [];
    const stepId = savedConflict(item.conflict)?.entityId;
    const photoOps = all.slice(0, at).filter((r) => {
      const step = r.status === 'sent' ? null : photoStepOf(r);
      return step !== null && step === stepId && stepsConfirmedBy(item).includes(step);
    });
    const d = await localDb();
    let uris: string[] = [];
    d.withTransactionSync(() => {
      uris = [...photoOps.flatMap((r) => removeOp(d, r)), ...removePhotos(d, item)];
      closeReview(d, item.id);
    });
    emitQueueChange();
    return uris;
  });
}

/** Các mục bị từ chối mà `r` đã sửa lại (nối tiếp nhau): bỏ `r` thì bỏ luôn, không hiện lại bản nhập cũ hơn. */
function failedBefore(all: readonly OwnRow[], r: OwnRow): OwnRow[] {
  const prev = all.find((x) => x.id === r.replaces);
  return prev && isFailed(prev) ? [prev, ...failedBefore(all, prev)] : [];
}

/**
 * Bỏ các mục lỗi (hoặc riêng mục `only`) của người đang đăng nhập cùng ảnh của chúng, và các bản nhập trước mà chúng đã
 * thay; mục "Cần xem lại" thì hiện lại, không bỏ theo. Trả đường dẫn các tệp ảnh cần xóa. Mục đang chờ chúng không được
 * tự gửi đi (kết thúc thu hoạch mà thiếu đợt vừa bỏ), cũng không bị bỏ theo mà người dùng không biết: chuyển thành mục
 * lỗi để người dùng tự chọn gửi hay bỏ.
 */
export async function discardFailed(only?: string): Promise<string[]> {
  const all = await mine();
  const rows = failedIn(all, only).flatMap((r) => [r, ...failedBefore(all, r)]);
  const stillHeld = heldIds(all.filter((r) => !rows.includes(r)));
  const waiting = [...heldIds(all)].filter((id) => !stillHeld.has(id));
  const d = await localDb();
  let uris: string[] = [];
  d.withTransactionSync(() => {
    uris = rows.flatMap((r) => removeOp(d, r));
    for (const id of waiting)
      d.runSync(
        "UPDATE outbox SET status = 'failed', last_error = ? WHERE id = ?",
        vi.outbox.parentDiscarded,
        id,
      );
  });
  emitQueueChange();
  return uris;
}

export type SubmitResult<T> =
  { status: 'sent'; data: T } | { status: 'queued'; reason: QueuedReason };

/**
 * Gửi các mục trước, chạy trong inOrder; true là không còn mục nào chờ. `alreadyTried`: trong lúc xếp hàng đã
 * có lần gửi hỏng vì mạng, không thử lại để người dùng khỏi chờ thêm một lần quá giờ.
 */
async function sendEarlier(alreadyTried: boolean): Promise<boolean> {
  if ((await pendingCount()) === 0) return true;
  if (!alreadyTried) await flushOnce().catch(() => undefined);
  return (await pendingCount()) === 0;
}

/** Lý do mục `id` phải chờ, null là gửi được ngay. */
async function waitReason(id: string, alreadyTried: boolean): Promise<QueuedReason | null> {
  if (!(await sendEarlier(alreadyTried))) return stoppedBy;
  return heldIds(await mine()).has(id) ? 'held' : null;
}

/** Người dùng còn đang ở form để sửa rồi gửi thành mục mới: bỏ mục cùng dòng ảnh, giữ tệp ảnh cho lần gửi lại. */
function forget(d: SQLiteDatabase, ids: readonly string[]): void {
  d.withTransactionSync(() => {
    for (const id of ids) {
      d.runSync('DELETE FROM photo_queue WHERE op_id = ?', id);
      d.runSync('DELETE FROM outbox WHERE id = ?', id);
    }
  });
}

/**
 * Ghi qua outbox rồi gửi ngay mục đó để màn hình nhận kết quả (lưu xong, hoặc lỗi từng ô cần sửa). Mục được lưu trên máy
 * trước khi chạm tới mạng, nên app bị tắt giữa chừng cũng không mất:
 *  - Còn mục cũ chờ gửi: gửi các mục đó trước; vẫn còn thì mục mới nằm sau chúng, trả 'queued' (giữ đúng thứ tự,
 *    ví dụ sửa một bản ghi tạo lúc mất mạng). Mục trước của cùng bản ghi đang lỗi thì cũng chờ ('held').
 *  - Gửi được: trả response.
 *  - Lỗi 4xx (dữ liệu sai, không có quyền), kho ảnh của máy chủ hỏng: xóa khỏi hàng đợi và ném ApiClientError để màn
 *    hiện lỗi; người dùng sửa hoặc chờ rồi gửi lại thành mục mới.
 *  - Mất mạng, quá OUTBOX_SEND_TIMEOUT_MS không trả lời, 5xx khác: giữ trong hàng đợi (flush() gửi lại cùng
 *    Idempotency-Key), trả 'queued' kèm lý do (do mạng hay do máy chủ) để màn báo đúng.
 * `saveOnly`: chỉ lưu, không thử gửi (mục trước trong cùng lần bấm vừa cho thấy đang mất mạng).
 * `followUps`: các mục đi theo (ảnh hóa đơn của phiếu nhập), lưu cùng giao dịch nên app bị tắt lúc đang gửi cũng không
 * mất; gửi sau ở lượt flush(). Mục chính bị từ chối ngay trên form thì bỏ cả chúng, giữ tệp ảnh cho lần lưu lại.
 */
export async function submit<T>(
  input: WriteInput,
  {
    saveOnly = false,
    followUps = [],
  }: { saveOnly?: boolean; followUps?: readonly WriteInput[] } = {},
): Promise<SubmitResult<T>> {
  const id = Crypto.randomUUID();
  const after = followUps.map((x) => ({ id: Crypto.randomUUID(), input: x }));
  const ids = [id, ...after.map((x) => x.id)];
  const generation = sessionGeneration();
  for (const x of ids) drafts.add(x);
  const settle = () => {
    for (const x of ids) drafts.delete(x);
    emitQueueChange();
  };
  try {
    await store([{ id, input }, ...after]);
  } catch (err) {
    settle();
    throw err;
  }
  if (saveOnly) {
    settle();
    return { status: 'queued', reason: stoppedBy };
  }
  const stopsBefore = stops;
  return inOrder(async () => {
    try {
      const wait = await waitReason(id, stops > stopsBefore);
      if (wait) return { status: 'queued', reason: wait };
      // Đăng xuất trong lúc gửi các mục trước: để mục lại cho đúng người của nó.
      if (generation !== sessionGeneration()) return { status: 'queued', reason: 'offline' };
      return await sendNew<T>(ids, id, input);
    } finally {
      // Trong lượt của mình, để mục kế trong hàng thấy mục này còn chờ hay đã gửi.
      settle();
    }
  });
}

/** Gửi mục `id`; bị từ chối hẳn thì bỏ mọi mục `ids` của lần lưu này. */
async function sendNew<T>(
  ids: readonly string[],
  id: string,
  input: WriteInput,
): Promise<SubmitResult<T>> {
  const d = await localDb();
  const op = { ...input, id, body: JSON.stringify(input.body) };
  let data: T;
  try {
    data = (await send<{ data: T }>(op)).data;
  } catch (err) {
    if (isPermanentError(err)) {
      forget(d, ids);
      throw err;
    }
    const failure = classifyFailure(err);
    await d.runAsync(
      'UPDATE outbox SET attempts = ?, last_error = ?, stuck_since = ? WHERE id = ?',
      countsAsAttempt(failure) ? 1 : 0,
      errText(err),
      stuckSinceAfter(failure, null, new Date()),
      id,
    );
    return { status: 'queued', reason: noteStop(failure) };
  }
  markSent(d, op);
  return { status: 'sent', data };
}

/** Thao tác chỉ làm được khi có mạng mà máy chủ không trả lời. */
export class NeedsNetworkError extends Error {
  constructor() {
    super(vi.form.offline);
    this.name = 'NeedsNetworkError';
  }
}

/**
 * Ghi thẳng lên máy chủ, không xếp hàng: việc cần kết quả của máy chủ mới làm tiếp được (lập phiếu cân: máy chủ cấp mã
 * lô, chọn cuộn mẫu). `key` là Idempotency-Key: gửi lại đúng nội dung cũ thì giữ nguyên key để không tạo trùng. Các mục
 * đang chờ được gửi trước, vì việc này có thể cần tới chúng.
 */
export async function submitOnline<T>(input: Omit<WriteInput, 'photo'>, key: string): Promise<T> {
  const stopsBefore = stops;
  return inOrder(async () => {
    if (!(await sendEarlier(stops > stopsBefore))) throw new NeedsNetworkError();
    try {
      const op = { ...input, id: key, body: JSON.stringify(input.body) };
      return (await send<{ data: T }>(op)).data;
    } catch (err) {
      throw isNetworkFailure(classifyFailure(err)) ? new NeedsNetworkError() : err;
    }
  });
}
