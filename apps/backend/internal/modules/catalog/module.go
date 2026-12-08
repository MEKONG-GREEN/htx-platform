// Package catalog là danh mục dùng chung do Admin soạn (BRD v1.8 FN-01..FN-05, ADR 0010): mùa vụ, cây trồng và
// giống, vật tư và loại máy, phụ phẩm (thông số kiểm mẫu có lịch sử, bảng giá theo tỉnh), quy trình canh tác có
// phiên bản, loại đất (Q-07).
//
// Dữ liệu không thuộc HTX nào nên repository không nhận htxID (ngoại lệ ghi trong ADR 0010). Route ghi chỉ cho
// Admin nền tảng; route đọc /v1/catalog cho mọi tài khoản đã đăng nhập và chỉ trả mục đang dùng.
package catalog

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New dựng module. now nil là time.Now (test truyền đồng hồ cố định).
func New(pool *pgxpool.Pool, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return NewHandler(newService(&repository{pool: pool}, now))
}
