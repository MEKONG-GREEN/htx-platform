// Package account là module Admin quản lý tài khoản (BRD v1.8 FN-07, FN-08, ADR 0011): người dùng của HTX với vai
// trò Quản lý HTX hoặc Cán bộ HTX và quyền module, tài khoản Admin, khóa/mở khóa, đặt lại mật khẩu, gửi mật khẩu
// tạm qua email theo công tắc OTP, lịch sử công tắc. Route chỉ cho Admin nền tảng.
//
// Bảng user, membership không thuộc riêng HTX nào (một tài khoản Admin không có HTX) nên repository không nhận
// htxID ở đầu như module nghiệp vụ; lọc theo HTX là tham số tùy chọn (ADR 0011).
package account

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Links là quyền "Được xem dữ liệu của HTX" (FN-07 B4); linking.Service thỏa. Nil là chưa bật (không đọc, không lưu).
type Links interface {
	Grants(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID][]api.HtxRef, error)
	CheckGrants(ctx context.Context, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error
	SetGrants(ctx context.Context, actor, userID uuid.UUID, viewerHtxID *uuid.UUID, ownerIDs []uuid.UUID) error
}

// Deps là phụ thuộc của module.
type Deps struct {
	Pool   *pgxpool.Pool
	Htx    htx.Service
	Links  Links
	Mailer mail.Sender
	Logger *slog.Logger
	// Now nil là time.Now (test truyền đồng hồ cố định).
	Now func() time.Time
	// MailWait là thời gian request chờ gửi email mật khẩu tạm; 0 là mặc định (20 giây).
	MailWait time.Duration
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.MailWait <= 0 {
		d.MailWait = defaultMailWait
	}
	return NewHandler(&service{repo: &repository{pool: d.Pool}, htx: d.Htx, links: d.Links, mailer: d.Mailer, logger: d.Logger,
		now: d.Now, mailWait: d.MailWait})
}
