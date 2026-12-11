package auth

import (
	"regexp"
	"strings"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

var otpRe = regexp.MustCompile(`^\d{6}$`)

// Kiểm SĐT, email, mật khẩu dùng chung với module tài khoản (internal/platform/auth).
var (
	normalizePhone   = platformauth.NormalizePhone
	normalizeEmail   = platformauth.NormalizeEmail
	checkNewPassword = platformauth.CheckNewPassword
)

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
	return loginID{phone: p}, platformauth.ValidPhone(p)
}

func checkDeviceID(id *string) []api.FieldError {
	if id != nil && (*id == "" || len(*id) > 100) {
		return []api.FieldError{{Path: "deviceId", Message: "Mã máy dài 1–100 ký tự"}}
	}
	return nil
}
