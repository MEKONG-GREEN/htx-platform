// Package health là module kiểm tra sống: GET /health (không có tiền tố /v1, không cần đăng nhập).
// Module nhỏ nhất theo mẫu handler → service → repository (docs/conventions.md).
package health

import "github.com/jackc/pgx/v5/pgxpool"

// New dựng module từ pool DB.
func New(pool *pgxpool.Pool) *Handler {
	return NewHandler(NewService(&repository{pool: pool}))
}
