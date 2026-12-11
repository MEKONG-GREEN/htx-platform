package admindata

import (
	"strings"
)

// csvSafe chặn chèn công thức khi Admin mở tệp CSV bằng Excel: ô chữ bắt đầu bằng = + - @ tab hoặc CR (do HTX nhập,
// vd tên vật tư, tên bên mua, SĐT "+84 90…") được thêm dấu ' phía trước để Excel hiểu là chữ. Số thập phân thường
// (vd -12.5, +7) giữ nguyên để không hỏng dữ liệu; ô chỉ có một ký tự "-" hoặc "+" (dấu ô trống) giữ nguyên vì Excel
// hiểu là chữ. Dạng số lạ như "+Inf", "-0x1p-2" vẫn thêm dấu ' vì Excel sẽ tính như công thức.
func csvSafe(v string) string {
	if v == "" || v == "-" || v == "+" || !strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return v
	}
	if plainDecimal(v) {
		return v
	}
	return "'" + v
}

// plainDecimal báo v là số thập phân viết thường: dấu + hoặc - tùy chọn, chữ số, nhiều nhất một dấu chấm, có ít nhất
// một chữ số. Không nhận Inf, NaN, số mũ, hệ 16 hay dấu cách.
func plainDecimal(v string) bool {
	if v != "" && (v[0] == '+' || v[0] == '-') {
		v = v[1:]
	}
	digits, dots := 0, 0
	for i := 0; i < len(v); i++ {
		switch c := v[i]; {
		case c >= '0' && c <= '9':
			digits++
		case c == '.':
			dots++
		default:
			return false
		}
	}
	return digits > 0 && dots <= 1
}
