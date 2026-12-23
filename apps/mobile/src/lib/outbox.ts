import * as Crypto from 'expo-crypto';
import * as SQLite from 'expo-sqlite';
import { htxFetch } from '@htx/api-client';
import {
  afterFailure,
  canSendNext,
  classifyFailure,
  countsAsAttempt,
  isPermanentError,
  OUTBOX_SEND_TIMEOUT_MS,
  queuedReason,
  sendable,
  stuckSinceAfter,
  type OutboxOwner,
  type QueuedReason,
} from '@/logic/outbox';
import { writeErrorText } from '@/logic/conflict';
import { withTimeout } from '@/logic/timeout';
import { loadSession, sessionGeneration } from './session';

/**
 * Hàng đợi ghi offline. Mọi thao tác ghi từ màn hình đi qua đây, không gọi API ghi trực tiếp:
 *  1. enqueue() lưu request vào SQLite với id = UUID tạo trên máy (dùng làm Idempotency-Key) và người tạo.
 *  2. flush() gửi lần lượt khi có mạng (useOutboxSync gọi lúc mở app, quay lại app và mỗi 30 giây); gửi lại cùng key
 *     thì server trả lại kết quả cũ, không tạo trùng. Chỉ gửi mục của người đang đăng nhập.
 *  3. Lỗi 4xx (dữ liệu sai, không có quyền), 5xx hoặc lỗi không rõ quá số lần thử, hay mục hỏng liên tục quá
 *     OUTBOX_STUCK_AFTER_MS (src/logic/outbox.ts) chuyển sang 'failed'; trang chủ hiện các mục này để người dùng gửi
 *     lại hoặc bỏ (useOutboxFailed). Mất mạng thật thì giữ lại để thử lần sau, không tính lần thử.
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

interface Row {
  id: string;
  user_id: string | null;
  htx_id: string;
  method: string;
  path: string;
  body: string;
  attempts: number;
  last_error: string | null;
  created_at: string;
  stuck_since: string | null;
}

let dbPromise: Promise<SQLite.SQLiteDatabase> | null = null;

function db() {
  dbPromise ??= SQLite.openDatabaseAsync('htx.db').then(async (d) => {
    await d.execAsync(`
      CREATE TABLE IF NOT EXISTS outbox (
        id TEXT PRIMARY KEY NOT NULL,
        htx_id TEXT NOT NULL,
        method TEXT NOT NULL,
        path TEXT NOT NULL,
        body TEXT NOT NULL,
        status TEXT NOT NULL DEFAULT 'pending',
        attempts INTEGER NOT NULL DEFAULT 0,
        last_error TEXT,
        created_at TEXT NOT NULL
      );
    `);
    // Bảng tạo từ bản trước chưa có cột người tạo.
    const cols = await d.getAllAsync<{ name: string }>('PRAGMA table_info(outbox)');
    if (!cols.some((c) => c.name === 'user_id')) {
      await d.execAsync('ALTER TABLE outbox ADD COLUMN user_id TEXT');
    }
    // Mốc mục bắt đầu hỏng (lỗi không phải mất mạng đầu tiên), để mục đứng đầu hỏng mãi không chặn hàng đợi.
    if (!cols.some((c) => c.name === 'stuck_since')) {
      await d.execAsync('ALTER TABLE outbox ADD COLUMN stuck_since TEXT');
    }
    return d;
  });
  return dbPromise;
}

/** Mục submit() đang gửi: flush() bỏ qua để không gửi cùng lúc hai lần cùng Idempotency-Key. */
const inFlight = new Set<string>();

async function owner(): Promise<OutboxOwner | null> {
  const s = await loadSession();
  return s ? { userId: s.user.id, htxIds: s.memberships.map((m) => m.htxId) } : null;
}

const toRow = (r: Row) => ({ ...r, userId: r.user_id, htxId: r.htx_id });

async function mine(status: 'pending' | 'failed') {
  const who = await owner();
  if (!who) return [];
  const d = await db();
  const rows = await d.getAllAsync<Row>(
    'SELECT id, user_id, htx_id, method, path, body, attempts, last_error, created_at, stuck_since FROM outbox WHERE status = ? ORDER BY created_at',
    status,
  );
  return sendable(rows.map(toRow), who, inFlight);
}

export async function enqueue(input: {
  htxId: string;
  method: OutboxItem['method'];
  path: string;
  body: unknown;
}): Promise<string> {
  const id = Crypto.randomUUID();
  const who = await owner();
  const d = await db();
  await d.runAsync(
    'INSERT INTO outbox (id, user_id, htx_id, method, path, body, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)',
    id,
    who?.userId ?? null,
    input.htxId,
    input.method,
    input.path,
    JSON.stringify(input.body),
    new Date().toISOString(),
  );
  return id;
}

/** Số mục đang chờ gửi của người đang đăng nhập (không kể mục submit() đang gửi). */
export async function pendingCount(): Promise<number> {
  return (await mine('pending')).length;
}

/** Vì sao vòng gửi gần nhất dừng giữa chừng; submit() dùng để báo đúng khi phải xếp mục mới sau các mục cũ. */
let stoppedBy: QueuedReason = 'offline';

let flushing: Promise<{ sent: number; failed: number }> | null = null;

/** Gửi lại hàng đợi; đang gửi dở thì trả về lần đang chạy, không chạy song song. */
export function flush(): Promise<{ sent: number; failed: number }> {
  flushing ??= flushOnce().finally(() => {
    flushing = null;
  });
  return flushing;
}

const errText = writeErrorText;

/**
 * Ghi lần gửi lỗi vào mục: số lần thử (mất mạng không tính), câu lỗi, mốc bắt đầu hỏng, trạng thái. Trả trạng thái mới.
 */
async function recordFailure(
  d: SQLite.SQLiteDatabase,
  item: { id: string; attempts: number; stuck_since: string | null },
  err: unknown,
): Promise<'pending' | 'failed'> {
  const failure = classifyFailure(err);
  const now = new Date();
  const next = afterFailure(
    failure,
    { attempts: item.attempts, stuckSince: item.stuck_since },
    now,
  );
  await d.runAsync(
    'UPDATE outbox SET attempts = ?, last_error = ?, status = ?, stuck_since = ? WHERE id = ?',
    item.attempts + (countsAsAttempt(failure) ? 1 : 0),
    errText(err),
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

async function flushOnce(): Promise<{ sent: number; failed: number }> {
  const startGeneration = sessionGeneration();
  const items = await mine('pending');
  const d = await db();
  let sent = 0;
  let failed = 0;
  for (const item of items) {
    // Đăng xuất hoặc đổi tài khoản giữa vòng gửi: dừng, không gửi mục của người cũ bằng token của người mới.
    if (!(await stillSendable(item, startGeneration))) break;
    inFlight.add(item.id);
    try {
      await withTimeout(
        (signal) =>
          htxFetch(item.path, {
            method: item.method,
            body: item.body,
            headers: { 'Idempotency-Key': item.id, 'X-Htx-Id': item.htx_id },
            signal,
          }),
        OUTBOX_SEND_TIMEOUT_MS,
      );
      await d.runAsync('DELETE FROM outbox WHERE id = ?', item.id);
      sent++;
    } catch (err) {
      // Phiên bị xóa trong lúc gửi (refresh token bị từ chối, đăng xuất): không tính lần thử cho mục, dừng.
      if (!(await stillSendable(item, startGeneration))) break;
      const next = await recordFailure(d, item, err);
      if (next === 'failed') {
        failed++;
        continue;
      }
      // Mất mạng, máy chủ lỗi: dừng, giữ thứ tự cho lần sau.
      stoppedBy = queuedReason(classifyFailure(err));
      break;
    } finally {
      inFlight.delete(item.id);
    }
  }
  return { sent, failed };
}

/** Mục không gửi được (4xx, 5xx quá số lần thử) của người đang đăng nhập, cũ trước. */
export async function failedItems(): Promise<OutboxItem[]> {
  return (await mine('failed')).map((r) => ({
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

/** Đưa các mục lỗi của người đang đăng nhập về hàng chờ để gửi lại (cùng Idempotency-Key). */
export async function retryFailed(): Promise<void> {
  const ids = (await mine('failed')).map((r) => r.id);
  const d = await db();
  for (const id of ids) {
    await d.runAsync(
      "UPDATE outbox SET status = 'pending', attempts = 0, stuck_since = NULL WHERE id = ?",
      id,
    );
  }
}

/** Bỏ các mục lỗi của người đang đăng nhập. */
export async function discardFailed(): Promise<void> {
  const ids = (await mine('failed')).map((r) => r.id);
  const d = await db();
  for (const id of ids) {
    await d.runAsync('DELETE FROM outbox WHERE id = ?', id);
  }
}

export type SubmitResult<T> =
  { status: 'sent'; data: T } | { status: 'queued'; reason: QueuedReason };

/**
 * Ghi qua outbox rồi gửi ngay mục đó để màn hình nhận kết quả (lưu xong, hoặc lỗi từng ô cần sửa):
 *  - Còn mục cũ chờ gửi: gửi các mục đó trước; vẫn còn thì xếp mục mới sau chúng, trả 'queued' (giữ đúng thứ tự,
 *    ví dụ sửa một bản ghi tạo lúc mất mạng).
 *  - Gửi được: xóa khỏi hàng đợi, trả response.
 *  - Lỗi 4xx (dữ liệu sai, không có quyền), kho ảnh của máy chủ hỏng: xóa khỏi hàng đợi và ném ApiClientError để màn
 *    hiện lỗi; người dùng sửa hoặc chờ rồi gửi lại thành mục mới.
 *  - Mất mạng, quá OUTBOX_SEND_TIMEOUT_MS không trả lời, 5xx khác: giữ trong hàng đợi (flush() gửi lại cùng
 *    Idempotency-Key), trả 'queued' kèm lý do (do mạng hay do máy chủ) để màn báo đúng.
 */
export async function submit<T>(input: {
  htxId: string;
  method: OutboxItem['method'];
  path: string;
  body: unknown;
}): Promise<SubmitResult<T>> {
  if ((await pendingCount()) > 0) {
    await flush().catch(() => undefined);
    if ((await pendingCount()) > 0) {
      await enqueue(input);
      return { status: 'queued', reason: stoppedBy };
    }
  }
  const id = await enqueue(input);
  inFlight.add(id);
  const d = await db();
  try {
    const res = await withTimeout(
      (signal) =>
        htxFetch<{ data: T }>(input.path, {
          method: input.method,
          body: JSON.stringify(input.body),
          headers: { 'Idempotency-Key': id, 'X-Htx-Id': input.htxId },
          signal,
        }),
      OUTBOX_SEND_TIMEOUT_MS,
    );
    await d.runAsync('DELETE FROM outbox WHERE id = ?', id);
    return { status: 'sent', data: res.data };
  } catch (err) {
    if (isPermanentError(err)) {
      await d.runAsync('DELETE FROM outbox WHERE id = ?', id);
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
    return { status: 'queued', reason: queuedReason(failure) };
  } finally {
    inFlight.delete(id);
  }
}
