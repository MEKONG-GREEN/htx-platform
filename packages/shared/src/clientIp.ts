/**
 * IP trình duyệt lấy từ header của request đến máy chủ web (Next.js), để chuyển tiếp sang API qua
 * X-Forwarded-For: API giới hạn lượt gọi theo IP người dùng, không theo IP máy chủ web.
 * Chỉ nhận IPv4/IPv6 đúng cú pháp nên giá trị lạ (chèn header, danh sách, cổng) bị bỏ.
 */

/** Đọc một header theo tên; trả null khi không có (khớp `Headers.get`). */
export type HeaderLookup = { get(name: string): string | null };

const IPV4_PART = /^(25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/;
const IPV6_GROUP = /^[0-9a-fA-F]{1,4}$/;
const IPV6_GROUPS = 8;

export function isIPv4(value: string): boolean {
  const parts = value.split('.');
  return parts.length === 4 && parts.every((p) => IPV4_PART.test(p));
}

export function isIPv6(value: string): boolean {
  const halves = value.split('::');
  if (halves.length > 2) return false;
  const groups = halves.map((h) => (h === '' ? [] : h.split(':')));
  const all = groups.flat();
  // Đuôi IPv4 (::ffff:1.2.3.4) tính bằng 2 nhóm.
  const last = all.at(-1);
  const tailV4 = last !== undefined && last.includes('.');
  if (tailV4 && !isIPv4(last)) return false;
  const hex = tailV4 ? all.slice(0, -1) : all;
  if (!hex.every((g) => IPV6_GROUP.test(g))) return false;
  const count = hex.length + (tailV4 ? 2 : 0);
  return halves.length === 2 ? count < IPV6_GROUPS : count === IPV6_GROUPS;
}

/** Trả IP đã bỏ khoảng trắng nếu đúng cú pháp IPv4/IPv6, ngược lại undefined. */
export function parseIp(raw: string | null | undefined): string | undefined {
  const value = raw?.trim();
  if (!value) return undefined;
  return isIPv4(value) || isIPv6(value) ? value : undefined;
}

/**
 * IP người dùng: mục đầu của x-forwarded-for, không có thì x-real-ip. Không hợp lệ thì undefined.
 * Chỉ tin được khi máy chủ web đứng sau reverse proxy ghi đè X-Forwarded-For (xem apps/web/src/lib/api.ts).
 */
export function clientIpFromHeaders(headers: HeaderLookup): string | undefined {
  const forwarded = headers.get('x-forwarded-for');
  if (forwarded !== null && forwarded.trim() !== '') return parseIp(forwarded.split(',')[0]);
  return parseIp(headers.get('x-real-ip'));
}
