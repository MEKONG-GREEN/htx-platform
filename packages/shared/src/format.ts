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

/** Đơn giá: 7500n, "kg" → "7.500 đ/kg". Nhận cả đơn vị API dạng "đ/kg"; đơn vị viết thường. */
export function formatVndPer(amount: bigint | number, unit: string): string {
  const u = unit
    .trim()
    .replace(/^(đ|đồng)\//i, '')
    .toLowerCase();
  return u ? `${formatVnd(amount)}/${u}` : formatVnd(amount);
}

/** Ô nhập tiền: chỉ giữ chữ số, nhóm hàng nghìn bằng dấu chấm. "850000" → "850.000"; rỗng giữ rỗng. */
export function groupMoneyInput(value: string | number | bigint | undefined | null): string {
  const digits = String(value ?? '')
    .replace(/\D/g, '')
    .replace(/^0+(?=\d)/, '');
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, '.');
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

/** Việt Nam dùng UTC+7 cố định (không đổi giờ mùa hè). */
const VN_OFFSET_MS = 7 * 3600 * 1000;

/**
 * Ngày hôm nay theo giờ Việt Nam, dạng yyyy-MM-dd (kiểu ngày của API). Không dùng getFullYear() hay
 * toISOString().slice(0, 10): chúng theo múi giờ máy chạy hoặc UTC.
 */
export function todayVn(now: Date = new Date()): string {
  const v = new Date(now.getTime() + VN_OFFSET_MS);
  const pad = (n: number): string => String(n).padStart(2, '0');
  return `${v.getUTCFullYear()}-${pad(v.getUTCMonth() + 1)}-${pad(v.getUTCDate())}`;
}

/** Chuẩn hóa số điện thoại: bỏ khoảng trắng, +84 → 0. */
export function normalizePhone(input: string): string {
  const digits = input.replace(/[\s.-]/g, '');
  return digits.startsWith('+84') ? `0${digits.slice(3)}` : digits;
}

/**
 * SĐT di động Việt Nam (đã chuẩn hóa): 10 số, đầu số 032-039, 052/055/056/058/059, 070/076-079, 081-089, 09x.
 * Giống ValidMobile của backend (internal/platform/auth/validate.go); sửa thì sửa cả hai.
 */
export function isMobilePhone(phone: string): boolean {
  return /^0(3[2-9]|5[25689]|7[06-9]|8[1-9]|9\d)\d{7}$/.test(phone);
}

/** Chữ trên ảnh đại diện: chữ cái đầu của tên gọi (từ cuối họ tên), viết hoa; họ tên trống thì trả chuỗi rỗng. */
export function avatarInitial(fullName: string): string {
  const last = fullName.trim().split(/\s+/).pop() ?? '';
  return last.charAt(0).toLocaleUpperCase('vi');
}
