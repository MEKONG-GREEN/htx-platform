package catalog

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Service là nghiệp vụ danh mục dùng chung. Hàm nhận actor là Admin đã qua access.RequirePlatformAdmin; hàm đọc
// công khai (Public*) chỉ trả mục đang dùng. Module khác đọc danh mục qua interface này.
type Service interface {
	// FN-01 Mùa vụ.
	ListSeasons(ctx context.Context, year *int) (api.SeasonList, error)
	SeasonDefaults(year int) (api.CreateSeasonYear, error)
	CreateSeasonYear(ctx context.Context, actor uuid.UUID, in api.CreateSeasonYear) (api.SeasonList, error)
	UpdateSeason(ctx context.Context, actor, id uuid.UUID, in api.UpdateSeason) (api.Season, error)
	CloseSeason(ctx context.Context, actor, id uuid.UUID) (api.Season, error)
	PublicSeasons(ctx context.Context) (api.SeasonList, error)

	// FN-02 Nhóm cây (Admin thêm được, Q-17), cây trồng, giống.
	ListCropGroups(ctx context.Context) (api.CropGroupList, error)
	CreateCropGroup(ctx context.Context, actor uuid.UUID, in api.CropGroupInput) (api.CropGroupItem, error)
	UpdateCropGroup(ctx context.Context, actor uuid.UUID, code string, in api.CropGroupInput) (api.CropGroupItem, error)
	DeleteCropGroup(ctx context.Context, actor uuid.UUID, code string) error
	// ListCrops trả cây trồng; visibleOnly cho danh mục công khai (bỏ cây đang ẩn).
	ListCrops(ctx context.Context, visibleOnly bool) (api.CropList, error)
	CreateCrop(ctx context.Context, actor uuid.UUID, in api.CropInput) (api.Crop, error)
	UpdateCrop(ctx context.Context, actor, id uuid.UUID, in api.CropInput) (api.Crop, error)
	SetCropHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Crop, error)
	DeleteCrop(ctx context.Context, actor, id uuid.UUID) error
	ListVarieties(ctx context.Context, f VarietyFilter) (api.VarietyList, error)
	CreateVariety(ctx context.Context, actor uuid.UUID, in api.VarietyInput) (api.Variety, error)
	UpdateVariety(ctx context.Context, actor, id uuid.UUID, in api.VarietyInput) (api.Variety, error)
	SetVarietyHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Variety, error)
	// Vật nuôi, giống vật nuôi (chỉ 2 cấp, không có nhóm; Diệu chốt 10/12).
	ListLivestock(ctx context.Context, visibleOnly bool) (api.LivestockList, error)
	CreateLivestock(ctx context.Context, actor uuid.UUID, in api.LivestockInput) (api.Livestock, error)
	UpdateLivestock(ctx context.Context, actor, id uuid.UUID, in api.LivestockInput) (api.Livestock, error)
	SetLivestockHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Livestock, error)
	DeleteLivestock(ctx context.Context, actor, id uuid.UUID) error
	ListLivestockBreeds(ctx context.Context, f LivestockBreedFilter) (api.LivestockBreedList, error)
	CreateLivestockBreed(ctx context.Context, actor uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error)
	UpdateLivestockBreed(ctx context.Context, actor, id uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error)
	SetLivestockBreedHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.LivestockBreed, error)
	DeleteLivestockBreed(ctx context.Context, actor, id uuid.UUID) error
	// VarietiesByID cho module khác (hệ số rơm của giống ở thu gom rơm, FN-23 BR-03).
	VarietiesByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Variety, error)

	// FN-03 Vật tư, loại máy.
	ListMaterials(ctx context.Context, f MaterialFilter) (api.MaterialList, error)
	MaterialsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Material, error)
	CreateMaterial(ctx context.Context, actor uuid.UUID, in api.MaterialInput) (api.Material, error)
	UpdateMaterial(ctx context.Context, actor, id uuid.UUID, in api.MaterialInput) (api.Material, error)
	SetMaterialHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Material, error)
	ListMachineTypes(ctx context.Context, f MachineTypeFilter) (api.MachineTypeList, error)
	CreateMachineType(ctx context.Context, actor uuid.UUID, in api.MachineTypeInput) (api.MachineType, error)
	UpdateMachineType(ctx context.Context, actor, id uuid.UUID, in api.MachineTypeInput) (api.MachineType, error)
	SetMachineTypeHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.MachineType, error)

	// FN-04 Phụ phẩm, thông số quy đổi, bảng giá theo tỉnh.
	ListByproducts(ctx context.Context, visibleOnly bool) (api.ByproductList, error)
	CreateByproduct(ctx context.Context, actor uuid.UUID, in api.ByproductInput) (api.Byproduct, error)
	UpdateByproduct(ctx context.Context, actor, id uuid.UUID, in api.ByproductInput) (api.Byproduct, error)
	SetByproductHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Byproduct, error)
	ListByproductParams(ctx context.Context, id uuid.UUID) (api.ByproductParamList, error)
	SaveByproductParams(ctx context.Context, actor, id uuid.UUID, in api.ByproductParamInput) (api.ByproductParam, error)
	ListByproductPrices(ctx context.Context, byproductID *uuid.UUID, provinceCode *string) (api.ByproductPriceList, error)
	CreateByproductPrice(ctx context.Context, actor uuid.UUID, in api.ByproductPriceInput) (api.ByproductPrice, error)
	ListProvinces(ctx context.Context) (api.AdmUnitList, error)
	// ListCommunes trả xã/phường còn hiệu lực của tỉnh (địa chỉ HTX, FN-06 BR-07); tỉnh lạ trả danh sách rỗng.
	ListCommunes(ctx context.Context, provinceCode string) (api.AdmUnitList, error)

	// FN-05 Quy trình canh tác.
	ListProcesses(ctx context.Context, f ProcessFilter) (api.ProcessList, error)
	CreateProcess(ctx context.Context, actor uuid.UUID, in api.CreateProcess) (api.ProcessDetail, error)
	GetProcess(ctx context.Context, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, error)
	// GetProcessVersion: Admin xem nội dung đúng một bản (màn xem chi tiết); bản không có thì NOT_FOUND.
	GetProcessVersion(ctx context.Context, id uuid.UUID, version int) (api.ProcessDetail, error)
	SaveProcessContent(ctx context.Context, actor, id uuid.UUID, in api.SaveProcessContent) (api.ProcessDetail, error)
	DiscardProcessDraft(ctx context.Context, actor, id uuid.UUID) error
	PublishProcess(ctx context.Context, actor, id uuid.UUID) (api.ProcessDetail, error)
	CloseProcess(ctx context.Context, actor, id uuid.UUID) (api.ProcessDetail, error)
}

type service struct {
	repo *repository
	now  func() time.Time
}

func newService(repo *repository, now func() time.Time) *service {
	return &service{repo: repo, now: now}
}

var _ Service = (*service)(nil)
