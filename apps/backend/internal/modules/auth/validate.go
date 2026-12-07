package auth

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

var (
	phoneRe = regexp.MustCompile(`^0\d{9}$`)
	otpRe   = regexp.MustCompile(`^\d{6}$`)
)

// normalizePhone bỏ dấu cách, chấm, gạch ngang và đổi +84 thành 0, giống normalizePhone của packages/shared.
func normalizePhone(in string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) || r == '.' || r == '-' {
			return -1
		}
		return r
	}, in)
	if rest, ok := strings.CutPrefix(s, "+84"); ok {
		return "0" + rest
	}
	return s
}

// loginID là tên đăng nhập đã chuẩn hóa: số điện thoại hoặc email (FN-10 nhận cả hai).
type loginID struct {
	phone string
	email string
}

// parseLogin đọc SĐT hoặc email. Có "@" thì là email (chữ thường), còn lại là SĐT 10 số.
func parseLogin(in string) (loginID, bool) {
	in = strings.TrimSpace(in)
	if strings.Contains(in, "@") {
		e, ok := normalizeEmail(in)
		return loginID{email: e}, ok
	}
	p := normalizePhone(in)
	return loginID{phone: p}, phoneRe.MatchString(p)
}

// normalizeEmail trả email chữ thường; email lưu DB cũng ở dạng này (ràng buộc user_email_lowercase).
func normalizeEmail(in string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(in))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 {
		return "", false
	}
	return e, true
}

// checkNewPassword theo BRD FN-10 BR-01: ít nhất 8 ký tự, có cả chữ và số.
func checkNewPassword(field, pw string) []api.FieldError {
	n := utf8.RuneCountInString(pw)
	var letter, digit bool
	for _, r := range pw {
		switch {
		case unicode.IsLetter(r):
			letter = true
		case unicode.IsDigit(r):
			digit = true
		}
	}
	switch {
	case n < 8 || n > 128:
		return []api.FieldError{{Path: field, Message: "Mật khẩu phải có từ 8 đến 128 ký tự"}}
	case !letter || !digit:
		return []api.FieldError{{Path: field, Message: "Mật khẩu phải có cả chữ và số"}}
	}
	return nil
}

func checkDeviceID(id *string) []api.FieldError {
	if id != nil && (*id == "" || len(*id) > 100) {
		return []api.FieldError{{Path: "deviceId", Message: "Mã máy dài 1–100 ký tự"}}
	}
	return nil
}
