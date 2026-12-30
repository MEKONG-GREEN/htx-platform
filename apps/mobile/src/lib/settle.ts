import type { SQLiteDatabase } from 'expo-sqlite';
import { ownedBy } from '@/logic/outbox';
import { listPatchOf } from '@/logic/patchList';
import { covers } from '@/logic/pendingOps';
import { readCacheKey } from '@/logic/readCache';
import { localDb } from './db';
import { emitQueueChange } from './queueEvents';
import { getHtxId, getUserId } from './session';

/** Sửa bản lưu nếu có; giữ nguyên giờ lưu vì phần còn lại của danh sách vẫn là bản cũ. */
function patchSaved(d: SQLiteDatabase, key: string, apply: (list: unknown) => unknown): void {
  const [row] = d.getAllSync<{ body: string }>('SELECT body FROM read_cache WHERE key = ?', key);
  if (!row) return;
  const body = JSON.stringify(apply(JSON.parse(row.body)));
  d.runSync('UPDATE read_cache SET body = ? WHERE key = ?', body, key);
}

/**
 * Bỏ các thao tác đã gửi mà bản vừa đọc từ máy chủ đã gồm kết quả (xem keptAfterSend). `startedAt`: lúc bắt đầu đọc, chỉ
 * bỏ mục gửi xong trước lúc đó. Lỗi SQLite thì để lần đọc sau.
 */
export async function settleSent(
  key: readonly unknown[],
  data: unknown,
  startedAt: string,
): Promise<void> {
  const userId = getUserId();
  const htxId = getHtxId();
  if (!userId || !htxId) return;
  try {
    const d = await localDb();
    const rows = await d.getAllAsync<{
      id: string;
      user_id: string | null;
      htx_id: string;
      method: string;
      path: string;
      body: string;
    }>(
      "SELECT id, user_id, htx_id, method, path, body FROM outbox WHERE status = 'sent' AND sent_at <= ?",
      startedAt,
    );
    const done = rows.filter(
      (r) =>
        ownedBy({ userId: r.user_id, htxId: r.htx_id }, { userId, htxIds: [htxId] }) &&
        covers(key, data, r),
    );
    if (done.length === 0) return;
    const patch = listPatchOf(key, data);
    d.withTransactionSync(() => {
      if (patch) patchSaved(d, readCacheKey(userId, htxId, patch.key), patch.apply);
      for (const r of done) d.runSync('DELETE FROM outbox WHERE id = ?', r.id);
    });
    emitQueueChange();
  } catch {
    // Bỏ qua: mục còn lại chỉ để hiện, lần đọc sau dọn tiếp.
  }
}
