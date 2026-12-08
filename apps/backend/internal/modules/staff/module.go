// Package staff là module Cán bộ HTX (BRD v1.8 FN-13; kế hoạch G5 và câu G5-01..20 Diệu duyệt 08/12/2026):
//
//   - Hồ sơ Cán bộ HTX: mã CB-xxxx, họ tên, người liên hệ, SĐT, CCCD, ấp, diện tích phụ trách, ngày vào HTX.
//     SĐT, CCCD duy nhất trong HTX (BR-01, AC-01), che trong danh sách, xem chi tiết thì ghi nhật ký truy cập (BR-04).
//   - Thửa phụ trách có lịch sử theo ngày; một thửa một cán bộ đang phụ trách (BR-06, G5-04).
//   - Tổ: tên, tổ trưởng, thành viên (luồng phụ, G5-05).
//
// Hồ sơ khác tài khoản đăng nhập; tự liên kết khi SĐT trùng tài khoản trong HTX (G5-19). Ngừng làm việc khóa tài
// khoản liên kết (BR-02). Thửa đọc qua htx.Service, kế hoạch trên thửa qua production.Service. Mọi truy vấn lọc theo
// htxID đã qua access.Guard (module staff).
package staff

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Htx là phần hồ sơ HTX module cần (số nông hộ khai báo, thửa); htx.Service thỏa.
type Htx interface {
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
	ListParcels(ctx context.Context, htxID uuid.UUID, status *api.RecordStatus) (api.ParcelList, error)
}

// Plans là phần kế hoạch module cần; production.Service thỏa.
type Plans interface {
	PlansOnParcels(ctx context.Context, htxID uuid.UUID, parcelIDs []uuid.UUID) ([]api.StaffPlan, error)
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
