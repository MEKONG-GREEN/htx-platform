//go:build integration

// Test e2e G8 FN-31, FN-32 (BRD v1.8): dữ liệu theo module mọi HTX chỉ xem (AC-01), bộ đếm tab khớp số dòng sau lọc
// (AC-02), CSV đúng cột (AC-03, G8-04), CCCD và SĐT che (AC-04), nhật ký truy cập khi xem chi tiết, xuất tệp (BR-03),
// "Yêu cầu HTX xem lại" (G8-08), mức độ đầy đủ (BR-04), bảng điều khiển (FN-32 AC-01), góp ý quy trình (G8-13) và chỉ
// Admin nền tảng gọi được. Nền dữ liệu dựng như test báo cáo G8.
package admindata_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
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
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/admindata"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/qr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/sales"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/staff"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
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
)

const buyerEmail = "mua@example.test"

// now: 10:00 ngày 08/12/2026 giờ Việt Nam.
var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type fakeMailer struct {
	mu   sync.Mutex
	sent []mail.Message
}

func (f *fakeMailer) Enabled() bool { return true }

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

type fakeStore struct {
	mu   sync.Mutex
	objs map[string]bool
	data map[string][]byte
	down bool // giả lập kho tệp không ghi được
}

func (f *fakeStore) Put(_ context.Context, key string, data []byte, _ string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.down {
		return errors.New("kho tệp không phản hồi")
	}
	if f.data == nil {
		f.data = map[string][]byte{}
	}
	f.data[key] = data
	return nil
}

func (f *fakeStore) Get(_ context.Context, key string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.data[key]
	if !ok {
		return nil, errors.New("không có tệp")
	}
	return d, nil
}

func (f *fakeStore) Remove(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.data, key)
	return nil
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

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type env struct {
	t                    *testing.T
	pool                 *pgxpool.Pool
	router               http.Handler
	adminTok, mA, sA, mB string
	clock                *time.Time
	mailer               *fakeMailer
	store                *fakeStore
	logs                 *syncBuffer

	winter api.Season
	om18   api.Variety
	qtLua  api.ProcessDetail
	straw  api.Byproduct
	plan   api.PlanDetail
	worker api.StaffProfile
	svc    sales.Service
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
	  ($1, 'HTX Thử An', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	exec(`INSERT INTO adm_unit (code, name, level, parent_code, effective_from, updated_at) VALUES
	  ('92', 'Tỉnh Thử', 'province', NULL, '2025-07-01', now())`)
	exec(`UPDATE htx SET province_code = '92' WHERE id = $1`, htxA)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, true, now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
		[]uuid.UUID{htxA, htxB})
	user := func(id uuid.UUID, phone, name string, admin bool, email *string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, email, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, 'active', $5, now())`, id, name, phone, admin, email)
	}
	mgrEmail := "quanly.a@example.test"
	user(adminID, "0900000301", "Admin", true, nil)
	user(managerA, "0900000101", "Quản lý A", false, &mgrEmail)
	user(staffA, "0900000102", "Cán bộ A", false, nil)
	user(managerB, "0900000201", "Quản lý B", false, nil)
	staffMembership := uuid.Must(uuid.NewV7())
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff'), ($6, $7, $8, 'manager')`,
		uuid.Must(uuid.NewV7()), managerA, htxA, staffMembership, staffA, uuid.Must(uuid.NewV7()), managerB, htxB)
	// Cán bộ A: Kinh doanh và Xác thực QR được nhập (tạo, sửa hợp đồng; không ký phía HTX, BR-07).
	exec(`DELETE FROM user_permission WHERE membership_id = $1`, staffMembership)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'sales', 'edit'), ($1, 'qr', 'edit')`, staffMembership)
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)
	land := func(h, by uuid.UUID, area string) {
		v := uuid.Must(uuid.NewV7())
		exec(`INSERT INTO htx_land_version (id, htx_id, effective_on, total_area_ha, created_by, created_at)
		      VALUES ($1, $2, '2026-11-01', $3::numeric, $4, now())`, v, h, area, by)
	}
	land(htxA, managerA, "100")
	land(htxB, managerB, "20")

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
	logs := &syncBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	store := &fakeStore{objs: map[string]bool{}}
	mailer := &fakeMailer{}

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
	st := staff.New(staff.Deps{Pool: pool, Htx: h.Service(), Plans: prod.Service(), Now: nowFn})
	st.Register(r, requireUser, staff.Guards{
		View: guard.Require(shared.ModuleStaff, shared.LevelView), Edit: guard.Require(shared.ModuleStaff, shared.LevelEdit), Idempotency: idem,
	})
	notes := notification.New(pool, nowFn)
	qrh := qr.New(qr.Deps{Pool: pool, Plans: prod.Service(), Htx: h.Service(), Storage: store, WebURL: "https://web.test", Now: nowFn})
	sh := sales.New(sales.Deps{Pool: pool, Plans: prod.Service(), Catalog: cat.Service(), Htx: h.Service(),
		Notify: notes.Service(), Mailer: mailer, Storage: store, Qr: qrh.Service(), Logger: logger, Secret: secret,
		WebURL: "https://web.test", Now: nowFn, Dispatch: func(f func()) { f() }})
	qrh.SetContracts(sh.Service())
	sh.Register(r, requireUser, sales.Guards{
		View: guard.Require(shared.ModuleSales, shared.LevelView), Edit: guard.Require(shared.ModuleSales, shared.LevelEdit), Idempotency: idem,
	})
	sh.RegisterPublic(r)
	qrh.Register(r, requireUser, qr.Guards{
		View: guard.Require(shared.ModuleQr, shared.LevelView), Edit: guard.Require(shared.ModuleQr, shared.LevelEdit), Idempotency: idem,
	})
	qrh.RegisterPublic(r)
	admindata.New(admindata.Deps{Pool: pool, Seasons: prod.Service(), Notify: notes.Service(), Mailer: mailer, Files: store,
		Logger: logger, Now: nowFn, Dispatch: func(f func()) { f() }}).Register(r, requireUser, requireAdmin)
	e := &env{svc: sh.Service(),
		t: t, pool: pool, router: r, clock: &clock, mailer: mailer, store: store, logs: logs,
		adminTok: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false),
	}
	e.catalog()
	e.production()
	return e
}

// catalog: mùa vụ 2026, lúa OM18 (tấn, hệ số rơm 6 tấn/ha), quy trình 2 bước, Rơm cuộn 15–25 kg, 20 kg/cuộn, kiểm 3 cuộn.
func (e *env) catalog() {
	admin := func(method, path string, body, out any) {
		e.t.Helper()
		e.ok(req{method: method, path: path, token: e.adminTok, body: body}, 0, out)
	}
	var defaults api.CreateSeasonYear
	admin(http.MethodGet, "/v1/admin/catalog/seasons/defaults?year=2026", nil, &defaults)
	admin(http.MethodPost, "/v1/admin/catalog/seasons/year", defaults, nil)
	var seasons api.SeasonList
	admin(http.MethodGet, "/v1/admin/catalog/seasons?year=2026", nil, &seasons)
	for _, s := range seasons.Items {
		if s.Kind == api.SeasonKindWinterSpring {
			e.winter = s
		}
	}
	var rice api.Crop
	admin(http.MethodPost, "/v1/admin/catalog/crops", api.CropInput{Name: "Lúa", CropGroup: api.CropGroupRice}, &rice)
	admin(http.MethodPost, "/v1/admin/catalog/varieties", api.VarietyInput{
		CropId: rice.Id, Name: "OM18", HarvestMode: api.HarvestModeSingle, Lifecycle: api.CropLifecycleShort,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWinterSpring}, YieldUnit: api.YieldUnitTon, StrawTonPerHa: ptr("6"),
	}, &e.om18)
	step := func(name string, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: []api.ProcessStepMaterial{}}
	}
	var p api.ProcessDetail
	admin(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{Name: "qt-lua-om18", Code: ptr("qt-lua-om18"), CropId: &rice.Id, VarietyId: &e.om18.Id,
		Stages: &[]string{"Làm đất", "Thu hoạch"}}, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	admin(http.MethodPut, path+"/content", api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{
		{Name: "Làm đất", Steps: []api.ProcessStep{step("Sạ giống", 0)}},
		{Name: "Thu hoạch", Steps: []api.ProcessStep{step("Thu hoạch", 5)}},
	}}, nil)
	admin(http.MethodPost, path+"/publish", nil, &e.qtLua)
	admin(http.MethodPost, "/v1/admin/catalog/byproducts", api.ByproductInput{Name: "Rơm cuộn", SourceGroup: "Lúa", Unit: "cuộn"}, &e.straw)
	admin(http.MethodPost, "/v1/admin/catalog/byproducts/"+e.straw.Id.String()+"/params", api.ByproductParamInput{
		UnitWeightMinKg: "15", UnitWeightMaxKg: "25", AvgKgPerUnit: ptr(api.Quantity("20")), MinSamples: ptr(3),
	}, nil)
}

// production: Thành viên HTX Thử; kế hoạch lúa OM18 Đông Xuân 10 ha (dự kiến 60 tấn) gồm thành viên Thử.
func (e *env) production() {
	phone, cccd := "0911000001", "079000000001"
	e.ok(write(http.MethodPost, "/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: "Nguyễn Văn Thử",
		Phone: &phone, NationalId: &cccd}), http.StatusCreated, &e.worker)
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members:  []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("10")}},
		StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "60",
	}), http.StatusCreated, &e.plan)
}

// harvest thêm một đợt thu của kế hoạch (dữ liệu nền; FN-16 đã có test riêng).
func (e *env) harvest(qty string) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO harvest_batch (id, htx_id, plan_id, harvested_on, area_ha, quantity, unit, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, '2026-12-01', 10, $4::numeric, 'ton', $5, now(), $5, now())`, uuid.Must(uuid.NewV7()), htxA, e.plan.Plan.Id, qty, managerA); err != nil {
		e.t.Fatal(err)
	}
}

type resp struct {
	code   int
	body   []byte
	header http.Header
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
	return resp{code: w.Code, body: w.Body.Bytes(), header: w.Header()}
}

func (e *env) ok(q req, status int, out any) resp {
	e.t.Helper()
	r := e.send(q)
	if (status == 0 && (r.code < 200 || r.code > 299)) || (status != 0 && r.code != status) {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s\n%s", q.method, q.path, r.code, status, r.body, e.logs.String())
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

func write(method, path, token string, h uuid.UUID, body any) req {
	return req{method: method, path: path, token: token, htx: &h, key: uuid.Must(uuid.NewV7()).String(), body: body}
}

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// --- G8 FN-31, FN-32 ---

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// admin gọi API Admin (không cần X-Htx-Id).
func (e *env) admin(path string, out any) resp {
	e.t.Helper()
	return e.ok(req{method: http.MethodGet, path: path, token: e.adminTok}, http.StatusOK, out)
}

// firstStep trả id bước nhật ký đầu tiên của kế hoạch.
func (e *env) firstStep(plan uuid.UUID) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM diary_step WHERE plan_id = $1 ORDER BY position LIMIT 1`, plan).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// data dựng nền cho báo cáo: kế hoạch 1 (thửa 1, 10 ha, Cán bộ HTX phụ trách) đã xuống giống 21/11 (hạn 20/11 nên
// Xong trễ), bước Thu hoạch hạn 25/11 chưa ghi; kế hoạch 2 (thửa 2, 5 ha, chưa có người phụ trách) bắt đầu 01/12.
func (e *env) data() (plan2 api.PlanDetail) {
	e.t.Helper()
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members: []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("5")}}, StartsOn: d("2026-12-01"), EndsOn: d("2027-03-20"), ExpectedYield: "30",
	}), http.StatusCreated, &plan2)
	e.exec(`UPDATE diary_step SET status = 'confirmed', done_on = '2026-11-21', confirmed_at = now(), confirmed_by = $2 WHERE id = $1`,
		e.firstStep(e.plan.Plan.Id), managerA)
	return plan2
}

// fixtures: Lệch quy trình + thiếu ảnh ở bước đã xác nhận, một đợt thu, vật tư sắp hết, hai phiếu dịch vụ (một chưa
// thu), hai việc (một quá hạn, một chờ duyệt), một hợp đồng chờ ký.
func (e *env) fixtures() api.Contract {
	e.t.Helper()
	e.data()
	e.exec(`UPDATE diary_step SET deviation = true, note = 'Sạ thưa hơn quy trình', photo_required = true WHERE id = $1`,
		e.firstStep(e.plan.Plan.Id))
	e.harvest("55")
	mat := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, min_stock, created_by, updated_by) VALUES
	        ($1, 'Urê thử', 'fertilizer', 'kg', 50, $2, $2)`, mat, adminID)
	rc := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO stock_receipt (id, htx_id, code, received_on, source, total, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, 'PN-1', '2026-12-02', 'purchase', 400000, $3, now(), $3, now())`, rc, htxA, managerA)
	e.exec(`INSERT INTO stock_movement (id, htx_id, material_id, qty, kind, doc_id, moved_on, created_by, created_at)
	        VALUES ($1, $2, $3, 40, 'receipt', $4, '2026-12-02', $5, now())`, uuid.Must(uuid.NewV7()), htxA, mat, rc, managerA)
	svc := func(code, payment string) {
		e.exec(`INSERT INTO service_ticket (id, htx_id, code, kind, staff_id, recipient_name, work_on, work_days, unit_price, amount,
		        payment, created_by, created_at, updated_by, updated_at)
		        VALUES ($1, $2, $3, 'plow', $4, $5, '2026-12-03', 1, 300000, 300000, $6, $7, now(), $7, now())`,
			uuid.Must(uuid.NewV7()), htxA, code, e.worker.Id, e.worker.FullName, payment, managerA)
	}
	svc("DV-1", "debt")
	svc("DV-2", "paid")
	task := func(title, status, due string) {
		e.exec(`INSERT INTO task (id, htx_id, title, assignee_id, recipient_name, due_on, priority, result_kind, plan_id, status,
		        created_by, created_at, updated_by, updated_at)
		        VALUES ($1, $2, $3, $4, $5, $6, 'normal', 'none', $7, $8, $9, now(), $9, now())`,
			uuid.Must(uuid.NewV7()), htxA, title, managerA, e.worker.FullName, d(due).Time, e.plan.Plan.Id, status, managerA)
	}
	task("Thăm đồng", "received", "2026-12-01")
	task("Bón phân đợt 1", "submitted", "2026-12-20")
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, api.ContractInput{Id: uuid.Must(uuid.NewV7()), BuyerName: "Công ty Thử Gạo",
		BuyerEmail: buyerEmail, PlanId: e.plan.Plan.Id, Product: api.ContractProductMain, Qty: "10", Price: "7200",
		DeliverFrom: d("2027-03-01"), DeliverTo: d("2027-03-15")}), http.StatusCreated, &c)
	return c
}

func tabCount(t *testing.T, tb api.AdminDataTable, key string) int {
	t.Helper()
	for _, x := range tb.Tabs {
		if x.Key == key {
			return x.Count
		}
	}
	t.Fatalf("không có tab %s: %+v", key, tb.Tabs)
	return 0
}

// AC-02: bộ đếm mỗi tab bằng số dòng khi mở tab đó với cùng bộ lọc.
func (e *env) countsMatch(section, filter string) api.AdminDataTable {
	e.t.Helper()
	var first api.AdminDataTable
	e.admin("/v1/admin/data/"+section+"?"+filter, &first)
	for _, tab := range first.Tabs {
		var tb api.AdminDataTable
		e.admin("/v1/admin/data/"+section+"?tab="+tab.Key+"&pageSize=100&"+filter, &tb)
		if tb.Total != tab.Count || len(tb.Rows) != tab.Count {
			e.t.Fatalf("%s tab %s (%s): đếm %d, dòng %d/%d", section, tab.Key, filter, tab.Count, tb.Total, len(tb.Rows))
		}
	}
	return first
}

func TestTablesTabsAndFilters(t *testing.T) {
	e := setup(t)
	c := e.fixtures()

	plans := e.countsMatch("plans", "")
	if plans.Season == nil || plans.Season.Id != e.winter.Id || plans.Total != 2 || tabCount(t, plans, "starting") != 1 ||
		tabCount(t, plans, "late") != 1 || tabCount(t, plans, "in_progress") != 0 {
		t.Fatalf("kế hoạch: %+v", plans)
	}
	if plans.HtxEnabled != 2 || plans.HtxTotal != 2 {
		t.Fatalf("N / M HTX bật module: %d/%d", plans.HtxEnabled, plans.HtxTotal)
	}
	if other := e.countsMatch("plans", "htxId="+htxB.String()); other.Total != 0 {
		t.Fatalf("Đổi HTX: %+v", other)
	}

	diary := e.countsMatch("diary", "")
	if tabCount(t, diary, "confirmed") != 1 || tabCount(t, diary, "deviation") != 1 || tabCount(t, diary, "missing_photo") != 1 ||
		tabCount(t, diary, "harvest") != 1 || diary.Rows[0].Cells["check"] != "missing_photo" || diary.Rows[0].Cells["confirmed_by"] != "Quản lý A" {
		t.Fatalf("nhật ký: %+v", diary)
	}
	if out := e.countsMatch("diary", "from=2026-12-01"); tabCount(t, out, "confirmed") != 0 {
		t.Fatalf("lọc theo ngày làm: %+v", out.Tabs)
	}

	stock := e.countsMatch("inventory", "")
	if tabCount(t, stock, "stock") != 1 || tabCount(t, stock, "receipts") != 1 || stock.Rows[0].Cells["alert"] != "low" ||
		stock.Rows[0].Cells["on_hand"] != "40" || stock.Rows[0].Cells["received"] != "40" {
		t.Fatalf("kho: %+v", stock)
	}
	if out := e.countsMatch("inventory", "flag=ok"); tabCount(t, out, "stock") != 0 {
		t.Fatalf("lọc Cảnh báo: %+v", out.Tabs)
	}

	services := e.countsMatch("services", "")
	if tabCount(t, services, "unpaid") != 1 || tabCount(t, services, "paid") != 1 {
		t.Fatalf("dịch vụ: %+v", services.Tabs)
	}
	// Phiếu thuê máy không chọn loại máy: vẫn có tên dịch vụ. Tìm không dấu ra kết quả có dấu.
	for _, r := range services.Rows {
		if r.Cells["service"] != "Thuê máy cày" {
			t.Fatalf("tên dịch vụ: %+v", r.Cells)
		}
	}
	if got := e.countsMatch("services", "q=thue+may+cay"); got.Total != services.Total {
		t.Fatalf("tìm không dấu: %d, muốn %d", got.Total, services.Total)
	}
	if got := e.countsMatch("services", "q=may+bom"); got.Total != 0 {
		t.Fatalf("tìm không dấu sai loại: %d", got.Total)
	}
	tasks := e.countsMatch("tasks", "")
	if tabCount(t, tasks, "overdue") != 1 || tabCount(t, tasks, "submitted") != 1 || tabCount(t, tasks, "in_progress") != 0 {
		t.Fatalf("công việc: %+v", tasks.Tabs)
	}

	contracts := e.countsMatch("contracts", "")
	if tabCount(t, contracts, "pending") != 1 || contracts.Rows[0].Id != c.Id || contracts.Rows[0].Cells["qr"] != "none" ||
		contracts.Rows[0].Cells["amount"] != "72000000" {
		t.Fatalf("hợp đồng: %+v", contracts)
	}
	// Ngoại lệ: HTX tắt module QR thì cột Mã QR ghi "Module QR tắt".
	e.exec(`UPDATE htx_module SET enabled = false WHERE htx_id = $1 AND module = 'qr'`, htxA)
	e.admin("/v1/admin/data/contracts", &contracts)
	if contracts.Rows[0].Cells["qr"] != "module_off" {
		t.Fatalf("module QR tắt: %+v", contracts.Rows[0])
	}
	e.exec(`UPDATE htx_module SET enabled = false WHERE htx_id = $1 AND module = 'sales'`, htxB)
	e.admin("/v1/admin/data/contracts", &contracts)
	if contracts.HtxEnabled != 1 || len(contracts.ModuleOffHtxIds) != 1 || contracts.ModuleOffHtxIds[0] != htxB {
		t.Fatalf("HTX tắt module: %+v", contracts)
	}

	// AC-04: SĐT che trong danh sách; tab theo từng HTX.
	staffs := e.countsMatch("staff", "")
	if staffs.Total != 1 || staffs.Rows[0].Cells["phone"] != "091****001" || tabCount(t, staffs, "htx:"+htxA.String()) != 1 ||
		staffs.Rows[0].Cells["crops"] != "Lúa" || staffs.Rows[0].Cells["debt"] != "300000" {
		t.Fatalf("Cán bộ HTX: %+v", staffs)
	}
	if _, ok := staffs.Rows[0].Cells["national_id"]; ok {
		t.Fatal("CCCD không có trên bảng màn (chỉ trong tệp xuất, đã che)")
	}
	if out := e.countsMatch("staff", "flag=debt&q=nguyễn"); out.Total != 1 {
		t.Fatalf("lọc Còn nợ + tìm: %+v", out)
	}
	if out := e.countsMatch("staff", "q=không-có"); out.Total != 0 {
		t.Fatalf("tìm không thấy: %+v", out)
	}
	e.fail(req{method: http.MethodGet, path: "/v1/admin/data/plans?tab=khac", token: e.adminTok}, http.StatusBadRequest, shared.CodeValidationFailed)
	e.fail(req{method: http.MethodGet, path: "/v1/admin/data/thu-gom", token: e.adminTok}, http.StatusNotFound, shared.CodeNotFound)
}

// AC-01: không có route Thêm/Sửa/Xóa dữ liệu HTX dưới /v1/admin/data.
func TestNoWriteRoutes(t *testing.T) {
	e := setup(t)
	for _, s := range []string{"plans", "diary", "contracts", "inventory", "services", "tasks", "staff"} {
		for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			path := "/v1/admin/data/" + s
			for _, p := range []string{path, path + "/" + uuid.Must(uuid.NewV7()).String()} {
				r := e.send(req{method: m, path: p, token: e.adminTok, body: map[string]string{}})
				if r.code != http.StatusNotFound && r.code != http.StatusMethodNotAllowed {
					t.Fatalf("%s %s: %d", m, p, r.code)
				}
			}
		}
	}
}

func TestExportDetailAndAccessLog(t *testing.T) {
	e := setup(t)
	e.fixtures()
	r := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/staff/export?format=csv", token: e.adminTok}, http.StatusOK, nil)
	body := strings.TrimPrefix(string(r.body), "\uFEFF")
	lines := strings.Split(strings.TrimSpace(body), "\n")
	// AC-03 (G8-04): cột định danh + cột trên màn, tiêu đề snake_case.
	if lines[0] != "id,htx_id,htx_registration_no,season_id,htx_name,full_name,phone,hamlet,crop_area_ha,crops,debt,national_id" {
		t.Fatalf("tiêu đề CSV: %s", lines[0])
	}
	// AC-04: CCCD, SĐT trong tệp vẫn che.
	if len(lines) != 2 || !strings.Contains(lines[1], "079******001") || strings.Contains(lines[1], "079000000001") ||
		strings.Contains(lines[1], "0911000001") || !strings.Contains(lines[1], "DK-A") || !strings.Contains(lines[1], e.winter.Id.String()) {
		t.Fatalf("dòng CSV: %v", lines)
	}
	x := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/plans/export?format=xlsx&tab=late", token: e.adminTok}, http.StatusOK, nil)
	if !bytes.HasPrefix(x.body, []byte("PK")) {
		t.Fatal("tệp Excel không hợp lệ")
	}
	e.fail(req{method: http.MethodGet, path: "/v1/admin/data/plans/export?format=pdf", token: e.adminTok}, http.StatusBadRequest, shared.CodeValidationFailed)
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.export' AND user_id = $1`, adminID); n != 2 {
		t.Fatalf("nhật ký xuất: %d", n)
	}

	step := e.firstStep(e.plan.Plan.Id)
	e.exec(`INSERT INTO diary_photo (id, htx_id, step_id, object_key, uploaded_at, created_by, created_at) VALUES ($1, $2, $3, 'nk/a.jpg', now(), $4, now())`,
		uuid.Must(uuid.NewV7()), htxA, step, managerA)
	// Ảnh mới khai báo, tệp chưa lên kho: không có link xem (kho sẽ trả NoSuchKey).
	e.exec(`INSERT INTO diary_photo (id, htx_id, step_id, object_key, created_by, created_at) VALUES ($1, $2, $3, 'nk/b.jpg', $4, now())`,
		uuid.Must(uuid.NewV7()), htxA, step, managerA)
	var st api.AdminDiaryStep
	e.admin("/v1/admin/data/diary/"+step.String(), &st)
	if st.HtxId != htxA || !st.Deviation || st.Note == nil || *st.Note != "Sạ thưa hơn quy trình" || st.Guide == nil ||
		len(st.Photos) != 2 || st.Photos[0].Url == nil || *st.Photos[0].Url != "https://kho.test/get/nk/a.jpg" || st.Photos[1].Url != nil ||
		st.ConfirmedByName == nil || *st.ConfirmedByName != "Quản lý A" || len(st.Reviews) != 0 {
		t.Fatalf("chi tiết bước: %+v", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.view' AND entity = 'diary_step' AND entity_id = $1`, step.String()); n != 1 {
		t.Fatalf("nhật ký xem chi tiết: %d", n)
	}
	var groups api.AdminDiaryGroups
	e.admin("/v1/admin/data/diary/groups", &groups)
	if len(groups.Items) != 1 || groups.Items[0].HtxId != htxA || groups.Items[0].Records != 1 || groups.Items[0].Plans != 2 ||
		groups.Items[0].Confirmed != 1 || groups.Items[0].Due != 4 || groups.Items[0].NeedReview != 1 || groups.Items[0].OnTimePct != 0 {
		t.Fatalf("nhóm theo HTX: %+v", groups)
	}
	if strings.Contains(e.logs.String(), "0911000001") || strings.Contains(e.logs.String(), "079000000001") {
		t.Fatal("log có SĐT hoặc CCCD")
	}
}

// /data/diary/export không được rơi vào route chi tiết bước /data/diary/:id (nút "Xuất" mục Nhật ký trên web Admin).
func TestDiaryExport(t *testing.T) {
	e := setup(t)
	e.fixtures()
	c := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/diary/export?format=csv", token: e.adminTok}, http.StatusOK, nil)
	if !strings.HasPrefix(c.header.Get("Content-Type"), "text/csv") {
		t.Fatalf("Content-Type CSV: %s", c.header.Get("Content-Type"))
	}
	lines := strings.Split(strings.TrimSpace(strings.TrimPrefix(string(c.body), "\uFEFF")), "\n")
	if len(lines) < 2 || !strings.Contains(lines[0], "htx_id") {
		t.Fatalf("CSV nhật ký: %v", lines)
	}
	x := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/diary/export?format=xlsx", token: e.adminTok}, http.StatusOK, nil)
	if !bytes.HasPrefix(x.body, []byte("PK")) {
		t.Fatal("tệp Excel nhật ký không hợp lệ")
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.export' AND user_id = $1`, adminID); n != 2 {
		t.Fatalf("nhật ký xuất: %d", n)
	}
}

func TestReviewRequest(t *testing.T) {
	e := setup(t)
	e.fixtures()
	step := e.firstStep(e.plan.Plan.Id)
	path := "/v1/admin/data/reviews"
	e.fail(req{method: http.MethodPost, path: path, token: e.adminTok, body: api.ReviewRequestInput{Entity: api.ReviewEntityDiaryStep,
		EntityId: step, Note: "   "}}, http.StatusBadRequest, shared.CodeValidationFailed)
	e.fail(req{method: http.MethodPost, path: path, token: e.adminTok, body: api.ReviewRequestInput{Entity: api.ReviewEntityDiaryStep,
		EntityId: uuid.Must(uuid.NewV7()), Note: "Kiểm tra"}}, http.StatusNotFound, shared.CodeNotFound)
	before := e.count(`SELECT count(*) FROM diary_step WHERE id = $1 AND deviation AND status = 'confirmed'`, step)
	var rv api.ReviewRequest
	e.ok(req{method: http.MethodPost, path: path, token: e.adminTok, body: api.ReviewRequestInput{Entity: api.ReviewEntityDiaryStep,
		EntityId: step, Note: "Bổ sung ảnh bước sạ"}}, http.StatusCreated, &rv)
	if rv.HtxId != htxA || rv.CreatedByName != "Admin" {
		t.Fatalf("yêu cầu: %+v", rv)
	}
	if n := e.count(`SELECT count(*) FROM notification WHERE htx_id = $1 AND user_id = $2 AND type = 'admin_review'
	        AND link = $3 AND body = 'Bổ sung ảnh bước sạ'`, htxA, managerA, "NKChiTiet?id="+step.String()); n != 1 {
		t.Fatalf("thông báo Quản lý HTX: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM notification WHERE user_id <> $1`, managerA); n != 0 {
		t.Fatalf("thông báo gửi nhầm người: %d", n)
	}
	last := e.mailer.sent[len(e.mailer.sent)-1]
	if last.To != "quanly.a@example.test" || !strings.Contains(last.Body, "Bổ sung ảnh bước sạ") {
		t.Fatalf("email: %+v", last)
	}
	// BR-01: Admin không sửa dữ liệu HTX.
	if after := e.count(`SELECT count(*) FROM diary_step WHERE id = $1 AND deviation AND status = 'confirmed'`, step); after != before {
		t.Fatal("bước nhật ký bị đổi")
	}
	var st api.AdminDiaryStep
	e.admin("/v1/admin/data/diary/"+step.String(), &st)
	if len(st.Reviews) != 1 || st.Reviews[0].Note != "Bổ sung ảnh bước sạ" {
		t.Fatalf("lịch sử yêu cầu: %+v", st.Reviews)
	}
	var hb uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM harvest_batch LIMIT 1`).Scan(&hb); err != nil {
		t.Fatal(err)
	}
	e.ok(req{method: http.MethodPost, path: path, token: e.adminTok, body: api.ReviewRequestInput{Entity: api.ReviewEntityHarvest,
		EntityId: hb, Note: "Sản lượng cao bất thường"}}, http.StatusCreated, nil)
	if n := e.count(`SELECT count(*) FROM notification WHERE link = $1`, "SuaSanLuong?planId="+e.plan.Plan.Id.String()+"&id="+hb.String()); n != 1 {
		t.Fatal("đường dẫn thông báo đợt thu")
	}
}

func TestDashboardCompletenessFeedback(t *testing.T) {
	e := setup(t)
	e.fixtures()
	// AC-01: mọi kế hoạch của mọi HTX trong mùa, kể cả kế hoạch Nháp (kế hoạch 2 chưa xuống giống).
	var db api.AdminDashboard
	e.admin("/v1/admin/dashboard", &db)
	if db.HtxTotal != 2 || db.HtxNewThisMonth != 2 || db.AdminAccounts != 1 || db.Accounts != 4 || db.HtxAccounts != 3 ||
		db.Season == nil || db.Season.Id != e.winter.Id || db.PlanAreaHa != "15" || db.PendingLinks != 0 {
		t.Fatalf("thẻ chỉ số: %+v", db)
	}
	if len(db.Sowing) != 1 || db.Sowing[0].HtxId != htxA || db.Sowing[0].SownHa != "10" || db.Sowing[0].Pct != 66 {
		t.Fatalf("xuống giống theo HTX: %+v", db.Sowing)
	}
	if len(db.Activities) == 0 {
		t.Fatal("không có hoạt động")
	}
	for _, a := range db.Activities {
		if strings.HasPrefix(a.Action, "access.") {
			t.Fatalf("hoạt động gồm nhật ký truy cập: %+v", a)
		}
	}
	// HTX A xin dữ liệu của HTX B: nhật ký ghi ở B, hoạt động hiện tên A (bên đi xin) ở cả bảng chung, chi tiết A và B.
	e.exec(`INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, after, created_at)
	        VALUES ($1, $2, 'link.request', 'htx_link', $3, jsonb_build_object('viewerHtxId', $4::text), now() + interval '1 hour')`,
		htxB, managerA, uuid.Must(uuid.NewV7()), htxA.String())
	e.admin("/v1/admin/dashboard", &db)
	if first := db.Activities[0]; first.Action != "link.request" || first.HtxId == nil || *first.HtxId != htxA {
		t.Fatalf("yêu cầu liên kết ghi sai HTX: %+v", first)
	}
	for _, id := range []uuid.UUID{htxA, htxB} {
		var one api.HtxOverview
		e.admin("/v1/admin/htx/"+id.String()+"/overview", &one)
		if len(one.Activities) == 0 || one.Activities[0].Action != "link.request" || *one.Activities[0].HtxId != htxA {
			t.Fatalf("hoạt động của HTX %s: %+v", id, one.Activities)
		}
	}
	var ov api.HtxOverview
	e.admin("/v1/admin/htx/"+htxA.String()+"/overview", &ov)
	if ov.ModulesOn != 10 || ov.ModulesTotal != 10 || ov.Plans != 2 || ov.PlanAreaHa != "15" || len(ov.Varieties) != 1 ||
		ov.StepsDue != 4 || ov.StepsConfirmed != 1 || ov.Materials != 1 || ov.LowStock != 1 || len(ov.Progress) != 2 {
		t.Fatalf("tổng quan HTX: %+v", ov)
	}
	e.fail(req{method: http.MethodGet, path: "/v1/admin/htx/" + uuid.Must(uuid.NewV7()).String() + "/overview", token: e.adminTok},
		http.StatusNotFound, shared.CodeNotFound)

	var cp api.Completeness
	e.admin("/v1/admin/completeness", &cp)
	if len(cp.Items) != 2 || cp.Items[0].HtxId != htxA {
		t.Fatalf("mức độ đầy đủ: %+v", cp)
	}
	a := cp.Items[0]
	// Hạng mục 2 đạt (mùa có kế hoạch, kế hoạch nào cũng có thành viên tham gia); hạng mục 3 đạt (Quản lý HTX đang hoạt
	// động và có Thành viên HTX đang tham gia). Hạng mục 4: 15 / 100 ha; hạng mục 5: 1 / 4 bước đến hạn.
	want := []string{"0.00", "1.00", "1.00", "0.15", "0.25", "0.00", "0.00"}
	for i, it := range a.Items {
		if it.Score != want[i] {
			t.Fatalf("hạng mục %d: %+v", it.Item, a.Items)
		}
	}
	if a.Pct != 34 {
		t.Fatalf("%% đầy đủ: %d", a.Pct)
	}
	// HTX B: chưa có kế hoạch (hạng mục 2), có Quản lý nhưng chưa có Thành viên HTX (hạng mục 3) → chưa đạt.
	if b := cp.Items[1]; b.HtxId != htxB || b.Items[1].Met || b.Items[2].Met {
		t.Fatalf("mức độ đầy đủ HTX B: %+v", b)
	}
	// Một kế hoạch không còn thành viên tham gia → hạng mục 2 chưa đạt; thành viên ngừng hết → hạng mục 3 chưa đạt.
	e.exec(`DELETE FROM plan_member WHERE htx_id = $1 AND area_ha = 5`, htxA)
	e.exec(`UPDATE staff_profile SET status = 'inactive' WHERE htx_id = $1`, htxA)
	e.admin("/v1/admin/completeness", &cp)
	if it := cp.Items[0].Items; it[1].Met || it[1].Score != "0.00" || it[2].Met || it[2].Score != "0.00" {
		t.Fatalf("hạng mục 2, 3 sau khi bỏ thành viên: %+v", it)
	}
	e.exec(`UPDATE staff_profile SET status = 'active' WHERE htx_id = $1`, htxA)
	e.exec(`UPDATE membership SET status = 'inactive' WHERE htx_id = $1 AND role = 'manager'`, htxA)
	e.admin("/v1/admin/completeness", &cp)
	if it := cp.Items[0].Items; it[2].Met {
		t.Fatalf("hạng mục 3 khi không còn Quản lý HTX: %+v", it)
	}
	e.exec(`UPDATE membership SET status = 'active' WHERE htx_id = $1 AND role = 'manager'`, htxA)
	e.exec(`INSERT INTO plan_member (plan_id, staff_id, htx_id, area_ha) SELECT p.id, $2, p.htx_id, p.area_ha FROM plan p
	        WHERE p.htx_id = $1 AND NOT EXISTS (SELECT 1 FROM plan_member m WHERE m.plan_id = p.id)`, htxA, e.worker.Id)
	e.exec(`INSERT INTO adm_unit (code, name, level, parent_code, effective_from, updated_at) VALUES
	  ('92001', 'Xã Thử', 'commune', '92', '2025-07-01', now())`)
	e.exec(`UPDATE htx SET commune_code = '92001', representative = 'Người đại diện' WHERE id = $1`, htxA)
	e.admin("/v1/admin/completeness", &cp)
	if !cp.Items[0].Items[0].Met {
		t.Fatalf("hồ sơ HTX đủ: %+v", cp.Items[0].Items[0])
	}

	fb := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO process_feedback (id, htx_id, process_id, process_version, content, status, created_by, created_at)
	        VALUES ($1, $2, $3, 1, 'Bước sạ nên lùi 2 ngày', 'new', $4, now())`, fb, htxA, e.qtLua.Id, managerA)
	var list api.FeedbackList
	e.admin("/v1/admin/process-feedback?status=new", &list)
	if list.Total != 1 || list.NewCount != 1 || list.Items[0].ProcessCode != "QT-LUA-OM18" || list.Items[0].SenderName != "Quản lý A" ||
		list.Items[0].HtxName != "HTX Thử An" {
		t.Fatalf("góp ý: %+v", list)
	}
	var f api.Feedback
	e.ok(req{method: http.MethodPost, path: "/v1/admin/process-feedback/" + fb.String() + "/seen", token: e.adminTok}, http.StatusOK, &f)
	e.ok(req{method: http.MethodPost, path: "/v1/admin/process-feedback/" + fb.String() + "/seen", token: e.adminTok}, http.StatusOK, &f)
	e.admin("/v1/admin/process-feedback", &list)
	if f.Status != api.FeedbackStatusSeen || list.NewCount != 0 || list.Total != 1 {
		t.Fatalf("đã xem: %+v %+v", f, list)
	}
}

// Chỉ Admin nền tảng: người của HTX (kể cả Quản lý HTX) không đọc, không ghi được API Admin.
func TestAdminOnly(t *testing.T) {
	e := setup(t)
	step := e.firstStep(e.plan.Plan.Id)
	for _, tok := range []string{e.mA, e.sA, e.mB} {
		for _, p := range []string{"/v1/admin/data/plans", "/v1/admin/data/staff/export?format=csv", "/v1/admin/data/diary/" + step.String(),
			"/v1/admin/data/diary/groups", "/v1/admin/completeness", "/v1/admin/dashboard", "/v1/admin/htx/" + htxA.String() + "/overview",
			"/v1/admin/process-feedback"} {
			if r := e.send(req{method: http.MethodGet, path: p, token: tok, htx: ptr(htxA)}); r.code != http.StatusForbidden {
				t.Fatalf("GET %s: %d", p, r.code)
			}
		}
		r := e.send(req{method: http.MethodPost, path: "/v1/admin/data/reviews", token: tok, htx: ptr(htxA),
			body: api.ReviewRequestInput{Entity: api.ReviewEntityDiaryStep, EntityId: step, Note: "x"}})
		if r.code != http.StatusForbidden {
			t.Fatalf("POST reviews: %d", r.code)
		}
	}
	if r := e.send(req{method: http.MethodGet, path: "/v1/admin/dashboard"}); r.code != http.StatusUnauthorized {
		t.Fatalf("chưa đăng nhập: %d", r.code)
	}
}
