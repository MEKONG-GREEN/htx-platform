// Package production là nghiệp vụ sản xuất của HTX (BRD v1.8 mục V.3.1, V.3.2; kế hoạch G4 Diệu duyệt 08/12/2026):
//
//   - Kế hoạch sản xuất (FN-14), quyền theo module plan.
//   - Nhật ký sản xuất (FN-15) và sản lượng thu hoạch (FN-16), quyền theo module diary.
//
// Gộp một gói vì lưu kế hoạch sinh bước nhật ký trong cùng transaction (FN-14 BR-05) và chốt vụ khóa nhật ký, sản
// lượng của kế hoạch (BR-06). Danh mục (mùa vụ, giống, quy trình, vật tư, loại máy) đọc qua catalog.Service; diện
// tích đất và thửa của HTX đọc qua htx.Service. Mọi truy vấn lọc theo htxID đã qua access.Guard.
package production

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
)

// Catalog là phần danh mục dùng chung module cần; catalog.Service thỏa.
type Catalog interface {
	ListSeasons(ctx context.Context, year *int) (api.SeasonList, error)
	ListVarieties(ctx context.Context, f catalog.VarietyFilter) (api.VarietyList, error)
	ListProcesses(ctx context.Context, f catalog.ProcessFilter) (api.ProcessList, error)
	GetProcess(ctx context.Context, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, error)
	ListMaterials(ctx context.Context, f catalog.MaterialFilter) (api.MaterialList, error)
	ListMachineTypes(ctx context.Context, f catalog.MachineTypeFilter) (api.MachineTypeList, error)
}

// Htx là phần hồ sơ HTX module cần (diện tích theo loại đất, thửa); htx.Service thỏa.
type Htx interface {
	Profile(ctx context.Context, htxID uuid.UUID, canEdit bool) (api.HtxProfile, error)
	ListParcels(ctx context.Context, htxID uuid.UUID, status *api.RecordStatus) (api.ParcelList, error)
}

// Storage là kho ảnh (S3/MinIO). Link ký sẵn để app tải ảnh lên, xem ảnh trực tiếp, API không nhận tệp.
type Storage interface {
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	Exists(ctx context.Context, key string) (bool, error)
}

// Deps là phụ thuộc của module. Storage nil là chưa cấu hình kho ảnh: khai báo ảnh vẫn được (xác nhận offline
// không bị chặn), lấy link tải lên trả PHOTO_STORAGE_UNAVAILABLE. Stocktakes bắt buộc: chốt vụ cần một lần kiểm kê kho
// đã lưu (FN-17 BR-05). Now nil là time.Now.
type Deps struct {
	Pool       *pgxpool.Pool
	Catalog    Catalog
	Htx        Htx
	Storage    Storage
	Stocktakes StocktakeChecker
	Now        func() time.Time
}

// New dựng module.
func New(d Deps) *Handler {
	if d.Stocktakes == nil {
		panic("production.New: thiếu Stocktakes")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Handler{svc: &service{repo: &repository{pool: d.Pool}, cat: d.Catalog, htx: d.Htx, store: d.Storage, stocktakes: d.Stocktakes, now: d.Now}}
}
