//go:build integration

// Test e2e G6 FN-21..24 (BRD v1.8): hợp đồng bán và ký qua link + OTP (FN-21), mã QR và trang truy xuất công khai
// (FN-22), thu gom rơm, cân mẫu, duyệt lô (FN-23), bảng giá phụ phẩm (FN-24), quyền và cách ly dữ liệu giữa các HTX.
// Route dựng như cmd/api; email và kho ảnh là bản giả trong bộ nhớ.
package sales_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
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

func (f *fakeMailer) to(addr string) []mail.Message {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []mail.Message
	for _, m := range f.sent {
		if m.To == addr {
			out = append(out, m)
		}
	}
	return out
}

type fakeStore struct {
	mu   sync.Mutex
	objs map[string]bool
	data map[string][]byte
	down bool // giả lập kho tệp không ghi được
	// getDown giả lập kho không ký được link xem ảnh; existsDown giả lập kho không trả lời kiểm tệp.
	getDown, existsDown bool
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

func (f *fakeStore) setDown(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.down = v
}

func (f *fakeStore) files() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.data)
}

func (f *fakeStore) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://kho.test/put/" + key, nil
}

func (f *fakeStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getDown {
		return "", errors.New("kho tệp không phản hồi")
	}
	return "https://kho.test/get/" + key, nil
}

func (f *fakeStore) Exists(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.existsDown {
		return false, errors.New("kho tệp không phản hồi")
	}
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
	// worker, partner tham gia kế hoạch lúa; outsider không.
	worker, partner, outsider api.StaffProfile
	svc                       sales.Service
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
	// GPS trên trang truy xuất là trụ sở HTX (đổi 09/12, bỏ thửa).
	exec(`UPDATE htx SET hq_lat = 10.5, hq_lng = 105.3 WHERE id = $1`, htxA)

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

// production: hai Thành viên HTX; kế hoạch lúa OM18 Đông Xuân 10 ha (dự kiến 60 tấn) gồm thành viên Thử 7,5 ha và Mẫu
// 2,5 ha; thành viên Ngoài không tham gia.
func (e *env) production() {
	member := func(name, phone, cccd string) api.StaffProfile {
		var out api.StaffProfile
		e.ok(write(http.MethodPost, "/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: name,
			Phone: &phone, NationalId: &cccd}), http.StatusCreated, &out)
		return out
	}
	e.worker = member("Nguyễn Văn Thử", "0911000001", "079000000001")
	e.partner = member("Trần Thị Mẫu", "0911000002", "079000000002")
	e.outsider = member("Lê Văn Ngoài", "0911000003", "079000000003")
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members:  []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("7.5")}, {StaffId: e.partner.Id, AreaHa: ptr("2.5")}},
		StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "60",
	}), http.StatusCreated, &e.plan)
}

// planB tạo kế hoạch lúa OM18 của HTX B (2 ha, dự kiến 12 tấn) với một thành viên của HTX B.
func (e *env) planB() api.PlanDetail {
	e.t.Helper()
	var m api.StaffProfile
	e.ok(write(http.MethodPost, "/v1/staff", e.mB, htxB, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: "Phạm Văn Bê",
		Phone: ptr("0922000001"), NationalId: ptr("079000000021")}), http.StatusCreated, &m)
	var p api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mB, htxB, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, VarietyId: &e.om18.Id, ProcessId: e.qtLua.Id,
		Members:  []api.PlanMemberInput{{StaffId: m.Id, AreaHa: ptr("2")}},
		StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "12",
	}), http.StatusCreated, &p)
	return p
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

func (e *env) invalid(q req) map[string]string {
	e.t.Helper()
	return e.fail(q, http.StatusBadRequest, shared.CodeValidationFailed)
}

func write(method, path, token string, h uuid.UUID, body any) req {
	return req{method: method, path: path, token: token, htx: &h, key: uuid.Must(uuid.NewV7()).String(), body: body}
}

func get(path, token string, h uuid.UUID) req {
	return req{method: http.MethodGet, path: path, token: token, htx: &h}
}

func public(method, path string, body any) req { return req{method: method, path: path, body: body} }

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

func (e *env) signatureKeys(htxID, contractID uuid.UUID) (seller, buyer *string) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), `SELECT seller_signature_key, buyer_signature_key FROM sales_contract WHERE htx_id = $1 AND id = $2`,
		htxID, contractID).Scan(&seller, &buyer); err != nil {
		e.t.Fatal(err)
	}
	return seller, buyer
}

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// --- FN-21 ---

var signature = api.Signature{Strokes: [][][]float64{{{0.1, 0.2}, {0.4, 0.8}, {0.9, 0.3}}}}

func (e *env) contractInput(qty string, product api.ContractProduct) api.ContractInput {
	return api.ContractInput{Id: uuid.Must(uuid.NewV7()), BuyerName: "Công ty Thử Gạo", BuyerEmail: buyerEmail, BuyerContact: ptr("Người liên hệ thử"),
		DistributorName: ptr("Nhà phân phối Thử"), PlanId: e.plan.Plan.Id, Product: product, Qty: qty, Price: "7200",
		DeliverFrom: d("2027-03-01"), DeliverTo: d("2027-03-15")}
}

func (e *env) createContract(token, qty string) api.Contract {
	e.t.Helper()
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", token, htxA, e.contractInput(qty, api.ContractProductMain)), http.StatusCreated, &c)
	return c
}

var (
	linkRe = regexp.MustCompile(`https://web\.test/ky/([A-Za-z0-9_-]{43})`)
	otpRe  = regexp.MustCompile(`là: (\d{6})`)
)

// lastLink trả mã link trong email gần nhất gửi bên mua.
func (e *env) lastLink() string {
	e.t.Helper()
	msgs := e.mailer.to(buyerEmail)
	for i := len(msgs) - 1; i >= 0; i-- {
		if m := linkRe.FindStringSubmatch(msgs[i].Body); m != nil {
			return m[1]
		}
	}
	e.t.Fatal("không có email chứa link ký")
	return ""
}

// otp xin OTP cho link và đọc mã trong email.
func (e *env) otp(token string) string {
	e.t.Helper()
	before := len(e.mailer.to(buyerEmail))
	var sent api.OtpSent
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+token+"/otp", nil), http.StatusOK, &sent)
	msgs := e.mailer.to(buyerEmail)
	if len(msgs) != before+1 {
		e.t.Fatalf("không gửi OTP: %+v", sent)
	}
	m := otpRe.FindStringSubmatch(msgs[len(msgs)-1].Body)
	if m == nil {
		e.t.Fatal("email không có OTP")
	}
	return m[1]
}

func (e *env) buyerSign(token, otp string) api.PublicContract {
	e.t.Helper()
	var out api.PublicContract
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+token+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "Người ký bên mua", Signature: signature, Agreed: true}), http.StatusOK, &out)
	return out
}

func (e *env) sellerSign(id uuid.UUID) api.Contract {
	e.t.Helper()
	var out api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+id.String()+"/sign", e.mA, htxA, api.SellerSignInput{Signature: signature, Agreed: true}),
		http.StatusOK, &out)
	return out
}

func TestContract(t *testing.T) {
	e := setup(t)

	// G6-10: sản phẩm chính (dự kiến 60 tấn) và rơm cuộn theo dự báo 10 ha × 6 × 1000 ÷ 20 = 3000 cuộn.
	var opts api.ContractProductOptionList
	e.ok(get("/v1/sales/product-options", e.sA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 2 || opts.Items[0].Available != "60" || opts.Items[0].Basis != api.ContractProductOptionBasisExpected ||
		opts.Items[0].Unit != "tấn" || opts.Items[0].PriceUnit != "đ/kg" || opts.Items[1].Available != "3000" || opts.Items[1].Unit != "cuộn" {
		t.Fatalf("sản phẩm: %+v", opts.Items)
	}

	// Ngoại lệ: thiếu đơn vị mua, email bên mua.
	bad := e.contractInput("10", api.ContractProductMain)
	bad.BuyerName, bad.BuyerEmail = "", ""
	errs := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, bad))
	if errs["buyerName"] != "Chưa nhập tên đơn vị mua" || errs["buyerEmail"] != "Nhập email bên mua để gửi link ký" {
		t.Errorf("thiếu đơn vị mua: %v", errs)
	}
	// AC-01 (dự kiến): vượt sản lượng còn bán bị chặn.
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, e.contractInput("61", api.ContractProductMain)))["qty"]; got != "Kế hoạch chỉ còn 60 tấn chưa có hợp đồng" {
		t.Errorf("vượt dự kiến: %q", got)
	}
	// Cán bộ HTX tạo: Chờ ký, link ký gửi email bên mua, Quản lý HTX nhận thông báo chờ ký (BR-07); tên mới vào danh bạ (BR-05).
	c1 := e.createContract(e.sA, "50")
	if c1.Status != api.ContractStatusPending || c1.Code != "HD-0001" || c1.Amount != "360000000" || c1.PriceUnit != "đ/kg" || c1.LinkSentAt == nil {
		t.Fatalf("hợp đồng: %+v", c1)
	}
	if n := e.count(`SELECT count(*) FROM notification WHERE htx_id = $1 AND user_id = $2 AND type = 'contract_pending'`, htxA, managerA); n != 1 {
		t.Errorf("thông báo chờ ký: %d", n)
	}
	var partners api.PartnerList
	e.ok(get("/v1/sales/partners?kind=buyer&q=Gạo", e.sA, htxA), http.StatusOK, &partners)
	if len(partners.Items) != 1 || partners.Items[0].Email == nil || *partners.Items[0].Email != buyerEmail {
		t.Errorf("danh bạ: %+v", partners.Items)
	}
	link1 := e.lastLink()
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, e.contractInput("11", api.ContractProductMain)))["qty"]; got != "Kế hoạch chỉ còn 10 tấn chưa có hợp đồng" {
		t.Errorf("còn bán: %q", got)
	}
	// AC-01 (thực tế): có đợt thu thì lấy sản lượng thực tế 55 tấn → còn 5 tấn.
	e.harvest("55")
	e.ok(get("/v1/sales/product-options", e.sA, htxA), http.StatusOK, &opts)
	if opts.Items[0].Basis != api.ContractProductOptionBasisActual || opts.Items[0].Available != "5" {
		t.Errorf("thực tế: %+v", opts.Items[0])
	}
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, e.contractInput("6", api.ContractProductMain)))["qty"]; got != "Kế hoạch chỉ còn 5 tấn chưa có hợp đồng" {
		t.Errorf("vượt thực tế: %q", got)
	}

	// BR-07: Cán bộ HTX ký phía HTX bị từ chối.
	e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/sign", e.sA, htxA, api.SellerSignInput{Signature: signature, Agreed: true}),
		http.StatusForbidden, shared.CodeForbidden)
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/sign", e.mA, htxA, api.SellerSignInput{Signature: signature}))["agreed"]; got == "" {
		t.Error("chưa tích điều khoản vẫn ký được")
	}

	// AC-02 thứ tự 1: bên mua ký trước qua link + OTP, không tài khoản; Quản lý HTX ký sau → Đã ký ngay.
	var pub api.PublicContract
	e.ok(public(http.MethodGet, "/v1/public/contract-links/"+link1, nil), http.StatusOK, &pub)
	if pub.Code != "HD-0001" || pub.HtxName != "HTX Thử An" || pub.EmailMasked != "mu***@example.test" || pub.Done || pub.Purpose != api.PublicContractPurposeSign {
		t.Errorf("trang bên mua: %+v", pub)
	}
	otp := e.otp(link1)
	// Gửi lại trong 60 giây: không gửi mã mới.
	before := len(e.mailer.to(buyerEmail))
	var wait api.OtpSent
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+link1+"/otp", nil), http.StatusOK, &wait)
	if wait.ResendAfterSeconds != 60 || len(e.mailer.to(buyerEmail)) != before {
		t.Errorf("gửi lại sớm: %+v", wait)
	}
	pub = e.buyerSign(link1, otp)
	if !pub.Done || !pub.BuyerSigned || pub.Status != api.ContractStatusPending {
		t.Errorf("bên mua ký: %+v", pub)
	}
	// Link đã dùng: không ký lại được; mở lại thấy màn đã xong.
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link1+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "X", Signature: signature, Agreed: true}), http.StatusGone, shared.CodeLinkExpired)
	e.ok(public(http.MethodGet, "/v1/public/contract-links/"+link1, nil), http.StatusOK, &pub)
	if !pub.Done {
		t.Errorf("mở lại link đã dùng: %+v", pub)
	}
	signed := e.sellerSign(c1.Id)
	if signed.Status != api.ContractStatusSigned || signed.EffectiveOn == nil || signed.EffectiveOn.Format(time.DateOnly) != "2026-12-08" {
		t.Fatalf("đủ 2 chữ ký: %+v", signed)
	}
	// Bản PDF có chữ ký gửi email hai bên; Quản lý HTX, người tạo nhận thông báo đã ký.
	for _, to := range []string{buyerEmail, "quanly.a@example.test"} {
		msgs := e.mailer.to(to)
		if len(msgs) == 0 || len(msgs[len(msgs)-1].Attachments) != 1 || !bytes.HasPrefix(msgs[len(msgs)-1].Attachments[0].Data, []byte("%PDF")) {
			t.Errorf("PDF gửi %s: %d email", to, len(msgs))
		} else if n := bytes.Count(msgs[len(msgs)-1].Attachments[0].Data, []byte("/Subtype /Image")); n != 2 {
			t.Errorf("PDF gửi %s có %d ảnh chữ ký, muốn 2", to, n)
		}
	}
	if n := e.count(`SELECT count(*) FROM notification WHERE htx_id = $1 AND type = 'contract_signed'`, htxA); n != 2 {
		t.Errorf("thông báo đã ký: %d", n)
	}
	// G6-24: ảnh chữ ký hai bên là PNG trong kho tệp (MinIO), CSDL chỉ giữ khóa.
	sellerKey, buyerKey := e.signatureKeys(htxA, c1.Id)
	prefix := "htx/" + htxA.String() + "/contract/" + c1.Id.String() + "/"
	for _, k := range []*string{sellerKey, buyerKey} {
		if k == nil || !strings.HasPrefix(*k, prefix) {
			t.Fatalf("khóa ảnh chữ ký: %v", k)
		}
		png, err := e.store.Get(context.Background(), *k)
		if err != nil || !bytes.HasPrefix(png, []byte("\x89PNG")) {
			t.Errorf("ảnh chữ ký %s: %v", *k, err)
		}
	}

	// AC-03: sửa hợp đồng Đã ký → Chờ ký, xóa hai chữ ký, link cũ hết hạn, gửi link mới.
	upd := e.contractInput("40", api.ContractProductMain)
	var edited api.Contract
	e.ok(write(http.MethodPut, "/v1/sales/contracts/"+c1.Id.String(), e.sA, htxA, upd), http.StatusOK, &edited)
	if edited.Status != api.ContractStatusPending || edited.SellerSignedAt != nil || edited.BuyerSignedAt != nil || edited.Qty != "40" {
		t.Fatalf("sửa hợp đồng đã ký: %+v", edited)
	}
	if sk, bk := e.signatureKeys(htxA, c1.Id); sk != nil || bk != nil {
		t.Errorf("sửa hợp đồng chưa xóa chữ ký: %v %v", sk, bk)
	}
	link2 := e.lastLink()
	if link2 == link1 {
		t.Fatal("không gửi link mới")
	}
	// AC-02 thứ tự 2: Quản lý HTX ký trước, bên mua ký sau → Đã ký ngay.
	e.sellerSign(c1.Id)
	// OTP: sai 5 lần thì mã hết hiệu lực, nhập đúng cũng không ký được.
	otp = e.otp(link2)
	wrong := "000000"
	if otp == wrong {
		wrong = "111111"
	}
	files := e.store.files()
	for range 5 {
		e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link2+"/sign",
			api.BuyerSignInput{Otp: wrong, SignerName: "X", Signature: signature, Agreed: true}), http.StatusBadRequest, shared.CodeOtpInvalid)
	}
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link2+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "X", Signature: signature, Agreed: true}), http.StatusBadRequest, shared.CodeOtpInvalid)
	if n := e.store.files(); n != files {
		t.Errorf("OTP sai vẫn ghi ảnh lên kho: %d → %d tệp", files, n)
	}
	// OTP hết hạn sau 5 phút.
	*e.clock = e.clock.Add(2 * time.Minute)
	otp = e.otp(link2)
	*e.clock = e.clock.Add(6 * time.Minute)
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link2+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "X", Signature: signature, Agreed: true}), http.StatusBadRequest, shared.CodeOtpInvalid)
	otp = e.otp(link2)
	// Kho tệp lỗi: không ký được, OTP chưa bị dùng, thử lại được.
	e.store.setDown(true)
	e.fail(public(http.MethodPost, "/v1/public/contract-links/"+link2+"/sign",
		api.BuyerSignInput{Otp: otp, SignerName: "X", Signature: signature, Agreed: true}), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
	e.store.setDown(false)
	pub = e.buyerSign(link2, otp)
	if pub.Status != api.ContractStatusSigned {
		t.Errorf("bên mua ký sau: %+v", pub)
	}
	// Log không chứa OTP, mã link, email bên mua.
	logs := e.logs.String()
	for _, secret := range []string{otp, link1, link2, buyerEmail} {
		if strings.Contains(logs, secret) {
			t.Errorf("log chứa dữ liệu nhạy cảm %q", secret)
		}
	}
	if n := e.count(`SELECT count(*) FROM contract_link WHERE otp_hash = $1`, otp); n != 0 {
		t.Error("OTP lưu dạng rõ")
	}

	// Hợp đồng Đã ký: ký lại bị từ chối và không ghi thêm ảnh lên kho.
	files = e.store.files()
	e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/sign", e.mA, htxA, api.SellerSignInput{Signature: signature, Agreed: true}),
		http.StatusConflict, shared.CodeContractStatus)
	if n := e.store.files(); n != files {
		t.Errorf("ký lại hợp đồng đã ký vẫn ghi ảnh: %d → %d tệp", files, n)
	}

	// "Đã giao đủ": chỉ Quản lý HTX (BR-06, G6-07).
	e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/complete", e.sA, htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	var done api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/complete", e.mA, htxA, nil), http.StatusOK, &done)
	if done.Status != api.ContractStatusCompleted {
		t.Errorf("hoàn thành: %+v", done)
	}

	// Hủy: Chờ ký hủy ngay; Đã ký cần bên mua xác nhận qua link + OTP (G6-09).
	c2 := e.createContract(e.mA, "5")
	if n := e.count(`SELECT count(*) FROM notification WHERE htx_id = $1 AND type = 'contract_pending'`, htxA); n != 1 {
		t.Errorf("Quản lý HTX tự tạo không cần thông báo chờ ký: %d", n)
	}
	// G6-24: kho tệp lỗi thì Quản lý HTX ký nhận 503, hợp đồng vẫn Chờ ký.
	e.store.setDown(true)
	e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c2.Id.String()+"/sign", e.mA, htxA, api.SellerSignInput{Signature: signature, Agreed: true}),
		http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
	e.store.setDown(false)
	if sk, _ := e.signatureKeys(htxA, c2.Id); sk != nil {
		t.Errorf("kho lỗi vẫn ghi khóa chữ ký: %v", *sk)
	}
	var cancelled api.Contract
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts/"+c2.Id.String()+"/cancel", e.sA, htxA, api.CancelInput{}))["reason"]; got != "Nhập lý do hủy" {
		t.Errorf("thiếu lý do: %q", got)
	}
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c2.Id.String()+"/cancel", e.sA, htxA, api.CancelInput{Reason: "Bên mua đổi kế hoạch"}), http.StatusOK, &cancelled)
	if cancelled.Status != api.ContractStatusCancelled {
		t.Errorf("hủy Chờ ký: %+v", cancelled)
	}
	c3 := e.createContract(e.sA, "5")
	e.sellerSign(c3.Id)
	e.buyerSign(e.lastLink(), e.otp(e.lastLink()))
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c3.Id.String()+"/cancel", e.sA, htxA, api.CancelInput{Reason: "Mất mùa"}), http.StatusOK, &cancelled)
	if cancelled.Status != api.ContractStatusSigned || !cancelled.CancelRequested {
		t.Errorf("chờ bên mua xác nhận hủy: %+v", cancelled)
	}
	cancelLink := e.lastLink()
	e.ok(public(http.MethodGet, "/v1/public/contract-links/"+cancelLink, nil), http.StatusOK, &pub)
	if pub.Purpose != api.PublicContractPurposeCancel || pub.CancelReason == nil || *pub.CancelReason != "Mất mùa" {
		t.Errorf("trang xác nhận hủy: %+v", pub)
	}
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+cancelLink+"/confirm-cancel", api.BuyerOtpInput{Otp: e.otp(cancelLink)}), http.StatusOK, &pub)
	if pub.Status != api.ContractStatusCancelled {
		t.Errorf("bên mua đồng ý hủy: %+v", pub)
	}
	e.fail(public(http.MethodGet, "/v1/public/contract-links/không-hợp-lệ", nil), http.StatusGone, shared.CodeLinkExpired)

	// Danh sách: tab, đếm; hợp đồng đã hủy không hiện.
	var list api.ContractList
	e.ok(get("/v1/sales/contracts?tab=completed", e.sA, htxA), http.StatusOK, &list)
	if list.Counts.All != 1 || list.Counts.Completed != 1 || len(list.Items) != 1 || list.Items[0].CreatedByName != "Cán bộ A" {
		t.Errorf("danh sách: %+v", list)
	}

	// Cách ly: người của HTX khác không đọc, không ghi được.
	e.fail(get("/v1/sales/contracts/"+c1.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	// Thân request hợp lệ với HTX B (kế hoạch, bên mua của B) để chắc 404 đến từ cách ly, không phải từ kiểm dữ liệu.
	updB := e.contractInput("5", api.ContractProductMain)
	updB.PlanId = e.planB().Plan.Id
	e.fail(write(http.MethodPut, "/v1/sales/contracts/"+c1.Id.String(), e.mB, htxB, updB), http.StatusNotFound, shared.CodeNotFound)
	for _, action := range []string{"sign", "resend", "complete"} {
		body := any(nil)
		if action == "sign" {
			body = api.SellerSignInput{Signature: signature, Agreed: true}
		}
		e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/"+action, e.mB, htxB, body), http.StatusNotFound, shared.CodeNotFound)
	}
	e.fail(write(http.MethodPost, "/v1/sales/contracts/"+c1.Id.String()+"/cancel", e.mB, htxB, api.CancelInput{Reason: "x"}), http.StatusNotFound, shared.CodeNotFound)
	e.ok(get("/v1/sales/contracts", e.mB, htxB), http.StatusOK, &list)
	e.ok(get("/v1/sales/partners", e.mB, htxB), http.StatusOK, &partners)
	if list.Total != 0 || len(partners.Items) != 0 {
		t.Errorf("HTX B thấy dữ liệu HTX A: %d hợp đồng, %d đối tác", list.Total, len(partners.Items))
	}
	e.fail(get("/v1/sales/contracts", e.mA, htxB), http.StatusForbidden, shared.CodeForbidden)
}

// Id đã dùng ở HTX khác: HTX B tạo hợp đồng, phiếu thu gom trùng id của HTX A nhận 409, dữ liệu HTX A giữ nguyên.
func TestCreateWithIDFromOtherHtx(t *testing.T) {
	e := setup(t)
	c := e.createContract(e.sA, "20")
	in := e.contractInput("5", api.ContractProductMain)
	in.Id, in.PlanId = c.Id, e.planB().Plan.Id
	e.fail(write(http.MethodPost, "/v1/sales/contracts", e.mB, htxB, in), http.StatusConflict, shared.CodeConflict)
	var after api.Contract
	e.ok(get("/v1/sales/contracts/"+c.Id.String(), e.sA, htxA), http.StatusOK, &after)
	if after.Qty != c.Qty || after.Code != c.Code || after.Status != c.Status {
		t.Errorf("hợp đồng HTX A bị đổi: trước %+v, sau %+v", c, after)
	}
	if n := e.count(`SELECT count(*) FROM sales_contract WHERE htx_id = $1`, htxB); n != 0 {
		t.Errorf("HTX B có %d hợp đồng", n)
	}
	// Cùng HTX vẫn báo trùng như cũ.
	in = e.contractInput("5", api.ContractProductMain)
	in.Id = c.Id
	e.fail(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, in), http.StatusConflict, shared.CodeConflict)
}

// --- FN-22 ---

func TestQr(t *testing.T) {
	e := setup(t)
	c := e.createContract(e.sA, "20")
	// AC-01: hợp đồng Chờ ký không tạo được QR.
	e.fail(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusConflict, shared.CodeContractNotSigned)
	var list api.QrContractList
	e.ok(get("/v1/qr/contracts", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Signed || list.Items[0].QrCode != nil {
		t.Fatalf("DSLoQR: %+v", list)
	}
	e.sellerSign(c.Id)
	e.buyerSign(e.lastLink(), e.otp(e.lastLink()))
	// Nhật ký đã xác nhận của kế hoạch hiện trên trang công khai.
	var steps api.DiaryStepList
	e.ok(get("/v1/diary/plans/"+e.plan.Plan.Id.String()+"/steps", e.mA, htxA), http.StatusOK, &steps)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.mA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-20"), Items: []api.DiaryWorkInput{
		{StepId: steps.Steps[0].Id, AreaHa: "10", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}},
	}}), http.StatusOK, nil)

	var label api.QrLabel
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
	first := label.Code
	if !qrCodeRe("HTX-TA-HD0001").MatchString(first) || label.Url != "https://web.test/t/"+first || label.ScanCount != 0 || label.RegistrationNo != "DK-A" ||
		label.Lat == nil || label.PlanName != "Lúa OM18" {
		t.Fatalf("tem: %+v", label)
	}
	var contract api.Contract
	e.ok(get("/v1/sales/contracts/"+c.Id.String(), e.sA, htxA), http.StatusOK, &contract)
	if !contract.HasQr {
		t.Error("hợp đồng chưa đánh dấu đã có QR")
	}

	// AC-02: trang công khai không cần đăng nhập, đếm lượt quét, không trả giá, thông tin cán bộ.
	r := e.ok(public(http.MethodGet, "/v1/public/trace/"+first, nil), http.StatusOK, nil)
	var trace api.PublicTrace
	if err := json.Unmarshal(r.body, &trace); err != nil {
		t.Fatal(err)
	}
	if trace.ProductName != "Lúa OM18" || len(trace.Steps) != 1 || trace.Steps[0].Name != "Sạ giống" || trace.BuyerName != "Công ty Thử Gạo" {
		t.Errorf("trang truy xuất: %+v", trace)
	}
	for _, leak := range []string{"7200", "price", "amount", "0911000001", "079000000001", "Nguyễn Văn Thử", buyerEmail} {
		if bytes.Contains(r.body, []byte(leak)) {
			t.Errorf("trang công khai lộ %q", leak)
		}
	}
	e.ok(get("/v1/qr/contracts/"+c.Id.String(), e.sA, htxA), http.StatusOK, &label)
	if label.ScanCount != 1 {
		t.Errorf("lượt quét: %d", label.ScanCount)
	}
	// BR-01: tạo lại → mã mới, mã cũ hết hiệu lực ngay.
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
	if !qrCodeRe("HTX-TA-HD0001").MatchString(label.Code) || label.Code == first {
		t.Errorf("mã tạo lại: %s (cũ %s)", label.Code, first)
	}
	e.fail(public(http.MethodGet, "/v1/public/trace/"+first, nil), http.StatusGone, shared.CodeQrExpired)
	e.ok(public(http.MethodGet, "/v1/public/trace/"+label.Code, nil), http.StatusOK, nil)
	e.fail(public(http.MethodGet, "/v1/public/trace/KHONG-CO", nil), http.StatusNotFound, shared.CodeNotFound)
	// Mã không suy ra được từ số hợp đồng: bỏ phần ngẫu nhiên thì không tra được.
	e.fail(public(http.MethodGet, "/v1/public/trace/HTX-TA-HD0001", nil), http.StatusNotFound, shared.CodeNotFound)

	// Cách ly.
	e.fail(get("/v1/qr/contracts/"+c.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	e.ok(get("/v1/qr/contracts", e.mB, htxB), http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Errorf("HTX B thấy hợp đồng của HTX A: %+v", list.Items)
	}
}

func TestInitials(t *testing.T) {
	for name, want := range map[string]string{
		"HTX Thử An": "TA", "Hợp tác xã Châu Thành": "CT", "HTX Nông nghiệp Đông Phú": "NNDP", "Ấp Ủy": "AU",
	} {
		if got := qr.Initials(name); got != want {
			t.Errorf("%s: %s, muốn %s", name, got, want)
		}
	}
}

// --- FN-23 ---

func (e *env) createTicket(rolls int) api.CollectionTicket {
	e.t.Helper()
	var tk api.CollectionTicket
	e.ok(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, api.CollectionInput{Id: uuid.Must(uuid.NewV7()), PlanId: e.plan.Plan.Id,
		StaffId: e.worker.Id, ExpectedRolls: rolls, AppointmentOn: d("2026-12-10"), Vehicle: api.CollectionVehicleHtx}), http.StatusCreated, &tk)
	return tk
}

func (e *env) step(id uuid.UUID, no int, in api.StepConfirmInput) req {
	return write(http.MethodPost, fmt.Sprintf("/v1/sales/collections/%s/steps/%d", id, no), e.sA, htxA, in)
}

func (e *env) gathered(id uuid.UUID) {
	e.t.Helper()
	for _, no := range []int{1, 3, 4} {
		e.ok(e.step(id, no, api.StepConfirmInput{DoneOn: d("2026-12-08"), Lat: ptr("10.5"), Lng: ptr("105.3")}), http.StatusOK, nil)
	}
}

func (e *env) sample(batch uuid.UUID, roll int, kg string, tight bool) api.WeighBatch {
	e.t.Helper()
	var b api.WeighBatch
	id := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.String()+"/samples", e.sA, htxA, api.WeighSampleInput{Id: id, RollNo: roll,
		WeightKg: kg, Tight: tight, Photo: &api.PhotoInput{Id: id}}), http.StatusCreated, &b)
	return b
}

func TestCollection(t *testing.T) {
	e := setup(t)
	// Điều kiện tiên quyết: kế hoạch lúa đã gặt.
	var opts api.CollectionOptions
	e.ok(get("/v1/sales/collection-options", e.sA, htxA), http.StatusOK, &opts)
	if !opts.StrawReady || len(opts.Members) != 0 {
		t.Fatalf("chưa gặt: %+v", opts)
	}
	e.harvest("55")
	e.ok(get("/v1/sales/collection-options", e.sA, htxA), http.StatusOK, &opts)
	// Mỗi thành viên của kế hoạch một dòng; BR-03 tính theo diện tích của thành viên:
	// 7,5 ha × 6 tấn/ha × 1000 ÷ 20 kg = 2250 cuộn, 45 tấn; 2,5 ha → 750 cuộn, 15 tấn.
	if len(opts.Members) != 2 {
		t.Fatalf("thành viên có rơm: %+v", opts.Members)
	}
	byStaff := map[uuid.UUID]api.CollectionMemberOption{}
	for _, m := range opts.Members {
		if m.PlanId != e.plan.Plan.Id || m.PlanName != "Lúa OM18" || m.SeasonKind != api.SeasonKindWinterSpring || m.SeasonYear != 2026 ||
			m.HarvestedOn == nil {
			t.Errorf("dòng thành viên: %+v", m)
		}
		byStaff[m.StaffId] = m
	}
	w, p := byStaff[e.worker.Id], byStaff[e.partner.Id]
	if w.StaffName != "Nguyễn Văn Thử" || w.AreaHa != "7.5" || w.ForecastRolls == nil || *w.ForecastRolls != 2250 || *w.ForecastTon != "45" {
		t.Errorf("dự báo thành viên Thử: %+v", w)
	}
	if p.StaffName != "Trần Thị Mẫu" || p.AreaHa != "2.5" || p.ForecastRolls == nil || *p.ForecastRolls != 750 || *p.ForecastTon != "15" {
		t.Errorf("dự báo thành viên Mẫu: %+v", p)
	}
	// Ngoại lệ: thiếu ngày hẹn, vượt dự báo của thành viên.
	errs := e.invalid(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, api.CollectionInput{Id: uuid.Must(uuid.NewV7()),
		PlanId: e.plan.Plan.Id, StaffId: e.worker.Id, ExpectedRolls: 2251, Vehicle: api.CollectionVehicleRented}))
	if errs["appointmentOn"] != "Chọn ngày hẹn thu" || errs["expectedRolls"] != "Vượt dự báo của thành viên (khoảng 2.250 cuộn với 7,5 ha). Kiểm tra lại." {
		t.Errorf("ngoại lệ tạo phiếu: %v", errs)
	}
	// Thành viên không tham gia kế hoạch, thành viên không có, hoặc kế hoạch khác: không chọn được.
	for _, c := range []struct {
		plan, staff uuid.UUID
	}{
		{e.plan.Plan.Id, e.outsider.Id},
		{e.plan.Plan.Id, uuid.Must(uuid.NewV7())},
		{uuid.Must(uuid.NewV7()), e.worker.Id},
	} {
		errs := e.invalid(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, api.CollectionInput{Id: uuid.Must(uuid.NewV7()),
			PlanId: c.plan, StaffId: c.staff, ExpectedRolls: 10, AppointmentOn: d("2026-12-10"), Vehicle: api.CollectionVehicleHtx}))
		if errs["staffId"] != "Chọn thành viên có rơm của kế hoạch" {
			t.Errorf("thành viên %s ngoài kế hoạch %s: %v", c.staff, c.plan, errs)
		}
	}
	// HTX B không thấy thành viên có rơm của HTX A, không tạo phiếu bằng thành viên HTX A.
	var optsB api.CollectionOptions
	e.ok(get("/v1/sales/collection-options", e.mB, htxB), http.StatusOK, &optsB)
	if len(optsB.Members) != 0 {
		t.Errorf("HTX B thấy thành viên HTX A: %+v", optsB.Members)
	}
	errs = e.invalid(write(http.MethodPost, "/v1/sales/collections", e.mB, htxB, api.CollectionInput{Id: uuid.Must(uuid.NewV7()),
		PlanId: e.plan.Plan.Id, StaffId: e.worker.Id, ExpectedRolls: 10, AppointmentOn: d("2026-12-10"), Vehicle: api.CollectionVehicleHtx}))
	if errs["staffId"] != "Chọn thành viên có rơm của kế hoạch" {
		t.Errorf("HTX B dùng thành viên HTX A: %v", errs)
	}
	tk := e.createTicket(600)
	if tk.Code != "CT-TG-2026-0001" || tk.Status != api.CollectionStatusWaitingWeigh || len(tk.Steps) != 6 || tk.DoneCount != 0 {
		t.Fatalf("phiếu: %+v", tk)
	}
	if n := e.count(`SELECT count(*) FROM collection_ticket WHERE id = $1 AND htx_id = $2 AND staff_id = $3 AND staff_name = 'Nguyễn Văn Thử'`,
		tk.Id, htxA, e.worker.Id); n != 1 {
		t.Errorf("phiếu lưu thành viên: %d", n)
	}

	// AC-01: bước Nhập kho khóa tới khi lô được duyệt Đạt; bước Cân mẫu không tự xác nhận.
	e.fail(e.step(tk.Id, 6, api.StepConfirmInput{DoneOn: d("2026-12-08"), ReceivedRolls: ptr(600)}), http.StatusConflict, shared.CodeStepLocked)
	e.invalid(e.step(tk.Id, 5, api.StepConfirmInput{DoneOn: d("2026-12-08")}))
	e.gathered(tk.Id)
	e.ok(get("/v1/sales/collections/"+tk.Id.String(), e.sA, htxA), http.StatusOK, &tk)
	if tk.DoneCount != 3 || !tk.Steps[0].Done || tk.Steps[0].Lat == nil || *tk.Steps[0].DoneByName != "Cán bộ A" {
		t.Errorf("tiến độ (BR-06): %+v", tk)
	}

	var cands api.CollectionList
	e.ok(get("/v1/sales/weigh-candidates", e.sA, htxA), http.StatusOK, &cands)
	if len(cands.Items) != 1 {
		t.Fatalf("phiếu chờ cân: %+v", cands.Items)
	}
	var batch api.WeighBatch
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches", e.sA, htxA, api.WeighBatchInput{Id: uuid.Must(uuid.NewV7()), CollectionPoint: "Bến Ấp 3",
		TicketIds: []uuid.UUID{tk.Id}}), http.StatusCreated, &batch)
	if batch.Code != "CT-PCK-2026-0001" || batch.TotalRolls != 600 || batch.MinSamples != 3 || len(batch.SuggestedRolls) != 3 ||
		batch.MinKg != "15" || batch.MaxKg != "25" || batch.Status != api.WeighBatchStatusDraft {
		t.Fatalf("phiếu cân: %+v", batch)
	}
	seen := map[int]bool{}
	for _, r := range batch.SuggestedRolls {
		if r < 1 || r > 600 || seen[r] {
			t.Errorf("gợi ý cuộn: %v", batch.SuggestedRolls)
		}
		seen[r] = true
	}
	// Cuộn chưa có ảnh: chặn lưu.
	if got := e.invalid(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/samples", e.sA, htxA,
		api.WeighSampleInput{Id: uuid.Must(uuid.NewV7()), RollNo: 1, WeightKg: "20", Tight: true}))["photo"]; got != "Chụp ảnh cuộn trước khi lưu" {
		t.Errorf("thiếu ảnh: %q", got)
	}
	// AC-02: 14,6 kg bó chặt là Không chuẩn với 15–25 kg.
	batch = e.sample(batch.Id, 12, "14.6", true)
	if batch.Samples[0].Passed {
		t.Error("cuộn 14,6 kg được tính Đạt chuẩn")
	}
	// Thiếu số cuộn kiểm tối thiểu: chưa duyệt được (lô còn Nháp).
	if got := e.invalid(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultPassed, Note: ptr("ok")}))["result"]; got != "Chưa đủ số cuộn kiểm tối thiểu (1/3 cuộn)" {
		t.Errorf("duyệt lô thiếu cuộn kiểm: %q", got)
	}
	e.sample(batch.Id, 30, "19.8", true)
	batch = e.sample(batch.Id, 45, "21", true)
	if batch.Status != api.WeighBatchStatusWaitingReview || batch.PassedCount != 2 || batch.AvgKg == nil || *batch.AvgKg != "18.467" {
		t.Fatalf("đủ cuộn kiểm: %+v", batch)
	}
	if n := e.count(`SELECT count(*) FROM notification WHERE htx_id = $1 AND user_id = $2 AND type = 'weigh_review'`, htxA, managerA); n != 1 {
		t.Errorf("thông báo lô chờ duyệt: %d", n)
	}
	// Ảnh cuộn mẫu lên kho.
	var up api.WeighPhotoUpload
	e.ok(write(http.MethodPost, "/v1/sales/sample-photos/"+batch.Samples[0].Id.String()+"/upload-url", e.sA, htxA, nil), http.StatusOK, &up)
	if !strings.Contains(up.UploadUrl, "/weigh/"+batch.Id.String()+"/sample-") {
		t.Errorf("link tải ảnh: %s", up.UploadUrl)
	}
	// Chỉ Quản lý HTX duyệt; AC-03: có cuộn không chuẩn mà thiếu ý kiến thì chặn.
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/review", e.sA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultPassed}), http.StatusForbidden, shared.CodeForbidden)
	if got := e.invalid(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultPassed}))["note"]; got != "Nhập ý kiến, lý do khi có cuộn không chuẩn" {
		t.Errorf("thiếu ý kiến: %q", got)
	}
	// Trả lại để sửa: lô về Nháp, phiếu về Chờ cân (BR-04); cân lại cuộn 12 thì lô lại Chờ duyệt.
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultReturned, Note: ptr("Cân lại cuộn 12")}), http.StatusOK, &batch)
	e.ok(get("/v1/sales/collections/"+tk.Id.String(), e.sA, htxA), http.StatusOK, &tk)
	if batch.Status != api.WeighBatchStatusDraft || tk.Status != api.CollectionStatusWaitingWeigh {
		t.Errorf("trả lại: lô %s, phiếu %s", batch.Status, tk.Status)
	}
	batch = e.sample(batch.Id, 12, "15.2", true)
	if batch.Status != api.WeighBatchStatusWaitingReview || len(batch.Samples) != 3 || batch.PassedCount != 3 {
		t.Fatalf("cân lại: %+v", batch)
	}
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultPassed}), http.StatusOK, &batch)
	e.ok(get("/v1/sales/collections/"+tk.Id.String(), e.sA, htxA), http.StatusOK, &tk)
	if batch.Status != api.WeighBatchStatusPassed || !tk.Steps[4].Done || tk.Status != api.CollectionStatusWaitingReview {
		t.Fatalf("lô Đạt: lô %s, phiếu %+v", batch.Status, tk)
	}
	// Lô Đạt mở bước Nhập kho; nhập kho xong → Đã xong.
	if got := e.invalid(e.step(tk.Id, 6, api.StepConfirmInput{DoneOn: d("2026-12-08")}))["receivedRolls"]; got != "Nhập số cuộn nhập kho" {
		t.Errorf("thiếu số cuộn: %q", got)
	}
	e.ok(e.step(tk.Id, 6, api.StepConfirmInput{DoneOn: d("2026-12-08"), ReceivedRolls: ptr(590)}), http.StatusOK, &tk)
	if tk.Status != api.CollectionStatusDone || tk.DoneCount != 5 || *tk.ReceivedRolls != 590 {
		t.Errorf("nhập kho: %+v", tk)
	}

	// Lô Không đạt: phiếu Kết thúc – không nhập kho.
	tk2 := e.createTicket(100)
	e.gathered(tk2.Id)
	var b2 api.WeighBatch
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches", e.sA, htxA, api.WeighBatchInput{Id: uuid.Must(uuid.NewV7()), CollectionPoint: "Bến Ấp 3",
		TicketIds: []uuid.UUID{tk2.Id}}), http.StatusCreated, &b2)
	for i, kg := range []string{"12", "13", "30"} {
		e.sample(b2.Id, i+1, kg, false)
	}
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+b2.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultFailed, Note: ptr("Rơm ướt, bó lỏng")}), http.StatusOK, &b2)
	e.ok(get("/v1/sales/collections/"+tk2.Id.String(), e.sA, htxA), http.StatusOK, &tk2)
	if b2.Status != api.WeighBatchStatusFailed || tk2.Status != api.CollectionStatusEnded {
		t.Errorf("lô Không đạt: lô %s, phiếu %s", b2.Status, tk2.Status)
	}
	var list api.CollectionList
	e.ok(get("/v1/sales/collections?tab=done", e.sA, htxA), http.StatusOK, &list)
	if list.Counts.All != 2 || list.Counts.Done != 2 || len(list.Items) != 2 || list.Season == nil {
		t.Errorf("DSThuGom: %+v", list)
	}

	// Cách ly.
	e.fail(get("/v1/sales/collections/"+tk.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/sales/weigh-batches/"+batch.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, fmt.Sprintf("/v1/sales/collections/%s/steps/1", tk2.Id), e.mB, htxB, api.StepConfirmInput{DoneOn: d("2026-12-08")}),
		http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+b2.Id.String()+"/review", e.mB, htxB,
		api.WeighReviewInput{Result: api.WeighReviewInputResultReturned}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+b2.Id.String()+"/samples", e.mB, htxB, api.WeighSampleInput{Id: uuid.Must(uuid.NewV7()),
		RollNo: 1, WeightKg: "20", Tight: true, Photo: &api.PhotoInput{Id: uuid.Must(uuid.NewV7())}}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/sales/sample-photos/"+batch.Samples[0].Id.String()+"/upload-url", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	e.ok(get("/v1/sales/collections", e.mB, htxB), http.StatusOK, &list)
	e.ok(get("/v1/sales/weigh-candidates", e.mB, htxB), http.StatusOK, &cands)
	if list.Counts.All != 0 || len(cands.Items) != 0 {
		t.Errorf("HTX B thấy phiếu của HTX A")
	}
}

func TestSamplePassed(t *testing.T) {
	for _, c := range []struct {
		kg    string
		tight bool
		want  bool
	}{{"14.6", true, false}, {"15", true, true}, {"25", true, true}, {"25.1", true, false}, {"20", false, false}} {
		if got := sales.SamplePassed(c.kg, "15", "25", c.tight); got != c.want {
			t.Errorf("%s kg bó chặt %v: %v", c.kg, c.tight, got)
		}
	}
}

// --- FN-24 ---

func TestPrices(t *testing.T) {
	e := setup(t)
	var husk api.Byproduct
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/byproducts", token: e.admin,
		body: api.ByproductInput{Name: "Vỏ dừa", SourceGroup: "Dừa", Unit: "kg"}}, http.StatusCreated, &husk)
	price := func(p, on string) {
		e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/byproduct-prices", token: e.admin, body: api.ByproductPriceInput{
			ByproductId: e.straw.Id, ProvinceCode: "92", DeliveryPoint: api.DeliveryPointField, Price: p, EffectiveOn: d(on),
			MarketMin: ptr("18000"), MarketMax: ptr("26000"),
		}}, http.StatusCreated, nil)
	}
	price("20000", "2026-12-08")
	price("22000", "2026-12-09")
	var board api.PriceBoard
	e.ok(get("/v1/sales/prices", e.sA, htxA), http.StatusOK, &board)
	if board.ProvinceCode == nil || *board.ProvinceCode != "92" || len(board.Items) != 2 {
		t.Fatalf("bảng giá: %+v", board)
	}
	straw := board.Items[0]
	if straw.Name != "Rơm cuộn" {
		straw = board.Items[1]
	}
	if straw.Current == nil || straw.Current.Price != "20000" || straw.Upcoming == nil || straw.Upcoming.Price != "22000" || straw.Trend != nil {
		t.Errorf("hôm nay: %+v", straw)
	}
	// AC-01: tới ngày áp dụng thì tự chuyển Đang áp dụng, biến động tăng.
	*e.clock = e.clock.Add(24 * time.Hour)
	board = api.PriceBoard{}
	e.ok(get("/v1/sales/prices", e.sA, htxA), http.StatusOK, &board)
	for _, it := range board.Items {
		switch it.Name {
		case "Rơm cuộn":
			if it.Current == nil || it.Current.Price != "22000" || it.Upcoming != nil || it.Trend == nil || *it.Trend != api.PriceTrendUp || len(it.History) != 2 {
				t.Errorf("ngày mai: %+v", it)
			}
		case "Vỏ dừa":
			if it.Current != nil {
				t.Errorf("chưa có giá: %+v", it)
			}
		}
	}
	// HTX B chưa có tỉnh: không có giá.
	board = api.PriceBoard{}
	e.ok(get("/v1/sales/prices", e.mB, htxB), http.StatusOK, &board)
	for _, it := range board.Items {
		if it.Current != nil {
			t.Errorf("HTX B có giá: %+v", it)
		}
	}
}

// G7-12: giá hợp đồng đã ký gần nhất theo sản phẩm cho liên kết HTX; hợp đồng Chờ ký không tính; HTX khác không thấy.
func TestRecentSalePrices(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	c := e.createContract(e.sA, "20")
	if got, err := e.svc.RecentPrices(ctx, htxA); err != nil || len(got) != 0 {
		t.Fatalf("hợp đồng Chờ ký có giá: %+v %v", got, err)
	}
	e.sellerSign(c.Id)
	e.buyerSign(e.lastLink(), e.otp(e.lastLink()))
	e.createContract(e.sA, "5")
	got, err := e.svc.RecentPrices(ctx, htxA)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Price != 7200 || got[0].Unit != c.Unit || got[0].Product != c.ProductName {
		t.Fatalf("giá bán gần nhất: %+v", got)
	}
	if got, err = e.svc.RecentPrices(ctx, htxB); err != nil || len(got) != 0 {
		t.Fatalf("HTX B thấy giá HTX A: %+v %v", got, err)
	}
}

// G8-15: "Ghi đã thu" của hợp đồng: chỉ hợp đồng Đã ký / Hoàn thành, không thu quá giá trị, gửi trùng không ghi trùng,
// HTX khác không ghi được, Cán bộ HTX chỉ xem không ghi được.
func TestContractPayment(t *testing.T) {
	e := setup(t)
	c := e.createContract(e.mA, "10")
	path := "/v1/sales/contracts/" + c.Id.String() + "/payments"
	pay := func(amount string) api.PaymentInput {
		return api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: amount, PaidOn: d("2026-12-05")}
	}
	if c.Paid != "0" || len(c.Payments) != 0 {
		t.Fatalf("hợp đồng mới phải chưa thu: %+v", c)
	}
	// Chờ ký chưa ghi thu được.
	e.fail(write(http.MethodPost, path, e.mA, htxA, pay("1000")), http.StatusConflict, shared.CodeContractStatus)
	if _, err := e.pool.Exec(context.Background(), `
UPDATE sales_contract SET status = 'signed', seller_signed_at = now(), buyer_signed_at = now(), effective_on = '2026-12-01'
WHERE id = $1`, c.Id); err != nil {
		t.Fatal(err)
	}
	total := atoi(t, c.Amount)
	errs := e.invalid(write(http.MethodPost, path, e.mA, htxA, pay(strconv.FormatInt(total+1, 10))))
	if errs["amount"] != "Số tiền lớn hơn số khách còn nợ" {
		t.Fatalf("thu quá giá trị: %v", errs)
	}
	if errs := e.invalid(write(http.MethodPost, path, e.mA, htxA, pay("0"))); errs["amount"] == "" {
		t.Fatalf("số tiền 0 phải lỗi: %v", errs)
	}
	future := pay("1000")
	future.PaidOn = d("2026-12-09")
	if errs := e.invalid(write(http.MethodPost, path, e.mA, htxA, future)); errs["paidOn"] == "" {
		t.Fatalf("ngày thu sau hôm nay phải lỗi: %v", errs)
	}
	// Quyền: HTX khác không thấy hợp đồng; Cán bộ HTX có quyền Nhập ghi được (G8-15).
	e.fail(write(http.MethodPost, path, e.mB, htxB, pay("1000")), http.StatusNotFound, shared.CodeNotFound)
	first := pay("1000000")
	q := write(http.MethodPost, path, e.sA, htxA, first)
	var got api.Contract
	e.ok(q, http.StatusCreated, &got)
	e.ok(q, http.StatusCreated, nil) // gửi lại cùng Idempotency-Key: không ghi trùng
	if got.Paid != "1000000" || len(got.Payments) != 1 || got.Payments[0].Amount != "1000000" {
		t.Fatalf("đã thu: %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM contract_payment WHERE contract_id = $1`, c.Id); n != 1 {
		t.Fatalf("số khoản thu %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'contract.payment' AND entity_id = $1`, c.Id); n != 1 {
		t.Fatalf("audit_log %d", n)
	}
	// Trùng id khoản thu với key khác: xung đột.
	e.fail(write(http.MethodPost, path, e.mA, htxA, first), http.StatusConflict, shared.CodeConflict)
	rest := strconv.FormatInt(total-1000000, 10)
	e.ok(write(http.MethodPost, path, e.mA, htxA, pay(rest)), http.StatusCreated, &got)
	if got.Paid != c.Amount {
		t.Fatalf("thu đủ: %+v", got)
	}
	e.invalid(write(http.MethodPost, path, e.mA, htxA, pay("1")))
}

func atoi(t *testing.T, s string) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Hợp đồng đã ghi thu tiền không sửa được (sửa sẽ về Chờ ký, xóa chữ ký); đang chờ duyệt hủy thì không ghi thu thêm.
func TestContractPaidLocked(t *testing.T) {
	e := setup(t)
	c := e.createContract(e.mA, "10")
	if _, err := e.pool.Exec(context.Background(), `
UPDATE sales_contract SET status = 'signed', seller_signed_at = now(), buyer_signed_at = now(), effective_on = '2026-12-01'
WHERE id = $1`, c.Id); err != nil {
		t.Fatal(err)
	}
	path := "/v1/sales/contracts/" + c.Id.String()
	pay := func() api.PaymentInput {
		return api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "1000", PaidOn: d("2026-12-05")}
	}
	e.ok(write(http.MethodPost, path+"/payments", e.mA, htxA, pay()), http.StatusCreated, nil)

	if f := e.fail(write(http.MethodPut, path, e.mA, htxA, e.contractInput("12", api.ContractProductMain)), http.StatusBadRequest, shared.CodeValidationFailed); f["payment"] == "" {
		t.Fatalf("thiếu lỗi ô payment: %v", f)
	}
	var got api.Contract
	e.ok(get(path, e.mA, htxA), http.StatusOK, &got)
	if got.Status != api.ContractStatusSigned || got.Qty != "10" || got.SellerSignedAt == nil || got.BuyerSignedAt == nil || got.Paid != "1000" {
		t.Fatalf("hợp đồng đã thu bị sửa: %+v", got)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'contract.update' AND entity_id = $1`, c.Id); n != 0 {
		t.Fatalf("audit_log sửa %d", n)
	}

	// Đang chờ duyệt hủy: không ghi thu thêm.
	if _, err := e.pool.Exec(context.Background(), `UPDATE sales_contract SET cancel_requested_at = now(), cancel_reason = 'thử' WHERE id = $1`,
		c.Id); err != nil {
		t.Fatal(err)
	}
	if f := e.fail(write(http.MethodPost, path+"/payments", e.mA, htxA, pay()), http.StatusBadRequest, shared.CodeValidationFailed); f["amount"] == "" {
		t.Fatalf("thiếu lỗi ô amount: %v", f)
	}
	if n := e.count(`SELECT count(*) FROM contract_payment WHERE contract_id = $1`, c.Id); n != 1 {
		t.Fatalf("số khoản thu %d", n)
	}
}

// qrCodeRe: mã QR = phần đọc được + "-" + 13 ký tự ngẫu nhiên Crockford base32 (≥ 64 bit).
func qrCodeRe(prefix string) *regexp.Regexp {
	return regexp.MustCompile(`^` + regexp.QuoteMeta(prefix) + `-[0-9A-HJKMNP-TV-Z]{13}$`)
}

// Mã QR của hai hợp đồng số liền nhau không đoán được từ nhau (trang /t/ công khai không bị dò lần lượt).
func TestQrCodeUnpredictable(t *testing.T) {
	e := setup(t)
	codes := []string{}
	for i, want := range []string{"HTX-TA-HD0001", "HTX-TA-HD0002"} {
		c := e.createContract(e.sA, "10")
		e.sellerSign(c.Id)
		e.buyerSign(e.lastLink(), e.otp(e.lastLink()))
		var label api.QrLabel
		e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
		if !qrCodeRe(want).MatchString(label.Code) {
			t.Fatalf("mã %d: %q", i, label.Code)
		}
		codes = append(codes, label.Code)
	}
	if codes[0][len("HTX-TA-HD0001-"):] == codes[1][len("HTX-TA-HD0002-"):] {
		t.Fatalf("phần ngẫu nhiên trùng nhau: %v", codes)
	}
}
