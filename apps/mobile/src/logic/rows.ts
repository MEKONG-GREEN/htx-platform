/**
 * Khóa ổn định cho danh sách dòng thêm, xóa được (vật tư, máy trong nhật ký). Không dùng số thứ tự làm key: xóa dòng
 * giữa thì ô chọn của dòng dưới nhận nhầm trạng thái (chữ đang tìm, focus) của dòng vừa xóa.
 */

/** Khớp số khóa với số dòng: thiếu thì thêm khóa mới ở cuối, thừa thì bỏ bớt ở cuối. */
export function fitKeys(keys: readonly string[], count: number, make: () => string): string[] {
  if (keys.length === count) return [...keys];
  if (keys.length > count) return keys.slice(0, count);
  return [...keys, ...Array.from({ length: count - keys.length }, make)];
}

/** Bỏ khóa của dòng thứ i (gọi cùng lúc với việc xóa dòng đó khỏi giá trị). */
export const withoutKey = (keys: readonly string[], i: number): string[] =>
  keys.filter((_, j) => j !== i);
