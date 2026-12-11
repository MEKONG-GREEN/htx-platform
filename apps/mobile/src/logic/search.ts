import { fold } from './report';

/**
 * Lọc danh sách chọn theo chữ người dùng gõ (gợi ý khi gõ): không phân biệt dấu, hoa thường; khớp mọi từ đã gõ ở bất
 * kỳ vị trí nào của nhãn. Chữ trống thì giữ nguyên danh sách.
 */
export function filterByText<T extends { label: string }>(items: readonly T[], query: string): T[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [...items];
  return items.filter((it) => {
    const label = fold(it.label);
    return words.every((w) => label.includes(w));
  });
}
