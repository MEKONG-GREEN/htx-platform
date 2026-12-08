// Package task là module Công việc (BRD v1.8 FN-25; kế hoạch G7 và câu G7-01..22, Diệu chốt 08/12/2026):
//
//   - Giao việc cho một Cán bộ HTX đang hoạt động có tài khoản hoặc một tổ (BR-03, G7-02); giao cho tổ thì mọi thành
//     viên có tài khoản thấy việc, một người gửi kết quả.
//   - Trạng thái (BR-01): Mới giao → Đã nhận → Đang làm → Chờ duyệt → Đã duyệt; Yêu cầu làm lại → Đang làm; Đã hủy.
//     "Quá hạn" là nhãn. SuaGiaoViec có chip Tiến độ Mới giao / Đang làm / Xong theo thiết kế (G7-04).
//   - Người nhận: Đã nhận, gửi kết quả (ảnh tối đa 5, số liệu, ghi chú; BR-02, G7-07). Người giao hoặc Quản lý HTX:
//     Duyệt xong hoặc Yêu cầu làm lại có lý do (G7-08).
//   - Thông báo trong app ngay khi giao, gửi kết quả, duyệt, hủy (AC-01); nhắc trước hạn 1 ngày và báo quá hạn bằng job
//     định kỳ (Reminders, G7-10).
//
// Mọi truy vấn lọc theo htxID đã qua access.Guard (module task).
package task

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
)

// Staff là phần Cán bộ HTX module cần; staff.Service thỏa.
type Staff interface {
	Options(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error)
	Teams(ctx context.Context, htxID uuid.UUID) (api.TeamList, error)
	UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

// Plans trả kế hoạch chưa đóng và các bước để gắn việc với bước quy trình (G7-05); production.Service thỏa.
type Plans interface {
	MaterialPlans(ctx context.Context, htxID uuid.UUID, includeClosed bool) ([]api.PlanOption, error)
}

// Notifier tạo thông báo; notification.Service thỏa. Nil là không gửi.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Storage là kho ảnh (MinIO). Nil là chưa cấu hình: khai báo ảnh vẫn được, tải lên báo PHOTO_STORAGE_UNAVAILABLE.
type Storage interface {
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now, Logger nil là slog.Default().
type Deps struct {
	Pool    *pgxpool.Pool
	Staff   Staff
	Plans   Plans
	Notify  Notifier
	Storage Storage
	Logger  *slog.Logger
	Now     func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, staff: d.Staff, plans: d.Plans, notify: d.Notify, store: d.Storage,
		logger: d.Logger, now: d.Now}}
}
