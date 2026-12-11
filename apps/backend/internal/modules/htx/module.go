// Package htx là module HTX:
//
//   - Phía Admin (BRD v1.8 FN-06, ADR 0011): tạo, sửa, ngừng hoạt động HTX; 3 module lõi luôn bật. Route
//     /v1/admin/htx chỉ cho Admin nền tảng; repository nhận id HTX từ path, danh sách HTX không lọc theo HTX nào.
//   - Phía HTX tự khai (FN-12): điều khoản, hồ sơ, tổng diện tích có phiên bản. Route /v1/htx lấy
//     HTX từ header X-Htx-Id đã qua access.Guard; mọi truy vấn lọc theo htxID.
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
