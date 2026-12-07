// Package logging dựng logger slog dùng chung. Không ghi SĐT, CCCD, mật khẩu, OTP, token, URL DB vào log.
package logging

import (
	"io"
	"log/slog"
)

// New trả logger JSON (production, test) hoặc dạng chữ dễ đọc (development).
func New(w io.Writer, level slog.Level, env string) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if env == "development" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}
