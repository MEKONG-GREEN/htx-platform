package auth

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"net/mail"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

var phoneRe = regexp.MustCompile(`^0\d{9}$`)

// NormalizePhone bỏ dấu cách, chấm, gạch ngang và đổi +84 thành 0, giống normalizePhone của packages/shared.
func NormalizePhone(in string) string {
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

// ValidPhone cho biết SĐT đã chuẩn hóa đủ 10 số, bắt đầu bằng 0 (tên đăng nhập, FN-09 BR-01).
func ValidPhone(phone string) bool {
	return phoneRe.MatchString(phone)
}

// NormalizeEmail trả email chữ thường; email lưu DB cũng ở dạng này (ràng buộc user_email_lowercase).
func NormalizeEmail(in string) (string, bool) {
	e := strings.ToLower(strings.TrimSpace(in))
	a, err := mail.ParseAddress(e)
	if err != nil || a.Address != e || len(e) > 254 {
		return "", false
	}
	return e, true
}

// CheckNewPassword theo BRD FN-10 BR-01, FN-08 BR-07: ít nhất 8 ký tự, có cả chữ và số.
func CheckNewPassword(field, pw string) []api.FieldError {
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

// passwordAlphabet bỏ ký tự dễ nhầm khi đọc cho người dùng (0/O, 1/l/I).
const (
	passwordLetters = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ"
	passwordDigits  = "23456789"
)

// RandomPassword sinh mật khẩu 10 ký tự (crypto/rand) có cả chữ và số, đọc dễ để Admin giao cho người dùng
// (FN-08 "Tạo ngẫu nhiên") hoặc gửi làm mật khẩu tạm.
func RandomPassword() (string, error) {
	const n = 10
	all := passwordLetters + passwordDigits
	pick := func(set string) (byte, error) {
		i, err := rand.Int(rand.Reader, big.NewInt(int64(len(set))))
		if err != nil {
			return 0, fmt.Errorf("auth: sinh mật khẩu: %w", err)
		}
		return set[i.Int64()], nil
	}
	buf := make([]byte, n)
	for i := range buf {
		set := all
		switch i {
		case 0:
			set = passwordLetters
		case 1:
			set = passwordDigits
		}
		b, err := pick(set)
		if err != nil {
			return "", err
		}
		buf[i] = b
	}
	// Trộn để chữ và số bắt buộc không luôn ở đầu.
	for i := n - 1; i > 0; i-- {
		j, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", fmt.Errorf("auth: sinh mật khẩu: %w", err)
		}
		buf[i], buf[j.Int64()] = buf[j.Int64()], buf[i]
	}
	return string(buf), nil
}
