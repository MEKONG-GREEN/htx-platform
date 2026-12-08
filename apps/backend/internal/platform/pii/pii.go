// Package pii che dữ liệu cá nhân khi hiển thị trong danh sách (Nghị định 13/2023/NĐ-CP): SĐT, CCCD chỉ hiện đầu và
// cuối, kể cả với Admin. Màn chi tiết hiện đầy đủ và ghi nhật ký truy cập (auditlog.Access).
package pii

import "strings"

// MaskPhone giữ 3 số đầu và 3 số cuối, che phần giữa: 0901234567 → 090****567. Chuỗi quá ngắn che hết.
func MaskPhone(s string) string {
	return mask(s, 3, 3)
}

// MaskCitizenID giữ 3 số đầu và 3 số cuối của CCCD 12 số: 079123456789 → 079******789.
func MaskCitizenID(s string) string {
	return mask(s, 3, 3)
}

func mask(s string, head, tail int) string {
	r := []rune(s)
	if len(r) <= head+tail {
		return strings.Repeat("*", len(r))
	}
	return string(r[:head]) + strings.Repeat("*", len(r)-head-tail) + string(r[len(r)-tail:])
}
