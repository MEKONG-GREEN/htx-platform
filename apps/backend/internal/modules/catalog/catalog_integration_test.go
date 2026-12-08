//go:build integration

package catalog_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA        = uuid.MustParse("0193b000-0000-7000-8000-00000000000a")
	adminID     = uuid.MustParse("0193b000-0000-7000-8000-000000000301")
	lockedAdmin = uuid.MustParse("0193b000-0000-7000-8000-000000000302")
	managerID   = uuid.MustParse("0193b000-0000-7000-8000-000000000101")
	staffID     = uuid.MustParse("0193b000-0000-7000-8000-000000000102")
)

// Đồng hồ cố định: 07/12/2026 10:00 giờ Việt Nam.
var now = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)

type env struct {
	t                     *testing.T
	pool                  *pgxpool.Pool
	router                http.Handler
	admin, manager, staff string
	locked                string
}

func setup(t *testing.T) *env {
	t.Helper()
	gin.SetMode(gin.TestMode)
	url := pgtest.NewDatabase(t)
	if _, err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now())`, htxA)
	user := func(id uuid.UUID, phone, name string, admin bool, status string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, $5, now())`, id, name, phone, admin, status)
	}
	user(adminID, "0900000301", "Admin", true, "active")
	user(lockedAdmin, "0900000302", "Admin đã khóa", true, "inactive")
	user(managerID, "0900000101", "Quản lý A", false, "active")
	user(staffID, "0900000102", "Cán bộ A", false, "active")
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff')`,
		uuid.Must(uuid.NewV7()), managerID, htxA, uuid.Must(uuid.NewV7()), staffID)
	exec(`INSERT INTO adm_unit (code, name, level, parent_code, effective_from, updated_at) VALUES
	  ('92', 'Tỉnh Thử', 'province', NULL, '2025-07-01', now()), ('92001', 'Xã Thử', 'commune', '92', '2025-07-01', now()),
	  ('93', 'Tỉnh Đã Gộp', 'province', NULL, '2020-01-01', now())`)
	exec(`UPDATE adm_unit SET expired_on = '2025-07-01', replaced_by = '92' WHERE code = '93'`)

	tokens, err := auth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(id uuid.UUID, admin bool) string {
		s, err := tokens.SignAccess(auth.Principal{UserID: id, IsPlatformAdmin: admin})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	catalog.New(pool, func() time.Time { return now }).
		Register(r, auth.RequireUser(tokens), access.NewGuard(pool).RequirePlatformAdmin())
	return &env{
		t: t, pool: pool, router: r,
		admin: sign(adminID, true), locked: sign(lockedAdmin, true),
		manager: sign(managerID, false), staff: sign(staffID, false),
	}
}

type resp struct {
	code int
	body []byte
}

func (e *env) do(method, path, token string, body any) resp {
	e.t.Helper()
	var rd io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

// ok gọi route, đòi status và đọc body vào out (nil thì bỏ qua).
func (e *env) ok(method, path string, status int, body, out any) {
	e.t.Helper()
	r := e.do(method, path, e.admin, body)
	if r.code != status {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", method, path, r.code, status, r.body)
	}
	if out != nil {
		if err := json.Unmarshal(r.body, out); err != nil {
			e.t.Fatalf("body %q: %v", r.body, err)
		}
	}
}

type errBody struct {
	Code    shared.ErrorCode `json:"code"`
	Details []api.FieldError `json:"details"`
}

// fail gọi route bằng token, đòi status và mã lỗi; trả chi tiết lỗi theo trường.
func (e *env) fail(method, path, token string, body any, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	r := e.do(method, path, token, body)
	if r.code != status {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", method, path, r.code, status, r.body)
	}
	var b errBody
	if err := json.Unmarshal(r.body, &b); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
	if b.Code != code {
		e.t.Fatalf("%s %s: code %s, muốn %s", method, path, b.Code, code)
	}
	out := map[string]string{}
	for _, d := range b.Details {
		out[d.Path] = d.Message
	}
	return out
}

func (e *env) invalid(method, path string, body any) map[string]string {
	e.t.Helper()
	return e.fail(method, path, e.admin, body, http.StatusBadRequest, shared.CodeValidationFailed)
}

func (e *env) auditCount(action string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE action = $1 AND htx_id IS NULL AND user_id = $2`, action, adminID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func date(y int, m time.Month, d int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func ptr[T any](v T) *T { return &v }

func TestOnlyActivePlatformAdminWrites(t *testing.T) {
	e := setup(t)
	crop := api.CropInput{Name: "Lúa", CropGroup: api.CropGroupRice}
	for _, tok := range []string{e.manager, e.staff, e.locked} {
		e.fail(http.MethodPost, "/v1/admin/catalog/crops", tok, crop, http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodGet, "/v1/admin/catalog/crops", tok, nil, http.StatusForbidden, shared.CodeForbidden)
	}
	e.fail(http.MethodGet, "/v1/admin/catalog/crops", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.fail(http.MethodGet, "/v1/catalog/seasons", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)

	// Người của HTX nào cũng đọc được danh mục dùng chung (ADR 0010).
	for _, tok := range []string{e.manager, e.staff} {
		if r := e.do(http.MethodGet, "/v1/catalog/seasons", tok, nil); r.code != http.StatusOK {
			t.Fatalf("đọc mùa vụ: %d %s", r.code, r.body)
		}
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, crop, nil)
	if got := e.auditCount("crop.create"); got != 1 {
		t.Errorf("audit crop.create = %d", got)
	}
	// Q-17: chỉ 3 nhóm cây Lúa, Hoa màu, Cây ăn trái (WebGiong); API và DB đều chặn nhóm khác.
	if errs := e.invalid(http.MethodPost, "/v1/admin/catalog/crops", map[string]string{"name": "Mía", "cropGroup": "industrial"}); errs["cropGroup"] == "" {
		t.Errorf("nhóm cây industrial vẫn nhận: %v", errs)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE crop SET crop_group = 'industrial'`); err == nil {
		t.Error("DB nhận nhóm cây industrial")
	}
}

// FN-01: mỗi năm đủ 3 mùa và Cả năm; ba mùa trong năm không chồng ngày; đóng mùa thì HTX không chọn được.
func TestSeasons(t *testing.T) {
	e := setup(t)
	var defaults api.CreateSeasonYear
	e.ok(http.MethodGet, "/v1/admin/catalog/seasons/defaults?year=2026", http.StatusOK, nil, &defaults)
	if len(defaults.Seasons) != 4 {
		t.Fatalf("khung mặc định: %+v", defaults)
	}

	bad := defaults
	bad.Seasons = append([]api.SeasonDates(nil), defaults.Seasons...)
	for i, s := range bad.Seasons {
		if s.Kind == api.SeasonKindSummerAutumn {
			bad.Seasons[i].StartsOn = date(2027, 3, 1)
		}
	}
	errs := e.invalid(http.MethodPost, "/v1/admin/catalog/seasons/year", bad)
	found := false
	for _, m := range errs {
		found = found || m == "Hè Thu bắt đầu trước khi Đông Xuân kết thúc"
	}
	if !found {
		t.Errorf("chồng ngày: %v", errs)
	}

	var list api.SeasonList
	e.ok(http.MethodPost, "/v1/admin/catalog/seasons/year", http.StatusCreated, defaults, &list)
	if len(list.Items) != 4 {
		t.Fatalf("tạo năm: %+v", list)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/seasons/year", defaults)["year"]; got != "Năm 2026 – 2027 đã có đủ 3 mùa vụ" {
		t.Errorf("trùng năm: %q", got)
	}

	byKind := map[api.SeasonKind]api.Season{}
	for _, s := range list.Items {
		byKind[s.Kind] = s
	}
	ws := byKind[api.SeasonKindWinterSpring]
	if ws.Status != api.SeasonStatusRunning {
		t.Errorf("Đông Xuân 2026 ngày 07/12/2026: %s", ws.Status)
	}
	if byKind[api.SeasonKindSummerAutumn].Status != api.SeasonStatusUpcoming {
		t.Errorf("Hè Thu: %s", byKind[api.SeasonKindSummerAutumn].Status)
	}

	// Kéo Đông Xuân lấn sang Hè Thu thì báo lỗi; sửa trong khung thì được.
	ha := byKind[api.SeasonKindSummerAutumn]
	e.invalid(http.MethodPut, "/v1/admin/catalog/seasons/"+ws.Id.String(),
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: date(2027, 4, 15)})
	var updated api.Season
	e.ok(http.MethodPut, "/v1/admin/catalog/seasons/"+ws.Id.String(), http.StatusOK,
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: date(2027, 3, 20)}, &updated)
	if updated.EndsOn != date(2027, 3, 20) {
		t.Errorf("sửa mùa: %+v", updated)
	}

	var closed api.Season
	e.ok(http.MethodPost, "/v1/admin/catalog/seasons/"+ha.Id.String()+"/close", http.StatusOK, nil, &closed)
	if closed.Status != api.SeasonStatusClosed {
		t.Errorf("đóng mùa: %s", closed.Status)
	}
	var public api.SeasonList
	r := e.do(http.MethodGet, "/v1/catalog/seasons", e.manager, nil)
	if err := json.Unmarshal(r.body, &public); err != nil {
		t.Fatal(err)
	}
	for _, s := range public.Items {
		if s.Id == ha.Id {
			t.Error("HTX vẫn thấy mùa đã đóng")
		}
	}
	if len(public.Items) != 3 {
		t.Errorf("HTX thấy %d mùa", len(public.Items))
	}
	e.fail(http.MethodPut, "/v1/admin/catalog/seasons/"+uuid.Must(uuid.NewV7()).String(), e.admin,
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: ws.EndsOn}, http.StatusNotFound, shared.CodeNotFound)
}

func (e *env) crop(name string, group api.CropGroup) api.Crop {
	e.t.Helper()
	var c api.Crop
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: name, CropGroup: group}, &c)
	return c
}

// FN-02: hệ số rơm (tấn/ha) bắt buộc với lúa, không dùng cho cây khác; tên giống không trùng trong một cây; ẩn
// giống thì HTX không thấy.
func TestVarieties(t *testing.T) {
	e := setup(t)
	rice := e.crop("Lúa", api.CropGroupRice)
	mango := e.crop("Xoài", api.CropGroupFruit)
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/crops", api.CropInput{Name: " lúa ", CropGroup: api.CropGroupRice})["name"]; got != "Cây lúa đã có" {
		t.Errorf("trùng cây: %q", got)
	}

	in := api.VarietyInput{
		CropId: rice.Id, Name: "OM18", Lifecycle: api.CropLifecycleShort,
		GrowthDaysMin: ptr(95), GrowthDaysMax: ptr(100),
		SeasonKinds: []api.SeasonKind{api.SeasonKindWinterSpring, api.SeasonKindSummerAutumn},
		YieldUnit:   api.YieldUnitTon, HarvestMode: api.HarvestModeSingle,
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", in)["strawTonPerHa"]; got != "Chưa nhập hệ số rơm" {
		t.Errorf("thiếu hệ số rơm: %q", got)
	}
	in.StrawTonPerHa = ptr(api.Quantity("4.5"))
	var om18 api.Variety
	e.ok(http.MethodPost, "/v1/admin/catalog/varieties", http.StatusCreated, in, &om18)
	if om18.StrawTonPerHa == nil || *om18.StrawTonPerHa != "4.5" || om18.CropGroup != api.CropGroupRice {
		t.Errorf("giống: %+v", om18)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", in)["name"]; got != "Giống OM18 đã có" {
		t.Errorf("trùng giống: %q", got)
	}

	fruit := api.VarietyInput{
		CropId: mango.Id, Name: "Cát Hòa Lộc", Lifecycle: api.CropLifecyclePerennial,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWholeYear}, YieldUnit: api.YieldUnitKg,
		HarvestMode: api.HarvestModeMultiple, StrawTonPerHa: ptr(api.Quantity("1")),
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", fruit)["strawTonPerHa"]; got != "Hệ số rơm chỉ dùng cho lúa" {
		t.Errorf("hệ số rơm cây ăn trái: %q", got)
	}
	fruit.StrawTonPerHa = nil
	e.ok(http.MethodPost, "/v1/admin/catalog/varieties", http.StatusCreated, fruit, nil)

	var list api.VarietyList
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?cropGroup=rice", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Counts.All != 2 || list.Counts.Fruit != 1 || list.Items[0].Name != "OM18" {
		t.Errorf("lọc theo nhóm: %+v", list)
	}
	e.invalid(http.MethodGet, "/v1/admin/catalog/varieties?cropGroup=lua", nil)

	e.ok(http.MethodPut, "/v1/admin/catalog/varieties/"+om18.Id.String()+"/visibility", http.StatusOK, api.Visibility{Hidden: true}, nil)
	r := e.do(http.MethodGet, "/v1/catalog/varieties", e.staff, nil)
	var public api.VarietyList
	if err := json.Unmarshal(r.body, &public); err != nil {
		t.Fatal(err)
	}
	if len(public.Items) != 1 || public.Items[0].Name != "Cát Hòa Lộc" {
		t.Errorf("HTX thấy giống đã ẩn: %+v", public.Items)
	}
	if e.auditCount("variety.hide") != 1 {
		t.Error("thiếu audit variety.hide")
	}
}

// FN-03: vật tư có đơn vị, giá tham khảo; loại máy gắn nhóm cây hoặc Mọi cây.
func TestMaterialsAndMachineTypes(t *testing.T) {
	e := setup(t)
	var urea api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated, api.MaterialInput{
		Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg",
		ReferencePrice: ptr(api.Money("12500")), MinStock: ptr(api.Quantity("100")),
	}, &urea)
	if urea.ReferencePrice == nil || *urea.ReferencePrice != "12500" {
		t.Errorf("vật tư: %+v", urea)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{
		Name: "Thuốc", Group: api.MaterialGroupPesticide, Unit: "chai", ReferencePrice: ptr(api.Money("12.5")),
	}); got["referencePrice"] == "" {
		t.Errorf("giá lẻ: %v", got)
	}

	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{
		Name: "Máy gặt", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa, CropGroups: []api.CropGroup{},
	})["cropGroups"]; got != "Chọn ít nhất một nhóm cây hoặc Mọi cây" {
		t.Errorf("thiếu nhóm cây: %q", got)
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Máy gặt đập liên hợp", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, nil)
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Drone phun thuốc", FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitHa,
		AllCrops: true, CropGroups: []api.CropGroup{},
	}, nil)
	var fruitMachines api.MachineTypeList
	r := e.do(http.MethodGet, "/v1/catalog/machine-types?cropGroup=fruit", e.manager, nil)
	if err := json.Unmarshal(r.body, &fruitMachines); err != nil {
		t.Fatal(err)
	}
	if len(fruitMachines.Items) != 1 || fruitMachines.Items[0].Name != "Drone phun thuốc" {
		t.Errorf("loại máy cho cây ăn trái: %+v", fruitMachines.Items)
	}
}

// FN-04: thông số kiểm mẫu có lịch sử; bảng giá theo tỉnh, điểm giao, ngày áp dụng.
func TestByproductParamsAndPrices(t *testing.T) {
	e := setup(t)
	var straw api.Byproduct
	e.ok(http.MethodPost, "/v1/admin/catalog/byproducts", http.StatusCreated,
		api.ByproductInput{Name: "Rơm cuộn", SourceGroup: "Lúa", Unit: "cuộn"}, &straw)
	base := "/v1/admin/catalog/byproducts/" + straw.Id.String() + "/params"
	if got := e.invalid(http.MethodPost, base, api.ByproductParamInput{UnitWeightMinKg: "15", UnitWeightMaxKg: "14"})["unitWeightMaxKg"]; got != "Phải lớn hơn mức “từ” (15,0 kg)" {
		t.Errorf("khoảng khối lượng: %q", got)
	}
	e.ok(http.MethodPost, base, http.StatusCreated, api.ByproductParamInput{
		UnitWeightMinKg: "15", UnitWeightMaxKg: "20", AvgKgPerUnit: ptr(api.Quantity("17.5")),
		EquivalencePct: ptr(api.Quantity("10")), MinSamples: ptr(5),
	}, nil)
	e.ok(http.MethodPost, base, http.StatusCreated, api.ByproductParamInput{UnitWeightMinKg: "16", UnitWeightMaxKg: "21"}, nil)
	var params api.ByproductParamList
	e.ok(http.MethodGet, base, http.StatusOK, nil, &params)
	if len(params.Items) != 2 {
		t.Fatalf("lịch sử thông số: %+v", params)
	}
	var got api.ByproductList
	e.ok(http.MethodGet, "/v1/admin/catalog/byproducts", http.StatusOK, nil, &got)
	if cp := got.Items[0].CurrentParam; cp == nil || cp.UnitWeightMinKg != "16" {
		t.Errorf("thông số đang dùng: %+v", got.Items[0])
	}

	price := api.ByproductPriceInput{
		ByproductId: straw.Id, ProvinceCode: "92", DeliveryPoint: api.DeliveryPointField,
		Price: "25000", EffectiveOn: date(2026, 12, 15),
	}
	var p api.ByproductPrice
	e.ok(http.MethodPost, "/v1/admin/catalog/byproduct-prices", http.StatusCreated, price, &p)
	if !p.Upcoming || p.ProvinceName != "Tỉnh Thử" {
		t.Errorf("giá sắp áp dụng: %+v", p)
	}
	if e.invalid(http.MethodPost, "/v1/admin/catalog/byproduct-prices", price)["effectiveOn"] == "" {
		t.Error("trùng ngày áp dụng không báo lỗi")
	}
	price.EffectiveOn = date(2026, 12, 1)
	for _, code := range []string{"92001", "93"} {
		price.ProvinceCode = code
		if e.invalid(http.MethodPost, "/v1/admin/catalog/byproduct-prices", price)["provinceCode"] == "" {
			t.Errorf("mã %s (xã hoặc tỉnh hết hiệu lực) được dùng làm tỉnh", code)
		}
	}
	var provinces api.AdmUnitList
	e.ok(http.MethodGet, "/v1/admin/catalog/provinces", http.StatusOK, nil, &provinces)
	if len(provinces.Items) != 1 || provinces.Items[0].Code != "92" {
		t.Errorf("tỉnh còn hiệu lực: %+v", provinces.Items)
	}
	var prices api.ByproductPriceList
	e.ok(http.MethodGet, "/v1/admin/catalog/byproduct-prices?provinceCode=92", http.StatusOK, nil, &prices)
	if len(prices.Items) != 1 {
		t.Errorf("bảng giá: %+v", prices)
	}
}

func (e *env) process(t *testing.T) (api.ProcessDetail, api.Material, api.MachineType) {
	t.Helper()
	rice := e.crop("Lúa", api.CropGroupRice)
	var m api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated,
		api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg"}, &m)
	var mt api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Drone phun thuốc", FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitHa, AllCrops: true,
		CropGroups: []api.CropGroup{},
	}, &mt)
	var p api.ProcessDetail
	e.ok(http.MethodPost, "/v1/admin/catalog/processes", http.StatusCreated, api.CreateProcess{
		Code: "qt-lua-dx", CropId: rice.Id, Stages: []string{"Làm đất", "Chăm sóc"},
	}, &p)
	return p, m, mt
}

func step(name string, day int, materials ...api.ProcessStepMaterial) api.ProcessStep {
	if materials == nil {
		materials = []api.ProcessStepMaterial{}
	}
	return api.ProcessStep{Name: name, DayOffset: day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: materials}
}

// FN-05: quy trình có phiên bản; sửa bản đã phát hành tạo bản mới, bản cũ giữ nguyên (BR-01); HTX chỉ thấy quy
// trình Đang dùng.
func TestProcessVersions(t *testing.T) {
	e := setup(t)
	p, urea, drone := e.process(t)
	if p.Code != "QT-LUA-DX" || p.Version != 1 || p.Published || p.Status != api.ProcessStatusDraft || len(p.Stages) != 2 {
		t.Fatalf("tạo quy trình: %+v", p)
	}
	path := "/v1/admin/catalog/processes/" + p.Id.String()

	// Bản nháp không có bước thì không phát hành được; HTX không thấy bản nháp.
	e.invalid(http.MethodPost, path+"/publish", nil)
	e.fail(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.manager, nil, http.StatusNotFound, shared.CodeNotFound)

	bad := api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{Name: "Làm đất", Steps: []api.ProcessStep{
		{Name: " ", DayOffset: -1, Materials: []api.ProcessStepMaterial{{MaterialId: uuid.Must(uuid.NewV7()), QtyPerHa: "0"}}},
	}}}}
	errs := e.invalid(http.MethodPut, path+"/content", bad)
	for k, want := range map[string]string{
		"stages[0].steps[0].name":                    "Nhập tên bước",
		"stages[0].steps[0].dayOffset":               "Ngày thứ phải từ 0 trở lên",
		"stages[0].steps[0].guide":                   "Cần hướng dẫn để HTX làm đúng",
		"stages[0].steps[0].materials[0].qtyPerHa":   "Định mức/ha phải là số lớn hơn 0",
		"stages[0].steps[0].materials[0].materialId": "Chọn vật tư trong danh mục",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q", k, errs[k], want)
		}
	}

	spray := step("Phun thuốc", 20)
	spray.MachineTypeId = &drone.Id
	spray.PhotoRequired = true
	content := api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{
		{Name: "Làm đất", Steps: []api.ProcessStep{step("Cày ải", 0)}},
		{Name: "Chăm sóc", Steps: []api.ProcessStep{
			step("Bón thúc", 10, api.ProcessStepMaterial{MaterialId: urea.Id, QtyPerHa: "50.5"}), spray,
		}},
	}}
	var draft api.ProcessDetail
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &draft)
	if draft.Version != 1 || draft.Published || len(draft.Versions) != 1 {
		t.Errorf("sửa bản nháp không tạo bản mới: %+v", draft)
	}
	var published api.ProcessDetail
	e.ok(http.MethodPost, path+"/publish", http.StatusOK, nil, &published)
	if !published.Published || published.Status != api.ProcessStatusActive {
		t.Fatalf("phát hành: %+v", published)
	}
	m := published.Stages[1].Steps[0].Materials[0]
	if m.QtyPerHa != "50.5" || m.Unit == nil || *m.Unit != "kg" {
		t.Errorf("vật tư gợi ý: %+v", m)
	}
	if mt := published.Stages[1].Steps[1].MachineTypeName; mt == nil || *mt != "Drone phun thuốc" {
		t.Errorf("loại máy gợi ý: %v", mt)
	}

	// Bản đã phát hành không sửa được, kể cả bằng SQL trực tiếp.
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE process_step SET name = 'Sửa lén' WHERE version_id = (SELECT id FROM process_version WHERE process_id = $1)`, p.Id); err == nil ||
		!strings.Contains(err.Error(), "phát hành") && !strings.Contains(err.Error(), "published") {
		t.Errorf("DB cho sửa bản đã phát hành: %v", err)
	}

	// Lưu dựa trên bản cũ thì CONFLICT; lưu đúng thì thành bản 2, đã phát hành, bản 1 giữ nguyên.
	content.Stages[0].Steps[0].DayOffset = 2
	e.fail(http.MethodPut, path+"/content", e.admin, api.SaveProcessContent{BaseVersion: 0, Stages: content.Stages},
		http.StatusConflict, shared.CodeConflict)
	var v2 api.ProcessDetail
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &v2)
	if v2.Version != 2 || !v2.Published || len(v2.Versions) != 2 || v2.Stages[0].Steps[0].DayOffset != 2 {
		t.Errorf("bản 2: %+v", v2)
	}
	var oldDay int
	if err := e.pool.QueryRow(context.Background(), `
SELECT s.day_offset FROM process_step s JOIN process_version v ON v.id = s.version_id
WHERE v.process_id = $1 AND v.version = 1 AND s.position = 1`, p.Id).Scan(&oldDay); err != nil || oldDay != 0 {
		t.Errorf("bản 1 bị đổi: %d %v", oldDay, err)
	}

	r := e.do(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.staff, nil)
	var public api.ProcessDetail
	if err := json.Unmarshal(r.body, &public); err != nil || public.Version != 2 {
		t.Errorf("HTX đọc quy trình: %s %v", r.body, err)
	}
	var list api.ProcessList
	e.ok(http.MethodGet, "/v1/admin/catalog/processes?status=active", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].StepCount != 3 || list.Items[0].PublishedVersion == nil || *list.Items[0].PublishedVersion != 2 {
		t.Errorf("danh sách quy trình: %+v", list)
	}

	e.ok(http.MethodPost, path+"/close", http.StatusOK, nil, nil)
	e.fail(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.staff, nil, http.StatusNotFound, shared.CodeNotFound)
	for _, action := range []string{"process.create", "process.content", "process.publish", "process.close"} {
		if e.auditCount(action) == 0 {
			t.Errorf("thiếu audit %s", action)
		}
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{
		Code: "QT-LUA-DX", CropId: p.CropId, Stages: []string{"Làm đất"},
	})["code"]; got != "Mã quy trình QT-LUA-DX đã có" {
		t.Errorf("trùng mã: %q", got)
	}
}
