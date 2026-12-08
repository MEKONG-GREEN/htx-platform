// Package report là module Báo cáo HTX (BRD v1.8 FN-30; kế hoạch G8 và câu G8-01..14 Diệu duyệt 08/12/2026).
//
// Mọi báo cáo chỉ đọc, tính từ dữ liệu gốc (BR-01): kế hoạch, nhật ký, đợt thu, hợp đồng, phiếu kho, phiếu dịch vụ,
// phiếu thu gom. "Theo Cán bộ HTX phụ trách" dựa trên thửa của kế hoạch và người phụ trách thửa trong thời gian kế
// hoạch (BR-05, FN-13 BR-06). Vụ đã chốt: dữ liệu gốc bị khóa sau chốt, chỉ đổi qua phiếu điều chỉnh, nên tính trực
// tiếp ra đúng "số lúc chốt + phiếu điều chỉnh" (BR-06).
//
// Mọi truy vấn lọc theo htxID đã qua access.Guard (module report).
package report

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
)

// Seasons là phần kế hoạch sản xuất module cần; production.Service thỏa.
type Seasons interface {
	SeasonWindow(ctx context.Context, htxID, seasonID uuid.UUID) (api.SeasonWindow, error)
	ReportSeasons(ctx context.Context, htxID uuid.UUID) (api.ReportSeasons, error)
}

// Straw trả kg/cuộn rơm theo danh mục; sales.Service thỏa.
type Straw interface {
	StrawKgPerRoll(ctx context.Context, on time.Time) (*string, error)
}

// Staff trả tài khoản của Cán bộ HTX để gửi nhắc; staff.Service thỏa.
type Staff interface {
	UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

// Notifier tạo thông báo; notification.Service thỏa.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now.
type Deps struct {
	Pool    *pgxpool.Pool
	Seasons Seasons
	Straw   Straw
	Staff   Staff
	Notify  Notifier
	Now     func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{pool: d.Pool, seasons: d.Seasons, straw: d.Straw, staff: d.Staff, notify: d.Notify, now: d.Now}}
}
