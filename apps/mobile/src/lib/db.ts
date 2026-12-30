import * as SQLite from 'expo-sqlite';
import { photoIdOf } from '@/logic/outboxRefs';
import { TASK_OWNER } from '@/logic/photoQueue';
import { READ_CACHE_KEY_PREFIX } from '@/logic/readCache';
import { loadSession } from './session';

/**
 * SQLite trên máy, một kết nối dùng chung cho hàng đợi ghi, hàng đợi ảnh và bản đọc lưu, để thao tác ghi và ảnh của nó
 * nằm trong cùng một giao dịch. Bảng của bản app trước chỉ được thêm cột, không xóa dữ liệu đang chờ.
 */
const TABLES = `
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
  CREATE TABLE IF NOT EXISTS photo_queue (
    id TEXT PRIMARY KEY NOT NULL,
    htx_id TEXT NOT NULL,
    step_id TEXT NOT NULL,
    uri TEXT NOT NULL,
    created_at TEXT NOT NULL
  );
  CREATE TABLE IF NOT EXISTS read_cache (
    key TEXT PRIMARY KEY NOT NULL,
    body TEXT NOT NULL,
    saved_at TEXT NOT NULL
  );
`;

/** Cột thêm sau bản đầu. */
const ADDED_COLUMNS = {
  outbox: [
    // Người tạo: chỉ gửi mục của người đang đăng nhập.
    'user_id',
    // Mốc mục bắt đầu hỏng (lỗi không phải mất mạng đầu tiên), để mục đứng đầu hỏng mãi không chặn hàng đợi.
    'stuck_since',
    // Lúc máy chủ nhận. Mục 'sent' giữ lại để màn còn hiện tới khi tải được bản mới từ máy chủ.
    'sent_at',
    // JSON của EditedByOther (src/logic/conflict.ts) khi máy chủ giữ bản của người khác: ai ghi, lúc nào.
    'conflict',
    // Mục "Cần xem lại" mà thao tác này sửa lại: ẩn khi thao tác này còn trên máy, bỏ khi máy chủ đã nhận.
    'replaces',
  ],
  photo_queue: [
    // Lý do lần tải gần nhất hỏng.
    'last_error',
    // Người chụp: người khác đăng nhập trên máy này không thấy, không tải ảnh này.
    'user_id',
    // Mục outbox khai báo ảnh: chưa gửi xong mục đó thì chưa tải tệp.
    'op_id',
  ],
} as const;

async function addColumns(d: SQLite.SQLiteDatabase): Promise<void> {
  for (const [table, columns] of Object.entries(ADDED_COLUMNS)) {
    const existing = await d.getAllAsync<{ name: string }>(`PRAGMA table_info(${table})`);
    for (const column of columns) {
      if (existing.some((c) => c.name === column)) continue;
      await d.execAsync(`ALTER TABLE ${table} ADD COLUMN ${column} TEXT`);
    }
  }
}

/**
 * Ảnh của bản app trước chưa ghi nó thuộc thao tác nào: nối lại theo id ảnh trong nội dung thao tác còn trên máy, để ảnh
 * chỉ được tải lên (hoặc bỏ) sau khi máy chủ đã nhận thao tác đó.
 */
async function linkOldPhotos(d: SQLite.SQLiteDatabase): Promise<void> {
  const photos = await d.getAllAsync<{ id: string }>(
    'SELECT id FROM photo_queue WHERE op_id IS NULL',
  );
  if (photos.length === 0) return;
  const ids = new Set(photos.map((p) => p.id));
  const ops = await d.getAllAsync<{ id: string; path: string; body: string }>(
    "SELECT id, path, body FROM outbox WHERE status <> 'sent'",
  );
  for (const op of ops) {
    const photoId = photoIdOf(op);
    if (photoId === null || !ids.has(photoId)) continue;
    await d.runAsync('UPDATE photo_queue SET op_id = ? WHERE id = ?', op.id, photoId);
  }
}

/**
 * Ảnh của bản app trước chưa ghi ai chụp, nên người khác cùng HTX đăng nhập trên máy này sẽ thấy và tải lên bằng tài
 * khoản của họ. Gắn cho người tạo thao tác khai báo ảnh; thao tác đã gửi xong và bị xóa thì gắn cho người đang đăng nhập
 * lúc mở app sau khi cập nhật. Riêng ảnh công việc thì để trống: máy chủ biết ai khai báo ảnh và từ chối người khác, gắn
 * nhầm thì ảnh kẹt mãi, còn để trống thì đúng người đăng nhập là tải được (uploadOnce trong photos.ts).
 */
async function claimOldPhotos(d: SQLite.SQLiteDatabase): Promise<void> {
  await d.runAsync(
    'UPDATE photo_queue SET user_id = (SELECT user_id FROM outbox WHERE id = op_id) WHERE user_id IS NULL',
  );
  const left = await d.getAllAsync<{ id: string; htx_id: string }>(
    'SELECT id, htx_id FROM photo_queue WHERE user_id IS NULL AND substr(step_id, 1, ?) <> ?',
    TASK_OWNER.length,
    TASK_OWNER,
  );
  if (left.length === 0) return;
  const session = await loadSession();
  if (!session) return;
  const mine = left.filter((p) => session.memberships.some((m) => m.htxId === p.htx_id));
  for (const { id } of mine)
    await d.runAsync('UPDATE photo_queue SET user_id = ? WHERE id = ?', session.user.id, id);
}

async function open(): Promise<SQLite.SQLiteDatabase> {
  const d = await SQLite.openDatabaseAsync('htx.db');
  await d.execAsync(TABLES);
  await addColumns(d);
  await linkOldPhotos(d);
  await claimOldPhotos(d);
  // Bản lưu của phiên bản dạng dữ liệu cũ (app trước khi cập nhật): bỏ, xem READ_CACHE_VERSION.
  await d.runAsync(
    'DELETE FROM read_cache WHERE substr(key, 1, ?) <> ?',
    READ_CACHE_KEY_PREFIX.length,
    READ_CACHE_KEY_PREFIX,
  );
  return d;
}

let opening: Promise<SQLite.SQLiteDatabase> | null = null;

/** Mở một lần; mở hỏng thì lần gọi sau mở lại. */
export function localDb(): Promise<SQLite.SQLiteDatabase> {
  opening ??= open().catch((err: unknown) => {
    opening = null;
    throw err;
  });
  return opening;
}
