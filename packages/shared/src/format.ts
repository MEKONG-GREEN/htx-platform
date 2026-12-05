/**
 * Định dạng hiển thị kiểu Việt Nam. Dữ liệu lưu UTC; chỉ đổi sang giờ Việt Nam khi hiển thị.
 */
export const VN_TIME_ZONE = 'Asia/Ho_Chi_Minh';

const numberFmt = new Intl.NumberFormat('vi-VN', { maximumFractionDigits: 2 });
const dateFmt = new Intl.DateTimeFormat('vi-VN', {
  timeZone: VN_TIME_ZONE,
  day: '2-digit',
  month: '2-digit',
  year: 'numeric',
});
const timeFmt = new Intl.DateTimeFormat('vi-VN', {
  timeZone: VN_TIME_ZONE,
  hour: '2-digit',
  minute: '2-digit',
  hour12: false,
});

/** Tiền lưu bằng số nguyên đồng (bigint). 12400000n → "12.400.000 đ". */
export function formatVnd(amount: bigint | number): string {
  const n = typeof amount === 'bigint' ? amount : BigInt(Math.trunc(amount));
  const sign = n < 0n ? '-' : '';
  const digits = (n < 0n ? -n : n).toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.');
  return `${sign}${digits} đ`;
}

/** Số lượng, diện tích (Decimal truyền dạng chuỗi). "86.5" → "86,5". */
export function formatNumber(value: string | number): string {
  return numberFmt.format(typeof value === 'string' ? Number(value) : value);
}

export function formatArea(hectares: string | number): string {
  return `${formatNumber(hectares)} ha`;
}

/** dd/MM/yyyy theo giờ Việt Nam. */
export function formatDate(value: Date | string): string {
  return dateFmt.format(typeof value === 'string' ? new Date(value) : value);
}

/** HH:mm dd/MM/yyyy theo giờ Việt Nam. */
export function formatDateTime(value: Date | string): string {
  const d = typeof value === 'string' ? new Date(value) : value;
  return `${timeFmt.format(d)} ${dateFmt.format(d)}`;
}

/** Chuẩn hóa số điện thoại: bỏ khoảng trắng, +84 → 0. */
export function normalizePhone(input: string): string {
  const digits = input.replace(/[\s.-]/g, '');
  return digits.startsWith('+84') ? `0${digits.slice(3)}` : digits;
}
