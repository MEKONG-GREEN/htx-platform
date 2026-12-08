// Package service là module Dịch vụ (BRD v1.8 FN-20; kế hoạch G6 và câu G6-01..21 Diệu duyệt 08/12/2026):
//
//   - Phiếu dịch vụ DV-yyyy-xxxx cho một Cán bộ HTX hoặc một tổ (G6-03): Bán vật tư, Thuê máy cày, Thuê máy bơm,
//     Gặt lúa, loại tự tạo. Tiền = số ngày công × giá mỗi ngày công hoặc số lượng × đơn giá (BR-01).
//   - Lịch máy theo loại máy (G6-02): máy Của HTX một lịch mỗi ngày làm (BR-02, AC-01); máy thuê ngoài không kiểm.
//   - Bán vật tư lập phiếu xuất "Bán cho cán bộ" trong cùng transaction, khóa kho, không bán quá tồn (G6-05); hủy dịch
//     vụ thì hủy phiếu xuất bằng chứng từ đảo nên tồn được hoàn lại và lịch máy được trả (AC-02).
//   - Dịch vụ thuê máy Ghi nợ cộng vào công nợ của cán bộ (BR-03): inventory gọi StaffDebts.
//   - Báo cáo máy theo năm, chỉ phiếu chưa hủy, tiền theo đơn giá lưu trên phiếu (BR-04, BR-05; G6-06).
//
// Mọi truy vấn lọc theo htxID đã qua access.Guard (module service).
package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
)

// Catalog là phần danh mục module cần; catalog.Service thỏa (bọc qua CatalogAdapter ở main).
type Catalog interface {
	MaterialsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Material, error)
	// MachineTypes trả loại máy đang dùng (FN-03).
	MachineTypes(ctx context.Context) ([]api.MachineTypeOption, error)
}

// Staff là phần Cán bộ HTX module cần; staff.Service thỏa.
type Staff interface {
	Options(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error)
	Active(ctx context.Context, htxID, id uuid.UUID) (api.StaffOption, error)
	Teams(ctx context.Context, htxID uuid.UUID) (api.TeamList, error)
	UserIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
}

// Stock đọc tồn kho để hiện "còn x" ở form; inventory.Service thỏa.
type Stock interface {
	Overview(ctx context.Context, htxID uuid.UUID) (api.InventoryOverview, error)
}

// Seasons trả vụ đang chạy (G6-20); production.Service thỏa.
type Seasons interface {
	CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error)
}

// Notifier tạo thông báo; notification.Service thỏa. Nil là không gửi.
type Notifier interface {
	Create(ctx context.Context, htxID uuid.UUID, n notification.Draft) (api.Notification, error)
}

// Deps là phụ thuộc của module. Now nil là time.Now.
type Deps struct {
	Pool    *pgxpool.Pool
	Catalog Catalog
	Staff   Staff
	Stock   Stock
	Seasons Seasons
	Notify  Notifier
	Now     func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, cat: d.Catalog, staff: d.Staff, stock: d.Stock, seasons: d.Seasons,
		notify: d.Notify, now: d.Now}}
}

// CatalogSource là phần catalog.Service mà FromCatalog cần.
type CatalogSource interface {
	MaterialsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Material, error)
	ListMachineTypes(ctx context.Context, f catalog.MachineTypeFilter) (api.MachineTypeList, error)
}

// FromCatalog bọc catalog.Service thành Catalog của module.
func FromCatalog(c CatalogSource) Catalog { return catalogAdapter{c} }

type catalogAdapter struct{ CatalogSource }

func (a catalogAdapter) MachineTypes(ctx context.Context) ([]api.MachineTypeOption, error) {
	l, err := a.ListMachineTypes(ctx, catalog.MachineTypeFilter{VisibleOnly: true})
	if err != nil {
		return nil, err
	}
	out := make([]api.MachineTypeOption, 0, len(l.Items))
	for _, t := range l.Items {
		out = append(out, api.MachineTypeOption{Id: t.Id, Name: t.Name})
	}
	return out, nil
}
