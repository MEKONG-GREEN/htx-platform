// Package qr là module Xác thực QR (BRD v1.8 FN-22; kế hoạch G6 và câu G6-12 Diệu duyệt 08/12/2026):
//
//   - Mã QR theo hợp đồng đã ký đủ 2 bên (AC-01, CONTRACT_NOT_SIGNED). Mã dạng HTX-{chữ đầu tên HTX}-HD{số}-{13 ký tự
//     ngẫu nhiên Crockford base32} để trang công khai không dò được theo số hợp đồng; tạo lại thì sinh phần ngẫu nhiên
//     mới và mã cũ hết hiệu lực ngay (BR-01). Mã cũ không có phần ngẫu nhiên vẫn tra được. Mã duy nhất toàn hệ thống vì
//     trang công khai không biết HTX.
//   - Trang truy xuất công khai /t/{mã}, không đăng nhập (AC-02): chỉ nhật ký đã xác nhận của kế hoạch gắn với hợp đồng,
//     đọc lúc quét nên bước, ảnh mới hiện ngay (BR-02, BR-04); đếm lượt quét (BR-03). Không trả giá bán, công nợ, thông tin
//     cá nhân cán bộ HTX.
//
// Mọi truy vấn của HTX lọc theo htxID đã qua access.Guard (module qr); trang công khai tra theo mã.
package qr

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
)

// Contracts là phần hợp đồng bán module cần; sales.Service thỏa.
type Contracts interface {
	Contract(ctx context.Context, htxID, id uuid.UUID) (api.Contract, error)
	ContractsForQr(ctx context.Context, htxID uuid.UUID, q *string) ([]api.Contract, error)
}

// Plans là phần kế hoạch module cần; production.Service thỏa.
type Plans interface {
	SalesPlan(ctx context.Context, htxID, id uuid.UUID) (production.SalesPlan, error)
	TraceDiary(ctx context.Context, htxID, planID uuid.UUID) ([]production.TraceStep, error)
}

// Htx là phần HTX module cần; htx.Service thỏa.
type Htx interface {
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
}

// Storage cho link xem ảnh nhật ký có hạn. Nil là chưa có kho ảnh (trang công khai không có ảnh).
type Storage interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

// Deps là phụ thuộc của module. Contracts có thể gán sau khi dựng module sales (SetContracts). Now nil là time.Now.
type Deps struct {
	Pool      *pgxpool.Pool
	Contracts Contracts
	Plans     Plans
	Htx       Htx
	Storage   Storage
	// WebURL là địa chỉ web công khai (PUBLIC_WEB_URL), nội dung mã QR là WebURL/t/{mã}.
	WebURL string
	Now    func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{pool: d.Pool, contracts: d.Contracts, plans: d.Plans, htx: d.Htx, store: d.Storage, web: d.WebURL, now: d.Now}}
}

// SetContracts nối module hợp đồng bán (dựng sau vì sales cần biết hợp đồng nào đã có QR).
func (h *Handler) SetContracts(c Contracts) { h.svc.contracts = c }
