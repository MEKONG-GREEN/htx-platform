import * as SQLite from 'expo-sqlite';
import { ApiClientError } from '@htx/api-client';
import { getHtxId, getUserId } from './session';

/**
 * Bản đọc gần nhất của nhật ký, sản lượng lưu trong SQLite để mở được màn khi mất mạng (kế hoạch G4 mục 5). Chỉ dùng
 * bản lưu khi không gọi được máy chủ; lỗi nghiệp vụ (4xx) vẫn báo như thường. Khóa gồm người đăng nhập và HTX đang
 * làm việc, để tài khoản khác dùng chung máy không đọc được bản lưu của nhau.
 */

let dbPromise: Promise<SQLite.SQLiteDatabase> | null = null;

function db() {
  dbPromise ??= SQLite.openDatabaseAsync('htx.db').then(async (d) => {
    await d.execAsync(`
      CREATE TABLE IF NOT EXISTS read_cache (
        key TEXT PRIMARY KEY NOT NULL,
        body TEXT NOT NULL,
        saved_at TEXT NOT NULL
      );
    `);
    return d;
  });
  return dbPromise;
}

/** Lỗi do mạng hoặc máy chủ (không phải dữ liệu sai, không có quyền). */
export function isNetworkError(err: unknown): boolean {
  return !(err instanceof ApiClientError) || err.status >= 500;
}

export async function cached<T>(key: readonly unknown[], load: () => Promise<T>): Promise<T> {
  const k = JSON.stringify([getUserId(), getHtxId(), ...key]);
  try {
    const data = await load();
    const d = await db();
    await d.runAsync(
      'INSERT OR REPLACE INTO read_cache (key, body, saved_at) VALUES (?, ?, ?)',
      k,
      JSON.stringify(data),
      new Date().toISOString(),
    );
    return data;
  } catch (err) {
    if (!isNetworkError(err)) throw err;
    const d = await db();
    const row = await d.getFirstAsync<{ body: string }>(
      'SELECT body FROM read_cache WHERE key = ?',
      k,
    );
    if (!row) throw err;
    return JSON.parse(row.body) as T;
  }
}
