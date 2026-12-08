// Package htx là module Admin quản lý HTX và bật/tắt module (BRD v1.8 FN-06, ADR 0011): tạo, sửa, ngừng hoạt động
// HTX; 3 module lõi luôn bật. Route chỉ cho Admin nền tảng.
//
// HTX là gốc của dữ liệu nghiệp vụ nên repository nhận id HTX từ path (không từ header X-Htx-Id); danh sách HTX
// không lọc theo HTX nào (ADR 0011).
package htx

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New dựng module. now nil là time.Now (test truyền đồng hồ cố định).
func New(pool *pgxpool.Pool, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return NewHandler(&service{repo: &repository{pool: pool}, now: now})
}
