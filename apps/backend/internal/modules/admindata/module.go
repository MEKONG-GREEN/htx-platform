// Package admindata là phần phân tích của Admin nền tảng (BRD v1.8; kế hoạch G8 Diệu duyệt 08/12/2026):
//   - FN-31 Dữ liệu theo module mọi HTX: chỉ xem, lọc, tab đếm, xuất Excel/CSV, "Yêu cầu HTX xem lại", mức độ đầy
//     đủ dữ liệu (Mục IV.5);
//   - FN-32 Bảng điều khiển Admin và tab Tổng quan của chi tiết HTX;
//   - màn Admin xem góp ý quy trình (dời từ G4, G8-13).
//
// Admin đọc chéo mọi HTX nên truy vấn chỉ lọc htx_id khi Admin chọn "Đổi HTX". Module không có thao tác sửa dữ liệu
// HTX (BR-01). SĐT, CCCD luôn che (BR-03); xem chi tiết, xuất tệp thì ghi nhật ký truy cập.
package admindata

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Seasons trả mùa vụ đang chạy theo khung chuẩn của Admin; production.Service thỏa (htxID uuid.Nil là khung chuẩn).
type Seasons interface {
	CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error)
}

// Notifier tạo thông báo trong app; notification.Service thỏa.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Files trả link xem ảnh nhật ký; storage.S3 thỏa. Nil thì chi tiết bước không có link ảnh.
type Files interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now; Dispatch nil là chạy goroutine.
type Deps struct {
	Pool     *pgxpool.Pool
	Seasons  Seasons
	Notify   Notifier
	Mailer   mail.Sender
	Files    Files
	Logger   *slog.Logger
	Now      func() time.Time
	Dispatch func(func())
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	if d.Dispatch == nil {
		d.Dispatch = func(f func()) { go f() }
	}
	return &Handler{svc: &service{pool: d.Pool, seasons: d.Seasons, notify: d.Notify, mailer: d.Mailer, files: d.Files,
		logger: d.Logger, now: d.Now, dispatch: d.Dispatch}}
}

type service struct {
	pool     *pgxpool.Pool
	seasons  Seasons
	notify   Notifier
	mailer   mail.Sender
	files    Files
	logger   *slog.Logger
	now      func() time.Time
	dispatch func(func())
}
