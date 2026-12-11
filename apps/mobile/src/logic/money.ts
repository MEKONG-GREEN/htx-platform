import { formatVnd, formatVndPer, groupMoneyInput as groupDigits, vi } from '@htx/shared';

/**
 * Hiển thị và nhập tiền (đồng, số nguyên). API truyền tiền dạng chuỗi số nguyên; mọi phép tính bằng bigint, không
 * dùng số thực. Một chỗ duy nhất cho tiền đủ ("12.400.000 đ"), đơn giá ("7.500 đ/kg"), tiền gọn ("96,5 tr") và ô nhập.
 */

const toBig = (s: string | bigint) => (typeof s === 'bigint' ? s : BigInt(s));

/** Tiền đủ: "12.400.000 đ", âm "-12.400.000 đ". */
export const money = (s: string | bigint) => formatVnd(toBig(s));

/**
 * Đơn giá: "7.500 đ/kg". `unit` là đơn vị hàng ("kg") hoặc đơn vị giá có sẵn "đ/kg" (hợp đồng); không có đơn vị thì
 * ghi tiền đủ.
 */
export function unitPrice(price: string | bigint, unit: string): string {
  const u = unit.trim().replace(/^(đ|đồng)\s*\/\s*/i, '');
  return u && u !== 'đ' ? formatVndPer(toBig(price), u) : money(price);
}

/** Số nguyên có dấu chấm ngăn nghìn: 1234567n → "1.234.567". */
const group = (n: bigint) => n.toString().replace(/\B(?=(\d{3})+(?!\d))/g, '.');

/**
 * Tiền gọn cho thẻ, cột, dòng danh sách: dưới 1 triệu ghi đủ ("500.000 đ"); từ 1 triệu "96,5 tr"; từ 1 tỷ "1,2 tỷ".
 * `long` ghi "96,5 triệu đ", "1,2 tỷ đ" cho ô tổng. Một chữ số lẻ, làm tròn nửa lên (theo trị tuyệt đối) bằng bigint.
 */
export function compactMoney(s: string | bigint, long = false): string {
  const n = toBig(s);
  const abs = n < 0n ? -n : n;
  if (abs < 1_000_000n) return formatVnd(n);
  const unit = abs >= 1_000_000_000n ? 1_000_000_000n : 1_000_000n;
  const tenths = (abs * 10n + unit / 2n) / unit;
  const frac = tenths % 10n;
  const v = `${n < 0n ? '-' : ''}${group(tenths / 10n)}${frac === 0n ? '' : `,${frac}`}`;
  if (unit === 1_000_000_000n) return long ? vi.report.billionLong(v) : vi.report.billion(v);
  return long ? vi.report.millionLong(v) : vi.report.million(v);
}

/** Tiền gõ tay: chỉ chữ số, bỏ dấu chấm, khoảng trắng phân cách ("850.000" → 850000n). */
export function parseMoney(s: string): bigint | null {
  const v = s.trim().replace(/[.\s]/g, '');
  return /^\d{1,15}$/.test(v) ? BigInt(v) : null;
}

/** Tối đa 15 chữ số như parseMoney. */
const MAX_DIGITS = 15;

/**
 * Ô nhập tiền khi đang gõ: giữ chữ số, bỏ số 0 thừa ở đầu, chấm ngăn nghìn ("850000" → "850.000"). Không có phần
 * thập phân; dấu phẩy, chữ cái bị bỏ. Gửi API thì đọc lại bằng `moneyValue` (chuỗi số nguyên trơn).
 */
export function groupMoneyInput(s: string): string {
  return groupDigits(
    s
      .replace(/\D/g, '')
      .replace(/^0+(?=\d)/, '')
      .slice(0, MAX_DIGITS),
  );
}

/** Giá trị ô nhập tiền gửi API: "850.000" → "850000"; ô sai hoặc rỗng → "" để kiểm form báo lỗi. */
export function moneyValue(s: string): string {
  const v = parseMoney(s);
  return v === null ? '' : v.toString();
}
