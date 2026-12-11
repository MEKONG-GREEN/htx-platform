// Package staff là module Thành viên HTX (BRD v1.8 FN-13; kế hoạch G5 và câu G5-01..20 Diệu duyệt 08/12/2026):
//
//   - Hồ sơ Thành viên HTX: mã TV-xxxx, họ tên, người liên hệ, SĐT, CCCD, ấp, diện tích phụ trách, ngày vào HTX.
//     SĐT, CCCD duy nhất trong HTX (BR-01, AC-01), che trong danh sách, xem chi tiết thì ghi nhật ký truy cập (BR-04).
//   - Tổ: tên, tổ trưởng, thành viên (luồng phụ, G5-05).
//
// Thành viên HTX không có tài khoản đăng nhập (G5-01 đổi 09/12). Hệ thống không quản lý thửa (09/12): kế hoạch thành viên
// tham gia đọc qua production.Service. Mọi truy vấn lọc theo htxID đã qua access.Guard (module staff).
package staff

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Htx là phần hồ sơ HTX module cần (số nông hộ khai báo); htx.Service thỏa.
type Htx interface {
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
}

// Plans là phần kế hoạch module cần; production.Service thỏa.
type Plans interface {
	PlansOfMember(ctx context.Context, htxID, staffID uuid.UUID) ([]api.StaffPlan, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now.
type Deps struct {
	Pool  *pgxpool.Pool
	Htx   Htx
	Plans Plans
	Now   func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, htx: d.Htx, plans: d.Plans, now: d.Now}}
}
