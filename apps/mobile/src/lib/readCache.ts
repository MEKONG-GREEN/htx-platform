import { readCacheKey, readCachePrefix } from '@/logic/readCache';
import { readFromNetwork, readWithFallback } from '@/logic/offlineRead';
import type { Stored } from '@/logic/offlineLists';
import type { Read } from '@/logic/reads';
import { localDb } from './db';
import { getHtxId, getUserId, sessionGeneration } from './session';
import { settleSent } from './settle';

/**
 * Bản đọc gần nhất lưu trong SQLite để mở được màn khi mất mạng hoặc sóng yếu (kế hoạch G4 mục 5, G4-18). Luật chọn bản
 * mới hay bản lưu ở src/logic/offlineRead.ts; lỗi nghiệp vụ (4xx) vẫn báo như thường. Khóa gồm người đăng nhập và HTX
 * đang làm việc, để tài khoản khác dùng chung máy không đọc được bản lưu của nhau.
 */

/** Dữ liệu đang giữ trên màn hình (react-query), nối ở src/app/_layout.tsx. */
export interface ScreenData {
  has: (key: readonly unknown[]) => boolean;
  /** Bản mới của máy chủ về sau khi màn đã mở bản lưu (sóng yếu), hoặc do tải trước lấy về. */
  update: (key: readonly unknown[], data: unknown) => void;
}

let screen: ScreenData | null = null;

export function setScreenData(next: ScreenData | null): void {
  screen = next;
}

/** Thứ tự của lần đọc thành công mới nhất mỗi khóa: phản hồi về trễ của lần đọc cũ không ghi đè bản mới hơn. */
const saved = new Map<string, number>();
let sequence = 0;

/** Ghi nhớ phiên và thứ tự của một lần đọc, dùng chung cho màn hình và tải trước. */
function begin<T>(key: readonly unknown[]) {
  const userId = getUserId();
  const htxId = getHtxId();
  const generation = sessionGeneration();
  const k = readCacheKey(userId, htxId, key);
  const order = ++sequence;
  const startedAt = new Date().toISOString();
  const isCurrent = () =>
    userId === getUserId() && htxId === getHtxId() && generation === sessionGeneration();
  return {
    k,
    prefix: (from: readonly unknown[]) => readCachePrefix(userId, htxId, from),
    isCurrent,
    save: async (data: T) => {
      if ((saved.get(k) ?? 0) > order) return;
      saved.set(k, order);
      // Chưa lưu được bản mới thì giữ thao tác đã gửi: mất mạng lại là bản lưu cũ vẫn cần nó.
      if ((await save(k, data)) && isCurrent()) await settleSent(key, data, startedAt);
    },
    /** Đưa lên màn hình, trừ khi đã có bản mới hơn hoặc đã đổi phiên. */
    show: (data: T) => {
      if (saved.get(k) === order && isCurrent()) screen?.update(key, data);
    },
  };
}

/** Đọc có bản lưu dự phòng. `load` nhận AbortSignal để hủy request quá hạn. */
export function cached<T>(
  key: readonly unknown[],
  load: (signal: AbortSignal) => Promise<T>,
  derive?: Read<T>['derive'],
): Promise<T> {
  const at = begin<T>(key);
  return readWithFallback({
    load,
    save: at.save,
    isCurrent: at.isCurrent,
    stored: () => stored(at.k, derive, at.prefix),
    shown: screen?.has(key) ?? false,
    onLate: at.show,
  });
}

/** Tham số useQuery cho một lần đọc khai ở src/logic/reads.ts. */
export const offlineQuery = <T>(read: Read<T>) => ({
  queryKey: read.key,
  queryFn: () => cached(read.key, read.load, read.derive),
});

/** Tải trước: chỉ đọc từ máy chủ rồi lưu, không dùng bản lưu, để biết lúc mất mạng mà dừng. */
export async function download<T>(read: Read<T>): Promise<T> {
  const at = begin<T>(read.key);
  const data = await readFromNetwork({
    load: read.load,
    save: at.save,
    isCurrent: at.isCurrent,
  });
  at.show(data);
  return data;
}

interface CacheRow {
  body: string;
  saved_at: string;
}

const toStored = <T>(row: CacheRow): Stored<T> => ({
  data: JSON.parse(row.body) as T,
  savedAt: row.saved_at,
});

/** Bản lưu của khóa, hoặc dựng từ bản lưu khác. SQLite lỗi thì coi như chưa có bản lưu. */
async function stored<T>(
  key: string,
  derive: Read<T>['derive'],
  prefixOf: (from: readonly unknown[]) => string,
): Promise<T | undefined> {
  try {
    const d = await localDb();
    const row = await d.getFirstAsync<CacheRow>(
      'SELECT body, saved_at FROM read_cache WHERE key = ?',
      key,
    );
    const own = row ? toStored<T>(row) : undefined;
    if (!derive) return own?.data;
    const prefix = prefixOf(derive.from);
    const others = await d.getAllAsync<CacheRow>(
      'SELECT body, saved_at FROM read_cache WHERE substr(key, 1, ?) = ?',
      prefix.length,
      prefix,
    );
    return derive.pick(
      own,
      others.map((r) => toStored<unknown>(r)),
    );
  } catch {
    return undefined;
  }
}

/**
 * Lưu bản đọc được để dùng khi mất mạng. Lưu lỗi (SQLite bận, đầy bộ nhớ) không làm hỏng lần đọc: dữ liệu mới vẫn
 * trả về, lần đọc sau lưu lại. Trả true khi đã lưu.
 */
async function save(key: string, data: unknown): Promise<boolean> {
  try {
    const d = await localDb();
    await d.runAsync(
      'INSERT OR REPLACE INTO read_cache (key, body, saved_at) VALUES (?, ?, ?)',
      key,
      JSON.stringify(data),
      new Date().toISOString(),
    );
    return true;
  } catch {
    // Bỏ qua: bản lưu chỉ là dự phòng khi mất mạng.
    return false;
  }
}

/** Mọi bản lưu có khóa bắt đầu bằng `from`, của người và HTX đang làm việc. */
export async function savedUnder<T>(from: readonly unknown[]): Promise<T[]> {
  const prefix = readCachePrefix(getUserId(), getHtxId(), from);
  const d = await localDb();
  const rows = await d.getAllAsync<CacheRow>(
    'SELECT body, saved_at FROM read_cache WHERE substr(key, 1, ?) = ?',
    prefix.length,
    prefix,
  );
  return rows.map((r) => toStored<T>(r).data);
}
