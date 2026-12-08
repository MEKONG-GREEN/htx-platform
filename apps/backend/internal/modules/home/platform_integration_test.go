//go:build integration

// Test e2e phần Nền tảng trên app (BRD v1.8 G3): hồ sơ HTX, điều khoản, thửa (FN-12), vai trò lần trước (FN-11),
// trang chủ (FN-28), thông báo, thời tiết (FN-29) và loại đất do Admin quản lý (Q-07). Route dựng như cmd/api.
package home_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	authmodule "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/home"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/weather"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA      = uuid.MustParse("0193c000-0000-7000-8000-00000000000a")
	htxB      = uuid.MustParse("0193c000-0000-7000-8000-00000000000b")
	adminID   = uuid.MustParse("0193c000-0000-7000-8000-000000000301")
	managerA  = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA    = uuid.MustParse("0193c000-0000-7000-8000-000000000102")
	managerB  = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
	landLua   = uuid.MustParse("01938a00-0000-7000-8000-000000000001")
	landHoaMa = uuid.MustParse("01938a00-0000-7000-8000-000000000003")
)

// now: 10:00 ngày 08/12/2026 giờ Việt Nam.
var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type env struct {
	t                 *testing.T
	pool              *pgxpool.Pool
	router            http.Handler
	routerNoWeather   http.Handler
	admin, mA, sA, mB string
	notify            notification.Service
	clock             *time.Time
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
	exec(`INSERT INTO adm_unit (code, name, level, parent_code, effective_from, updated_at) VALUES
	  ('92', 'Tỉnh Thử', 'province', NULL, '2025-07-01', now()), ('92001', 'Xã Thử', 'commune', '92', '2025-07-01', now())`)
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, m <> 'report', now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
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
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'sales', 'edit'), ($1, 'inventory', 'view')`, staffMembership)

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
	mailer, err := mail.NewSMTP(config.Mail{})
	if err != nil {
		t.Fatal(err)
	}
	authHandler, err := authmodule.New(authmodule.Deps{Pool: pool, Tokens: tokens, Mailer: mailer, Logger: logger, Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	notifications := notification.New(pool, nowFn)
	build := func(provider weather.Provider) http.Handler {
		r := httpserver.NewRouter(httpserver.Options{Logger: logger})
		guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
		requireUser, requireAdmin := auth.RequireUser(tokens), guard.RequirePlatformAdmin()
		authHandler.RegisterMe(r, idem)
		cat := catalog.New(pool, nowFn)
		cat.Register(r, requireUser, requireAdmin)
		h := htx.New(pool, nowFn, cat.Service())
		view, edit := guard.RequireMember(shared.LevelView), guard.RequireMember(shared.LevelEdit)
		h.RegisterProfile(r, requireUser, htx.HtxGuards{View: view, Edit: edit, AcceptTerms: guard.RequireManagerBeforeTerms(), Idempotency: idem})
		notifications.Register(r, requireUser, view, idem)
		home.New(authHandler.Service(), h.Service(), notifications.Service()).Register(r, requireUser, view)
		weather.New(pool, h.Service(), provider, logger, nowFn).Register(r, requireUser, view)
		return r
	}
	return &env{
		t: t, pool: pool, router: build(weather.MockProvider{}), routerNoWeather: build(nil),
		admin: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false),
		notify: notifications.Service(), clock: &clock,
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

func (e *env) send(h http.Handler, q req) resp {
	e.t.Helper()
	var rd io.Reader
	if q.body != nil {
		buf, err := json.Marshal(q.body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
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
	h.ServeHTTP(w, r)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

// newKey trả Idempotency-Key mới (route ghi từ mobile).
func newKey() string { return uuid.Must(uuid.NewV7()).String() }

func (e *env) ok(q req, status int, out any) {
	e.t.Helper()
	r := e.send(e.router, q)
	if r.code != status {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", q.method, q.path, r.code, status, r.body)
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

func (e *env) failOn(h http.Handler, q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	r := e.send(h, q)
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

func (e *env) fail(q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	return e.failOn(e.router, q, status, code)
}

func ptr[T any](v T) *T { return &v }

// accept: Quản lý HTX đồng ý điều khoản hiện hành.
func (e *env) accept(token string, h uuid.UUID) {
	e.t.Helper()
	var terms api.Terms
	e.ok(req{method: http.MethodGet, path: "/v1/htx/terms", token: token, htx: &h}, http.StatusOK, &terms)
	e.ok(req{method: http.MethodPost, path: "/v1/htx/terms", token: token, htx: &h, key: newKey(),
		body: api.AcceptTermsInput{Version: terms.Version}}, http.StatusOK, nil)
}

func profileInput(areas ...api.LandAreaInput) api.HtxProfileInput {
	return api.HtxProfileInput{
		RegistrationNo: "DK-A", ProvinceCode: "92", CommuneCode: "92001", Hamlet: ptr("Ấp Tân Thạnh"),
		Representative: "Người Đại Diện", RepresentativePhone: "0912345678", HouseholdCount: ptr(42),
		HqLat: ptr("10.035"), HqLng: ptr("105.78"), LandAreas: areas,
	}
}

func (e *env) saveProfile(in api.HtxProfileInput) api.HtxProfile {
	e.t.Helper()
	var out api.HtxProfile
	e.ok(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.mA, htx: &htxA, key: newKey(), body: in}, http.StatusOK, &out)
	return out
}

// FN-12 ngoại lệ, BR-05: chưa đồng ý điều khoản thì chưa nhập liệu được; lưu phiên bản và thời điểm đồng ý.
func TestFN12Terms(t *testing.T) {
	e := setup(t)
	in := profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "10"})
	e.fail(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.mA, htx: &htxA, key: newKey(), body: in},
		http.StatusForbidden, shared.CodeTermsNotAccepted)

	var terms api.Terms
	e.ok(req{method: http.MethodGet, path: "/v1/htx/terms", token: e.sA, htx: &htxA}, http.StatusOK, &terms)
	if terms.AcceptedAt != nil || terms.Version == "" || terms.Content == "" {
		t.Fatalf("điều khoản ban đầu: %+v", terms)
	}
	// Cán bộ HTX không đồng ý thay HTX; sai phiên bản thì CONFLICT.
	e.fail(req{method: http.MethodPost, path: "/v1/htx/terms", token: e.sA, htx: &htxA, key: newKey(),
		body: api.AcceptTermsInput{Version: terms.Version}}, http.StatusForbidden, shared.CodeForbidden)
	e.fail(req{method: http.MethodPost, path: "/v1/htx/terms", token: e.mA, htx: &htxA, key: newKey(),
		body: api.AcceptTermsInput{Version: "khac"}}, http.StatusConflict, shared.CodeConflict)
	var got api.Terms
	e.ok(req{method: http.MethodPost, path: "/v1/htx/terms", token: e.mA, htx: &htxA, key: newKey(),
		body: api.AcceptTermsInput{Version: terms.Version}}, http.StatusOK, &got)
	if got.AcceptedAt == nil || !got.AcceptedAt.Equal(now) || got.AcceptedVersion == nil || *got.AcceptedVersion != terms.Version {
		t.Fatalf("sau khi đồng ý: %+v", got)
	}
	e.saveProfile(in)
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE htx_id = $1 AND action = 'htx.terms_accept'`, htxA).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit đồng ý điều khoản: %d, %v", n, err)
	}
}

// FN-12 AC-01: tổng diện tích tự cập nhật khi sửa diện tích từng loại; BR-03: mỗi lần đổi là một phiên bản.
func TestFN12AC01(t *testing.T) {
	e := setup(t)
	e.accept(e.mA, htxA)
	p := e.saveProfile(profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "10.5"}, api.LandAreaInput{LandTypeId: landHoaMa, AreaHa: "2.25"}))
	if p.TotalAreaHa != "12.75" || p.DeclaredAt == nil || p.HouseholdCount == nil || *p.HouseholdCount != 42 {
		t.Fatalf("lần đầu: tổng %s, khai báo %v", p.TotalAreaHa, p.DeclaredAt)
	}
	p = e.saveProfile(profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "11"}, api.LandAreaInput{LandTypeId: landHoaMa, AreaHa: "2.25"}))
	if p.TotalAreaHa != "13.25" {
		t.Fatalf("sau khi sửa: tổng %s", p.TotalAreaHa)
	}
	// Lưu lại không đổi diện tích thì không thêm phiên bản.
	e.saveProfile(profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "11.000"}, api.LandAreaInput{LandTypeId: landHoaMa, AreaHa: "2.25"}))
	var h api.LandAreaHistory
	e.ok(req{method: http.MethodGet, path: "/v1/htx/land-areas/history", token: e.sA, htx: &htxA}, http.StatusOK, &h)
	if len(h.Items) != 2 || h.Items[0].TotalHa != "13.25" || h.Items[1].TotalHa != "12.75" || h.Items[0].CreatedByName != "Quản lý A" {
		t.Fatalf("lịch sử diện tích: %+v", h.Items)
	}
}

// FN-12 ngoại lệ: báo từng chỗ cần sửa; trùng ĐKKD với HTX khác thì chặn.
func TestFN12Validation(t *testing.T) {
	e := setup(t)
	e.accept(e.mA, htxA)
	bad := profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "10"}, api.LandAreaInput{LandTypeId: landHoaMa, AreaHa: ""})
	bad.RegistrationNo = "DK-B"
	bad.RepresentativePhone = "0912"
	got := e.fail(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.mA, htx: &htxA, key: newKey(), body: bad},
		http.StatusBadRequest, shared.CodeValidationFailed)
	want := map[string]string{
		"representativePhone": "Số điện thoại phải đủ 10 số",
		"landAreas.1.areaHa":  "Chưa nhập diện tích hoa màu",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %q, muốn %q (tất cả: %v)", k, got[k], v, got)
		}
	}
	bad = profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "10"})
	bad.RegistrationNo = "DK-B"
	got = e.fail(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.mA, htx: &htxA, key: newKey(), body: bad},
		http.StatusBadRequest, shared.CodeValidationFailed)
	if got["registrationNo"] != "Số ĐKKD này đã có HTX Thử B đăng ký" {
		t.Errorf("trùng ĐKKD: %v", got)
	}
}

// FN-12 AC-03: Cán bộ HTX không thấy nút sửa hồ sơ HTX (canEdit = false) và không sửa được.
func TestFN12AC03(t *testing.T) {
	e := setup(t)
	e.accept(e.mA, htxA)
	var p api.HtxProfile
	e.ok(req{method: http.MethodGet, path: "/v1/htx/profile", token: e.sA, htx: &htxA}, http.StatusOK, &p)
	if p.CanEdit {
		t.Error("cán bộ HTX thấy nút sửa")
	}
	e.ok(req{method: http.MethodGet, path: "/v1/htx/profile", token: e.mA, htx: &htxA}, http.StatusOK, &p)
	if !p.CanEdit || !p.TermsAccepted {
		t.Errorf("quản lý: canEdit %v, termsAccepted %v", p.CanEdit, p.TermsAccepted)
	}
	e.fail(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.sA, htx: &htxA, key: newKey(),
		body: profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "1"})}, http.StatusForbidden, shared.CodeForbidden)
	e.fail(req{method: http.MethodPost, path: "/v1/htx/parcels", token: e.sA, htx: &htxA, key: newKey(),
		body: api.CreateParcel{Id: uuid.Must(uuid.NewV7()), Name: "Thửa 1", LandTypeId: landLua, AreaHa: "1"}},
		http.StatusForbidden, shared.CodeForbidden)
}

// FN-12 B4, BR-04: thửa có mã tự sinh, một loại đất, ngừng chứ không xóa; Idempotency-Key chống tạo trùng.
func TestFN12Parcels(t *testing.T) {
	e := setup(t)
	e.accept(e.mA, htxA)
	id := uuid.Must(uuid.NewV7())
	in := api.CreateParcel{Id: id, Name: "Thửa số 12", Hamlet: ptr("Ấp 3"), LandTypeId: landLua, AreaHa: "1.2", Lat: ptr("10.03"), Lng: ptr("105.7")}
	path := "/v1/htx/parcels"
	e.fail(req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, body: in}, http.StatusBadRequest, shared.CodeIdempotencyKeyRequired)

	key := newKey()
	first := e.send(e.router, req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, key: key, body: in})
	again := e.send(e.router, req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, key: key, body: in})
	if first.code != http.StatusCreated || again.code != http.StatusCreated || !sameJSON(first.body, again.body) {
		t.Fatalf("gửi lại cùng khóa: %d %s / %d %s", first.code, first.body, again.code, again.body)
	}
	var p api.Parcel
	if err := json.Unmarshal(first.body, &p); err != nil || p.Code != "T001" || p.Id != id || p.LandTypeName != "Lúa" {
		t.Fatalf("thửa: %+v, %v", p, err)
	}
	// Khóa đã dùng cho request khác thì CONFLICT.
	e.fail(req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, key: key, body: api.CreateParcel{Id: uuid.Must(uuid.NewV7()), Name: "Khác", LandTypeId: landLua, AreaHa: "1"}},
		http.StatusConflict, shared.CodeConflict)

	var p2 api.Parcel
	e.ok(req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, key: newKey(),
		body: api.CreateParcel{Id: uuid.Must(uuid.NewV7()), Name: "Khu đồng Bắc", LandTypeId: landHoaMa, AreaHa: "0.5"}}, http.StatusCreated, &p2)
	if p2.Code != "T002" {
		t.Errorf("mã thửa thứ hai: %s", p2.Code)
	}
	got := e.fail(req{method: http.MethodPost, path: path, token: e.mA, htx: &htxA, key: newKey(),
		body: api.CreateParcel{Id: uuid.Must(uuid.NewV7()), Name: "", AreaHa: "0"}}, http.StatusBadRequest, shared.CodeValidationFailed)
	if got["name"] != "Nhập tên hoặc số thửa" || got["landTypeId"] != "Chọn loại đất" || got["areaHa"] != "Nhập diện tích thửa lớn hơn 0" {
		t.Errorf("thửa thiếu dữ liệu: %v", got)
	}

	var upd api.Parcel
	e.ok(req{method: http.MethodPut, path: path + "/" + id.String(), token: e.mA, htx: &htxA, key: newKey(),
		body: api.ParcelInput{Name: "Thửa số 12", LandTypeId: landHoaMa, AreaHa: "1.5"}}, http.StatusOK, &upd)
	if upd.AreaHa != "1.5" || upd.LandTypeName != "Hoa màu" || upd.Code != "T001" {
		t.Errorf("sửa thửa: %+v", upd)
	}
	e.ok(req{method: http.MethodPut, path: path + "/" + id.String() + "/status", token: e.mA, htx: &htxA, key: newKey(),
		body: api.StatusInput{Status: api.RecordStatusInactive}}, http.StatusOK, &upd)
	var list api.ParcelList
	e.ok(req{method: http.MethodGet, path: path, token: e.sA, htx: &htxA}, http.StatusOK, &list)
	if len(list.Items) != 2 || list.Items[0].Code != "T001" || list.Items[0].Status != api.RecordStatusInactive {
		t.Errorf("danh sách thửa: %+v", list.Items)
	}
	var prof api.HtxProfile
	e.ok(req{method: http.MethodGet, path: "/v1/htx/profile", token: e.sA, htx: &htxA}, http.StatusOK, &prof)
	if prof.ParcelCount != 1 {
		t.Errorf("số thửa đang dùng: %d", prof.ParcelCount)
	}
}

// Người của HTX khác không đọc, không ghi được dữ liệu Nền tảng của HTX A.
func TestPlatformCrossHtx(t *testing.T) {
	e := setup(t)
	e.accept(e.mA, htxA)
	e.accept(e.mB, htxB)
	parcel := uuid.Must(uuid.NewV7())
	e.ok(req{method: http.MethodPost, path: "/v1/htx/parcels", token: e.mA, htx: &htxA, key: newKey(),
		body: api.CreateParcel{Id: parcel, Name: "Thửa A", LandTypeId: landLua, AreaHa: "1"}}, http.StatusCreated, nil)

	for _, q := range []req{
		{method: http.MethodGet, path: "/v1/me/home"},
		{method: http.MethodGet, path: "/v1/htx/profile"},
		{method: http.MethodGet, path: "/v1/htx/terms"},
		{method: http.MethodGet, path: "/v1/htx/land-areas/history"},
		{method: http.MethodGet, path: "/v1/htx/parcels"},
		{method: http.MethodGet, path: "/v1/notifications"},
		{method: http.MethodGet, path: "/v1/weather/month?year=2026&month=12"},
		{method: http.MethodGet, path: "/v1/weather/day?date=2026-12-08"},
		{method: http.MethodPut, path: "/v1/htx/profile", key: newKey(), body: profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "1"})},
		{method: http.MethodPost, path: "/v1/htx/terms", key: newKey(), body: api.AcceptTermsInput{Version: "x"}},
		{method: http.MethodPost, path: "/v1/htx/parcels", key: newKey(), body: api.CreateParcel{Id: uuid.Must(uuid.NewV7()), Name: "X", LandTypeId: landLua, AreaHa: "1"}},
		{method: http.MethodPut, path: "/v1/htx/parcels/" + parcel.String(), key: newKey(), body: api.ParcelInput{Name: "X", LandTypeId: landLua, AreaHa: "1"}},
		{method: http.MethodPost, path: "/v1/notifications/read", key: newKey(), body: api.MarkReadInput{All: ptr(true)}},
	} {
		q.token, q.htx = e.mB, &htxA
		e.fail(q, http.StatusForbidden, shared.CodeForbidden)
	}
	// Quản lý B gửi id thửa của HTX A dưới HTX B: không thấy thửa.
	e.fail(req{method: http.MethodPut, path: "/v1/htx/parcels/" + parcel.String(), token: e.mB, htx: &htxB, key: newKey(),
		body: api.ParcelInput{Name: "X", LandTypeId: landLua, AreaHa: "1"}}, http.StatusNotFound, shared.CodeNotFound)
	e.fail(req{method: http.MethodPut, path: "/v1/htx/parcels/" + parcel.String() + "/status", token: e.mB, htx: &htxB, key: newKey(),
		body: api.StatusInput{Status: api.RecordStatusInactive}}, http.StatusNotFound, shared.CodeNotFound)
	// Admin nền tảng không dùng route của app HTX.
	e.fail(req{method: http.MethodGet, path: "/v1/me/home", token: e.admin, htx: &htxA}, http.StatusForbidden, shared.CodeForbidden)
	// Vai trò lần trước: chỉ HTX của chính mình.
	e.fail(req{method: http.MethodPut, path: "/v1/me/last-role", token: e.mB, key: newKey(), body: api.LastRoleInput{HtxId: htxA}},
		http.StatusForbidden, shared.CodeForbidden)
}

// FN-28 AC-01: hai người dùng cùng HTX khác quyền thấy lưới module khác nhau.
func TestFN28AC01(t *testing.T) {
	e := setup(t)
	var m, s api.HomeInfo
	e.ok(req{method: http.MethodGet, path: "/v1/me/home", token: e.mA, htx: &htxA}, http.StatusOK, &m)
	e.ok(req{method: http.MethodGet, path: "/v1/me/home", token: e.sA, htx: &htxA}, http.StatusOK, &s)
	grid := func(h api.HomeInfo) map[api.ModuleKey]api.PermissionLevel {
		out := map[api.ModuleKey]api.PermissionLevel{}
		for _, x := range h.Modules {
			if x.Enabled && x.Level != api.PermissionLevelNone {
				out[x.Module] = x.Level
			}
		}
		return out
	}
	gm, gs := grid(m), grid(s)
	if len(m.Modules) != 10 || len(gm) != 9 || gm[api.ModuleKeyReport] != "" {
		t.Errorf("quản lý: %d module, lưới %v", len(m.Modules), gm)
	}
	if len(gs) != 2 || gs[api.ModuleKeySales] != api.PermissionLevelEdit || gs[api.ModuleKeyInventory] != api.PermissionLevelView {
		t.Errorf("cán bộ: lưới %v", gs)
	}
	if m.Role != api.RoleManager || s.Role != api.RoleStaff || m.HtxName != "HTX Thử A" || s.FullName != "Cán bộ A" {
		t.Errorf("đầu trang: %+v / %+v", m, s)
	}
	if m.TermsAccepted || m.Declared {
		t.Errorf("HTX mới: termsAccepted %v, declared %v", m.TermsAccepted, m.Declared)
	}
}

// FN-11 B1: ghi vai trò vừa chọn để lần sau hiện nhãn "Lần trước".
func TestFN11LastRole(t *testing.T) {
	e := setup(t)
	var m api.Membership
	e.fail(req{method: http.MethodPut, path: "/v1/me/last-role", token: e.sA, body: api.LastRoleInput{HtxId: htxA}},
		http.StatusBadRequest, shared.CodeIdempotencyKeyRequired)
	e.ok(req{method: http.MethodPut, path: "/v1/me/last-role", token: e.sA, key: newKey(), body: api.LastRoleInput{HtxId: htxA}}, http.StatusOK, &m)
	if m.HtxId != htxA || m.LastSelectedAt == nil {
		t.Errorf("vai trò lần trước: %+v", m)
	}
}

// FN-28 luồng phụ: thông báo của chính mình, Chưa đọc, Đọc tất cả.
func TestFN28Notifications(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	mine1, err := e.notify.Create(ctx, htxA, notification.Draft{UserID: staffA, Type: api.NotificationTypeTaskDue, Title: "Bước bón phân đến hạn", Link: "/tasks/1"})
	if err != nil {
		t.Fatal(err)
	}
	*e.clock = now.Add(time.Minute)
	if _, err := e.notify.Create(ctx, htxA, notification.Draft{UserID: staffA, Type: api.NotificationTypeAdminReview, Title: "Admin yêu cầu xem lại"}); err != nil {
		t.Fatal(err)
	}
	other, err := e.notify.Create(ctx, htxA, notification.Draft{UserID: managerA, Type: api.NotificationTypeTaskOverdue, Title: "Việc quá hạn"})
	if err != nil {
		t.Fatal(err)
	}
	var list api.NotificationList
	e.ok(req{method: http.MethodGet, path: "/v1/notifications", token: e.sA, htx: &htxA}, http.StatusOK, &list)
	if len(list.Items) != 2 || list.UnreadCount != 2 || list.Items[0].Title != "Admin yêu cầu xem lại" {
		t.Fatalf("danh sách: %+v", list)
	}
	// Đánh dấu thông báo của người khác: bỏ qua, không đổi gì.
	var c api.UnreadCount
	e.ok(req{method: http.MethodPost, path: "/v1/notifications/read", token: e.sA, htx: &htxA, key: newKey(),
		body: api.MarkReadInput{Ids: &[]uuid.UUID{mine1.Id, other.Id}}}, http.StatusOK, &c)
	if c.UnreadCount != 1 {
		t.Errorf("còn chưa đọc: %d", c.UnreadCount)
	}
	var home api.HomeInfo
	e.ok(req{method: http.MethodGet, path: "/v1/me/home", token: e.mA, htx: &htxA}, http.StatusOK, &home)
	if home.UnreadNotifications != 1 {
		t.Errorf("thông báo của quản lý bị đánh dấu: còn %d", home.UnreadNotifications)
	}
	e.ok(req{method: http.MethodGet, path: "/v1/notifications?unread=true", token: e.sA, htx: &htxA}, http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Type != api.NotificationTypeAdminReview {
		t.Errorf("tab Chưa đọc: %+v", list.Items)
	}
	e.ok(req{method: http.MethodPost, path: "/v1/notifications/read", token: e.sA, htx: &htxA, key: newKey(),
		body: api.MarkReadInput{All: ptr(true)}}, http.StatusOK, &c)
	if c.UnreadCount != 0 {
		t.Errorf("Đọc tất cả: còn %d", c.UnreadCount)
	}
	e.fail(req{method: http.MethodPost, path: "/v1/notifications/read", token: e.sA, htx: &htxA, key: newKey(),
		body: api.MarkReadInput{}}, http.StatusBadRequest, shared.CodeValidationFailed)
}

// FN-29: cần vị trí trụ sở; dự báo 7 ngày; mất kết nối thì trả bản gần nhất kèm thời điểm.
func TestFN29Weather(t *testing.T) {
	e := setup(t)
	month := req{method: http.MethodGet, path: "/v1/weather/month?year=2026&month=12", token: e.sA, htx: &htxA}
	e.fail(month, http.StatusUnprocessableEntity, shared.CodeHqLocationRequired)

	e.accept(e.mA, htxA)
	e.saveProfile(profileInput(api.LandAreaInput{LandTypeId: landLua, AreaHa: "10"}))
	// Chưa cấu hình nguồn, chưa có bản lưu: 503.
	e.failOn(e.routerNoWeather, month, http.StatusServiceUnavailable, shared.CodeWeatherUnavailable)

	var w api.WeatherMonth
	e.ok(month, http.StatusOK, &w)
	if w.Stale || len(w.Forecast) != 7 || len(w.Observed) != 7 || w.LocationName != "HTX Thử A" || !w.FetchedAt.Equal(now) {
		t.Fatalf("tháng: stale %v, %d dự báo, %d ngày đo, %s", w.Stale, len(w.Forecast), len(w.Observed), w.FetchedAt)
	}
	if w.Forecast[0].Date.Format(time.DateOnly) != "2026-12-08" || w.Observed[6].Date.Format(time.DateOnly) != "2026-12-07" {
		t.Errorf("ngày: dự báo từ %s, đo tới %s", w.Forecast[0].Date, w.Observed[6].Date)
	}
	// Sau 2 giờ, nguồn mất kết nối: trả bản đã lưu, stale = true, giờ cập nhật cũ.
	*e.clock = now.Add(2 * time.Hour)
	r := e.send(e.routerNoWeather, month)
	var stale api.WeatherMonth
	if r.code != http.StatusOK || json.Unmarshal(r.body, &stale) != nil || !stale.Stale || !stale.FetchedAt.Equal(now) {
		t.Fatalf("bản gần nhất: %d %s", r.code, r.body)
	}

	var d api.WeatherDay
	e.ok(req{method: http.MethodGet, path: "/v1/weather/day?date=2026-12-09", token: e.sA, htx: &htxA}, http.StatusOK, &d)
	if d.Kind != api.WeatherDayKindForecast || len(d.Parts) != 3 || d.Parts[0].Part != api.DayPartMorning {
		t.Errorf("chi tiết ngày: %+v", d)
	}
	e.ok(req{method: http.MethodGet, path: "/v1/weather/day?date=2026-12-01", token: e.sA, htx: &htxA}, http.StatusOK, &d)
	if d.Kind != api.WeatherDayKindObserved {
		t.Errorf("ngày đã qua: %s", d.Kind)
	}
	e.fail(req{method: http.MethodGet, path: "/v1/weather/day?date=2026-12-15", token: e.sA, htx: &htxA}, http.StatusBadRequest, shared.CodeValidationFailed)
}

// Q-07: loại đất là danh mục do Admin quản lý; HTX chỉ thấy loại đang hiện.
func TestLandTypeCatalog(t *testing.T) {
	e := setup(t)
	var lt api.LandType
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/land-types", token: e.admin, body: api.LandTypeInput{Name: "Thủy sản"}}, http.StatusCreated, &lt)
	got := e.fail(req{method: http.MethodPost, path: "/v1/admin/catalog/land-types", token: e.admin, body: api.LandTypeInput{Name: "thủy sản"}},
		http.StatusBadRequest, shared.CodeValidationFailed)
	if got["name"] != "Loại đất thủy sản đã có" {
		t.Errorf("trùng tên: %v", got)
	}
	e.fail(req{method: http.MethodPost, path: "/v1/admin/catalog/land-types", token: e.mA, body: api.LandTypeInput{Name: "X"}},
		http.StatusForbidden, shared.CodeForbidden)
	e.ok(req{method: http.MethodPut, path: "/v1/admin/catalog/land-types/" + lt.Id.String() + "/visibility", token: e.admin,
		body: api.Visibility{Hidden: true}}, http.StatusOK, nil)
	var pub, all api.LandTypeList
	e.ok(req{method: http.MethodGet, path: "/v1/catalog/land-types", token: e.sA}, http.StatusOK, &pub)
	e.ok(req{method: http.MethodGet, path: "/v1/admin/catalog/land-types", token: e.admin}, http.StatusOK, &all)
	if len(pub.Items) != 3 || len(all.Items) != 4 {
		t.Errorf("HTX thấy %d loại, Admin thấy %d", len(pub.Items), len(all.Items))
	}
	// Tỉnh, xã cho Quản lý HTX chọn địa chỉ (FN-12 B2).
	var prov api.AdmUnitList
	e.ok(req{method: http.MethodGet, path: "/v1/catalog/provinces", token: e.mA}, http.StatusOK, &prov)
	e.ok(req{method: http.MethodGet, path: "/v1/catalog/provinces/92/communes", token: e.mA}, http.StatusOK, &prov)
	if len(prov.Items) != 1 || prov.Items[0].Name != "Xã Thử" {
		t.Errorf("xã: %+v", prov.Items)
	}
	// Loại đất ẩn không chọn được khi khai báo.
	e.accept(e.mA, htxA)
	got = e.fail(req{method: http.MethodPut, path: "/v1/htx/profile", token: e.mA, htx: &htxA, key: newKey(),
		body: profileInput(api.LandAreaInput{LandTypeId: lt.Id, AreaHa: "1"})}, http.StatusBadRequest, shared.CodeValidationFailed)
	if got["landAreas.0.landTypeId"] != "Chọn loại đất" {
		t.Errorf("loại đất ẩn: %v", got)
	}
}

func sameJSON(a, b []byte) bool {
	var x, y any
	if json.Unmarshal(a, &x) != nil || json.Unmarshal(b, &y) != nil {
		return false
	}
	ja, _ := json.Marshal(x)
	jb, _ := json.Marshal(y)
	return bytes.Equal(ja, jb)
}
