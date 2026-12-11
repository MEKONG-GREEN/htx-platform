// Package notification là thông báo, nhắc việc của người dùng app (BRD v1.8 FN-28 luồng phụ): tab Tất cả / Chưa
// đọc, "Đọc tất cả", bấm mở đúng màn. Mỗi người chỉ thấy thông báo của mình trong HTX đang làm việc.
//
// Các module nghiệp vụ (G4–G7) tạo thông báo qua Service.Create; G3 chưa có nguồn nên danh sách thường rỗng.
package notification

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// New dựng module. now nil là time.Now.
func New(pool *pgxpool.Pool, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	return &Handler{svc: &service{repo: &repository{pool: pool}, now: now}}
}
