//go:build integration

package htx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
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

var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type env struct {
	t                             *testing.T
	pool                          *pgxpool.Pool
	router                        http.Handler
	admin, manager, staff, locked string
	staffPerm                     uuid.UUID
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
	  ('92', 'Tỉnh Thử', 'province', NULL, '2025-07-01', now()), ('92001', 'Xã Thử', 'commune', '92', '2025-07-01', now()),
	  ('94', 'Tỉnh Khác', 'province', NULL, '2025-07-01', now()), ('94001', 'Xã Khác', 'commune', '94', '2025-07-01', now()),
	  ('92002', 'Xã Đã Gộp', 'commune', '92', '2020-01-01', now())`)
	exec(`UPDATE adm_unit SET expired_on = '2025-07-01' WHERE code = '92002'`)
	// HTX tạo trước G2: địa chỉ gõ tự do, chưa có tỉnh, xã.
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES ($1, 'HTX Thử A', 'DK-A', 'Ấp 1, xã cũ', now())`, htxA)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT $1, m, true, now() FROM unnest(enum_range(NULL::module_key)) AS m`, htxA)
	user := func(id uuid.UUID, phone, name string, admin bool, status string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, $5, now())`, id, name, phone, admin, status)
	}
	user(adminID, "0900000301", "Admin", true, "active")
	user(lockedAdmin, "0900000302", "Admin đã khóa", true, "inactive")
	user(managerID, "0900000101", "Quản lý A", false, "active")
	user(staffID, "0900000102", "Cán bộ A", false, "active")
	staffMembership := uuid.Must(uuid.NewV7())
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff')`,
		uuid.Must(uuid.NewV7()), managerID, htxA, staffMembership, staffID)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'sales', 'edit')`, staffMembership)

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
	guard := access.NewGuard(pool)
	htx.New(pool, func() time.Time { return now }).Register(r, auth.RequireUser(tokens), guard.RequirePlatformAdmin())
	// Route nghiệp vụ giả để kiểm tắt module có hiệu lực ngay với người dùng HTX (BR-03, AC-01).
	r.GET("/v1/test/sales", auth.RequireUser(tokens), guard.Require(shared.ModuleSales, shared.LevelView),
		func(c *gin.Context) { c.Status(http.StatusNoContent) })
	return &env{
		t: t, pool: pool, router: r, staffPerm: staffMembership,
		admin: sign(adminID, true), locked: sign(lockedAdmin, true),
		manager: sign(managerID, false), staff: sign(staffID, false),
	}
}

type resp struct {
	code int
	body []byte
}

func (e *env) do(method, path, token string, body any, headers ...string) resp {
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
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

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

// input dựng HtxInput; không truyền module thì bật Kế hoạch (HTX phải bật ít nhất một module).
func input(name, regNo string, modules ...api.ModuleKey) api.HtxInput {
	if len(modules) == 0 {
		modules = []api.ModuleKey{api.ModuleKeyPlan}
	}
	hamlet := " Ấp  Tân Thạnh "
	return api.HtxInput{
		Name: name, RegistrationNo: regNo, Representative: "Người Đại Diện", RepresentativePhone: "0912 345 678",
		ProvinceCode: "92", CommuneCode: "92001", Hamlet: &hamlet, Modules: modules,
	}
}

func TestOnlyActivePlatformAdmin(t *testing.T) {
	e := setup(t)
	for _, tok := range []string{e.manager, e.staff, e.locked} {
		e.fail(http.MethodGet, "/v1/admin/htx", tok, nil, http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPost, "/v1/admin/htx", tok, input("HTX Lạ", "DK-X"), http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPut, "/v1/admin/htx/"+htxA.String()+"/status", tok, api.StatusInput{Status: api.RecordStatusInactive},
			http.StatusForbidden, shared.CodeForbidden)
	}
	e.fail(http.MethodGet, "/v1/admin/htx", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)
}

func TestCreateModulesAsSentAndAddress(t *testing.T) {
	e := setup(t)
	var d api.HtxDetail
	e.ok(http.MethodPost, "/v1/admin/htx", http.StatusCreated, input(" HTX  Mới ", "DK-1", api.ModuleKeySales), &d)
	if d.Name != "HTX Mới" || *d.Hamlet != "Ấp Tân Thạnh" || *d.RepresentativePhone != "0912345678" {
		t.Errorf("chưa làm sạch dữ liệu: %+v", d)
	}
	want := []api.ModuleKey{api.ModuleKeySales}
	if !slices.Equal(d.EnabledModules, want) {
		t.Errorf("module bật = %v, muốn %v (không có module luôn bật)", d.EnabledModules, want)
	}
	if d.Address != "Ấp Tân Thạnh, Xã Thử, Tỉnh Thử" || d.UserCount != 0 || d.Status != api.RecordStatusActive {
		t.Errorf("hồ sơ = %+v", d)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE action = 'htx.create' AND htx_id = $1 AND user_id = $2`, d.Id, adminID).Scan(&n); err != nil || n != 1 {
		t.Errorf("audit_log htx.create = %d, %v", n, err)
	}

	// Sửa: tắt được module từng là "lõi", chỉ giữ module gửi lên.
	e.ok(http.MethodPut, "/v1/admin/htx/"+d.Id.String(), http.StatusOK, input("HTX Mới", "DK-1", api.ModuleKeyTask), &d)
	if !slices.Equal(d.EnabledModules, []api.ModuleKey{api.ModuleKeyTask}) {
		t.Errorf("sau khi sửa module bật = %v", d.EnabledModules)
	}
	// Không bật module nào: chặn "Bật ít nhất một module".
	none := input("HTX Mới", "DK-1")
	none.Modules = nil
	if got := e.invalid(http.MethodPut, "/v1/admin/htx/"+d.Id.String(), none)["modules"]; got != "Bật ít nhất một module" {
		t.Errorf("lỗi modules = %q", got)
	}
}

func TestValidation(t *testing.T) {
	e := setup(t)
	bad := input("", "", "rac")
	bad.RepresentativePhone = "091234567"
	bad.CommuneCode = ""
	errs := e.invalid(http.MethodPost, "/v1/admin/htx", bad)
	for _, f := range []string{"name", "registrationNo", "representativePhone", "communeCode", "modules"} {
		if errs[f] == "" {
			t.Errorf("thiếu lỗi %s: %v", f, errs)
		}
	}
	// Xã không thuộc tỉnh, xã đã hết hiệu lực.
	for _, commune := range []string{"94001", "92002"} {
		in := input("HTX B", "DK-B")
		in.CommuneCode = commune
		if errs := e.invalid(http.MethodPost, "/v1/admin/htx", in); errs["communeCode"] == "" {
			t.Errorf("%s: %v", commune, errs)
		}
	}
	e.fail(http.MethodGet, "/v1/admin/htx/"+uuid.Must(uuid.NewV7()).String(), e.admin, nil, http.StatusNotFound, shared.CodeNotFound)
}

// FN-06 AC-02: không tạo được HTX trùng số ĐKKD (không phân biệt hoa thường), báo đúng câu BRD.
func TestFN06AC02DuplicateRegistrationNo(t *testing.T) {
	e := setup(t)
	errs := e.invalid(http.MethodPost, "/v1/admin/htx", input("HTX B", "dk-a"))
	if errs["registrationNo"] != "Số ĐKKD này đã có HTX Thử A đăng ký" {
		t.Errorf("trùng ĐKKD: %v", errs)
	}
	var l api.HtxList
	e.ok(http.MethodGet, "/v1/admin/htx", http.StatusOK, nil, &l)
	if l.Total != 1 {
		t.Errorf("HTX trùng vẫn được tạo: %+v", l)
	}
	// Sửa chính HTX đó với số ĐKKD cũ thì được.
	e.ok(http.MethodPut, "/v1/admin/htx/"+htxA.String(), http.StatusOK, input("HTX Thử A", "DK-A", api.ModuleKeySales), nil)
}

// FN-06 AC-01, BR-03: tắt module thì cán bộ HTX mất quyền module đó ngay ở request kế tiếp.
func TestFN06AC01DisablingModuleRevokesAccessAtOnce(t *testing.T) {
	e := setup(t)
	if r := e.do(http.MethodGet, "/v1/test/sales", e.staff, nil, access.HtxHeader, htxA.String()); r.code != http.StatusNoContent {
		t.Fatalf("trước khi tắt: %d %s", r.code, r.body)
	}
	e.ok(http.MethodPut, "/v1/admin/htx/"+htxA.String(), http.StatusOK, input("HTX Thử A", "DK-A", api.ModuleKeyStaff), nil)
	for _, tok := range []string{e.staff, e.manager} {
		if r := e.do(http.MethodGet, "/v1/test/sales", tok, nil, access.HtxHeader, htxA.String()); r.code != http.StatusForbidden ||
			!strings.Contains(string(r.body), string(shared.CodeModuleDisabled)) {
			t.Errorf("sau khi tắt: %d %s", r.code, r.body)
		}
	}
	// BR-03: dữ liệu cũ (quyền đã cấp) giữ nguyên, bật lại là có quyền lại.
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM user_permission WHERE membership_id = $1`, e.staffPerm).Scan(&n); err != nil || n != 1 {
		t.Errorf("quyền đã cấp = %d, %v", n, err)
	}
}

func TestStatusAndList(t *testing.T) {
	e := setup(t)
	e.ok(http.MethodPost, "/v1/admin/htx", http.StatusCreated, input("HTX Bình", "DK-2"), nil)
	var d api.HtxDetail
	e.ok(http.MethodPut, "/v1/admin/htx/"+htxA.String()+"/status", http.StatusOK, api.StatusInput{Status: api.RecordStatusInactive}, &d)
	if d.Status != api.RecordStatusInactive || d.Address != "Ấp 1, xã cũ" || d.UserCount != 2 || d.ActiveManagerCount != 1 {
		t.Errorf("sau khi ngừng: %+v", d)
	}
	// HTX ngừng: người của HTX không vào được dữ liệu.
	if r := e.do(http.MethodGet, "/v1/test/sales", e.manager, nil, access.HtxHeader, htxA.String()); r.code != http.StatusForbidden {
		t.Errorf("HTX ngừng vẫn vào được: %d", r.code)
	}

	var l api.HtxList
	e.ok(http.MethodGet, "/v1/admin/htx?status=active", http.StatusOK, nil, &l)
	if l.Total != 1 || l.Items[0].Name != "HTX Bình" || l.Counts != (api.StatusCounts{All: 2, Active: 1, Inactive: 1}) {
		t.Errorf("lọc đang hoạt động: %+v", l)
	}
	if l.Items[0].Address != "Xã Thử, Tỉnh Thử" || l.Items[0].UserCount != 0 {
		t.Errorf("dòng danh sách: %+v", l.Items[0])
	}
	e.ok(http.MethodGet, "/v1/admin/htx?q=dk-a", http.StatusOK, nil, &l)
	if l.Total != 1 || l.Items[0].Id != htxA {
		t.Errorf("tìm theo ĐKKD: %+v", l)
	}
	e.invalid(http.MethodGet, "/v1/admin/htx?status=rac", nil)
}

// NĐ 13/2023: Admin xem chi tiết HTX thì ghi nhật ký truy cập; xem danh sách thì không.
func TestDetailViewIsLogged(t *testing.T) {
	e := setup(t)
	count := func() int {
		var n int
		if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log
		  WHERE action = 'access.view' AND entity = 'htx' AND entity_id = $1 AND user_id = $2`, htxA.String(), adminID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	e.ok(http.MethodGet, "/v1/admin/htx", http.StatusOK, nil, nil)
	if n := count(); n != 0 {
		t.Errorf("xem danh sách đã ghi: %d", n)
	}
	e.ok(http.MethodGet, "/v1/admin/htx/"+htxA.String(), http.StatusOK, nil, nil)
	if n := count(); n != 1 {
		t.Errorf("nhật ký truy cập = %d, muốn 1", n)
	}
}
