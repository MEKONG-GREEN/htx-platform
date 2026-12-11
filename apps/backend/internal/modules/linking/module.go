// Package linking là module Liên kết HTX (BRD v1.8 FN-26, FN-27, FN-07 B4; kế hoạch G7, câu G7-11..21 theo đề xuất,
// G7-12 nội dung tab XemLienKet theo đề xuất, Diệu chốt 08/12/2026):
//
//   - Liên kết một chiều "HTX xin xem (viewer) xem dữ liệu HTX có dữ liệu (owner)" (BR-01). Quản lý HTX viewer gửi
//     yêu cầu; Quản lý HTX owner đồng ý (chỉ bớt loại dữ liệu, đổi thời hạn) hoặc từ chối; Admin duyệt (chỉ bớt,
//     BR-04; hiệu lực từ ngày duyệt) hoặc từ chối có lý do; Admin thu hồi là mất quyền ngay (AC-01). Admin cũng tạo
//     liên kết hiệu lực ngay.
//   - Hết hạn tính theo ends_on lúc đọc (FN-27 AC-02). Mỗi cặp chỉ một liên kết đang chờ hoặc đang chạy (G7-19).
//     "Xin thêm dữ liệu" là yêu cầu con, duyệt xong gộp vào liên kết cũ, giữ thời hạn cũ (G7-16).
//   - Xem dữ liệu (FN-07 BR-03): liên kết đang chạy, hai HTX còn bật module, Admin đã chọn HTX owner cho người xem,
//     người xem có quyền Xem module Liên kết HTX, loại dữ liệu nằm trong liên kết. Dữ liệu HTX owner chỉ đọc qua
//     Service của module production, inventory, sales, qr; module khác vẫn lọc theo htx_id của người gọi.
package linking

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/sales"
)

// Managers trả Quản lý HTX đang hoạt động để báo tin; htx.Service thỏa.
type Managers interface {
	ManagerIDs(ctx context.Context, htxID uuid.UUID) ([]uuid.UUID, error)
}

// Plans là số liệu kế hoạch, nhật ký, sản lượng; production.Service thỏa.
type Plans interface {
	CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error)
	LinkFacts(ctx context.Context, htxID, seasonID uuid.UUID, today time.Time) (production.LinkFacts, error)
}

// Materials là giá nhập vật tư; inventory.Service thỏa.
type Materials interface {
	RecentPrices(ctx context.Context, htxID uuid.UUID, since time.Time) ([]inventory.MaterialPrice, error)
}

// Sales là giá bán theo hợp đồng; sales.Service thỏa.
type Sales interface {
	RecentPrices(ctx context.Context, htxID uuid.UUID) ([]sales.SalePrice, error)
}

// Lots là lô có mã QR; qr.Service thỏa.
type Lots interface {
	List(ctx context.Context, htxID uuid.UUID, q *string) (api.QrContractList, error)
}

// Notifier tạo thông báo; notification.Service thỏa. Nil là không gửi.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now, Logger nil là slog.Default().
type Deps struct {
	Pool      *pgxpool.Pool
	Managers  Managers
	Plans     Plans
	Materials Materials
	Sales     Sales
	Lots      Lots
	Notify    Notifier
	Logger    *slog.Logger
	Now       func() time.Time
	// WebURL: gốc trang web công khai, dựng link truy xuất /t/{mã} cho tab Truy xuất QR.
	WebURL string
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, managers: d.Managers, plans: d.Plans, materials: d.Materials,
		sales: d.Sales, lots: d.Lots, notify: d.Notify, logger: d.Logger, now: d.Now, web: d.WebURL}}
}
