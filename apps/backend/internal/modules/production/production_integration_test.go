//go:build integration

// Test e2e G4 (BRD v1.8): kế hoạch sản xuất (FN-14), nhật ký sản xuất (FN-15), sản lượng thu hoạch (FN-16) và cách
// ly dữ liệu giữa các HTX. Route dựng như cmd/api; kho ảnh là bản giả trong bộ nhớ.
package production_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA     = uuid.MustParse("0193c000-0000-7000-8000-00000000000a")
	htxB     = uuid.MustParse("0193c000-0000-7000-8000-00000000000b")
	adminID  = uuid.MustParse("0193c000-0000-7000-8000-000000000301")
	managerA = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193c000-0000-7000-8000-000000000102")
	managerB = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
	landLua  = uuid.MustParse("01938a00-0000-7000-8000-000000000001")
	landCAT  = uuid.MustParse("01938a00-0000-7000-8000-000000000002")
	// Thửa: P1, P2 đất lúa của HTX A; P3 đất cây ăn trái của HTX A; PB đất lúa của HTX B.
	p1 = uuid.MustParse("0193d000-0000-7000-8000-000000000001")
	p2 = uuid.MustParse("0193d000-0000-7000-8000-000000000002")
	p3 = uuid.MustParse("0193d000-0000-7000-8000-000000000003")
	pB = uuid.MustParse("0193d000-0000-7000-8000-0000000000b1")
)

// now: 10:00 ngày 08/12/2026 giờ Việt Nam.
var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

// fakeStore là kho ảnh giả: link ký sẵn là chuỗi cố định, tệp "lên kho" khi test gọi put.
type fakeStore struct {
	mu   sync.Mutex
	objs map[string]bool
}

func (f *fakeStore) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://kho.test/put/" + key, nil
}

func (f *fakeStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://kho.test/get/" + key, nil
}

func (f *fakeStore) Exists(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.objs[key], nil
}

func (f *fakeStore) put(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[key] = true
}

type env struct {
	t                 *testing.T
	pool              *pgxpool.Pool
	router            http.Handler
	admin, mA, sA, mB string
	clock             *time.Time
	store             *fakeStore
	svc               production.Service

	winter, whole api.Season // Đông Xuân 2026 – 2027, Cả năm 2026 – 2027
	om18, xoai    api.Variety
	qtLua, qtXoai api.ProcessDetail
	urea          api.Material
	harvester     api.MachineType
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
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, true, now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
		[]uuid.UUID{htxA, htxB})
	user := func(id uuid.UUID, phone, name string, admin bool) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, 'active', now())`, id, name, phone, admin)
	}
	user(adminID, "0900000301", "Admin", true)
	user(managerA, "0900000101", "Quản lý A", false)
	user(staffA, "0900000102", "Cán bộ A", false)
	user(managerB, "0900000201", "Quản lý B", false)
	staffMembership := uuid.Must(uuid.NewV7())
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff'), ($6, $7, $8, 'manager')`,
		uuid.Must(uuid.NewV7()), managerA, htxA, staffMembership, staffA, uuid.Must(uuid.NewV7()), managerB, htxB)
	// Cán bộ A: Kế hoạch chỉ xem, Nhật ký nhập.
	exec(`DELETE FROM user_permission WHERE membership_id = $1`, staffMembership)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'plan', 'view'), ($1, 'diary', 'edit')`, staffMembership)
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)
	// Diện tích khai báo (FN-12): A 100 ha lúa, 10 ha cây ăn trái; B 20 ha lúa.
	land := func(h, by uuid.UUID, areas map[uuid.UUID]string) {
		v := uuid.Must(uuid.NewV7())
		exec(`INSERT INTO htx_land_version (id, htx_id, effective_on, created_by, created_at) VALUES ($1, $2, '2026-11-01', $3, now())`, v, h, by)
		for lt, a := range areas {
			exec(`INSERT INTO htx_land_area (version_id, htx_id, land_type_id, area_ha) VALUES ($1, $2, $3, $4::numeric)`, v, h, lt, a)
		}
	}
	land(htxA, managerA, map[uuid.UUID]string{landLua: "100", landCAT: "10"})
	land(htxB, managerB, map[uuid.UUID]string{landLua: "20"})
	parcel := func(id, h uuid.UUID, seq int, lt uuid.UUID, area string, by uuid.UUID) {
		exec(`INSERT INTO parcel (id, htx_id, seq, code, name, land_type_id, area_ha, created_by, created_at, updated_by, updated_at)
		      VALUES ($1, $2, $3, $4, $5, $6, $7::numeric, $8, now(), $8, now())`, id, h, seq, fmt.Sprintf("T%03d", seq),
			fmt.Sprintf("Thửa %d", seq), lt, area, by)
	}
	parcel(p1, htxA, 1, landLua, "60", managerA)
	parcel(p2, htxA, 2, landLua, "50", managerA)
	parcel(p3, htxA, 3, landCAT, "10", managerA)
	parcel(pB, htxB, 1, landLua, "20", managerB)

	secret := []byte("khoa-ky-token-cho-test-du-32-ky-tu!!")
	tokens, err := auth.NewTokens(secret, 15*time.Minute, 24*time.Hour)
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
	clock := now
	nowFn := func() time.Time { return clock }
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	store := &fakeStore{objs: map[string]bool{}}

	r := httpserver.NewRouter(httpserver.Options{Logger: logger})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser, requireAdmin := auth.RequireUser(tokens), guard.RequirePlatformAdmin()
	cat := catalog.New(pool, nowFn)
	cat.Register(r, requireUser, requireAdmin)
	h := htx.New(pool, nowFn, cat.Service())
	prod := production.New(production.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Storage: store, Now: nowFn,
		Stocktakes: inventory.StocktakeChecker(pool)})
	prod.Register(r, requireUser, production.Guards{
		PlanView: guard.Require(shared.ModulePlan, shared.LevelView), PlanEdit: guard.Require(shared.ModulePlan, shared.LevelEdit),
		DiaryView: guard.Require(shared.ModuleDiary, shared.LevelView), DiaryEdit: guard.Require(shared.ModuleDiary, shared.LevelEdit),
		Idempotency: idem,
	})
	e := &env{
		t: t, pool: pool, router: r, clock: &clock, store: store, svc: prod.Service(),
		admin: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false),
	}
	e.catalog()
	return e
}

// catalog tạo danh mục qua API Admin: mùa vụ 2026, lúa OM18 (thu một lần, tấn), xoài (thu nhiều đợt, kg), quy trình
// lúa 18 bước, quy trình xoài 3 bước, vật tư, máy gặt.
func (e *env) catalog() {
	t := e.t
	admin := func(method, path string, body, out any) {
		t.Helper()
		e.ok(req{method: method, path: path, token: e.admin, body: body}, 0, out)
	}
	var defaults api.CreateSeasonYear
	admin(http.MethodGet, "/v1/admin/catalog/seasons/defaults?year=2026", nil, &defaults)
	var seasons api.SeasonList
	admin(http.MethodPost, "/v1/admin/catalog/seasons/year", defaults, nil)
	admin(http.MethodGet, "/v1/admin/catalog/seasons?year=2026", nil, &seasons)
	for _, s := range seasons.Items {
		switch s.Kind {
		case api.SeasonKindWinterSpring:
			e.winter = s
		case api.SeasonKindWholeYear:
			e.whole = s
		}
	}
	var rice, mango api.Crop
	admin(http.MethodPost, "/v1/admin/catalog/crops", api.CropInput{Name: "Lúa", CropGroup: api.CropGroupRice}, &rice)
	admin(http.MethodPost, "/v1/admin/catalog/crops", api.CropInput{Name: "Xoài", CropGroup: api.CropGroupFruit}, &mango)
	admin(http.MethodPost, "/v1/admin/catalog/varieties", api.VarietyInput{
		CropId: rice.Id, Name: "OM18", HarvestMode: api.HarvestModeSingle, Lifecycle: api.CropLifecycleShort,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWinterSpring}, YieldUnit: api.YieldUnitTon, StrawTonPerHa: ptr("6"),
	}, &e.om18)
	admin(http.MethodPost, "/v1/admin/catalog/varieties", api.VarietyInput{
		CropId: mango.Id, Name: "Cát Hòa Lộc", HarvestMode: api.HarvestModeMultiple, Lifecycle: api.CropLifecyclePerennial,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWholeYear}, YieldUnit: api.YieldUnitKg,
	}, &e.xoai)
	admin(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg"}, &e.urea)
	admin(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{
		Name: "Máy gặt đập liên hợp", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, &e.harvester)

	// Quy trình lúa 18 bước: bước 3 bắt buộc ảnh; bước 4 có vật tư gợi ý; bước 18 Thu hoạch ngày thứ 95.
	step := func(name string, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, DayOffset: day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: []api.ProcessStepMaterial{}}
	}
	prep := []api.ProcessStep{step("Cày ải", 0), step("Trục bùn", 1), step("Sạ giống", 2)}
	prep[2].PhotoRequired = true
	care := []api.ProcessStep{}
	for i := 4; i <= 17; i++ {
		s := step(fmt.Sprintf("Chăm sóc lần %d", i-3), 10*(i-3))
		if i == 4 {
			s.Materials = []api.ProcessStepMaterial{{MaterialId: e.urea.Id, QtyPerHa: "50"}}
		}
		care = append(care, s)
	}
	harvest := step("Thu hoạch", 95)
	harvest.MachineTypeId = &e.harvester.Id
	e.qtLua = e.publish("qt-lua-om18", rice.Id, &e.om18.Id, []api.ProcessStage{
		{Name: "Làm đất", Steps: prep}, {Name: "Chăm sóc", Steps: care}, {Name: "Thu hoạch", Steps: []api.ProcessStep{harvest}},
	})
	e.qtXoai = e.publish("qt-xoai", mango.Id, nil, []api.ProcessStage{
		{Name: "Chăm sóc", Steps: []api.ProcessStep{step("Tỉa cành", 0), step("Bón phân", 10)}},
		{Name: "Thu hoạch", Steps: []api.ProcessStep{step("Thu hoạch", 30)}},
	})
}

func (e *env) publish(code string, crop uuid.UUID, variety *uuid.UUID, stages []api.ProcessStage) api.ProcessDetail {
	e.t.Helper()
	names := make([]string, len(stages))
	for i, s := range stages {
		names[i] = s.Name
	}
	var p api.ProcessDetail
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/processes", token: e.admin,
		body: api.CreateProcess{Code: code, CropId: crop, VarietyId: variety, Stages: names}}, 0, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	e.ok(req{method: http.MethodPut, path: path + "/content", token: e.admin, body: api.SaveProcessContent{BaseVersion: 1, Stages: stages}}, 0, nil)
	e.ok(req{method: http.MethodPost, path: path + "/publish", token: e.admin}, 0, &p)
	return p
}

type resp struct {
	code int
	body []byte
}

type req struct {
	method, path, token string
	htx                 *uuid.UUID
	key                 string
	body                any
}

func (e *env) send(q req) resp {
	e.t.Helper()
	var rd io.Reader
	if q.body != nil {
		buf, err := json.Marshal(q.body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	} else if q.method == http.MethodPost || q.method == http.MethodPut {
		rd = strings.NewReader("{}")
	}
	r := httptest.NewRequest(q.method, q.path, rd)
	r.Header.Set("Content-Type", "application/json")
	if q.token != "" {
		r.Header.Set("Authorization", "Bearer "+q.token)
	}
	if q.htx != nil {
		r.Header.Set("X-Htx-Id", q.htx.String())
	}
	if q.key != "" {
		r.Header.Set("Idempotency-Key", q.key)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, r)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

func newKey() string { return uuid.Must(uuid.NewV7()).String() }

// ok gửi và kiểm status (0 là mọi 2xx).
func (e *env) ok(q req, status int, out any) resp {
	e.t.Helper()
	r := e.send(q)
	if (status == 0 && (r.code < 200 || r.code > 299)) || (status != 0 && r.code != status) {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", q.method, q.path, r.code, status, r.body)
	}
	if out != nil {
		if err := json.Unmarshal(r.body, out); err != nil {
			e.t.Fatalf("body %q: %v", r.body, err)
		}
	}
	return r
}

type errBody struct {
	Code    shared.ErrorCode `json:"code"`
	Details []api.FieldError `json:"details"`
}

func (e *env) fail(q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	r := e.send(q)
	if r.code != status {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", q.method, q.path, r.code, status, r.body)
	}
	var b errBody
	if err := json.Unmarshal(r.body, &b); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
	if b.Code != code {
		e.t.Fatalf("%s %s: code %s, muốn %s: %s", q.method, q.path, b.Code, code, r.body)
	}
	out := map[string]string{}
	for _, d := range b.Details {
		out[d.Path] = d.Message
	}
	return out
}

func (e *env) invalid(q req) map[string]string {
	e.t.Helper()
	return e.fail(q, http.StatusBadRequest, shared.CodeValidationFailed)
}

// write là request ghi của tài khoản token vào HTX h, kèm Idempotency-Key mới.
func write(method, path, token string, h uuid.UUID, body any) req {
	return req{method: method, path: path, token: token, htx: &h, key: newKey(), body: body}
}

func get(path, token string, h uuid.UUID) req {
	return req{method: http.MethodGet, path: path, token: token, htx: &h}
}

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

// sameJSON so hai body JSON theo nội dung (bản lưu chống gửi trùng không giữ thứ tự khóa).
func sameJSON(a, b []byte) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

func (e *env) riceInput(parcels ...api.PlanParcelInput) api.PlanInput {
	return api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: e.om18.Id, ProcessId: e.qtLua.Id,
		Parcels: parcels, StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "390",
	}
}

func (e *env) createPlan(in api.PlanInput) api.PlanDetail {
	e.t.Helper()
	var out api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, in), http.StatusCreated, &out)
	return out
}

func (e *env) steps(planID uuid.UUID) []api.DiaryStep {
	e.t.Helper()
	var l api.DiaryStepList
	e.ok(get("/v1/diary/plans/"+planID.String()+"/steps", e.sA, htxA), http.StatusOK, &l)
	return l.Steps
}

func work(stepID uuid.UUID, area string) api.DiaryWorkInput {
	return api.DiaryWorkInput{StepId: stepID, AreaHa: area, Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
}

// stocktake thêm một phiếu kiểm kê của HTX A (FN-17 BR-05: chốt vụ cần kiểm kê đã lưu).
func (e *env) stocktake(on, status string) {
	e.t.Helper()
	id := uuid.Must(uuid.NewV7())
	var savedAt any
	if status == "saved" {
		savedAt = now
	}
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO stocktake (id, htx_id, code, counted_on, status, saved_at, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, now(), $7, now())`, id, htxA, "KK-"+id.String(), on, status, savedAt, managerA); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// FN-14: khung vụ, lập kế hoạch sinh bước nhật ký (AC-02), đất còn trống (AC-01), thửa chồng thời gian (AC-05),
// trạng thái mùa vụ (G4-06), quyền Nhập.
func TestPlanCreate(t *testing.T) {
	e := setup(t)
	seasonPath := "/v1/plans/seasons/" + e.winter.Id.String()

	var year api.PlanYear
	e.ok(get("/v1/plans?year=2026", e.sA, htxA), http.StatusOK, &year)
	if year.Year != 2026 || year.LandTotalHa != "110" || len(year.Seasons) != 4 || year.Seasons[0].Status != api.SeasonPlanStatusNotPlanned {
		t.Fatalf("kế hoạch năm: %+v", year)
	}

	// Bước 1: khung vụ trong khung chuẩn Admin; Cán bộ chỉ xem không lưu được.
	frame := api.HtxSeasonInput{StartsOn: d("2026-11-20"), EndsOn: d("2027-03-15")}
	e.fail(write(http.MethodPut, seasonPath, e.sA, htxA, frame), http.StatusForbidden, shared.CodeForbidden)
	if got := e.invalid(write(http.MethodPut, seasonPath, e.mA, htxA, api.HtxSeasonInput{StartsOn: d("2027-03-15"), EndsOn: d("2027-03-01")}))["endsOn"]; got != "Ngày kết thúc phải sau ngày bắt đầu" {
		t.Errorf("khung vụ ngược ngày: %q", got)
	}
	var sum api.PlanSeasonSummary
	e.ok(write(http.MethodPut, seasonPath, e.mA, htxA, frame), http.StatusOK, &sum)
	if sum.Status != api.SeasonPlanStatusDraft || sum.StartsOn == nil || sum.StartsOn.String() != "2026-11-20" {
		t.Errorf("khung vụ: %+v", sum)
	}

	// Bước 3: quy trình Đang dùng của cây, gợi ý theo giống.
	var opts api.PlanProcessOptionList
	e.ok(get("/v1/plans/process-options?varietyId="+e.om18.Id.String(), e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 1 || !opts.Items[0].Suggested || opts.Items[0].StepCount != 18 {
		t.Fatalf("quy trình gợi ý: %+v", opts)
	}

	// Ngoại lệ: thiếu thửa, thiếu quy trình, ngày ngược, sản lượng 0, thửa khác loại đất.
	bad := e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "10"}, api.PlanParcelInput{ParcelId: p3, AreaHa: "5"})
	bad.ProcessId, bad.EndsOn, bad.ExpectedYield = uuid.Nil, d("2026-11-01"), "0"
	errs := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, bad))
	for k, want := range map[string]string{
		"processId":           "Chưa chọn quy trình",
		"endsOn":              "Ngày kết thúc phải sau ngày bắt đầu",
		"expectedYield":       "Nhập sản lượng dự kiến lớn hơn 0",
		"parcels[1].parcelId": "Các thửa trong một kế hoạch phải cùng loại đất",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], want, errs)
		}
	}
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.riceInput()))["parcels"]; got != "Chọn ít nhất một thửa" {
		t.Errorf("thiếu thửa: %q", got)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "61"})))["parcels[0].areaHa"]; got != "Diện tích trồng không vượt diện tích thửa (60 ha)" {
		t.Errorf("vượt diện tích thửa: %q", got)
	}
	// Cán bộ HTX chỉ xem kế hoạch: không lập được.
	e.fail(write(http.MethodPost, "/v1/plans", e.sA, htxA, e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"})), http.StatusForbidden, shared.CodeForbidden)

	// AC-02: quy trình 18 bước sinh đúng 18 bước nhật ký, ngày dự kiến = ngày bắt đầu + ngày thứ.
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	if plan.Plan.StepCount != 18 || plan.Plan.AreaHa != "60" || plan.Plan.Status != api.PlanStatusDraft || plan.LandFree.FreeHa != "40" ||
		plan.Plan.ProcessVersion != 1 || plan.Plan.LandTypeName != "Lúa" || len(plan.Parcels) != 1 || plan.Parcels[0].Code != "T001" {
		t.Fatalf("kế hoạch: %+v", plan)
	}
	steps := e.steps(plan.Plan.Id)
	if len(steps) != 18 {
		t.Fatalf("số bước nhật ký: %d", len(steps))
	}
	for i, st := range steps {
		want := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC).AddDate(0, 0, e.stepDays()[i])
		if !st.DueOn.Equal(want) || st.Position != i+1 || st.IsHarvest != (i == 17) {
			t.Errorf("bước %d: hạn %s, muốn %s; thu hoạch %v", i+1, st.DueOn, want.Format(time.DateOnly), st.IsHarvest)
		}
	}
	if steps[3].SuggestedMaterials[0].MaterialName != "Phân Urê" || !steps[2].PhotoRequired {
		t.Errorf("nội dung bước chụp từ quy trình: %+v / %+v", steps[3], steps[2])
	}
	// Bản chụp diện tích lúc lưu (BR-04).
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1 AND land_snapshot->>'freeHa' = '100'`, plan.Plan.Id); n != 1 {
		t.Errorf("bản chụp diện tích: %d", n)
	}

	// AC-05: thửa P1 đã thuộc kế hoạch chồng thời gian; đánh dấu Xen canh thì lưu được và không chiếm thêm đất.
	overlap := e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "10"})
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, overlap))["parcels[0].parcelId"]; got != "Thửa đã thuộc kế hoạch Lúa · OM18 cùng thời gian. Chọn thửa khác hoặc đánh dấu Xen canh." {
		t.Errorf("thửa chồng thời gian: %q", got)
	}
	overlap.Intercrop = true
	inter := e.createPlan(overlap)
	if !inter.Plan.Intercrop || inter.LandFree.FreeHa != "40" {
		t.Errorf("xen canh: %+v", inter.LandFree)
	}
	// Luân canh: kế hoạch nối tiếp không chồng thời gian dùng lại thửa P1.
	next := e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"})
	next.StartsOn, next.EndsOn = d("2027-03-11"), d("2027-03-14")
	e.createPlan(next)

	// AC-01: vượt đất lúa còn trống → chặn, câu theo BRD.
	over := e.riceInput(api.PlanParcelInput{ParcelId: p2, AreaHa: "50"})
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, over))["parcels"]; got != "Diện tích vượt đất lúa còn trống (40 ha). Giảm diện tích hoặc sửa khai báo HTX." {
		t.Errorf("vượt đất còn trống: %q", got)
	}
	var free api.LandFree
	e.ok(get(fmt.Sprintf("/v1/plans/land-free?seasonId=%s&landTypeId=%s&from=2026-11-20&to=2027-03-10", e.winter.Id, landLua), e.sA, htxA), http.StatusOK, &free)
	if free.DeclaredHa != "100" || free.UsedHa != "60" || free.FreeHa != "40" {
		t.Errorf("đất còn trống: %+v", free)
	}
	var parcels api.PlanParcelOptionList
	e.ok(get(fmt.Sprintf("/v1/plans/parcel-options?seasonId=%s&from=2026-11-20&to=2027-03-10", e.winter.Id), e.mA, htxA), http.StatusOK, &parcels)
	if len(parcels.Items) != 3 || parcels.Items[0].BusyWith == nil || parcels.Items[1].BusyWith != nil {
		t.Errorf("thửa để chọn: %+v", parcels.Items)
	}
	e.fail(get("/v1/plans/land-free?seasonId="+e.winter.Id.String(), e.mA, htxA), http.StatusBadRequest, shared.CodeValidationFailed)

	// Mùa "Cả năm" chiếm thửa cả khung vụ (BR-02).
	mango := api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: e.xoai.Id, ProcessId: e.qtXoai.Id,
		Parcels: []api.PlanParcelInput{{ParcelId: p3, AreaHa: "10"}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-01-31"), ExpectedYield: "80000"}
	e.createPlan(mango)
	e.ok(get(fmt.Sprintf("/v1/plans/land-free?seasonId=%s&landTypeId=%s&from=2027-06-01&to=2027-07-01", e.whole.Id, landCAT), e.mA, htxA), http.StatusOK, &free)
	if free.FreeHa != "0" {
		t.Errorf("Cả năm phải chiếm đất cả khung vụ: %+v", free)
	}

	var detail api.PlanSeasonDetail
	e.ok(get(seasonPath, e.sA, htxA), http.StatusOK, &detail)
	if detail.Season.Status != api.SeasonPlanStatusPlanned || detail.Season.PlanCount != 3 || detail.Season.UsedHa != "120" || detail.Season.CropCount != 1 {
		t.Errorf("chi tiết vụ: %+v", detail.Season)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'plan.create' AND htx_id = $1`, htxA); n != 4 {
		t.Errorf("audit plan.create: %d", n)
	}

	// Góp ý quy trình cho Admin.
	e.ok(write(http.MethodPost, "/v1/process-feedback", e.mA, htxA, api.ProcessFeedbackInput{ProcessId: e.qtLua.Id, Version: 1, Content: "Bước 5 nên dời 2 ngày"}), http.StatusCreated, nil)
	if got := e.invalid(write(http.MethodPost, "/v1/process-feedback", e.mA, htxA, api.ProcessFeedbackInput{ProcessId: e.qtLua.Id, Version: 1, Content: " "}))["content"]; got != "Nhập nội dung góp ý" {
		t.Errorf("góp ý rỗng: %q", got)
	}
}

func (e *env) stepDays() []int {
	out := []int{0, 1, 2}
	for i := 4; i <= 17; i++ {
		out = append(out, 10*(i-3))
	}
	return append(out, 95)
}

// FN-15: xác nhận nhiều bước (AC-01), bắt buộc ảnh (AC-02), vật tư không đổi tồn kho (AC-03), máy móc (AC-04),
// gửi lại không trùng (AC-05), sửa, bỏ xác nhận (BR-05); FN-14 AC-03 (đã có nhật ký chỉ sửa thời gian).
func TestDiary(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	steps := e.steps(plan.Plan.Id)

	var seasons api.DiarySeasonList
	e.ok(get("/v1/diary/seasons?year=2026", e.sA, htxA), http.StatusOK, &seasons)
	// Hôm nay 08/12: bước 1–4 (ngày thứ 0, 1, 2, 10) đến hạn.
	if len(seasons.Items) != 1 || seasons.Items[0].DueCount != 4 || seasons.Items[0].UpcomingCount != 14 || seasons.Items[0].ConfirmedCount != 0 {
		t.Fatalf("vụ nhật ký: %+v", seasons.Items)
	}

	// AC-01: xác nhận 2 bước một lần → 2 bản ghi cùng ngày làm; gửi lại cùng Idempotency-Key không tạo bản trùng (AC-05).
	confirm := write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{
		work(steps[0].Id, "60"), work(steps[1].Id, "55.5"),
	}})
	var res api.ConfirmResult
	first := e.ok(confirm, http.StatusOK, &res)
	again := e.ok(confirm, http.StatusOK, nil)
	if !sameJSON(first.body, again.body) {
		t.Errorf("gửi lại phải trả cùng kết quả:\n%s\n%s", first.body, again.body)
	}
	if len(res.Steps) != 2 || res.Steps[0].DoneOn.String() != "2026-12-01" || res.Steps[1].DoneOn.String() != "2026-12-01" ||
		res.Steps[1].AreaHa == nil || *res.Steps[1].AreaHa != "55.5" || res.Plan.DoneCount != 2 || res.Plan.Status != api.PlanStatusInProgress ||
		res.NextStep == nil || res.NextStep.Position != 3 || res.Steps[0].ConfirmedByName == nil || *res.Steps[0].ConfirmedByName != "Cán bộ A" {
		t.Fatalf("xác nhận 2 bước: %+v", res)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'diary.confirm'`); n != 2 {
		t.Errorf("lịch sử xác nhận: %d", n)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}}))["items[0].stepId"]; got != "Bước 1 đã xác nhận" {
		t.Errorf("xác nhận lại: %q", got)
	}

	// AC-02: bước bắt buộc ảnh chưa có ảnh → chặn, câu theo BRD.
	photoStep := work(steps[2].Id, "60")
	if got := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-08"), Items: []api.DiaryWorkInput{photoStep}}))["items[0].stepId"]; got != "Bước 3 cần ảnh ruộng. Bỏ chọn bước 3 hoặc mở bước để chụp ảnh." {
		t.Errorf("bước bắt buộc ảnh: %q", got)
	}
	// Ảnh khai báo qua outbox (thời gian chụp, GPS); gửi lại cùng id không tạo bản trùng.
	photo := api.PhotoInput{Id: uuid.Must(uuid.NewV7()), TakenAt: ptr(now), Lat: ptr("10.035"), Lng: ptr("105.78")}
	photoPath := "/v1/diary/steps/" + steps[2].Id.String() + "/photos"
	var ph api.DiaryPhoto
	e.ok(write(http.MethodPost, photoPath, e.sA, htxA, photo), http.StatusCreated, &ph)
	e.ok(write(http.MethodPost, photoPath, e.sA, htxA, photo), http.StatusCreated, nil)
	if n := e.count(`SELECT count(*) FROM diary_photo WHERE step_id = $1`, steps[2].Id); n != 1 || ph.Uploaded || *ph.Lat != "10.035" {
		t.Errorf("khai báo ảnh: %d %+v", n, ph)
	}
	if got := e.invalid(write(http.MethodPost, photoPath, e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7()), Lat: ptr("10")}))["lat"]; got != "Vị trí ảnh không hợp lệ" {
		t.Errorf("GPS thiếu kinh độ: %q", got)
	}

	// Ngoại lệ: Có thay đổi mà không ghi chú; có loại máy mà chưa nhập khối lượng; diện tích vượt kế hoạch; ngày làm
	// sau hôm nay.
	photoStep.Deviation = true
	photoStep.AreaHa = "61"
	photoStep.Machines = []api.MachineUseInput{{MachineTypeId: e.harvester.Id, MachineCount: 1, Source: api.MachineSourceRented}}
	errs := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-09"), Items: []api.DiaryWorkInput{photoStep}}))
	for k, want := range map[string]string{
		"items[0].note":                 "Nhập ghi chú thay đổi",
		"items[0].machines[0].workload": "Nhập khối lượng công việc",
		"items[0].areaHa":               "Diện tích đã làm không vượt diện tích kế hoạch (60 ha)",
		"doneOn":                        "Ngày làm không được sau hôm nay",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], want, errs)
		}
	}

	// AC-04: bước có khai báo máy lưu đủ loại máy, nguồn máy, khối lượng. AC-03: vật tư chỉ ghi nhận.
	photoStep.AreaHa, photoStep.Note = "60", ptr("Sạ thưa hơn quy trình do giống tốt")
	photoStep.Machines[0].Workload = "12.5"
	step4 := work(steps[3].Id, "60")
	step4.Materials = []api.MaterialUse{{MaterialId: e.urea.Id, Qty: "3000"}}
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-08"), Items: []api.DiaryWorkInput{photoStep, step4}}), http.StatusOK, &res)
	m := res.Steps[0].Machines
	if len(m) != 1 || m[0].MachineTypeName != "Máy gặt đập liên hợp" || m[0].Source != api.MachineSourceRented || m[0].Workload != "12.5" ||
		m[0].WorkUnit != api.WorkUnitHa || !res.Steps[0].Deviation {
		t.Errorf("máy móc sử dụng: %+v", res.Steps[0])
	}
	if mat := res.Steps[1].Materials; len(mat) != 1 || mat[0].Qty != "3000" || *mat[0].Unit != "kg" {
		t.Errorf("vật tư sử dụng: %+v", mat)
	}
	// FN-15 BR-03, AC-03: vật tư ghi trong nhật ký không đổi tồn kho.
	if n := e.count(`SELECT count(*) FROM stock_movement WHERE htx_id = $1`, htxA); n != 0 {
		t.Errorf("nhật ký làm đổi tồn kho: %d biến động", n)
	}

	// Sửa nội dung, bỏ xác nhận (BR-05: lưu lịch sử giá trị cũ – mới; AC-03 không đổi tồn kho).
	stepPath := "/v1/diary/steps/" + steps[3].Id.String()
	var upd api.DiaryStep
	e.ok(write(http.MethodPut, stepPath, e.sA, htxA, api.UpdateDiaryStep{DoneOn: d("2026-12-07"), AreaHa: "50", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}), http.StatusOK, &upd)
	if upd.AreaHa == nil || *upd.AreaHa != "50" || len(upd.Materials) != 0 || upd.DoneOn.String() != "2026-12-07" {
		t.Errorf("sửa bước: %+v", upd)
	}
	upd = api.DiaryStep{}
	e.ok(write(http.MethodPost, stepPath+"/unconfirm", e.sA, htxA, api.ReasonInput{}), http.StatusOK, &upd)
	if upd.Status != api.DiaryStepStatusPending || upd.DoneOn != nil {
		t.Errorf("bỏ xác nhận: %+v", upd)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE entity = 'diary_step' AND entity_id = $1 AND action IN ('diary.update', 'diary.unconfirm') AND before IS NOT NULL`, steps[3].Id.String()); n != 2 {
		t.Errorf("lịch sử sửa, bỏ xác nhận: %d", n)
	}
	var detail api.DiaryStepDetail
	e.ok(get("/v1/diary/steps/"+steps[2].Id.String(), e.sA, htxA), http.StatusOK, &detail)
	if len(detail.Photos) != 1 || detail.Step.PhotoCount != 1 || detail.Plan.Id != plan.Plan.Id {
		t.Errorf("chi tiết bước: %+v", detail)
	}
	// Bước Thu hoạch không xác nhận tay (G4-16).
	if got := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-08"), Items: []api.DiaryWorkInput{work(steps[17].Id, "60")}}))["items[0].stepId"]; got != "Bước Thu hoạch hoàn thành khi ghi sản lượng" {
		t.Errorf("bước Thu hoạch: %q", got)
	}

	// FN-14 AC-03: đã có nhật ký thì chỉ sửa thời gian; không bỏ khỏi kế hoạch được.
	planPath := "/v1/plans/" + plan.Plan.Id.String()
	in := e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"})
	in.ExpectedYield = "400"
	if got := e.invalid(write(http.MethodPut, planPath, e.mA, htxA, in))["expectedYield"]; got != "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian" {
		t.Errorf("sửa khi đã có nhật ký: %q", got)
	}
	in.ExpectedYield, in.StartsOn = "390", d("2026-11-25")
	var upPlan api.PlanDetail
	e.ok(write(http.MethodPut, planPath, e.mA, htxA, in), http.StatusOK, &upPlan)
	if !upPlan.HasDiary || upPlan.Plan.StartsOn.String() != "2026-11-25" {
		t.Errorf("sửa thời gian: %+v", upPlan.Plan)
	}
	if s := e.steps(plan.Plan.Id); s[4].DueOn.String() != "2026-12-15" {
		t.Errorf("ngày dự kiến tính lại theo ngày bắt đầu mới: %s", s[4].DueOn)
	}
	e.invalid(write(http.MethodPost, planPath+"/remove", e.mA, htxA, api.ReasonInput{}))

	// Kế hoạch chưa có nhật ký: bỏ được.
	other := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p2, AreaHa: "40"}))
	e.ok(write(http.MethodPost, "/v1/plans/"+other.Plan.Id.String()+"/remove", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(get("/v1/plans/"+other.Plan.Id.String(), e.mA, htxA), http.StatusNotFound, shared.CodeNotFound)
}

// FN-14 BR-06, BR-07, AC-04: chốt vụ (chỉ Quản lý HTX), khóa nhật ký và sản lượng; Quản lý sửa qua phiếu điều chỉnh
// có lý do, bản ghi hiện cờ "Đã điều chỉnh sau chốt".
func TestClosePlan(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	steps := e.steps(plan.Plan.Id)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}}), http.StatusOK, nil)

	closePath := "/v1/plans/" + plan.Plan.Id.String() + "/close"
	e.fail(write(http.MethodPost, closePath, e.sA, htxA, api.ReasonInput{}), http.StatusForbidden, shared.CodeForbidden)
	// FN-17 BR-05 (G5-16): vụ chưa có lần kiểm kê đã lưu thì chưa chốt được; phiếu Nháp không tính.
	e.stocktake("2026-12-05", "draft")
	e.fail(write(http.MethodPost, closePath, e.mA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodeStocktakeRequired)
	e.stocktake("2026-12-06", "saved")
	var closed api.PlanDetail
	e.ok(write(http.MethodPost, closePath, e.mA, htxA, api.ReasonInput{}), http.StatusOK, &closed)
	// Bước 2–4 đến hạn chưa xác nhận: ghi nhận 3 bước bỏ trống.
	if closed.Plan.Status != api.PlanStatusClosed || closed.ClosedAt == nil || closed.SkippedSteps == nil || *closed.SkippedSteps != 3 {
		t.Fatalf("chốt vụ: %+v", closed)
	}
	e.fail(write(http.MethodPost, closePath, e.mA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)

	stepPath := "/v1/diary/steps/" + steps[0].Id.String()
	upd := api.UpdateDiaryStep{DoneOn: d("2026-12-02"), AreaHa: "58", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
	// Cán bộ HTX: chỉ xem.
	e.fail(write(http.MethodPut, stepPath, e.sA, htxA, upd), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, stepPath+"/unconfirm", e.sA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[1].Id, "60")}}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/diary/steps/"+steps[1].Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPut, "/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA, e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"})), http.StatusConflict, shared.CodePlanClosed)
	// Quản lý HTX: phiếu điều chỉnh bắt buộc lý do.
	if got := e.invalid(write(http.MethodPut, stepPath, e.mA, htxA, upd))["reason"]; got != "Nhập lý do điều chỉnh" {
		t.Errorf("thiếu lý do: %q", got)
	}
	upd.Reason = ptr("Ghi nhầm diện tích")
	var adjusted api.DiaryStep
	e.ok(write(http.MethodPut, stepPath, e.mA, htxA, upd), http.StatusOK, &adjusted)
	if !adjusted.AdjustedAfterClose || *adjusted.AreaHa != "58" {
		t.Errorf("phiếu điều chỉnh: %+v", adjusted)
	}
	var after api.PlanDetail
	e.ok(get("/v1/plans/"+plan.Plan.Id.String(), e.sA, htxA), http.StatusOK, &after)
	if !after.Plan.AdjustedAfterClose {
		t.Errorf("kế hoạch phải có cờ Đã điều chỉnh sau chốt")
	}
	if n := e.count(`SELECT count(*) FROM plan_adjustment WHERE plan_id = $1 AND reason = 'Ghi nhầm diện tích' AND created_by = $2
	  AND before->>'areaHa' = '60' AND after->>'areaHa' = '58'`, plan.Plan.Id, managerA); n != 1 {
		t.Errorf("phiếu điều chỉnh lưu cũ – mới, lý do, người: %d", n)
	}
	var year api.PlanYear
	e.ok(get("/v1/plans?year=2026", e.mA, htxA), http.StatusOK, &year)
	if year.Seasons[0].Status != api.SeasonPlanStatusClosed {
		t.Errorf("vụ đã chốt: %+v", year.Seasons[0])
	}
}

// FN-16: tổng bằng tổng các đợt (AC-01), lúa thu đủ diện tích thì bước Thu hoạch tự hoàn thành (AC-02), xoài ghi
// nhiều đợt trong mùa Cả năm và chỉ đóng khi bấm Kết thúc thu hoạch (AC-03), độ ẩm chỉ với lúa (AC-04).
func TestHarvest(t *testing.T) {
	e := setup(t)
	rice := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	batch := func(plan uuid.UUID, on, area, qty string) api.HarvestInput {
		in := api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &plan, HarvestedOn: d(on), Quantity: qty, Machines: []api.MachineUseInput{}}
		if area != "" {
			in.AreaHa = &area
		}
		return in
	}
	// Chưa tới bước Thu hoạch (dự kiến 23/02/2027).
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, batch(rice.Plan.Id, "2026-12-08", "10", "50")))["planId"]; got != "Kế hoạch chưa tới bước Thu hoạch (dự kiến 23/02/2027)" {
		t.Errorf("chưa tới bước Thu hoạch: %q", got)
	}
	*e.clock = time.Date(2027, 2, 28, 11, 0, 0, 0, time.UTC)

	var list api.PlanSummaryList
	e.ok(get("/v1/harvests/plans", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != rice.Plan.Id {
		t.Fatalf("kế hoạch tới bước Thu hoạch: %+v", list)
	}

	// Ngoại lệ: sản lượng ≤ 0, thiếu diện tích (thu một lần), độ ẩm sai.
	bad := batch(rice.Plan.Id, "2027-02-27", "", "0")
	bad.MoisturePct = ptr("120")
	errs := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, bad))
	for k, want := range map[string]string{
		"quantity":    "Sản lượng phải là số lớn hơn 0",
		"areaHa":      "Nhập diện tích thu trong đợt",
		"moisturePct": "Độ ẩm từ 0 đến 100%",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q", k, errs[k], want)
		}
	}

	b1 := batch(rice.Plan.Id, "2027-02-27", "25", "80")
	b1.MoisturePct = ptr("23")
	b1.Machines = []api.MachineUseInput{{MachineTypeId: e.harvester.Id, MachineCount: 2, Source: api.MachineSourceOwn, Workload: "25"}}
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, b1), http.StatusCreated, &ov)
	if ov.TotalQuantity != "80" || ov.HarvestedHa != "25" || ov.Finished || ov.Items[0].Unit != api.YieldUnitTon ||
		*ov.Items[0].MoisturePct != "23" || len(ov.Items[0].Machines) != 1 || ov.Items[0].CreatedByName != "Cán bộ A" {
		t.Fatalf("đợt 1: %+v", ov)
	}
	// Tổng diện tích thu vượt diện tích kế hoạch → chặn.
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, batch(rice.Plan.Id, "2027-02-28", "40", "100")))["areaHa"]; got != "Tổng diện tích thu vượt diện tích kế hoạch (còn 35 ha chưa thu)" {
		t.Errorf("vượt diện tích: %q", got)
	}
	// AC-01, AC-02: thu đủ 60 ha → bước Thu hoạch Đã xác nhận.
	b2 := batch(rice.Plan.Id, "2027-02-28", "35", "82")
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, b2), http.StatusCreated, &ov)
	if ov.TotalQuantity != "162" || ov.HarvestedHa != "60" || !ov.Finished {
		t.Fatalf("đợt 2: %+v", ov)
	}
	steps := e.steps(rice.Plan.Id)
	if h := steps[17]; h.Status != api.DiaryStepStatusConfirmed || h.DoneOn.String() != "2027-02-28" || *h.AreaHa != "60" {
		t.Errorf("bước Thu hoạch tự hoàn thành: %+v", h)
	}
	// Gửi lại cùng id đợt (outbox) không tạo bản trùng.
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, b2), http.StatusCreated, &ov)
	if len(ov.Items) != 2 {
		t.Errorf("gửi lại đợt thu tạo bản trùng: %d", len(ov.Items))
	}
	// Xóa đợt ghi nhầm → thiếu diện tích, bước Thu hoạch mở lại; sửa đợt.
	e.ok(write(http.MethodPost, "/v1/harvests/"+b2.Id.String()+"/delete", e.sA, htxA, api.ReasonInput{}), http.StatusOK, &ov)
	if ov.Finished || ov.TotalQuantity != "80" || e.steps(rice.Plan.Id)[17].Status != api.DiaryStepStatusPending {
		t.Errorf("xóa đợt: %+v", ov)
	}
	b1.Quantity = "81.5"
	e.ok(write(http.MethodPut, "/v1/harvests/"+b1.Id.String(), e.sA, htxA, b1), http.StatusOK, &ov)
	if ov.TotalQuantity != "81.5" {
		t.Errorf("sửa đợt: %+v", ov)
	}
	if n := e.count(`SELECT count(*) FROM harvest_batch WHERE id = $1 AND deleted_at IS NOT NULL`, *b2.Id); n != 1 {
		t.Errorf("xóa đợt là xóa mềm: %d", n)
	}

	// AC-03, AC-04: xoài mùa Cả năm, nhiều đợt (kg), không có độ ẩm, đóng khi bấm Kết thúc thu hoạch.
	mango := e.createPlan(api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: e.xoai.Id, ProcessId: e.qtXoai.Id,
		Parcels: []api.PlanParcelInput{{ParcelId: p3, AreaHa: "10"}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-10-31"), ExpectedYield: "80000"})
	finish := "/v1/harvests/plans/" + mango.Plan.Id.String() + "/finish"
	e.invalid(write(http.MethodPost, finish, e.sA, htxA, api.ReasonInput{}))
	m1 := batch(mango.Plan.Id, "2027-02-10", "", "1200")
	m1.MoisturePct = ptr("20")
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, m1))["moisturePct"]; got != "Độ ẩm chỉ ghi với lúa" {
		t.Errorf("độ ẩm với xoài: %q", got)
	}
	m1.MoisturePct = nil
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, m1), http.StatusCreated, nil)
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, batch(mango.Plan.Id, "2027-02-20", "", "1500.5")), http.StatusCreated, &ov)
	if ov.Finished || ov.TotalQuantity != "2700.5" || ov.Items[0].Unit != api.YieldUnitKg {
		t.Errorf("xoài nhiều đợt: %+v", ov)
	}
	e.ok(write(http.MethodPost, finish, e.sA, htxA, api.ReasonInput{}), http.StatusOK, &ov)
	if !ov.Finished || e.steps(mango.Plan.Id)[2].Status != api.DiaryStepStatusConfirmed {
		t.Errorf("Kết thúc thu hoạch: %+v", ov)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, batch(mango.Plan.Id, "2027-02-21", "", "10")))["planId"]; got != "Kế hoạch đã kết thúc thu hoạch" {
		t.Errorf("ghi sau khi kết thúc: %q", got)
	}
	// G4-16: lúa thu một lần mất mùa một phần (25/60 ha) vẫn đóng được bằng Kết thúc thu hoạch; sửa đợt sau đó không mở lại.
	e.ok(write(http.MethodPost, "/v1/harvests/plans/"+rice.Plan.Id.String()+"/finish", e.sA, htxA, api.ReasonInput{}), http.StatusOK, &ov)
	if h := e.steps(rice.Plan.Id)[17]; !ov.Finished || h.Status != api.DiaryStepStatusConfirmed || *h.AreaHa != "25" {
		t.Errorf("kết thúc tay với lúa thu thiếu: %+v, bước %+v", ov, h)
	}
	b1.Quantity = "82"
	e.ok(write(http.MethodPut, "/v1/harvests/"+b1.Id.String(), e.sA, htxA, b1), http.StatusOK, &ov)
	if !ov.Finished || e.steps(rice.Plan.Id)[17].Status != api.DiaryStepStatusConfirmed {
		t.Errorf("sửa đợt sau Kết thúc thu hoạch mở lại bước: %+v", ov)
	}

	// Kế hoạch đã chốt: Cán bộ HTX không sửa, xóa đợt thu (FN-14 AC-04).
	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, "/v1/plans/"+mango.Plan.Id.String()+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(write(http.MethodPut, "/v1/harvests/"+m1.Id.String(), e.sA, htxA, m1), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/harvests/"+m1.Id.String()+"/delete", e.sA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)
	m1.Quantity, m1.Reason = "1250", ptr("Cân lại")
	e.ok(write(http.MethodPut, "/v1/harvests/"+m1.Id.String(), e.mA, htxA, m1), http.StatusOK, &ov)
	if !ov.Plan.AdjustedAfterClose || ov.TotalQuantity != "2750.5" {
		t.Errorf("điều chỉnh đợt thu sau chốt: %+v", ov)
	}
}

// Ảnh lên kho qua link ký sẵn; tối đa 5 ảnh mỗi bước.
func TestPhotoUpload(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	step := e.steps(plan.Plan.Id)[2]
	path := "/v1/diary/steps/" + step.Id.String() + "/photos"
	ids := []uuid.UUID{}
	for range 5 {
		id := uuid.Must(uuid.NewV7())
		ids = append(ids, id)
		e.ok(write(http.MethodPost, path, e.sA, htxA, api.PhotoInput{Id: id}), http.StatusCreated, nil)
	}
	if got := e.invalid(write(http.MethodPost, path, e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}))["id"]; got != "Mỗi bước tối đa 5 ảnh" {
		t.Errorf("quá 5 ảnh: %q", got)
	}
	photo := "/v1/diary/photos/" + ids[0].String()
	var up api.PhotoUpload
	e.ok(req{method: http.MethodPost, path: photo + "/upload-url", token: e.sA, htx: &htxA}, http.StatusOK, &up)
	key := fmt.Sprintf("htx/%s/diary/%s/%s.jpg", htxA, step.Id, ids[0])
	if up.UploadUrl != "https://kho.test/put/"+key || up.Photo.Uploaded {
		t.Errorf("link tải lên: %+v", up)
	}
	if got := e.invalid(req{method: http.MethodPost, path: photo + "/uploaded", token: e.sA, htx: &htxA})["id"]; got != "Ảnh chưa lên kho, vui lòng tải lại" {
		t.Errorf("chưa có tệp: %q", got)
	}
	e.store.put(key)
	var ph api.DiaryPhoto
	e.ok(req{method: http.MethodPost, path: photo + "/uploaded", token: e.sA, htx: &htxA}, http.StatusOK, &ph)
	if !ph.Uploaded || ph.Url == nil || *ph.Url != "https://kho.test/get/"+key {
		t.Errorf("ảnh đã lên kho: %+v", ph)
	}
}

// Người của HTX khác không đọc, không ghi được kế hoạch, nhật ký, sản lượng, ảnh (CLAUDE.md).
func TestOtherHtxIsolation(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	step := e.steps(plan.Plan.Id)[0]
	photoID := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, "/v1/diary/steps/"+step.Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: photoID}), http.StatusCreated, nil)
	planPath, stepPath := "/v1/plans/"+plan.Plan.Id.String(), "/v1/diary/steps/"+step.Id.String()

	// Quản lý HTX B, đứng ở HTX B.
	for _, p := range []string{planPath, "/v1/diary/plans/" + plan.Plan.Id.String() + "/steps", stepPath, "/v1/harvests/plans/" + plan.Plan.Id.String()} {
		e.fail(get(p, e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	}
	e.fail(write(http.MethodPut, planPath, e.mB, htxB, e.riceInput(api.PlanParcelInput{ParcelId: pB, AreaHa: "10"})), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, planPath+"/close", e.mB, htxB, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, planPath+"/remove", e.mB, htxB, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.mB, htxB, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(step.Id, "10")}}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, stepPath+"/photos", e.mB, htxB, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusNotFound, shared.CodeNotFound)
	// Cùng id ảnh của HTX A gửi từ HTX B: không ghi đè.
	e.fail(req{method: http.MethodPost, path: "/v1/diary/photos/" + photoID.String() + "/upload-url", token: e.mB, htx: &htxB}, http.StatusNotFound, shared.CodeNotFound)
	pid := plan.Plan.Id
	e.fail(write(http.MethodPost, "/v1/harvests", e.mB, htxB, api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid, HarvestedOn: d("2026-12-01"), Quantity: "1", Machines: []api.MachineUseInput{}}), http.StatusNotFound, shared.CodeNotFound)
	// Thửa của HTX A không dùng được ở HTX B.
	in := e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "10"})
	errs := e.fail(write(http.MethodPost, "/v1/plans", e.mB, htxB, in), http.StatusBadRequest, shared.CodeValidationFailed)
	if errs["parcels[0].parcelId"] != "Chọn thửa" {
		t.Errorf("thửa HTX khác: %v", errs)
	}
	// Quản lý HTX B gọi với header HTX A: không phải thành viên.
	e.fail(get(planPath, e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	var year api.PlanYear
	e.ok(get("/v1/plans?year=2026", e.mB, htxB), http.StatusOK, &year)
	if len(year.Plans) != 0 || year.LandTotalHa != "20" {
		t.Errorf("HTX B thấy kế hoạch của HTX A: %+v", year)
	}
}

// G7-12: số liệu so sánh cho liên kết HTX (Lịch vụ, Nhật ký, Sản lượng) theo mùa; HTX khác không có số liệu.
func TestLinkFacts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	empty, err := e.svc.LinkFacts(ctx, htxA, e.winter.Id, today)
	if err != nil {
		t.Fatal(err)
	}
	if empty.StartsOn != nil || empty.RiceAreaHa != "0" || empty.SownPct != nil || empty.MainVariety != nil || empty.StepsTotal != 0 ||
		len(empty.Yields) != 0 {
		t.Fatalf("chưa có kế hoạch: %+v", empty)
	}
	plan := e.createPlan(e.riceInput(api.PlanParcelInput{ParcelId: p1, AreaHa: "60"}))
	later := e.riceInput(api.PlanParcelInput{ParcelId: p2, AreaHa: "20"})
	later.StartsOn = d("2026-12-20")
	e.createPlan(later)
	steps := e.steps(plan.Plan.Id)
	var res api.ConfirmResult
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{
		work(steps[0].Id, "60"), work(steps[1].Id, "60"),
	}}), http.StatusOK, &res)
	f, err := e.svc.LinkFacts(ctx, htxA, e.winter.Id, today)
	if err != nil {
		t.Fatal(err)
	}
	if f.StartsOn == nil || f.StartsOn.Format(time.DateOnly) != "2026-11-20" || f.RiceAreaHa != "80" || *f.MainVariety != "OM18" ||
		*f.SownPct != 75 || f.CurrentStep == nil || *f.CurrentStep != steps[2].Name {
		t.Fatalf("Lịch vụ: %+v", f)
	}
	if f.StepsDone != 2 || f.StepsTotal != 36 || *f.LastStep != steps[1].Name || f.LastStepOn.Format(time.DateOnly) != "2026-12-01" {
		t.Fatalf("Nhật ký: %+v", f)
	}
	if len(f.Yields) != 1 || f.Yields[0].Crop != "Lúa" || f.Yields[0].Expected != "780" || f.Yields[0].Harvested != nil || f.Yields[0].Unit != "ton" {
		t.Fatalf("Sản lượng: %+v", f.Yields)
	}
	other, err := e.svc.LinkFacts(ctx, htxB, e.winter.Id, today)
	if err != nil {
		t.Fatal(err)
	}
	if other.StepsTotal != 0 || other.RiceAreaHa != "0" {
		t.Fatalf("HTX B thấy số liệu HTX A: %+v", other)
	}
}
