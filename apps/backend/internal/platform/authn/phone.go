package authn

import (
	"regexp"
	"strings"
)

var phoneRe = regexp.MustCompile(`^0\d{9}$`)

// NormalizePhone chuẩn hóa số điện thoại như normalizePhone của packages/shared: bỏ dấu cách, chấm, gạch ngang;
// +84 thành 0. ok = false khi kết quả không đủ 10 số bắt đầu bằng 0.
func NormalizePhone(input string) (phone string, ok bool) {
	p := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '\v', '\f', '.', '-':
			return -1
		}
		return r
	}, input)
	if rest, found := strings.CutPrefix(p, "+84"); found {
		p = "0" + rest
	}
	return p, phoneRe.MatchString(p)
}
