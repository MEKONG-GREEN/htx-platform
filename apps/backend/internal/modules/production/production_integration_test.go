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
	"slices"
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
	// Thành viên HTX: M1, M2, M3 đang tham gia và MOff đã ngừng của HTX A; MB của HTX B.
	m1   = uuid.MustParse("0193d000-0000-7000-8000-000000000001")
	m2   = uuid.MustParse("0193d000-0000-7000-8000-000000000002")
	m3   = uuid.MustParse("0193d000-0000-7000-8000-000000000003")
	mOff = uuid.MustParse("0193d000-0000-7000-8000-000000000004")
	mB   = uuid.MustParse("0193d000-0000-7000-8000-0000000000b1")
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
	// Tổng diện tích canh tác khai báo (FN-12): A 110 ha, B 20 ha.
	land := func(h, by uuid.UUID, total string) {
		exec(`INSERT INTO htx_land_version (id, htx_id, effective_on, total_area_ha, created_by, created_at)
		      VALUES ($1, $2, '2026-11-01', $3::numeric, $4, now())`, uuid.Must(uuid.NewV7()), h, total, by)
	}
	land(htxA, managerA, "110")
	land(htxB, managerB, "20")
	member := func(id, h uuid.UUID, seq int, name, status string) {
		exec(`INSERT INTO staff_profile (id, htx_id, code, full_name, hamlet, status, updated_at)
		      VALUES ($1, $2, $3, $4, 'Ấp 1', $5, now())`, id, h, fmt.Sprintf("TV-%04d", seq), name, status)
	}
	member(m1, htxA, 1, "Thành viên Một", "active")
	member(m2, htxA, 2, "Thành viên Hai", "active")
	member(m3, htxA, 3, "Thành viên Ba", "active")
	member(mOff, htxA, 4, "Thành viên Nghỉ", "inactive")
	member(mB, htxB, 1, "Thành viên B", "active")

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
	h := htx.New(pool, nowFn)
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
	admin(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{Domain: api.MachineDomainCrop,
		Name: "Máy gặt đập liên hợp", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, &e.harvester)

	// Quy trình lúa 18 bước: bước 3 bắt buộc ảnh; bước 4 có vật tư gợi ý; bước 18 Thu hoạch ngày thứ 95.
	step := func(name string, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: []api.ProcessStepMaterial{}}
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
		body: api.CreateProcess{Name: code, Code: ptr(code), CropId: &crop, VarietyId: variety, Stages: &names}}, 0, &p)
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

func (e *env) riceInput(members ...api.PlanMemberInput) api.PlanInput {
	return api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members: members, StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "390",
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

	// Mùa vụ Admin đã đóng mà HTX chưa lập kế hoạch thì không hiện trên màn kế hoạch năm của HTX.
	autumn := year.Seasons[slices.IndexFunc(year.Seasons, func(s api.PlanSeasonSummary) bool { return s.Kind == api.SeasonKindAutumnWinter })].SeasonId
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/seasons/" + autumn.String() + "/close", token: e.admin}, http.StatusOK, nil)
	e.ok(get("/v1/plans?year=2026", e.sA, htxA), http.StatusOK, &year)
	if len(year.Seasons) != 3 || slices.ContainsFunc(year.Seasons, func(s api.PlanSeasonSummary) bool { return s.SeasonId == autumn }) {
		t.Fatalf("mùa vụ đã đóng chưa lập kế hoạch vẫn hiện: %+v", year.Seasons)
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

	// Bước 2: chọn Thành viên HTX đang tham gia của HTX mình (không có người đã ngừng, không có người HTX khác).
	var members api.PlanMemberOptionList
	e.ok(get("/v1/plans/member-options", e.sA, htxA), http.StatusOK, &members)
	if len(members.Items) != 3 || members.Items[0].Id != m3 || members.Items[1].Id != m2 || members.Items[2].Id != m1 ||
		members.Items[2].Code != "TV-0001" || members.Items[2].Hamlet == nil || *members.Items[2].Hamlet != "Ấp 1" {
		t.Errorf("thành viên để chọn: %+v", members.Items)
	}

	// Bước 3: quy trình Đang dùng của cây, gợi ý theo giống.
	var opts api.PlanProcessOptionList
	e.ok(get("/v1/plans/process-options?varietyId="+e.om18.Id.String(), e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 1 || !opts.Items[0].Suggested || opts.Items[0].StepCount != 18 {
		t.Fatalf("quy trình gợi ý: %+v", opts)
	}

	// Ngoại lệ: thiếu quy trình, ngày ngược, sản lượng 0.
	bad := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}, api.PlanMemberInput{StaffId: m3, AreaHa: ptr("5")})
	bad.ProcessId, bad.EndsOn, bad.ExpectedYield = uuid.Nil, d("2026-11-01"), "0"
	errs := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, bad))
	for k, want := range map[string]string{
		"processId":     "Chưa chọn quy trình",
		"endsOn":        "Ngày kết thúc phải sau ngày bắt đầu",
		"expectedYield": "Nhập sản lượng dự kiến lớn hơn 0",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], want, errs)
		}
	}
	// Thành viên tham gia (đổi 09/12, bỏ thửa): ít nhất một; thành viên đang tham gia của HTX, không trùng; diện tích > 0.
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.riceInput()))["members"]; got != "Chọn ít nhất một thành viên tham gia" {
		t.Errorf("thiếu thành viên: %q", got)
	}
	errs = e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.riceInput(
		api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")},
		api.PlanMemberInput{StaffId: mOff, AreaHa: ptr("5")},
		api.PlanMemberInput{StaffId: mB, AreaHa: ptr("5")},
		api.PlanMemberInput{StaffId: m1, AreaHa: ptr("5")},
		api.PlanMemberInput{StaffId: uuid.Must(uuid.NewV7()), AreaHa: ptr("5")},
		api.PlanMemberInput{StaffId: m2, AreaHa: ptr("0")},
		api.PlanMemberInput{StaffId: m3, AreaHa: ptr("abc")},
	)))
	for k, want := range map[string]string{
		"members[1].staffId": "Chọn thành viên HTX đang tham gia", // đã ngừng
		"members[2].staffId": "Chọn thành viên HTX đang tham gia", // của HTX B
		"members[3].staffId": "Chọn thành viên HTX đang tham gia", // trùng
		"members[4].staffId": "Chọn thành viên HTX đang tham gia", // không có
		"members[5].areaHa":  "Nhập diện tích lớn hơn 0",
		"members[6].areaHa":  "Nhập diện tích lớn hơn 0",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], want, errs)
		}
	}
	if _, ok := errs["members[0].staffId"]; ok {
		t.Errorf("thành viên hợp lệ bị báo lỗi: %v", errs)
	}
	// Cán bộ HTX chỉ xem kế hoạch: không lập được.
	e.fail(write(http.MethodPost, "/v1/plans", e.sA, htxA, e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")})), http.StatusForbidden, shared.CodeForbidden)

	// AC-02: quy trình 18 bước sinh đúng 18 bước nhật ký, ngày dự kiến = ngày bắt đầu + ngày thứ.
	// Diện tích kế hoạch là tổng diện tích của thành viên (35,5 + 24,5 = 60 ha).
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("35.5")}, api.PlanMemberInput{StaffId: m2, AreaHa: ptr("24.50")}))
	if plan.Plan.StepCount != 18 || plan.Plan.AreaHa != "60" || plan.Plan.Status != api.PlanStatusDraft || plan.LandFree.FreeHa != "50" ||
		plan.Plan.ProcessVersion != 1 || len(plan.Members) != 2 {
		t.Fatalf("kế hoạch: %+v", plan)
	}
	got := map[uuid.UUID]api.PlanMember{}
	for _, m := range plan.Members {
		got[m.StaffId] = m
	}
	if got[m1].AreaHa != "35.5" || got[m1].Code != "TV-0001" || got[m1].FullName != "Thành viên Một" || got[m2].AreaHa != "24.5" {
		t.Errorf("thành viên kế hoạch: %+v", plan.Members)
	}
	if n := e.count(`SELECT count(*) FROM plan_member WHERE plan_id = $1 AND htx_id = $2`, plan.Plan.Id, htxA); n != 2 {
		t.Errorf("plan_member: %d", n)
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
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1 AND land_snapshot->>'freeHa' = '110'`, plan.Plan.Id); n != 1 {
		t.Errorf("bản chụp diện tích: %d", n)
	}

	// Kế hoạch nối tiếp không chồng thời gian, cùng thành viên M1 (40 ha, để khung "Cả năm" còn 10 ha cho xoài bên dưới).
	next := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("40")})
	next.StartsOn, next.EndsOn = d("2027-03-11"), d("2027-03-14")
	e.createPlan(next)

	// AC-01: vượt đất còn trống (110 - 60 = 50 ha) → chặn, câu theo BRD; tính trên tổng diện tích thành viên.
	over := e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("50")}, api.PlanMemberInput{StaffId: m3, AreaHa: ptr("5")})
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, over))["members"]; got != "Diện tích vượt đất còn trống (50 ha). Giảm diện tích hoặc sửa khai báo HTX." {
		t.Errorf("vượt đất còn trống: %q", got)
	}
	var free api.LandFree
	e.ok(get(fmt.Sprintf("/v1/plans/land-free?seasonId=%s&from=2026-11-20&to=2027-03-10", e.winter.Id), e.sA, htxA), http.StatusOK, &free)
	if free.DeclaredHa != "110" || free.UsedHa != "60" || free.FreeHa != "50" {
		t.Errorf("đất còn trống: %+v", free)
	}
	e.fail(get("/v1/plans/land-free?seasonId="+e.winter.Id.String(), e.mA, htxA), http.StatusBadRequest, shared.CodeValidationFailed)

	// Mùa "Cả năm" chiếm đất cả khung vụ (BR-02): khung chồng cả hai kế hoạch lúa (60 + 40), còn 110 - 100 = 10 ha.
	mango := api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: e.qtXoai.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-01-31"), ExpectedYield: "80000"}
	e.createPlan(mango)
	e.ok(get(fmt.Sprintf("/v1/plans/land-free?seasonId=%s&from=2027-06-01&to=2027-07-01", e.whole.Id), e.mA, htxA), http.StatusOK, &free)
	// Hỏi theo mùa "Cả năm" thì tính trên cả khung vụ: lúa 60 + 40 và xoài 10 (dù lịch xoài chỉ 11/2026 – 01/2027) chiếm hết 110 ha.
	if free.UsedHa != "110" || free.FreeHa != "0" {
		t.Errorf("Cả năm phải chiếm đất cả khung vụ: %+v", free)
	}

	var detail api.PlanSeasonDetail
	e.ok(get(seasonPath, e.sA, htxA), http.StatusOK, &detail)
	if detail.Season.Status != api.SeasonPlanStatusPlanned || detail.Season.PlanCount != 2 || detail.Season.UsedHa != "100" || detail.Season.CropCount != 1 {
		t.Errorf("chi tiết vụ: %+v", detail.Season)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'plan.create' AND htx_id = $1`, htxA); n != 3 {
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
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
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
	e.ok(write(http.MethodPut, stepPath, e.sA, htxA, api.UpdateDiaryStep{BaseUpdatedAt: noConflict, DoneOn: d("2026-12-07"), AreaHa: "50", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}), http.StatusOK, &upd)
	if upd.AreaHa == nil || *upd.AreaHa != "50" || len(upd.Materials) != 0 || upd.DoneOn.String() != "2026-12-07" {
		t.Errorf("sửa bước: %+v", upd)
	}
	upd = api.DiaryStep{}
	e.ok(write(http.MethodPost, stepPath+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusOK, &upd)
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
	in := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")})
	in.ExpectedYield = "400"
	if got := e.invalid(write(http.MethodPut, planPath, e.mA, htxA, in))["expectedYield"]; got != "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian" {
		t.Errorf("sửa khi đã có nhật ký: %q", got)
	}
	in.ExpectedYield = "390"
	// Đổi thành viên hoặc diện tích của thành viên cũng bị chặn.
	for _, ms := range [][]api.PlanMemberInput{
		{{StaffId: m2, AreaHa: ptr("60")}},
		{{StaffId: m1, AreaHa: ptr("50")}},
		{{StaffId: m1, AreaHa: ptr("50")}, {StaffId: m2, AreaHa: ptr("10")}},
	} {
		changed := in
		changed.Members = ms
		if got := e.invalid(write(http.MethodPut, planPath, e.mA, htxA, changed))["members"]; got != "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian" {
			t.Errorf("đổi thành viên khi đã có nhật ký %+v: %q", ms, got)
		}
	}
	in.StartsOn = d("2026-11-25")
	var upPlan api.PlanDetail
	e.ok(write(http.MethodPut, planPath, e.mA, htxA, in), http.StatusOK, &upPlan)
	if !upPlan.HasDiary || upPlan.Plan.StartsOn.String() != "2026-11-25" || len(upPlan.Members) != 1 || upPlan.Members[0].StaffId != m1 {
		t.Errorf("sửa thời gian: %+v", upPlan.Plan)
	}
	if s := e.steps(plan.Plan.Id); s[4].DueOn.String() != "2026-12-15" {
		t.Errorf("ngày dự kiến tính lại theo ngày bắt đầu mới: %s", s[4].DueOn)
	}
	e.invalid(write(http.MethodPost, planPath+"/remove", e.mA, htxA, api.ReasonInput{}))

	// Kế hoạch chưa có nhật ký: bỏ được.
	other := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("40")}))
	e.ok(write(http.MethodPost, "/v1/plans/"+other.Plan.Id.String()+"/remove", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(get("/v1/plans/"+other.Plan.Id.String(), e.mA, htxA), http.StatusNotFound, shared.CodeNotFound)
}

// FN-14 BR-06, BR-07, AC-04: chốt vụ (chỉ Quản lý HTX), khóa nhật ký và sản lượng; Quản lý sửa qua phiếu điều chỉnh
// có lý do, bản ghi hiện cờ "Đã điều chỉnh sau chốt".
func TestClosePlan(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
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
	upd := api.UpdateDiaryStep{BaseUpdatedAt: noConflict, DoneOn: d("2026-12-02"), AreaHa: "58", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
	// Cán bộ HTX: chỉ xem.
	e.fail(write(http.MethodPut, stepPath, e.sA, htxA, upd), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, stepPath+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[1].Id, "60")}}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/diary/steps/"+steps[1].Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPut, "/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA, e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")})), http.StatusConflict, shared.CodePlanClosed)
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
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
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
	e.ok(write(http.MethodPost, "/v1/harvests/"+b2.Id.String()+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusOK, &ov)
	if ov.Finished || ov.TotalQuantity != "80" || e.steps(rice.Plan.Id)[17].Status != api.DiaryStepStatusPending {
		t.Errorf("xóa đợt: %+v", ov)
	}
	b1.Quantity = "81.5"
	e.ok(write(http.MethodPut, "/v1/harvests/"+b1.Id.String(), e.sA, htxA, edited(b1)), http.StatusOK, &ov)
	if ov.TotalQuantity != "81.5" {
		t.Errorf("sửa đợt: %+v", ov)
	}
	if n := e.count(`SELECT count(*) FROM harvest_batch WHERE id = $1 AND deleted_at IS NOT NULL`, *b2.Id); n != 1 {
		t.Errorf("xóa đợt là xóa mềm: %d", n)
	}

	// AC-03, AC-04: xoài mùa Cả năm, nhiều đợt (kg), không có độ ẩm, đóng khi bấm Kết thúc thu hoạch.
	mango := e.createPlan(api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: e.qtXoai.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-10-31"), ExpectedYield: "80000"})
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
	e.ok(write(http.MethodPut, "/v1/harvests/"+b1.Id.String(), e.sA, htxA, edited(b1)), http.StatusOK, &ov)
	if !ov.Finished || e.steps(rice.Plan.Id)[17].Status != api.DiaryStepStatusConfirmed {
		t.Errorf("sửa đợt sau Kết thúc thu hoạch mở lại bước: %+v", ov)
	}

	// Kế hoạch đã chốt: Cán bộ HTX không sửa, xóa đợt thu (FN-14 AC-04).
	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, "/v1/plans/"+mango.Plan.Id.String()+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(write(http.MethodPut, "/v1/harvests/"+m1.Id.String(), e.sA, htxA, edited(m1)), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/harvests/"+m1.Id.String()+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusConflict, shared.CodePlanClosed)
	m1.Quantity, m1.Reason = "1250", ptr("Cân lại")
	e.ok(write(http.MethodPut, "/v1/harvests/"+m1.Id.String(), e.mA, htxA, edited(m1)), http.StatusOK, &ov)
	if !ov.Plan.AdjustedAfterClose || ov.TotalQuantity != "2750.5" {
		t.Errorf("điều chỉnh đợt thu sau chốt: %+v", ov)
	}
}

// Ảnh lên kho qua link ký sẵn; tối đa 5 ảnh mỗi bước.
func TestPhotoUpload(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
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
	// Ảnh đã lên kho: xin link lại (app mất phản hồi, gửi lại) vẫn được, kể cả ảnh ở trang truy xuất của kế hoạch đã
	// đóng. Link chỉ ghi vào khóa tạm nên không thay được tệp đang dùng (storage.PresignPut).
	e.ok(req{method: http.MethodPost, path: photo + "/upload-url", token: e.sA, htx: &htxA}, http.StatusOK, &up)
	if !up.Photo.Uploaded {
		t.Errorf("xin link lại sau khi đã lên kho: %+v", up)
	}
	e.ok(req{method: http.MethodPost, path: photo + "/uploaded", token: e.sA, htx: &htxA}, http.StatusOK, &ph)
	if ph.Url == nil || *ph.Url != "https://kho.test/get/"+key {
		t.Errorf("ảnh sau khi gửi lại: %+v", ph)
	}
}

// Người của HTX khác không đọc, không ghi được kế hoạch, nhật ký, sản lượng, ảnh (CLAUDE.md).
func TestOtherHtxIsolation(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	step := e.steps(plan.Plan.Id)[0]
	photoID := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, "/v1/diary/steps/"+step.Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: photoID}), http.StatusCreated, nil)
	planPath, stepPath := "/v1/plans/"+plan.Plan.Id.String(), "/v1/diary/steps/"+step.Id.String()

	// Quản lý HTX B, đứng ở HTX B.
	for _, p := range []string{planPath, "/v1/diary/plans/" + plan.Plan.Id.String() + "/steps", stepPath, "/v1/harvests/plans/" + plan.Plan.Id.String()} {
		e.fail(get(p, e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	}
	e.fail(write(http.MethodPut, planPath, e.mB, htxB, e.riceInput(api.PlanMemberInput{StaffId: mB, AreaHa: ptr("10")})), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, planPath+"/close", e.mB, htxB, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, planPath+"/remove", e.mB, htxB, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.mB, htxB, api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(step.Id, "10")}}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, stepPath+"/photos", e.mB, htxB, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusNotFound, shared.CodeNotFound)
	// Cùng id ảnh của HTX A gửi từ HTX B: không ghi đè.
	e.fail(req{method: http.MethodPost, path: "/v1/diary/photos/" + photoID.String() + "/upload-url", token: e.mB, htx: &htxB}, http.StatusNotFound, shared.CodeNotFound)
	pid := plan.Plan.Id
	e.fail(write(http.MethodPost, "/v1/harvests", e.mB, htxB, api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid, HarvestedOn: d("2026-12-01"), Quantity: "1", Machines: []api.MachineUseInput{}}), http.StatusNotFound, shared.CodeNotFound)
	// Thành viên của HTX A không dùng được ở kế hoạch HTX B, và ngược lại.
	in := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")})
	errs := e.fail(write(http.MethodPost, "/v1/plans", e.mB, htxB, in), http.StatusBadRequest, shared.CodeValidationFailed)
	if errs["members[0].staffId"] != "Chọn thành viên HTX đang tham gia" {
		t.Errorf("thành viên HTX khác: %v", errs)
	}
	errs = e.fail(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.riceInput(api.PlanMemberInput{StaffId: mB, AreaHa: ptr("10")})), http.StatusBadRequest, shared.CodeValidationFailed)
	if errs["members[0].staffId"] != "Chọn thành viên HTX đang tham gia" {
		t.Errorf("thành viên HTX B ở HTX A: %v", errs)
	}
	// Thành viên để chọn chỉ của HTX mình; HTX B không thấy thành viên kế hoạch HTX A.
	var opts api.PlanMemberOptionList
	e.ok(get("/v1/plans/member-options", e.mB, htxB), http.StatusOK, &opts)
	if len(opts.Items) != 1 || opts.Items[0].Id != mB {
		t.Errorf("thành viên để chọn của HTX B: %+v", opts.Items)
	}
	e.fail(get("/v1/plans/member-options", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	b := e.riceInput(api.PlanMemberInput{StaffId: mB, AreaHa: ptr("10")})
	var planB api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mB, htxB, b), http.StatusCreated, &planB)
	if len(planB.Members) != 1 || planB.Members[0].StaffId != mB || planB.Plan.AreaHa != "10" {
		t.Errorf("kế hoạch HTX B: %+v", planB)
	}
	// Quản lý HTX B gọi với header HTX A: không phải thành viên.
	e.fail(get(planPath, e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	var year api.PlanYear
	e.ok(get("/v1/plans?year=2026", e.mB, htxB), http.StatusOK, &year)
	if len(year.Plans) != 1 || year.Plans[0].Id != planB.Plan.Id || year.LandTotalHa != "20" {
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
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	later := e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("20")})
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

// Thư viện SOP: bước nhật ký tính ngày theo cách tính của bước (mốc gốc, theo giai đoạn, thu hoạch dự kiến, thu
// hoạch thực tế, không ngày); bước Thu hoạch là bước cuối có loại việc Thu hoạch.
func TestSopDueDates(t *testing.T) {
	e := setup(t)
	sop := func(name string, kind api.ProcessStepKind, ref api.ProcessDayRef, from int, to *int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: kind, DayRef: ref, DayOffset: from, DayTo: to, Guide: "Làm đúng kỹ thuật",
			Materials: []api.ProcessStepMaterial{}}
	}
	p := e.publish("qt-xoai-sop", *e.qtXoai.CropId, &e.xoai.Id, []api.ProcessStage{
		{Name: "Chuẩn bị", Steps: []api.ProcessStep{sop("Bón lót", api.ProcessStepKindFertilize, api.ProcessDayRefStart, -5, nil)}},
		{Name: "Ra hoa", DayFrom: ptr(0), DayTo: ptr(20), Steps: []api.ProcessStep{
			sop("Xử lý ra hoa", api.ProcessStepKindSpray, api.ProcessDayRefStage, 0, nil),
		}},
		{Name: "Thu hoạch", Steps: []api.ProcessStep{
			sop("Thu hoạch", api.ProcessStepKindHarvest, api.ProcessDayRefExpectedHarvest, -10, ptr(0)),
			sop("Tỉa cành sau thu", api.ProcessStepKindPrune, api.ProcessDayRefActualHarvest, 1, ptr(10)),
			sop("Ghi sổ", api.ProcessStepKindMonitor, api.ProcessDayRefNone, 0, nil),
		}},
	})
	plan := e.createPlan(api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: p.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-10-31"), ExpectedYield: "80000"})
	check := func(when string, want [][3]string) {
		t.Helper()
		steps := e.steps(plan.Plan.Id)
		for i, w := range want {
			until := ""
			if steps[i].DueUntil != nil {
				until = steps[i].DueUntil.String()
			}
			if steps[i].Name != w[0] || steps[i].DueOn.String() != w[1] || until != w[2] {
				t.Errorf("%s: bước %d = %s %s → %q, muốn %v", when, i+1, steps[i].Name, steps[i].DueOn, until, w)
			}
		}
		if !steps[2].IsHarvest || steps[4].IsHarvest {
			t.Errorf("%s: bước Thu hoạch phải là bước có loại Thu hoạch", when)
		}
	}
	check("lập kế hoạch", [][3]string{
		{"Bón lót", "2026-10-27", ""},
		{"Xử lý ra hoa", "2026-11-01", "2026-11-21"},
		{"Thu hoạch", "2027-10-21", "2027-10-31"},
		{"Tỉa cành sau thu", "2027-11-01", ""}, // chưa thu: tạm theo ngày dự kiến, không báo trễ
		{"Ghi sổ", "2026-11-01", ""},
	})

	// Đổi ngày bắt đầu, kết thúc: tính lại theo mốc.
	in := api.PlanInput{Id: &plan.Plan.Id, SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: p.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-11"), EndsOn: d("2027-09-30"), ExpectedYield: "80000"}
	e.ok(write(http.MethodPut, "/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA, in), http.StatusOK, nil)
	check("đổi thời gian", [][3]string{
		{"Bón lót", "2026-11-06", ""},
		{"Xử lý ra hoa", "2026-11-11", "2026-12-01"},
		{"Thu hoạch", "2027-09-20", "2027-09-30"},
		{"Tỉa cành sau thu", "2027-10-01", ""},
		{"Ghi sổ", "2026-11-11", ""},
	})

	// Kết thúc thu hoạch: bước theo ngày thu hoạch thực tế tính từ ngày thu cuối.
	*e.clock = time.Date(2027, 9, 25, 3, 0, 0, 0, time.UTC)
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &plan.Plan.Id,
		HarvestedOn: d("2027-09-24"), Quantity: "500", Machines: []api.MachineUseInput{}}), http.StatusCreated, nil)
	e.ok(write(http.MethodPost, "/v1/harvests/plans/"+plan.Plan.Id.String()+"/finish", e.sA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	if s := e.steps(plan.Plan.Id)[3]; s.DueOn.String() != "2027-09-25" || s.DueUntil == nil || s.DueUntil.String() != "2027-10-04" {
		t.Errorf("bước sau thu hoạch thực tế: %+v", s)
	}
}

// Sửa kế hoạch: thành viên đã có trong kế hoạch giữ được dù nay đã ngừng tham gia; thành viên thêm mới phải đang tham gia.
func TestPlanUpdateKeepsInactiveMember(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}))
	if _, err := e.pool.Exec(context.Background(), `UPDATE staff_profile SET status = 'inactive' WHERE id = $1 AND htx_id = $2`, m1, htxA); err != nil {
		t.Fatal(err)
	}
	in := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")})
	in.Id, in.StartsOn, in.EndsOn = &plan.Plan.Id, d("2026-11-25"), d("2027-03-12")
	var out api.PlanDetail
	e.ok(write(http.MethodPut, "/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA, in), http.StatusOK, &out)
	if out.Plan.StartsOn.String() != "2026-11-25" || len(out.Members) != 1 || out.Members[0].StaffId != m1 {
		t.Errorf("sửa kế hoạch giữ thành viên đã ngừng: %+v", out)
	}
	// Thêm mới người đã ngừng tham gia vẫn bị chặn.
	in.Members = append(in.Members, api.PlanMemberInput{StaffId: mOff, AreaHa: ptr("5")})
	if got := e.invalid(write(http.MethodPut, "/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA, in))["members[1].staffId"]; got != "Chọn thành viên HTX đang tham gia" {
		t.Errorf("thêm thành viên đã ngừng: %q", got)
	}
}

// Báo cáo mặc định chọn vụ có dữ liệu: vụ đang chạy chưa có kế hoạch thì lấy vụ gần nhất có kế hoạch, không để báo cáo trống.
func TestReportSeasonsDefault(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	current := func() uuid.UUID {
		t.Helper()
		l, err := e.svc.ReportSeasons(ctx, htxA)
		if err != nil {
			t.Fatal(err)
		}
		if l.CurrentId == nil {
			t.Fatalf("không có vụ mặc định: %+v", l)
		}
		return *l.CurrentId
	}
	// Chưa có kế hoạch nào: vụ đang chạy (Đông Xuân).
	if got := current(); got != e.winter.Id {
		t.Fatalf("chưa có kế hoạch, muốn Đông Xuân: %s", got)
	}
	// Chỉ vụ Cả năm có kế hoạch: Đông Xuân đang chạy nhưng trống, báo cáo phải mặc định vụ Cả năm.
	e.createPlan(api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: e.qtXoai.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-01-31"), ExpectedYield: "80000"})
	if got := current(); got != e.whole.Id {
		t.Fatalf("Đông Xuân trống, muốn vụ Cả năm có kế hoạch: %s", got)
	}
	// Đông Xuân có kế hoạch: lại là vụ đang chạy.
	e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}))
	if got := current(); got != e.winter.Id {
		t.Fatalf("Đông Xuân có kế hoạch, muốn Đông Xuân: %s", got)
	}
}
