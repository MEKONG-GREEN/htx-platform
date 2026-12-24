import type {
  CollectionList,
  CollectionStatus,
  CollectionTicket,
  ContractList,
  ContractTab,
  DiaryStepDetail,
  DiaryStepList,
} from '@htx/api-client';
import { fold } from './report';

/** Bản lưu trên máy kèm lúc lưu (ISO, UTC). */
export interface Stored<T> {
  data: T;
  savedAt: string;
}

const newest = <T>(items: readonly Stored<T>[]): Stored<T> | undefined =>
  items.reduce<Stored<T> | undefined>((a, b) => (a && a.savedAt >= b.savedAt ? a : b), undefined);

/**
 * Chi tiết bước nhật ký khi mất mạng: danh sách bước đã có đủ nội dung bước, chỉ thiếu ảnh. Lấy nội dung từ bản lưu mới
 * nhất (bản chi tiết mở từ lâu mang updatedAt cũ, sửa trên đó sẽ bị báo xung đột oan), ảnh từ bản chi tiết nếu có.
 */
export function stepDetailFrom(
  own: Stored<DiaryStepDetail> | undefined,
  lists: readonly Stored<DiaryStepList>[],
  id: string,
): DiaryStepDetail | undefined {
  const list = newest(lists.filter((l) => l.data.steps.some((s) => s.id === id)));
  if (!list || (own && own.savedAt >= list.savedAt)) return own?.data;
  const step = list.data.steps.find((s) => s.id === id);
  if (!step) return own?.data;
  return { plan: list.data.plan, step, photos: own?.data.photos ?? [] };
}

/** Phiếu thu gom khi mất mạng: danh sách trả đủ nội dung phiếu, lấy bản lưu mới nhất. */
export function ticketFrom(
  own: Stored<CollectionTicket> | undefined,
  lists: readonly Stored<CollectionList>[],
  id: string,
): CollectionTicket | undefined {
  const list = newest(lists.filter((l) => l.data.items.some((t) => t.id === id)));
  if (!list || (own && own.savedAt >= list.savedAt)) return own?.data;
  return list.data.items.find((t) => t.id === id);
}

/** Khớp ô tìm kiếm: chứa chữ đã gõ, không phân biệt dấu và hoa thường. */
const matches = (q: string, ...fields: string[]) => {
  const needle = fold(q.trim());
  return needle === '' || fields.some((f) => fold(f).includes(needle));
};

/** Tab "Đã xong" gồm cả phiếu Kết thúc – không nhập kho, như máy chủ. */
const ticketInTab = (t: CollectionTicket, tab: CollectionStatus) =>
  t.status === tab || (tab === 'done' && t.status === 'ended');

/** Lọc thu gom theo ô tìm kiếm và tab trên danh sách đầy đủ đã lưu. */
export function filterCollections(
  all: CollectionList,
  q: string,
  tab: CollectionStatus | null,
): CollectionList {
  const found = all.items.filter((t) => matches(q, t.staffName, t.code));
  const count = (s: CollectionStatus) => found.filter((t) => ticketInTab(t, s)).length;
  const items = tab ? found.filter((t) => ticketInTab(t, tab)) : found;
  return {
    ...all,
    items,
    total: items.length,
    counts: q.trim()
      ? {
          all: found.length,
          waitingWeigh: count('waiting_weigh'),
          waitingReview: count('waiting_review'),
          done: count('done'),
        }
      : all.counts,
  };
}

/** Lọc hợp đồng theo ô tìm kiếm và tab trên danh sách đầy đủ đã lưu. */
export function filterContracts(
  all: ContractList,
  q: string,
  tab: ContractTab | null,
): ContractList {
  const found = all.items.filter((c) => matches(q, c.code, c.buyerName));
  const count = (s: ContractTab) => found.filter((c) => c.status === s).length;
  const items = tab ? found.filter((c) => c.status === tab) : found;
  return {
    ...all,
    items,
    total: items.length,
    counts: q.trim()
      ? {
          all: found.length,
          pending: count('pending'),
          signed: count('signed'),
          completed: count('completed'),
        }
      : all.counts,
  };
}

/**
 * Số ảnh của bước để chặn quá số ảnh tối đa. Mất mạng mà chưa có danh sách ảnh thì cộng số ảnh máy chủ đã đếm với ảnh
 * đang chờ trên máy.
 */
export function photoTotal(p: {
  listed: number;
  shown: number;
  waiting: number;
  /** Trong số đang chờ, ảnh máy chủ chưa đếm. */
  undeclared: number;
  counted: number;
}): number {
  if (p.listed === 0 && p.counted > 0) return p.counted + p.undeclared;
  return Math.max(p.listed, p.shown + p.waiting);
}
