package production

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Actor là người thao tác và vai trò: Quản lý HTX được chốt vụ và lập phiếu điều chỉnh (FN-14 BR-07).
type Actor struct {
	ID      uuid.UUID
	Manager bool
}

// Service là nghiệp vụ sản xuất. htxID đã qua access.Guard (module plan hoặc diary).
type Service interface {
	// FN-14 Kế hoạch sản xuất.
	Year(ctx context.Context, htxID uuid.UUID, year *int) (api.PlanYear, error)
	Season(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanSeasonDetail, error)
	SaveSeason(ctx context.Context, htxID uuid.UUID, actor Actor, seasonID uuid.UUID, in api.HtxSeasonInput) (api.PlanSeasonSummary, error)
	LandFree(ctx context.Context, htxID, seasonID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (api.LandFree, error)
	MemberOptions(ctx context.Context, htxID uuid.UUID) (api.PlanMemberOptionList, error)
	// ProcessOptions nhận đúng một trong varietyID (kế hoạch cây trồng), breedID (kế hoạch vật nuôi).
	ProcessOptions(ctx context.Context, varietyID, breedID *uuid.UUID) (api.PlanProcessOptionList, error)
	ProcessOption(ctx context.Context, id uuid.UUID) (api.ProcessDetail, error)
	CopySources(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanDetailList, error)
	CreatePlan(ctx context.Context, htxID uuid.UUID, actor Actor, in api.PlanInput) (api.PlanDetail, error)
	GetPlan(ctx context.Context, htxID, id uuid.UUID) (api.PlanDetail, error)
	UpdatePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PlanInput) (api.PlanDetail, error)
	RemovePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Removed, error)
	ClosePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.PlanDetail, error)
	SendFeedback(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ProcessFeedbackInput) (api.Removed, error)

	// FN-15 Nhật ký sản xuất.
	DiarySeasons(ctx context.Context, htxID uuid.UUID, year *int) (api.DiarySeasonList, error)
	DiaryPlans(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanSummaryList, error)
	Steps(ctx context.Context, htxID, planID uuid.UUID) (api.DiaryStepList, error)
	Confirm(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ConfirmSteps) (api.ConfirmResult, error)
	Step(ctx context.Context, htxID, id uuid.UUID) (api.DiaryStepDetail, error)
	UpdateStep(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.UpdateDiaryStep) (api.DiaryStep, error)
	Unconfirm(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReasonInput) (api.DiaryStep, error)
	AddPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, stepID uuid.UUID, in api.PhotoInput) (api.DiaryPhoto, error)
	PhotoUploadURL(ctx context.Context, htxID, id uuid.UUID) (api.PhotoUpload, error)
	PhotoUploaded(ctx context.Context, htxID, id uuid.UUID) (api.DiaryPhoto, error)

	// FN-16 Sản lượng thu hoạch.
	HarvestPlans(ctx context.Context, htxID uuid.UUID) (api.PlanSummaryList, error)
	Harvest(ctx context.Context, htxID, planID uuid.UUID) (api.HarvestOverview, error)
	CreateHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, in api.HarvestInput) (api.HarvestOverview, error)
	UpdateHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.HarvestInput) (api.HarvestOverview, error)
	DeleteHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReasonInput) (api.HarvestOverview, error)
	FinishHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, planID uuid.UUID) (api.HarvestOverview, error)

	// Cho module khác (G5): kho vật tư, Cán bộ HTX.
	MaterialPlans(ctx context.Context, htxID uuid.UUID, includeClosed bool) ([]api.PlanOption, error)
	MaterialPlan(ctx context.Context, htxID, planID uuid.UUID) (api.PlanOption, error)
	DiaryMaterials(ctx context.Context, htxID, planID uuid.UUID) (map[uuid.UUID]DiaryMaterial, error)
	PlansOfMember(ctx context.Context, htxID, staffID uuid.UUID) ([]api.StaffPlan, error)
	// PlanMembers: thành viên tham gia và diện tích của họ theo từng kế hoạch (thu gom rơm).
	PlanMembers(ctx context.Context, htxID uuid.UUID, planIDs []uuid.UUID) (map[uuid.UUID][]api.PlanMember, error)
	// CurrentSeason: vụ đang chạy theo hôm nay (G6-20), nil khi không có.
	CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error)
	// G8 báo cáo: khung một vụ của HTX; danh sách vụ có kế hoạch cộng vụ đang chạy (mới nhất trước).
	SeasonWindow(ctx context.Context, htxID, seasonID uuid.UUID) (api.SeasonWindow, error)
	ReportSeasons(ctx context.Context, htxID uuid.UUID) (api.ReportSeasons, error)
	// G6: kế hoạch và sản lượng cho hợp đồng bán, thu gom; nhật ký đã xác nhận cho trang truy xuất QR.
	SalesPlans(ctx context.Context, htxID uuid.UUID) ([]SalesPlan, error)
	SalesPlan(ctx context.Context, htxID, id uuid.UUID) (SalesPlan, error)
	TraceDiary(ctx context.Context, htxID, planID uuid.UUID) ([]TraceStep, error)
	// LinkFacts: số liệu so sánh cho liên kết HTX (FN-26, G7-12).
	LinkFacts(ctx context.Context, htxID, seasonID uuid.UUID, today time.Time) (LinkFacts, error)
}

type service struct {
	repo       *repository
	cat        Catalog
	htx        Htx
	store      Storage
	stocktakes StocktakeChecker
	now        func() time.Time
}
