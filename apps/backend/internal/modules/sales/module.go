// Package sales là module Kinh doanh (BRD v1.8; kế hoạch G6 và câu G6-01..21 Diệu duyệt 08/12/2026):
//
//   - FN-21 Hợp đồng bán HD-xxxx từ sản lượng kế hoạch (sản phẩm chính hoặc rơm cuộn, G6-10), không vượt sản lượng còn
//     bán (BR-02, AC-01). Hai bên ký: Quản lý HTX ký trên app (BR-07), bên mua ký qua link email + OTP, không cần tài
//     khoản (AC-02). Đủ hai chữ ký thì Đã ký, bản PDF có chữ ký gửi email hai bên. Sửa hợp đồng Đã ký thì về Chờ ký
//     (BR-03, AC-03). Hủy hợp đồng đã ký cần bên mua xác nhận qua link (G6-09). "Đã giao đủ" → Hoàn thành (BR-06).
//   - FN-23 Thu gom rơm: phiếu CT-TG theo thửa, 6 bước, phiếu cân CT-PCK theo điểm tập kết, cuộn mẫu, duyệt lô.
//   - FN-24 Bảng giá phụ phẩm theo tỉnh của HTX (chỉ đọc).
//
// Link ký và OTP chỉ lưu HMAC; không ghi log mã link, OTP, email. Email gửi sau khi commit (như G2, tới khi có outbox).
// Mọi truy vấn lọc theo htxID đã qua access.Guard (module sales), trừ trang công khai tra theo mã băm của link.
package sales

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Plans là phần kế hoạch module cần; production.Service thỏa.
type Plans interface {
	SalesPlans(ctx context.Context, htxID uuid.UUID) ([]production.SalesPlan, error)
	SalesPlan(ctx context.Context, htxID, id uuid.UUID) (production.SalesPlan, error)
	CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error)
}

// Catalog là phần danh mục module cần; catalog.Service thỏa.
type Catalog interface {
	ListByproducts(ctx context.Context, visibleOnly bool) (api.ByproductList, error)
	ListByproductParams(ctx context.Context, id uuid.UUID) (api.ByproductParamList, error)
	ListByproductPrices(ctx context.Context, byproductID *uuid.UUID, provinceCode *string) (api.ByproductPriceList, error)
	ListProvinces(ctx context.Context) (api.AdmUnitList, error)
	VarietiesByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Variety, error)
}

// Htx là phần HTX module cần; htx.Service thỏa.
type Htx interface {
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
	ManagerIDs(ctx context.Context, htxID uuid.UUID) ([]uuid.UUID, error)
}

// Staff là phần Cán bộ HTX module cần; staff.Service thỏa.
type Staff interface {
	ParcelOptions(ctx context.Context, htxID uuid.UUID) (api.StaffParcelOptionList, error)
	UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

// Notifier tạo thông báo; notification.Service thỏa. Nil là không gửi.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Storage là kho ảnh (ảnh cuộn mẫu, ảnh hiện trường).
type Storage interface {
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Exists(ctx context.Context, key string) (bool, error)
	// Put, Get, Remove: ảnh chữ ký hợp đồng do máy chủ tạo (G6-24). Không gọi trong transaction.
	Put(ctx context.Context, key string, data []byte, contentType string) error
	Get(ctx context.Context, key string) ([]byte, error)
	Remove(ctx context.Context, key string) error
}

// Deps là phụ thuộc của module. Storage nil là chưa có kho ảnh. Now nil là time.Now. Dispatch nil là chạy việc gửi
// email trong goroutine (test truyền hàm chạy ngay).
type Deps struct {
	Pool    *pgxpool.Pool
	Plans   Plans
	Catalog Catalog
	Htx     Htx
	Staff   Staff
	Notify  Notifier
	Mailer  mail.Sender
	Storage Storage
	// Qr nil là chưa nối module QR (Contract.hasQr luôn false).
	Qr     QrIndex
	Logger *slog.Logger
	// Secret là bí mật chung (API_JWT_SECRET) để tách khóa HMAC cho link ký, OTP.
	Secret []byte
	// WebURL là địa chỉ web công khai (PUBLIC_WEB_URL), không có "/" cuối.
	WebURL   string
	Now      func() time.Time
	Dispatch func(func())
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Dispatch == nil {
		d.Dispatch = func(f func()) { go f() }
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	m := hmac.New(sha256.New, d.Secret)
	m.Write([]byte("htx/contract-link"))
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, plans: d.Plans, cat: d.Catalog, htx: d.Htx, staff: d.Staff,
		notify: d.Notify, mailer: d.Mailer, store: d.Storage, qr: d.Qr, logger: d.Logger, key: m.Sum(nil), web: d.WebURL, now: d.Now,
		dispatch: d.Dispatch}}
}
