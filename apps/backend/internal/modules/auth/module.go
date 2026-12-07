// Package auth là module đăng nhập theo BRD v1.8: đăng nhập bằng SĐT + mật khẩu (FN-09), quên mật khẩu bằng OTP
// gửi email và đặt mật khẩu mới, kể cả lần đầu dùng mật khẩu tạm (FN-10), xoay vòng refresh token theo máy,
// danh sách HTX kèm vai trò và quyền thực tế.
package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Deps là phụ thuộc của module.
type Deps struct {
	Pool   *pgxpool.Pool
	Tokens *platformauth.Tokens
	Mailer mail.Sender
	Logger *slog.Logger
	// Secret là API_JWT_SECRET; module dẫn ra khóa riêng để băm OTP.
	Secret []byte
	// Dispatch chạy việc gửi email sau khi trả lời; nil là chạy trong goroutine riêng. Test truyền hàm chạy ngay.
	Dispatch func(func())
}

// New dựng module.
func New(d Deps) (*Handler, error) {
	svc, err := newService(&repository{pool: d.Pool}, d.Tokens, d.Mailer, d.Logger, deriveKey(d.Secret, "htx/otp"))
	if err != nil {
		return nil, err
	}
	if d.Dispatch != nil {
		svc.dispatch = d.Dispatch
	}
	return NewHandler(svc, d.Tokens), nil
}

// deriveKey tách khóa theo mục đích từ một bí mật chung.
func deriveKey(secret []byte, purpose string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(purpose))
	return m.Sum(nil)
}
