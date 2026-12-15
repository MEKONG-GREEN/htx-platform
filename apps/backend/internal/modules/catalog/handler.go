package catalog

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// NewHandler tạo handler.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

// Service trả nghiệp vụ để module khác đọc danh mục.
func (h *Handler) Service() Service { return h.svc }

// Register đăng ký route (hợp đồng: api/openapi.yaml, tag catalog-admin và catalog). requireUser xác thực token;
// requireAdmin chỉ cho Admin nền tảng đang hoạt động (đọc DB mỗi request).
func (h *Handler) Register(r gin.IRouter, requireUser, requireAdmin gin.HandlerFunc) {
	a := r.Group("/v1/admin/catalog", requireUser, requireAdmin)
	a.GET("/seasons", h.listSeasons)
	a.GET("/seasons/defaults", h.seasonDefaults)
	a.POST("/seasons/year", h.createSeasonYear)
	a.PUT("/seasons/:id", h.updateSeason)
	a.POST("/seasons/:id/close", h.closeSeason)

	a.GET("/crop-groups", h.listCropGroups)
	a.POST("/crop-groups", h.createCropGroup)
	a.PUT("/crop-groups/:code", h.updateCropGroup)
	a.DELETE("/crop-groups/:code", h.deleteCropGroup)
	a.GET("/crops", h.listCrops(false))
	a.POST("/crops", h.createCrop)
	a.PUT("/crops/:id", h.updateCrop)
	a.DELETE("/crops/:id", h.deleteCrop)
	a.PUT("/crops/:id/visibility", h.cropVisibility)
	a.GET("/varieties", h.listVarieties(false))
	a.POST("/varieties", h.createVariety)
	a.PUT("/varieties/:id", h.updateVariety)
	a.PUT("/varieties/:id/visibility", h.varietyVisibility)
	a.GET("/livestock", h.listLivestock(false))
	a.POST("/livestock", h.createLivestock)
	a.PUT("/livestock/:id", h.updateLivestock)
	a.DELETE("/livestock/:id", h.deleteLivestock)
	a.PUT("/livestock/:id/visibility", h.livestockVisibility)
	a.GET("/livestock-breeds", h.listLivestockBreeds(false))
	a.POST("/livestock-breeds", h.createLivestockBreed)
	a.PUT("/livestock-breeds/:id", h.updateLivestockBreed)
	a.DELETE("/livestock-breeds/:id", h.deleteLivestockBreed)
	a.PUT("/livestock-breeds/:id/visibility", h.livestockBreedVisibility)

	a.GET("/materials", h.listMaterials(false))
	a.POST("/materials", h.createMaterial)
	a.PUT("/materials/:id", h.updateMaterial)
	a.PUT("/materials/:id/visibility", h.materialVisibility)
	a.GET("/machine-types", h.listMachineTypes(false))
	a.POST("/machine-types", h.createMachineType)
	a.PUT("/machine-types/:id", h.updateMachineType)
	a.PUT("/machine-types/:id/visibility", h.machineTypeVisibility)

	a.GET("/byproducts", h.listByproducts(false))
	a.POST("/byproducts", h.createByproduct)
	a.PUT("/byproducts/:id", h.updateByproduct)
	a.PUT("/byproducts/:id/visibility", h.byproductVisibility)
	a.GET("/byproducts/:id/params", h.listByproductParams)
	a.POST("/byproducts/:id/params", h.saveByproductParams)
	a.GET("/byproduct-prices", h.listByproductPrices)
	a.POST("/byproduct-prices", h.createByproductPrice)
	a.GET("/provinces", h.listProvinces)
	a.GET("/provinces/:code/communes", h.listCommunes)

	a.GET("/processes", h.listProcesses(false))
	a.POST("/processes", h.createProcess)
	a.GET("/processes/:id", h.getProcess(false))
	a.PUT("/processes/:id/content", h.saveProcessContent)
	a.DELETE("/processes/:id/draft", h.discardProcessDraft)
	a.POST("/processes/:id/publish", h.publishProcess)
	a.POST("/processes/:id/close", h.closeProcess)

	// Mọi tài khoản đã đăng nhập đọc danh mục đang dùng (ADR 0010).
	p := r.Group("/v1/catalog", requireUser)
	p.GET("/seasons", h.publicSeasons)
	p.GET("/crop-groups", h.listCropGroups)
	p.GET("/crops", h.listCrops(true))
	p.GET("/varieties", h.listVarieties(true))
	p.GET("/livestock", h.listLivestock(true))
	p.GET("/livestock-breeds", h.listLivestockBreeds(true))
	p.GET("/materials", h.listMaterials(true))
	p.GET("/machine-types", h.listMachineTypes(true))
	p.GET("/byproducts", h.listByproducts(true))
	p.GET("/provinces", h.listProvinces)
	p.GET("/provinces/:code/communes", h.listCommunes)
	p.GET("/processes", h.listProcesses(true))
	p.GET("/processes/:id", h.getProcess(true))
}

// --- tiện ích ---

// bind đọc body JSON; sai dạng thì VALIDATION_FAILED.
func bind(c *gin.Context, v any) bool {
	if err := json.NewDecoder(c.Request.Body).Decode(v); err != nil {
		_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
		return false
	}
	return true
}

func actor(c *gin.Context) (uuid.UUID, bool) {
	p, ok := platformauth.CurrentUser(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeUnauthenticated))
	}
	return p.UserID, ok
}

// pathID đọc :id; không phải UUID thì NOT_FOUND (như không có bản ghi).
func pathID(c *gin.Context) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		_ = c.Error(errNotFound)
		return uuid.Nil, false
	}
	return id, true
}

// query đọc tham số query; sai dạng thì VALIDATION_FAILED với path là tên tham số.
type query struct {
	c  *gin.Context
	fe fieldErrors
}

func (q *query) str(name string) *string {
	v, ok := q.c.GetQuery(name)
	if !ok || strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}

func (q *query) int(name string, minimum, maximum int) *int {
	v := q.str(name)
	if v == nil {
		return nil
	}
	n, err := strconv.Atoi(*v)
	if err != nil || n < minimum || n > maximum {
		q.fe.add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &n
}

func (q *query) uuid(name string) *uuid.UUID {
	v := q.str(name)
	if v == nil {
		return nil
	}
	id, err := uuid.Parse(*v)
	if err != nil {
		q.fe.add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &id
}

func enumQuery[T interface {
	~string
	Valid() bool
}](q *query, name string) *T {
	v := q.str(name)
	if v == nil {
		return nil
	}
	t := T(*v)
	if !t.Valid() {
		q.fe.add(name, "Giá trị không hợp lệ")
		return nil
	}
	return &t
}

// done ghi lỗi query nếu có; trả true khi đọc xong không lỗi.
func (q *query) done() bool {
	if err := q.fe.err(); err != nil {
		_ = q.c.Error(err)
		return false
	}
	return true
}

func respond[T any](c *gin.Context, status int, v T, err error) {
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(status, v)
}

// write chạy một thao tác ghi có body: đọc actor và body rồi gọi fn.
func write[In, Out any](status int, withID bool, fn func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := actor(c)
		if !ok {
			return
		}
		var id uuid.UUID
		if withID {
			if id, ok = pathID(c); !ok {
				return
			}
		}
		var in In
		if !bind(c, &in) {
			return
		}
		out, err := fn(c, user, id, in)
		respond(c, status, out, err)
	}
}

// action chạy một thao tác ghi không body trên :id.
func action[Out any](fn func(c *gin.Context, actor, id uuid.UUID) (Out, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := actor(c)
		if !ok {
			return
		}
		id, ok := pathID(c)
		if !ok {
			return
		}
		out, err := fn(c, user, id)
		respond(c, http.StatusOK, out, err)
	}
}

// --- FN-01 Mùa vụ ---

func (h *Handler) listSeasons(c *gin.Context) {
	q := query{c: c}
	year := q.int("year", 2000, 2200)
	if !q.done() {
		return
	}
	res, err := h.svc.ListSeasons(c.Request.Context(), year)
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) seasonDefaults(c *gin.Context) {
	q := query{c: c}
	year := q.int("year", 2000, 2200)
	if year == nil && len(q.fe) == 0 {
		q.fe.add("year", "Chọn năm")
	}
	if !q.done() {
		return
	}
	res, err := h.svc.SeasonDefaults(*year)
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) publicSeasons(c *gin.Context) {
	res, err := h.svc.PublicSeasons(c.Request.Context())
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) createSeasonYear(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.CreateSeasonYear) (api.SeasonList, error) {
		return h.svc.CreateSeasonYear(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateSeason(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.UpdateSeason) (api.Season, error) {
		return h.svc.UpdateSeason(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) closeSeason(c *gin.Context) {
	action(func(c *gin.Context, user, id uuid.UUID) (api.Season, error) {
		return h.svc.CloseSeason(c.Request.Context(), user, id)
	})(c)
}

// --- FN-02 Cây trồng, giống ---

func (h *Handler) listCrops(visibleOnly bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		res, err := h.svc.ListCrops(c.Request.Context(), visibleOnly)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) listCropGroups(c *gin.Context) {
	res, err := h.svc.ListCropGroups(c.Request.Context())
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) createCropGroup(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.CropGroupInput) (api.CropGroupItem, error) {
		return h.svc.CreateCropGroup(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateCropGroup(c *gin.Context) {
	write(http.StatusOK, false, func(c *gin.Context, user, _ uuid.UUID, in api.CropGroupInput) (api.CropGroupItem, error) {
		return h.svc.UpdateCropGroup(c.Request.Context(), user, c.Param("code"), in)
	})(c)
}

// deleteCropGroup xóa nhóm Admin thêm còn trống, trả 204.
func (h *Handler) deleteCropGroup(c *gin.Context) {
	user, ok := actor(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteCropGroup(c.Request.Context(), user, c.Param("code")); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) updateCrop(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.CropInput) (api.Crop, error) {
		return h.svc.UpdateCrop(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) cropVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.Crop, error) {
		return h.svc.SetCropHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

// deleteCrop xóa cây chưa dùng ở đâu, trả 204.
func (h *Handler) deleteCrop(c *gin.Context) {
	user, ok := actor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteCrop(c.Request.Context(), user, id); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) createCrop(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.CropInput) (api.Crop, error) {
		return h.svc.CreateCrop(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) listVarieties(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := query{c: c}
		f := VarietyFilter{CropGroup: q.str("cropGroup"), VisibleOnly: public}
		if !public {
			f.Q, f.Page, f.PageSize = q.str("q"), q.int("page", 1, 1<<20), q.int("pageSize", 1, 100)
			f.CropID = q.uuid("cropId")
		}
		if !q.done() {
			return
		}
		res, err := h.svc.ListVarieties(c.Request.Context(), f)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createVariety(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.VarietyInput) (api.Variety, error) {
		return h.svc.CreateVariety(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateVariety(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.VarietyInput) (api.Variety, error) {
		return h.svc.UpdateVariety(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) varietyVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.Variety, error) {
		return h.svc.SetVarietyHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

// --- Vật nuôi, giống vật nuôi ---

func (h *Handler) listLivestock(visibleOnly bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		res, err := h.svc.ListLivestock(c.Request.Context(), visibleOnly)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createLivestock(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.LivestockInput) (api.Livestock, error) {
		return h.svc.CreateLivestock(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateLivestock(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.LivestockInput) (api.Livestock, error) {
		return h.svc.UpdateLivestock(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) livestockVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.Livestock, error) {
		return h.svc.SetLivestockHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

// deleteLivestock xóa vật nuôi chưa dùng ở đâu, trả 204.
func (h *Handler) deleteLivestock(c *gin.Context) {
	remove(c, h.svc.DeleteLivestock)
}

func (h *Handler) listLivestockBreeds(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := query{c: c}
		f := LivestockBreedFilter{LivestockID: q.uuid("livestockId"), VisibleOnly: public}
		if !public {
			f.Q, f.Page, f.PageSize = q.str("q"), q.int("page", 1, 1<<20), q.int("pageSize", 1, 100)
		}
		if !q.done() {
			return
		}
		res, err := h.svc.ListLivestockBreeds(c.Request.Context(), f)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createLivestockBreed(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error) {
		return h.svc.CreateLivestockBreed(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateLivestockBreed(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error) {
		return h.svc.UpdateLivestockBreed(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) livestockBreedVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.LivestockBreed, error) {
		return h.svc.SetLivestockBreedHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

// deleteLivestockBreed xóa giống vật nuôi chưa dùng ở đâu, trả 204.
func (h *Handler) deleteLivestockBreed(c *gin.Context) {
	remove(c, h.svc.DeleteLivestockBreed)
}

// remove chạy một thao tác xóa trên :id, trả 204.
func remove(c *gin.Context, fn func(ctx context.Context, actor, id uuid.UUID) error) {
	user, ok := actor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := fn(c.Request.Context(), user, id); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- FN-03 Vật tư, loại máy ---

func (h *Handler) listMaterials(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := query{c: c}
		f := MaterialFilter{VisibleOnly: public}
		if !public {
			f.Group = enumQuery[api.MaterialGroup](&q, "group")
			f.Q, f.Page, f.PageSize = q.str("q"), q.int("page", 1, 1<<20), q.int("pageSize", 1, 100)
		}
		if !q.done() {
			return
		}
		res, err := h.svc.ListMaterials(c.Request.Context(), f)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createMaterial(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.MaterialInput) (api.Material, error) {
		return h.svc.CreateMaterial(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateMaterial(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.MaterialInput) (api.Material, error) {
		return h.svc.UpdateMaterial(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) materialVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.Material, error) {
		return h.svc.SetMaterialHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

func (h *Handler) listMachineTypes(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := query{c: c}
		f := MachineTypeFilter{VisibleOnly: public, Domain: enumQuery[api.MachineDomain](&q, "domain")}
		if public {
			f.CropGroup = q.str("cropGroup")
		} else {
			f.Q, f.Page, f.PageSize = q.str("q"), q.int("page", 1, 1<<20), q.int("pageSize", 1, 100)
		}
		if !q.done() {
			return
		}
		res, err := h.svc.ListMachineTypes(c.Request.Context(), f)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createMachineType(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
		return h.svc.CreateMachineType(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateMachineType(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
		return h.svc.UpdateMachineType(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) machineTypeVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.MachineType, error) {
		return h.svc.SetMachineTypeHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

// --- FN-04 Phụ phẩm ---

func (h *Handler) listByproducts(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		res, err := h.svc.ListByproducts(c.Request.Context(), public)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createByproduct(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.ByproductInput) (api.Byproduct, error) {
		return h.svc.CreateByproduct(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateByproduct(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.ByproductInput) (api.Byproduct, error) {
		return h.svc.UpdateByproduct(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) byproductVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.Byproduct, error) {
		return h.svc.SetByproductHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}

func (h *Handler) listByproductParams(c *gin.Context) {
	id, ok := pathID(c)
	if !ok {
		return
	}
	res, err := h.svc.ListByproductParams(c.Request.Context(), id)
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) saveByproductParams(c *gin.Context) {
	write(http.StatusCreated, true, func(c *gin.Context, user, id uuid.UUID, in api.ByproductParamInput) (api.ByproductParam, error) {
		return h.svc.SaveByproductParams(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) listByproductPrices(c *gin.Context) {
	q := query{c: c}
	byproduct, province := q.uuid("byproductId"), q.str("provinceCode")
	if !q.done() {
		return
	}
	res, err := h.svc.ListByproductPrices(c.Request.Context(), byproduct, province)
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) createByproductPrice(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.ByproductPriceInput) (api.ByproductPrice, error) {
		return h.svc.CreateByproductPrice(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) listProvinces(c *gin.Context) {
	res, err := h.svc.ListProvinces(c.Request.Context())
	respond(c, http.StatusOK, res, err)
}

func (h *Handler) listCommunes(c *gin.Context) {
	res, err := h.svc.ListCommunes(c.Request.Context(), c.Param("code"))
	respond(c, http.StatusOK, res, err)
}

// --- FN-05 Quy trình canh tác ---

func (h *Handler) listProcesses(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		q := query{c: c}
		f := ProcessFilter{Public: public}
		if public {
			f.CropID, f.LivestockID = q.uuid("cropId"), q.uuid("livestockId")
		} else {
			f.Domain = enumQuery[api.ProcessDomain](&q, "domain")
			f.Status = enumQuery[api.ProcessStatus](&q, "status")
			f.Q, f.Page, f.PageSize = q.str("q"), q.int("page", 1, 1<<20), q.int("pageSize", 1, 100)
		}
		if !q.done() {
			return
		}
		res, err := h.svc.ListProcesses(c.Request.Context(), f)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) getProcess(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := pathID(c)
		if !ok {
			return
		}
		if public {
			res, err := h.svc.GetProcess(c.Request.Context(), id, true)
			respond(c, http.StatusOK, res, err)
			return
		}
		q := query{c: c}
		version := q.int("version", 1, math.MaxInt32)
		if !q.done() {
			return
		}
		var (
			res api.ProcessDetail
			err error
		)
		if version == nil {
			res, err = h.svc.GetProcess(c.Request.Context(), id, false)
		} else {
			res, err = h.svc.GetProcessVersion(c.Request.Context(), id, *version)
		}
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createProcess(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.CreateProcess) (api.ProcessDetail, error) {
		return h.svc.CreateProcess(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) saveProcessContent(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.SaveProcessContent) (api.ProcessDetail, error) {
		return h.svc.SaveProcessContent(c.Request.Context(), user, id, in)
	})(c)
}

// discardProcessDraft hủy bản nháp, trả 204.
func (h *Handler) discardProcessDraft(c *gin.Context) {
	user, ok := actor(c)
	if !ok {
		return
	}
	id, ok := pathID(c)
	if !ok {
		return
	}
	if err := h.svc.DiscardProcessDraft(c.Request.Context(), user, id); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) publishProcess(c *gin.Context) {
	action(func(c *gin.Context, user, id uuid.UUID) (api.ProcessDetail, error) {
		return h.svc.PublishProcess(c.Request.Context(), user, id)
	})(c)
}

func (h *Handler) closeProcess(c *gin.Context) {
	action(func(c *gin.Context, user, id uuid.UUID) (api.ProcessDetail, error) {
		return h.svc.CloseProcess(c.Request.Context(), user, id)
	})(c)
}
