import * as Crypto from 'expo-crypto';
import * as SQLite from 'expo-sqlite';
import { ApiClientError, htxFetch } from '@htx/api-client';

/**
 * Hàng đợi ghi offline. Mọi thao tác ghi từ màn hình đi qua đây, không gọi API ghi trực tiếp:
 *  1. enqueue() lưu request vào SQLite với id = UUID tạo trên máy (dùng làm Idempotency-Key).
 *  2. flush() gửi lần lượt khi có mạng; gửi lại cùng key thì server trả lại kết quả cũ, không tạo trùng.
 *  3. Lỗi 4xx (dữ liệu sai, không có quyền) chuyển sang trạng thái 'failed' để người dùng sửa;
 *     lỗi mạng/5xx giữ lại để thử lần sau.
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
    return d;
  });
  return dbPromise;
}

export async function enqueue(input: {
  htxId: string;
  method: OutboxItem['method'];
  path: string;
  body: unknown;
}): Promise<string> {
  const id = Crypto.randomUUID();
  const d = await db();
  await d.runAsync(
    'INSERT INTO outbox (id, htx_id, method, path, body, created_at) VALUES (?, ?, ?, ?, ?, ?)',
    id,
    input.htxId,
    input.method,
    input.path,
    JSON.stringify(input.body),
    new Date().toISOString(),
  );
  return id;
}

export async function pendingCount(): Promise<number> {
  const d = await db();
  const row = await d.getFirstAsync<{ n: number }>(
    "SELECT COUNT(*) AS n FROM outbox WHERE status = 'pending'",
  );
  return row?.n ?? 0;
}

export async function flush(): Promise<{ sent: number; failed: number }> {
  const d = await db();
  const items = await d.getAllAsync<{
    id: string;
    htx_id: string;
    method: string;
    path: string;
    body: string;
  }>(
    "SELECT id, htx_id, method, path, body FROM outbox WHERE status = 'pending' ORDER BY created_at",
  );
  let sent = 0;
  let failed = 0;
  for (const item of items) {
    try {
      await htxFetch(item.path, {
        method: item.method,
        body: item.body,
        headers: { 'Idempotency-Key': item.id, 'X-Htx-Id': item.htx_id },
      });
      await d.runAsync('DELETE FROM outbox WHERE id = ?', item.id);
      sent++;
    } catch (err) {
      const permanent =
        err instanceof ApiClientError &&
        err.status >= 400 &&
        err.status < 500 &&
        err.status !== 401;
      await d.runAsync(
        'UPDATE outbox SET attempts = attempts + 1, last_error = ?, status = ? WHERE id = ?',
        err instanceof Error ? err.message : String(err),
        permanent ? 'failed' : 'pending',
        item.id,
      );
      if (permanent) failed++;
      else break; // mất mạng: dừng, giữ thứ tự cho lần sau
    }
  }
  return { sent, failed };
}

export type SubmitResult<T> = { status: 'sent'; data: T } | { status: 'queued' };

/**
 * Ghi qua outbox rồi gửi ngay mục đó để màn hình nhận kết quả (lưu xong, hoặc lỗi từng ô cần sửa):
 *  - Gửi được: xóa khỏi hàng đợi, trả response.
 *  - Lỗi 4xx (dữ liệu sai, không có quyền): xóa khỏi hàng đợi và ném ApiClientError để màn hiện lỗi; người dùng sửa
 *    rồi gửi lại thành mục mới.
 *  - Mất mạng, 5xx: giữ trong hàng đợi (flush() gửi lại cùng Idempotency-Key), trả 'queued'.
 */
export async function submit<T>(input: {
  htxId: string;
  method: OutboxItem['method'];
  path: string;
  body: unknown;
}): Promise<SubmitResult<T>> {
  const id = await enqueue(input);
  const d = await db();
  try {
    const res = await htxFetch<{ data: T }>(input.path, {
      method: input.method,
      body: JSON.stringify(input.body),
      headers: { 'Idempotency-Key': id, 'X-Htx-Id': input.htxId },
    });
    await d.runAsync('DELETE FROM outbox WHERE id = ?', id);
    return { status: 'sent', data: res.data };
  } catch (err) {
    if (
      err instanceof ApiClientError &&
      err.status >= 400 &&
      err.status < 500 &&
      err.status !== 401
    ) {
      await d.runAsync('DELETE FROM outbox WHERE id = ?', id);
      throw err;
    }
    await d.runAsync(
      'UPDATE outbox SET attempts = attempts + 1, last_error = ? WHERE id = ?',
      err instanceof Error ? err.message : String(err),
      id,
    );
    return { status: 'queued' };
  }
}
