package account

import "testing"

// Ô Mã HTX nhận cả số ĐKKD gõ tay lẫn dòng "<số ĐKKD> - <tên HTX>" chọn từ danh sách.
func TestHtxCode(t *testing.T) {
	cases := map[string]string{
		"DK-A":                       "DK-A",
		"DK-A - HTX Thử A":           "DK-A",
		"1800123456 - HTX Tân - Phú": "1800123456",
		"":                           "",
	}
	for in, want := range cases {
		if got := htxCode(in); got != want {
			t.Errorf("htxCode(%q) = %q, muốn %q", in, got, want)
		}
	}
}
