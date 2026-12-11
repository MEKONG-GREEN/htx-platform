// Package inventory là module Kho vật tư (BRD v1.8 FN-17, FN-18, FN-19; kế hoạch G5 và câu G5-01..20 Diệu duyệt
// 08/12/2026):
//
//   - Tồn kho = tổng sổ biến động stock_movement (FN-17 BR-01): nhập +, xuất −, điều chỉnh kiểm kê ±. Hủy, sửa phiếu
//     ghi dòng đảo, không xóa (CLAUDE.md). Mọi ghi kho chạy trong một transaction khóa kho của HTX, kèm audit_log, nên
//     hai phiếu xuất cùng lúc không làm âm kho (FN-19 BR-01).
//   - Phiếu nhập (FN-18), phiếu xuất cho kế hoạch / bán cho Cán bộ HTX / khác (FN-19), kiểm kê Nháp → Đã lưu (FN-17).
//   - Báo cáo tiêu thụ: Định mức / Đã xuất / Ghi trong nhật ký tách riêng (FN-17 BR-04).
//   - Công nợ vật tư của Cán bộ HTX = phiếu bán Ghi nợ − đã thu (FN-13 BR-03, G5-06).
//
// Vật tư đọc qua catalog.Service, cán bộ qua staff.Service, kế hoạch và định mức qua production.Service. Mọi truy vấn
// lọc theo htxID đã qua access.Guard (module inventory).
package inventory

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
)

// Catalog là phần danh mục vật tư module cần; catalog.Service thỏa.
type Catalog interface {
	MaterialsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Material, error)
}

// Htx đọc tên HTX để đặt tên kho mặc định; htx.Service thỏa.
type Htx interface {
	Info(ctx context.Context, id uuid.UUID) (*htx.Info, error)
}

// Staff là phần Cán bộ HTX module cần; staff.Service thỏa.
type Staff interface {
	Options(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error)
	Active(ctx context.Context, htxID, id uuid.UUID) (api.StaffOption, error)
}

// Plans là phần kế hoạch module cần; production.Service thỏa.
type Plans interface {
	MaterialPlans(ctx context.Context, htxID uuid.UUID, includeClosed bool) ([]api.PlanOption, error)
	MaterialPlan(ctx context.Context, htxID, planID uuid.UUID) (api.PlanOption, error)
	DiaryMaterials(ctx context.Context, htxID, planID uuid.UUID) (map[uuid.UUID]production.DiaryMaterial, error)
}

// Storage là kho ảnh (S3/MinIO) cho ảnh hóa đơn (G5-13).
type Storage interface {
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// ServiceDebts trả khoản nợ dịch vụ thuê máy của cán bộ (FN-20 BR-03); service.Service thỏa. Nối qua lớp trung gian ở
// main vì module dịch vụ cũng gọi kho (bán vật tư, G6-05).
type ServiceDebts interface {
	StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error)
}

// Deps là phụ thuộc của module. Storage nil là chưa cấu hình kho ảnh. Now nil là time.Now.
type Deps struct {
	Pool    *pgxpool.Pool
	Catalog Catalog
	Htx     Htx
	Staff   Staff
	Plans   Plans
	Storage Storage
	// Services nil là chưa có module dịch vụ: công nợ chỉ gồm phiếu bán vật tư.
	Services ServiceDebts
	Now      func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, cat: d.Catalog, htx: d.Htx, staff: d.Staff, plans: d.Plans,
		store: d.Storage, services: d.Services, now: d.Now}}
}

// StocktakeChecker trả production.StocktakeChecker đọc phiếu kiểm kê đã lưu (FN-17 BR-05: chốt vụ cần kiểm kê).
func StocktakeChecker(pool *pgxpool.Pool) production.StocktakeChecker {
	return &repository{pool: pool}
}
