/**
 * Đọc số thập phân người dùng gõ trong form Admin (cách viết Việt Nam: dấu chấm hàng nghìn, dấu phẩy số lẻ), trả chuỗi số
 * dạng API ("12.5"). Dạng chỉ có một nhóm ba chữ số sau dấu chấm ("12.500", "1.000") không rõ là hàng nghìn hay số lẻ:
 * trả ambiguous để form báo người dùng viết lại, không lưu nhầm 12,5 thành 12500 (hay ngược lại) mà không ai biết.
 */
export function readDecimalInput(raw: string | undefined): {
  value: string | undefined;
  ambiguous: boolean;
} {
  if (raw === undefined) return { value: undefined, ambiguous: false };
  const s = raw.replace(/\s/g, '');
  if (s === '') return { value: undefined, ambiguous: false };
  // Có dấu phẩy: dấu phẩy là số lẻ, dấu chấm là hàng nghìn.
  if (s.includes(',')) return { value: s.replace(/\./g, '').replace(',', '.'), ambiguous: false };
  // Nhiều nhóm hàng nghìn ("1.000.000"): số lẻ không thể có hai dấu chấm.
  if (/^\d{1,3}(\.\d{3}){2,}$/.test(s)) return { value: s.replace(/\./g, ''), ambiguous: false };
  if (/^\d{1,3}\.\d{3}$/.test(s)) return { value: undefined, ambiguous: true };
  return { value: s, ambiguous: false };
}
