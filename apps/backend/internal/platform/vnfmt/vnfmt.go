// Package vnfmt định dạng số và tiền kiểu Việt Nam cho chữ gửi người dùng (email, PDF, câu báo lỗi) và ô Excel.
package vnfmt

import "strconv"

// Int nhóm hàng nghìn bằng dấu chấm: 1800000 → "1.800.000", -5000 → "-5.000".
func Int(n int64) string {
	s := strconv.FormatInt(n, 10)
	sign := ""
	if s[0] == '-' {
		sign, s = "-", s[1:]
	}
	out := make([]byte, 0, len(s)+len(s)/3)
	for i := range len(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, s[i])
	}
	return sign + string(out)
}

// VND là số tiền đồng đầy đủ: 12400000 → "12.400.000 đ".
func VND(n int64) string { return Int(n) + " đ" }

// MoneyCell đổi tiền dạng chuỗi số nguyên (kiểu Money của API) thành số cho ô Excel, để cột tính tổng được;
// chuỗi rỗng hoặc sai dạng giữ nguyên.
func MoneyCell(s string) any {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return s
	}
	return n
}
