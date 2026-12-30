//go:build integration

// Test e2e G8 FN-30 (BRD v1.8): báo cáo HTX tính từ dữ liệu gốc (AC-01 doanh thu, AC-02 chi vật tư, AC-03 cơ giới hóa),
// xuống giống (G8-01), nhật ký đúng hạn / trễ / chưa ghi, năng suất (BR-04), thu gom rơm (G8-11), theo Cán bộ HTX
// phụ trách (BR-05), "Gửi nhắc lại", Excel, quyền và cách ly dữ liệu giữa các HTX. Nền dữ liệu dựng như test G6.
package report_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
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
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/qr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/report"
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
	t                 *testing.T
	pool              *pgxpool.Pool
	router            http.Handler
	admin, mA, sA, mB string
	clock             *time.Time
	mailer            *fakeMailer
	store             *fakeStore
	logs              *syncBuffer

	winter api.Season
	om18   api.Variety
	qtLua  api.ProcessDetail
	straw  api.Byproduct
	plan   api.PlanDetail
	// worker tham gia kế hoạch 1; partner tham gia kế hoạch 1 và 2.
	worker, partner api.StaffProfile
	svc             sales.Service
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
	report.New(report.Deps{Pool: pool, Seasons: prod.Service(), Straw: sh.Service(), Now: nowFn}).
		Register(r, requireUser, report.Guards{View: guard.Require(shared.ModuleReport, shared.LevelView)})
	e := &env{svc: sh.Service(),
		t: t, pool: pool, router: r, clock: &clock, mailer: mailer, store: store, logs: logs,
		admin: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false),
	}
	e.catalog()
	e.production()
	return e
}

// catalog: mùa vụ 2026, lúa OM18 (tấn, hệ số rơm 6 tấn/ha), quy trình 2 bước, Rơm cuộn 15–25 kg, 20 kg/cuộn, kiểm 3 cuộn.
func (e *env) catalog() {
	admin := func(method, path string, body, out any) {
		e.t.Helper()
		e.ok(req{method: method, path: path, token: e.admin, body: body}, 0, out)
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

// production: kế hoạch lúa OM18 Đông Xuân 10 ha (dự kiến 60 tấn) gồm thành viên Thử 6 ha và Mẫu 4 ha.
func (e *env) production() {
	member := func(name, phone, cccd string) api.StaffProfile {
		var out api.StaffProfile
		e.ok(write(http.MethodPost, "/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: name,
			Phone: &phone, NationalId: &cccd}), http.StatusCreated, &out)
		return out
	}
	e.worker = member("Nguyễn Văn Thử", "0911000001", "079000000001")
	e.partner = member("Trần Thị Mẫu", "0911000002", "079000000002")
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members:  []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("6")}, {StaffId: e.partner.Id, AreaHa: ptr("4")}},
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

func write(method, path, token string, h uuid.UUID, body any) req {
	return req{method: method, path: path, token: token, htx: &h, key: uuid.Must(uuid.NewV7()).String(), body: body}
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

// val đọc chuỗi tùy chọn; nil là "<nil>" để so sánh trong test.
func val(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// --- G8 FN-30 ---

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) report(path string, out any) {
	e.t.Helper()
	e.ok(get(path, e.mA, htxA), http.StatusOK, out)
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

// data dựng nền cho báo cáo: kế hoạch 1 (10 ha: Thử 6, Mẫu 4) đã xuống giống 21/11 (hạn 20/11 nên Xong trễ), bước
// Thu hoạch hạn 25/11 chưa ghi; kế hoạch 2 (5 ha, chỉ Mẫu) bắt đầu 01/12. Phần của thành viên theo diện tích của họ.
func (e *env) data() (plan2 api.PlanDetail) {
	e.t.Helper()
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members: []api.PlanMemberInput{{StaffId: e.partner.Id, AreaHa: ptr("5")}}, StartsOn: d("2026-12-01"), EndsOn: d("2027-03-20"), ExpectedYield: "30",
	}), http.StatusCreated, &plan2)
	e.exec(`UPDATE diary_step SET status = 'confirmed', done_on = '2026-11-21', confirmed_at = now(), confirmed_by = $2 WHERE id = $1`,
		e.firstStep(e.plan.Plan.Id), managerA)
	return plan2
}

func TestSowingAndDiary(t *testing.T) {
	e := setup(t)
	e.data()
	var sw api.SowingReport
	e.report("/v1/reports/sowing", &sw)
	if sw.Season.SeasonId != e.winter.Id || sw.PlanHa != "15" || sw.SownHa != "10" || sw.SownYesterdayHa != "10" {
		t.Fatalf("xuống giống: %+v", sw)
	}
	// Thử: 6 ha của kế hoạch 1 (đã xuống giống); Mẫu: 4 ha kế hoạch 1 (đã xuống giống) + 5 ha kế hoạch 2.
	if len(sw.ByStaff) != 2 || *sw.ByStaff[0].Staff.StaffId != e.worker.Id || *sw.ByStaff[0].Staff.Name != "Nguyễn Văn Thử" ||
		sw.ByStaff[0].PlanHa != "6" || sw.ByStaff[0].SownHa != "6" ||
		*sw.ByStaff[1].Staff.StaffId != e.partner.Id || sw.ByStaff[1].PlanHa != "9" || sw.ByStaff[1].SownHa != "4" {
		t.Fatalf("theo thành viên: %+v", sw.ByStaff)
	}
	if n := len(sw.Points); n != 12 || sw.Points[0].Date != d("2026-11-20") || *sw.Points[0].ActualHa != "0" ||
		*sw.Points[1].ActualHa != "10" || sw.Points[11].PlanHa != "15" {
		t.Fatalf("điểm biểu đồ: %+v", sw.Points)
	}
	// Lọc theo thành viên chỉ còn kế hoạch có người đó, và chỉ phần của người đó.
	e.report("/v1/reports/sowing?staffId="+e.worker.Id.String(), &sw)
	if sw.PlanHa != "10" || len(sw.ByStaff) != 1 || *sw.ByStaff[0].Staff.StaffId != e.worker.Id || sw.ByStaff[0].PlanHa != "6" {
		t.Fatalf("lọc thành viên: %+v", sw)
	}
	e.report("/v1/reports/sowing?staffId="+e.partner.Id.String(), &sw)
	if sw.PlanHa != "15" || len(sw.ByStaff) != 1 || sw.ByStaff[0].PlanHa != "9" || sw.ByStaff[0].SownHa != "4" {
		t.Fatalf("lọc thành viên Mẫu: %+v", sw)
	}

	var dr api.DiaryReport
	e.report("/v1/reports/diary", &dr)
	if dr.Due != 4 || dr.OnTime != 0 || dr.Late != 1 || dr.Missing != 3 {
		t.Fatalf("nhật ký: %+v", dr)
	}
	// Bước của kế hoạch tính cho mọi thành viên tham gia: Thử (kế hoạch 1), Mẫu (kế hoạch 1 và 2).
	if len(dr.ByStaff) != 2 || dr.ByStaff[0].Late != 1 || dr.ByStaff[0].Missing != 1 ||
		dr.ByStaff[1].Late != 1 || dr.ByStaff[1].Missing != 3 {
		t.Fatalf("nhật ký theo thành viên: %+v", dr.ByStaff)
	}
	// Chỉ bước Thu hoạch của kế hoạch 1 quá 7 ngày (hạn 25/11, hôm nay 08/12), của cả hai thành viên.
	if len(dr.Overdue) != 2 || dr.Overdue[0].Steps != 1 || dr.Overdue[0].MaxDays != 13 || *dr.Overdue[0].Staff.StaffId != e.worker.Id ||
		dr.Overdue[1].Steps != 1 || *dr.Overdue[1].Staff.StaffId != e.partner.Id {
		t.Fatalf("quá 7 ngày: %+v", dr.Overdue)
	}
	if len(dr.Weeks) != 8 || dr.Weeks[7].Due != 1 || dr.Weeks[6].Due != 2 || len(dr.ByPlan) != 2 || dr.ByPlan[0].Confirmed != 1 {
		t.Fatalf("tuần, kế hoạch: %+v %+v", dr.Weeks, dr.ByPlan)
	}
}

// AC-03 cơ giới hóa; BR-04 năng suất; vật tư trên 1 ha; ThongKeVu; thu gom rơm (G8-11).
func TestYieldMechanizationStraw(t *testing.T) {
	e := setup(t)
	plan2 := e.data()
	e.harvest("60")
	step1, harvestStep := e.firstStep(e.plan.Plan.Id), e.firstStep(plan2.Plan.Id)
	seed, fert := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, created_by, updated_by) VALUES
	        ($1, 'Giống thử', 'seed', 'kg', $3, $3), ($2, 'Phân thử', 'fertilizer', 'kg', $3, $3)`, seed, fert, adminID)
	e.exec(`INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty) VALUES
	        ($1, $2, $3, 'Giống thử', 'kg', 100), ($1, $2, $4, 'Phân thử', 'kg', 200)`, step1, htxA, seed, fert)
	plow, reaper := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO machine_type (id, name, farming_stage, all_crops, work_unit, created_by, updated_by) VALUES
	        ($1, 'Máy cày thử', 'land_prep', true, 'ha', $3, $3), ($2, 'Máy gặt thử', 'harvest', true, 'ton', $3, $3)`, plow, reaper, adminID)
	var batch uuid.UUID
	if err := e.pool.QueryRow(context.Background(), `SELECT id FROM harvest_batch WHERE plan_id = $1`, e.plan.Plan.Id).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	use := func(step, hb *uuid.UUID, mt uuid.UUID, name, unit, src, load string) {
		e.exec(`INSERT INTO machine_usage (id, htx_id, diary_step_id, harvest_batch_id, machine_type_id, machine_type_name, work_unit,
		        machine_count, source, workload) VALUES ($1, $2, $3, $4, $5, $6, $7, 1, $8, $9::numeric)`,
			uuid.Must(uuid.NewV7()), htxA, step, hb, mt, name, unit, src, load)
	}
	use(&step1, nil, plow, "Máy cày thử", "ha", "own", "10")
	use(&step1, nil, plow, "Máy cày thử", "ha", "rented", "2.5")
	use(nil, &batch, reaper, "Máy gặt thử", "ton", "staff", "60")
	use(&harvestStep, nil, plow, "Máy cày thử", "ha", "own", "5") // bước chưa xác nhận: không tính

	var mc api.MechanizationReport
	e.report("/v1/reports/mechanization", &mc)
	if mc.Uses != 3 || mc.Own != 1 || mc.Rented != 1 || mc.Staff != 1 || len(mc.ByMachine) != 2 {
		t.Fatalf("cơ giới hóa: %+v", mc)
	}
	if m := mc.ByMachine[0]; m.Name != "Máy cày thử" || m.Uses != 2 || len(m.Workloads) != 1 || m.Workloads[0].Quantity != "12.5" {
		t.Fatalf("máy cày: %+v", m)
	}
	if m := mc.ByMachine[1]; m.Workloads[0].Unit != api.WorkUnitTon || m.Workloads[0].Quantity != "60" {
		t.Fatalf("máy gặt: %+v", m)
	}
	if len(mc.ByStage) != 2 || mc.ByStage[0].Name != "Làm đất" || mc.ByStage[0].Count != 2 || mc.ByStage[1].Name != "Thu hoạch" {
		t.Fatalf("khâu: %+v", mc.ByStage)
	}

	var yr api.YieldReport
	e.report("/v1/reports/yield", &yr)
	// 60 tấn của kế hoạch 1 chia theo diện tích thành viên: Thử 36 tấn / 6 ha, Mẫu 24 tấn / 4 ha.
	if len(yr.Items) != 2 || val(yr.Items[0].PerHa) != "6" || yr.Items[0].Unit != api.YieldUnitTon || val(yr.Items[0].AreaHa) != "6" ||
		yr.Items[0].Kind != api.PlanKindCrop || yr.Items[0].HeadOut != nil ||
		yr.Items[0].Quantity != "36" || *yr.Items[0].Staff.StaffId != e.worker.Id || val(yr.Items[1].AreaHa) != "4" || yr.Items[1].Quantity != "24" ||
		len(yr.Totals) != 1 || val(yr.Totals[0].AreaHa) != "10" {
		t.Fatalf("năng suất: %+v", yr)
	}
	if len(yr.History) != 1 || yr.History[0].PerHa != "6" {
		t.Fatalf("năng suất các vụ: %+v", yr.History)
	}
	// Thử: 60 kg giống / 6 ha; Mẫu: 40 kg / 9 ha; cả HTX: 100 kg / 15 ha.
	if len(yr.Materials) != 3 || yr.Materials[0].SeedKgPerHa != "10" || yr.Materials[0].FertilizerKgPerHa != "20" ||
		yr.Materials[1].SeedKgPerHa != "4.444" || yr.Materials[1].FertilizerKgPerHa != "8.889" ||
		yr.Materials[2].Staff.StaffId != nil || yr.Materials[2].SeedKgPerHa != "6.667" {
		t.Fatalf("vật tư trên 1 ha: %+v", yr.Materials)
	}

	ticket := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO collection_ticket (id, htx_id, code, plan_id, staff_id, staff_name, area_ha, expected_rolls,
	        appointment_on, vehicle, status, received_rolls, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, 'TG-0001', $3, $4, 'Nguyễn Văn Thử', 6, 50, '2026-12-03', 'htx', 'done', 40, $5, now(), $5, now())`,
		ticket, htxA, e.plan.Plan.Id, e.worker.Id, managerA)
	e.exec(`INSERT INTO collection_step (ticket_id, htx_id, step_no, done_on, done_at) VALUES ($1, $2, 6, '2026-12-05', now())`, ticket, htxA)
	var st api.StrawReport
	e.report("/v1/reports/straw", &st)
	if st.KgPerRoll == nil || *st.KgPerRoll != "20" || st.ExpectedTon != "1" || st.ActualTon != "0.8" || st.ReceivedRolls != 40 ||
		len(st.ByStaff) != 1 || st.Weeks[7].Ton != "0.8" {
		t.Fatalf("thu gom rơm: %+v", st)
	}

	var ss api.SeasonStatsReport
	e.report("/v1/reports/season-stats", &ss)
	if ss.SeedKg != "100" || ss.SeedKinds != 1 || ss.FertilizerKg != "200" || ss.HarvestedHa != "10" || ss.PlanHa != "15" ||
		ss.StrawTon != "0.8" || len(ss.Harvest) != 1 || ss.Harvest[0].Quantity != "60" {
		t.Fatalf("thống kê vụ: %+v", ss)
	}
	// Rơm theo phiếu thu gom của thành viên; giống, phân, sản lượng theo phần diện tích.
	if len(ss.ByStaff) != 2 || !ss.ByStaff[0].Harvested || ss.ByStaff[0].StrawTon != "0.8" || ss.ByStaff[0].SeedKg != "60" ||
		!ss.ByStaff[1].Harvested || ss.ByStaff[1].StrawTon != "0" || ss.ByStaff[1].SeedKg != "40" || ss.ByStaff[1].FertilizerKg != "80" {
		t.Fatalf("thống kê theo thành viên: %+v", ss.ByStaff)
	}
}

// Phân ghi theo bao: đổi ra kg theo số kg mỗi đơn vị ở danh mục; đơn vị chưa khai số kg thì nêu tên chứ không cộng thiếu
// âm thầm.
func TestMaterialKgPerUnit(t *testing.T) {
	e := setup(t)
	e.data()
	step := e.firstStep(e.plan.Plan.Id)
	kg, npk, kali := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, created_by, updated_by) VALUES
	        ($1, 'Phân lân thử', 'fertilizer', 'KG', $4, $4), ($2, 'NPK thử', 'fertilizer', 'Bao 20kg', $4, $4),
	        ($3, 'Kali thử', 'fertilizer', 'Bao 20kg', $4, $4)`, kg, npk, kali, adminID)
	e.exec(`INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty) VALUES
	        ($1, $2, $3, 'Phân lân thử', 'KG', 10), ($1, $2, $4, 'NPK thử', 'Bao 20kg', 12), ($1, $2, $5, 'Kali thử', 'Bao 20kg', 25)`,
		step, htxA, kg, npk, kali)
	check := func(wantKg, wantPerHa string, unconverted ...string) {
		t.Helper()
		var ss api.SeasonStatsReport
		e.report("/v1/reports/season-stats", &ss)
		if ss.FertilizerKg != wantKg || ss.FertilizerKinds != 3 || !slices.Equal(ss.Unconverted, unconverted) {
			t.Fatalf("thống kê vụ: %s kg, %d loại, chưa đổi %v; cần %s kg, chưa đổi %v", ss.FertilizerKg, ss.FertilizerKinds,
				ss.Unconverted, wantKg, unconverted)
		}
		var yr api.YieldReport
		e.report("/v1/reports/yield", &yr)
		if got := yr.Materials[len(yr.Materials)-1].FertilizerKgPerHa; got != wantPerHa || !slices.Equal(yr.Unconverted, unconverted) {
			t.Fatalf("phân trên 1 ha cả HTX: %s, chưa đổi %v; cần %s, %v", got, yr.Unconverted, wantPerHa, unconverted)
		}
	}
	save := func(id uuid.UUID, name, unit, perUnit string) {
		t.Helper()
		e.ok(write(http.MethodPut, "/v1/admin/catalog/materials/"+id.String(), e.admin, htxA, api.MaterialInput{Name: name,
			Group: api.MaterialGroupFertilizer, Unit: unit, KgPerUnit: &perUnit}), http.StatusOK, nil)
	}
	// Kế hoạch 15 ha.
	check("10", "0.667", "Kali thử (Bao 20kg)", "NPK thử (Bao 20kg)")
	save(npk, "NPK thử", "Bao 20kg", "20")
	check("250", "16.667", "Kali thử (Bao 20kg)")
	save(kali, "Kali thử", "Bao 20kg", "20")
	check("750", "50")
	// Danh mục chỉ sửa cách viết đơn vị: vẫn là một quy cách.
	save(kali, "Kali thử", "bao 20 kg", "20")
	check("750", "50")
	// Danh mục đổi sang bao 25 kg: dòng nhật ký cũ ghi "Bao 20kg" vẫn nhân 20.
	save(kali, "Kali thử", "Bao 25kg", "25")
	check("750", "50")
}

// Đổi số kg mỗi đơn vị (bao 50 kg sang 40 kg) không tính lại phần đã ghi: nhật ký giữ số đang áp dụng lúc xác nhận, chỉ
// phần ghi sau khi đổi mới theo số mới. Khai lần đầu thì tính cho cả nhật ký đã ghi, vì trước đó chưa có số nào.
func TestMaterialKgKeepsPastRecords(t *testing.T) {
	e := setup(t)
	plan2 := e.data()
	oldStep, newStep := e.firstStep(e.plan.Plan.Id), e.firstStep(plan2.Plan.Id)
	start := *e.clock
	record := func(step, material uuid.UUID, unit, qty string, at time.Time) {
		t.Helper()
		e.exec(`UPDATE diary_step SET status = 'confirmed', done_on = '2026-12-02', confirmed_at = $2, confirmed_by = $3 WHERE id = $1`,
			step, at, managerA)
		e.exec(`INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty) VALUES ($1, $2, $3, 'NPK thử', $4, $5::numeric)`,
			step, htxA, material, unit, qty)
	}
	in := api.MaterialInput{Name: "NPK thử", Group: api.MaterialGroupFertilizer, Unit: "Bao"}
	var m api.Material
	e.ok(write(http.MethodPost, "/v1/admin/catalog/materials", e.admin, htxA, in), http.StatusCreated, &m)
	setKg := func(after time.Duration, unit, kg string) {
		t.Helper()
		*e.clock = start.Add(after)
		in.Unit, in.KgPerUnit = unit, &kg
		e.ok(write(http.MethodPut, "/v1/admin/catalog/materials/"+m.Id.String(), e.admin, htxA, in), http.StatusOK, nil)
	}
	check := func(when, want string) {
		t.Helper()
		var ss api.SeasonStatsReport
		e.report("/v1/reports/season-stats", &ss)
		if ss.FertilizerKg != want || len(ss.Unconverted) != 0 {
			t.Fatalf("%s: %s kg, chưa đổi %v; cần %s kg", when, ss.FertilizerKg, ss.Unconverted, want)
		}
	}

	record(oldStep, m.Id, "Bao", "10", start)
	setKg(time.Hour, "Bao", "50")
	check("khai lần đầu", "500")
	setKg(2*time.Hour, "Bao", "40")
	check("đổi sang 40 kg", "500")
	record(newStep, m.Id, "Bao", "10", start.Add(3*time.Hour))
	check("ghi thêm sau khi đổi", "900")
	setKg(4*time.Hour, "Bao", "30")
	check("đổi lần nữa", "900")
	setKg(5*time.Hour, "Bao 25kg", "25")
	check("đổi cả đơn vị tính", "900")
	*e.clock = start.Add(6 * time.Hour)
	in.KgPerUnit, in.ClearKgPerUnit = nil, ptr(true)
	e.ok(write(http.MethodPut, "/v1/admin/catalog/materials/"+m.Id.String(), e.admin, htxA, in), http.StatusOK, nil)
	check("xóa số kg", "900")
}

func (e *env) contract(qty string) api.Contract {
	e.t.Helper()
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, api.ContractInput{Id: uuid.Must(uuid.NewV7()), BuyerName: "Công ty Thử Gạo",
		BuyerEmail: buyerEmail, PlanId: e.plan.Plan.Id, Product: api.ContractProductMain, Qty: qty, Price: "7200",
		DeliverFrom: d("2027-03-01"), DeliverTo: d("2027-03-15")}), http.StatusCreated, &c)
	return c
}

// AC-01 doanh thu = tổng thành tiền hợp đồng chưa hủy; Đã thu, Khách còn nợ theo "Ghi đã thu" (G8-15); AC-02 chi vật
// tư = tổng tiền phiếu nhập chưa hủy trong vụ; lãi/ha (BR-03).
func TestSalesAndLedger(t *testing.T) {
	e := setup(t)
	e.data()
	c1 := e.contract("10")
	c2 := e.contract("5")
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c2.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Khách đổi ý"}), 0, nil)
	e.exec(`UPDATE sales_contract SET status = 'signed', seller_signed_at = now(), buyer_signed_at = now(), effective_on = '2026-12-01' WHERE id = $1`, c1.Id)
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/payments", e.mA, htxA,
		api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "1000000", PaidOn: d("2026-12-05")}), http.StatusCreated, nil)
	amount, _ := strconv.ParseInt(c1.Amount, 10, 64)

	var sa api.SalesReport
	e.report("/v1/reports/sales?year=2026", &sa)
	if sa.Revenue != c1.Amount || sa.Collected != "1000000" || sa.Debt != strconv.FormatInt(amount-1000000, 10) {
		t.Fatalf("bán hàng: %+v", sa)
	}
	if len(sa.Customers) != 1 || sa.Customers[0].Contracts != 1 || len(sa.ByMonth) != 12 || sa.ByMonth[11].Amount != c1.Amount ||
		len(sa.ByProduct) != 1 {
		t.Fatalf("bán hàng chi tiết: %+v", sa)
	}
	e.report("/v1/reports/sales?seasonId="+e.winter.Id.String(), &sa)
	if sa.Revenue != c1.Amount || sa.Season == nil {
		t.Fatalf("bán hàng theo vụ: %+v", sa)
	}

	var seasons api.ReportSeasons
	e.report("/v1/reports/seasons", &seasons)
	if seasons.CurrentId == nil || *seasons.CurrentId != e.winter.Id {
		t.Fatalf("vụ mặc định: %+v", seasons)
	}
	var w api.SeasonWindow
	for _, x := range seasons.Items {
		if x.SeasonId == e.winter.Id {
			w = x
		}
	}
	receipt := func(code string, on time.Time, total int64, cancelled bool) {
		var at *time.Time
		var reason *string
		if cancelled {
			at, reason = ptr(now), ptr("Nhập nhầm")
		}
		e.exec(`INSERT INTO stock_receipt (id, htx_id, code, received_on, source, total, cancelled_at, cancel_reason, created_by, created_at,
		        updated_by, updated_at) VALUES ($1, $2, $3, $4, 'purchase', $5, $6, $7, $8, now(), $8, now())`,
			uuid.Must(uuid.NewV7()), htxA, code, on, total, at, reason, managerA)
	}
	receipt("PN-1", w.StartsOn.Time, 1000000, false)
	receipt("PN-2", w.StartsOn.Time, 500000, true)
	receipt("PN-3", w.StartsOn.AddDate(0, 0, -1), 700000, false)
	var lg api.LedgerReport
	e.report("/v1/reports/ledger", &lg)
	profit := amount - 1000000
	if lg.SalesRevenue != c1.Amount || lg.MaterialCost != "1000000" || lg.ServiceCost != "0" || lg.Profit != strconv.FormatInt(profit, 10) ||
		lg.AreaHa != "15" || lg.ProfitPerHa != strconv.FormatInt((profit+7)/15, 10) || lg.AvgPrice == nil || *lg.AvgPrice != "7200" {
		t.Fatalf("sổ sách: %+v", lg)
	}
	if len(lg.History) != 1 || lg.History[0].ProfitPerHa != lg.ProfitPerHa {
		t.Fatalf("lãi qua các vụ: %+v", lg.History)
	}

	r := e.send(get("/v1/reports/export", e.mA, htxA))
	if r.code != http.StatusOK || len(r.body) < 100 || !bytes.HasPrefix(r.body, []byte("PK")) {
		t.Fatalf("xuất Excel: %d %d", r.code, len(r.body))
	}
}

// Quyền: người không có module Báo cáo bị chặn; người HTX khác không đọc được; HTX khác chỉ thấy số của mình.
// "Gửi nhắc lại" bỏ (09/12): Thành viên HTX không dùng app.
func TestReportAccess(t *testing.T) {
	e := setup(t)
	e.data()
	e.fail(get("/v1/reports/sowing", e.sA, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get("/v1/reports/sowing", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get("/v1/reports/sales", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	var mine api.DiaryReport
	r := e.send(get("/v1/reports/diary", e.mB, htxB))
	if r.code == http.StatusOK {
		if err := json.Unmarshal(r.body, &mine); err != nil {
			t.Fatal(err)
		}
		if mine.Due != 0 {
			t.Fatalf("HTX B thấy dữ liệu HTX A: %+v", mine)
		}
	} else if r.code != http.StatusNotFound {
		t.Fatalf("HTX B: %d %s", r.code, r.body)
	}
	e.fail(write(http.MethodPost, "/v1/reports/sowing/remind", e.mA, htxA, map[string]string{"seasonId": e.winter.Id.String()}),
		http.StatusNotFound, shared.CodeNotFound)
}

// BCTieuThu theo vụ (Diệu chốt 10/12): giá trị theo giá bình quân phiếu nhập Mua tới ngày xuất, theo tháng, theo kế hoạch;
// so với định mức của bước đã đến hạn; vật tư chưa có giá không tính tiền; phiếu hủy và phiếu nhập không phải Mua bỏ qua.
func TestConsumption(t *testing.T) {
	e := setup(t)
	e.data()
	step1 := e.firstStep(e.plan.Plan.Id)
	npk, ure := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, created_by, updated_by) VALUES
	        ($1, 'NPK thử', 'fertilizer', 'bao', $3, $3), ($2, 'Urê thử', 'fertilizer', 'bao', $3, $3)`, npk, ure, adminID)
	// Định mức: bước đầu (hạn 20/11, đã đến hạn) NPK 2 bao/ha × 10 ha = 20 bao.
	e.exec(`UPDATE diary_step SET suggested_materials = jsonb_build_array(jsonb_build_object('materialId', $1::text,
	        'materialName', 'NPK thử', 'unit', 'bao', 'qtyPerHa', '2')) WHERE id = $2`, npk, step1)
	receipt := func(on, source string, qty, price int64, cancelled bool) {
		id := uuid.Must(uuid.NewV7())
		var (
			at     *time.Time
			reason *string
		)
		if cancelled {
			at, reason = ptr(now), ptr("Nhập nhầm")
		}
		e.exec(`INSERT INTO stock_receipt (id, htx_id, code, received_on, source, total, cancelled_at, cancel_reason, created_by, created_at, updated_by,
		        updated_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now(), $9, now())`, id, htxA, "PN-"+id.String()[24:], on, source, qty*price,
			at, reason, managerA)
		e.exec(`INSERT INTO stock_receipt_line (id, receipt_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
		        VALUES ($1, $2, $3, 1, $4, 'NPK thử', 'bao', $5, $6, $7)`, uuid.Must(uuid.NewV7()), id, htxA, npk, qty, price, qty*price)
	}
	receipt("2026-11-01", "purchase", 10, 100000, false)
	receipt("2026-11-02", "purchase", 10, 999000, true) // phiếu hủy: không vào giá
	receipt("2026-12-05", "purchase", 10, 130000, false)
	issue := func(on string, step *uuid.UUID, mat uuid.UUID, name string, qty int, cancelled bool) {
		id := uuid.Must(uuid.NewV7())
		var (
			at     *time.Time
			reason *string
		)
		if cancelled {
			at, reason = ptr(now), ptr("Nhập nhầm")
		}
		e.exec(`INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, plan_id, diary_step_id, staff_id, staff_name, cancelled_at, cancel_reason,
		        created_by, created_at) VALUES ($1, $2, $3, $4, 'plan', $5, $6, $7, 'Thử', $8, $9, $10, now())`, id, htxA, "PX-"+id.String()[24:], on,
			e.plan.Plan.Id, step, e.worker.Id, at, reason, managerA)
		e.exec(`INSERT INTO stock_issue_line (id, issue_id, htx_id, position, material_id, material_name, unit, qty)
		        VALUES ($1, $2, $3, 1, $4, $5, 'bao', $6)`, uuid.Must(uuid.NewV7()), id, htxA, mat, name, qty)
	}
	issue("2026-11-25", &step1, npk, "NPK thử", 12, false) // giá 100.000 → 1.200.000
	issue("2026-12-06", nil, npk, "NPK thử", 10, false)    // giá bình quân (100.000 + 130.000)/2 → 1.150.000
	issue("2026-12-06", nil, npk, "NPK thử", 50, true)     // phiếu hủy
	issue("2026-12-07", nil, ure, "Urê thử", 5, false)     // chưa có giá

	var r api.ConsumptionReport
	e.report("/v1/reports/consumption?seasonId="+e.winter.Id.String(), &r)
	if r.Value != "2350000" || r.PlanCount != 2 || len(r.Unpriced) != 1 || r.Unpriced[0] != "Urê thử" {
		t.Fatalf("tổng: %+v", r)
	}
	// Định mức đến hạn 20 bao × 115.000 = 2.300.000; đã xuất 2.350.000 → +2%.
	if r.DeviationPct == nil || *r.DeviationPct != 2 || r.TopOver == nil || *r.TopOver != "NPK thử" {
		t.Fatalf("so với định mức: %+v %+v", r.DeviationPct, r.TopOver)
	}
	if len(r.Items) != 2 || r.Items[0].MaterialName != "NPK thử" || r.Items[0].Issued != "22" || r.Items[0].NormDue != "20" ||
		r.Items[0].Norm != "20" || r.Items[0].Value == nil || *r.Items[0].Value != "2350000" || r.Items[1].Value != nil || r.Items[1].Issued != "5" {
		t.Fatalf("theo vật tư: %+v", r.Items)
	}
	if len(r.ByMonth) != 2 || r.ByMonth[0] != (api.ConsumptionMonth{Month: "2026-11", Value: "1200000"}) ||
		r.ByMonth[1] != (api.ConsumptionMonth{Month: "2026-12", Value: "1150000"}) {
		t.Fatalf("theo tháng: %+v", r.ByMonth)
	}
	if len(r.ByPlan) != 2 || r.ByPlan[0].PlanId != e.plan.Plan.Id || r.ByPlan[0].Value != "2350000" || r.ByPlan[0].Steps != 1 ||
		r.ByPlan[1].Value != "0" {
		t.Fatalf("theo kế hoạch: %+v", r.ByPlan)
	}
	// HTX B không thấy phiếu của HTX A.
	var other api.ConsumptionReport
	e.ok(get("/v1/reports/consumption", e.mB, htxB), http.StatusOK, &other)
	if other.Value != "0" || len(other.Items) != 0 {
		t.Fatalf("HTX B thấy dữ liệu HTX A: %+v", other)
	}
}
