//go:build integration

package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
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

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	authmodule "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải nông hộ thật.
const password = "MatKhau123"

var (
	htxA = uuid.MustParse("0193a000-0000-7000-8000-00000000000a")
	htxB = uuid.MustParse("0193a000-0000-7000-8000-00000000000b")
)

type person struct {
	id    uuid.UUID
	phone string
	email string
}

var (
	managerA = person{uuid.MustParse("0193a000-0000-7000-8000-000000000101"), "0900000101", "quanly.a@example.vn"}
	staffA   = person{uuid.MustParse("0193a000-0000-7000-8000-000000000102"), "0900000102", "canbo.a@example.vn"}
	managerB = person{uuid.MustParse("0193a000-0000-7000-8000-000000000201"), "0900000201", ""}
	admin    = person{uuid.MustParse("0193a000-0000-7000-8000-000000000301"), "0900000301", ""}
	tempUser = person{uuid.MustParse("0193a000-0000-7000-8000-000000000103"), "0900000103", "moi.a@example.vn"}
)

type fakeMailer struct {
	enabled bool
	mu      sync.Mutex
	sent    []mail.Message
}

func (f *fakeMailer) Enabled() bool { return f.enabled }

func (f *fakeMailer) Send(_ context.Context, m mail.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, m)
	return nil
}

func (f *fakeMailer) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.sent)
}

var otpRe = regexp.MustCompile(`\b\d{6}\b`)

func (f *fakeMailer) lastOTP(t *testing.T, to string) string {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.sent) == 0 {
		t.Fatal("chưa gửi email nào")
	}
	m := f.sent[len(f.sent)-1]
	if m.To != to {
		t.Fatalf("email gửi tới %q, muốn %q", m.To, to)
	}
	otp := otpRe.FindString(m.Body)
	if otp == "" {
		t.Fatalf("email không có OTP: %q", m.Body)
	}
	return otp
}

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	mailer *fakeMailer
}

// setupOptions bật giới hạn request; mặc định tắt để test khác đăng nhập nhiều lần không bị chặn.
type setupOptions struct {
	rateLimits    []httpserver.RateLimit
	accountLimits bool
}

func setup(t *testing.T) *env {
	t.Helper()
	return setupWith(t, setupOptions{})
}

func setupWith(t *testing.T, opts setupOptions) *env {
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
	seed(t, pool)

	secret := []byte("khoa-ky-token-cho-test-du-32-ky-tu!!")
	tokens, err := auth.NewTokens(secret, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	r := httpserver.NewRouter(httpserver.Options{Logger: logger, RateLimits: opts.rateLimits})
	mailer := &fakeMailer{enabled: true}
	h, err := authmodule.New(authmodule.Deps{
		Pool: pool, Tokens: tokens, Mailer: mailer, Logger: logger, Secret: secret,
		Dispatch:         func(f func()) { f() },
		AccountRateLimit: opts.accountLimits,
	})
	if err != nil {
		t.Fatal(err)
	}
	h.Register(r)

	// Route thử phân quyền 3 lớp, đăng ký như module nghiệp vụ sẽ làm.
	guard := access.NewGuard(pool)
	probe := r.Group("/v1/probe", auth.RequireUser(tokens))
	reply := func(c *gin.Context) {
		id, _ := access.HtxID(c)
		c.JSON(http.StatusOK, gin.H{"htxId": id, "level": access.Level(c)})
	}
	probe.GET("/staff", guard.Require(shared.ModuleStaff, shared.LevelView), reply)
	probe.POST("/staff", guard.Require(shared.ModuleStaff, shared.LevelEdit), reply)
	probe.GET("/sales", guard.Require(shared.ModuleSales, shared.LevelView), reply)
	return &env{t: t, pool: pool, router: r, mailer: mailer}
}

func seed(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	// HTX A bật staff, plan; tắt sales. HTX B bật staff.
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at) VALUES
	  ($1, 'staff', true, now()), ($1, 'plan', true, now()), ($1, 'sales', false, now()),
	  ($2, 'staff', true, now())`, htxA, htxB)
	user := func(p person, name string, platformAdmin, mustChange bool) {
		var email *string
		if p.email != "" {
			email = &p.email
		}
		exec(`INSERT INTO "user" (id, full_name, phone, email, password_hash, is_platform_admin, must_change_password, updated_at)
		      VALUES ($1, $2, $3, $4, $5, $6, $7, now())`, p.id, name, p.phone, email, hash, platformAdmin, mustChange)
	}
	user(managerA, "Quản lý A", false, false)
	user(staffA, "Cán bộ A", false, false)
	user(managerB, "Quản lý B", false, false)
	user(admin, "Admin", true, false)
	user(tempUser, "Cán bộ mới A", false, true)
	member := func(p person, htx uuid.UUID, role string, position *string, perms map[string]string) {
		id := uuid.Must(uuid.NewV7())
		exec(`INSERT INTO membership (id, user_id, htx_id, role, position) VALUES ($1, $2, $3, $4::htx_role, $5::"position")`,
			id, p.id, htx, role, position)
		for m, l := range perms {
			exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, $2::module_key, $3::permission_level)`, id, m, l)
		}
	}
	member(managerA, htxA, "manager", nil, nil)
	member(staffA, htxA, "staff", ptr("technician"), map[string]string{"staff": "view", "sales": "edit", "plan": "none"})
	member(managerB, htxB, "manager", nil, nil)
	member(tempUser, htxA, "staff", ptr("other"), map[string]string{"staff": "edit"})
}

type resp struct {
	code int
	body []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
}

func (r resp) errCode(t *testing.T) shared.ErrorCode {
	t.Helper()
	var b struct {
		Code shared.ErrorCode `json:"code"`
	}
	r.json(t, &b)
	return b.Code
}

func (e *env) do(method, path, token string, htx *uuid.UUID, body any) resp {
	e.t.Helper()
	return e.doFrom("192.0.2.1:1234", method, path, token, htx, body)
}

// doFrom gửi request từ địa chỉ client remote (host:port).
func (e *env) doFrom(remote, method, path, token string, htx *uuid.UUID, body any) resp {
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
	req.RemoteAddr = remote
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if htx != nil {
		req.Header.Set(access.HtxHeader, htx.String())
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

func (e *env) expect(r resp, status int, code shared.ErrorCode) {
	e.t.Helper()
	if r.code != status {
		e.t.Fatalf("status %d, muốn %d: %s", r.code, status, r.body)
	}
	if code != "" && r.errCode(e.t) != code {
		e.t.Fatalf("code %s, muốn %s", r.body, code)
	}
}

func (e *env) login(phone, pw string) api.LoginResponse {
	e.t.Helper()
	r := e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: phone, Password: pw})
	e.expect(r, http.StatusOK, "")
	var out api.LoginResponse
	r.json(e.t, &out)
	return out
}

func ptr[T any](v T) *T { return &v }

func TestLoginReturnsRoleAndEffectivePermissions(t *testing.T) {
	e := setup(t)
	res := e.login("0900 000.101", password) // nhận SĐT có dấu cách, dấu chấm
	if res.User.Id != managerA.id || res.User.MustChangePassword || res.User.Email == nil || res.ExpiresIn != 900 || res.RefreshToken == "" {
		t.Fatalf("login = %+v", res)
	}
	if len(res.Memberships) != 1 {
		t.Fatalf("memberships = %+v", res.Memberships)
	}
	m := res.Memberships[0]
	// Quản lý HTX: Nhập mọi module HTX đã bật, không có module HTX tắt.
	if m.HtxId != htxA || m.Role != api.RoleManager || len(m.Permissions) != 2 ||
		m.Permissions["staff"] != "edit" || m.Permissions["plan"] != "edit" {
		t.Errorf("membership quản lý = %+v", m)
	}

	staff := e.login(staffA.phone, password).Memberships[0]
	// Cán bộ: theo quyền cấp (module staff Xem); sales cấp edit nhưng HTX tắt module nên không có; plan none thì không có khóa.
	if staff.Position == nil || *staff.Position != api.PositionTechnician {
		t.Errorf("chức vụ = %v", staff.Position)
	}
	if staff.Role != api.RoleStaff || len(staff.Permissions) != 1 || staff.Permissions["staff"] != "view" {
		t.Errorf("membership cán bộ = %+v", staff)
	}

	var last *time.Time
	if err := e.pool.QueryRow(context.Background(), `SELECT last_login_at FROM "user" WHERE id = $1`, managerA.id).Scan(&last); err != nil || last == nil {
		t.Errorf("chưa ghi đăng nhập gần nhất: %v %v", last, err)
	}

	adm := e.login(admin.phone, password)
	if !adm.User.IsPlatformAdmin || len(adm.Memberships) != 0 {
		t.Errorf("admin = %+v", adm)
	}

	r := e.do(http.MethodGet, "/v1/auth/memberships", res.AccessToken, nil, nil)
	e.expect(r, http.StatusOK, "")
	var ms []api.Membership
	r.json(t, &ms)
	if len(ms) != 1 || ms[0].HtxId != htxA {
		t.Errorf("GET memberships = %+v", ms)
	}
}

func TestLoginErrors(t *testing.T) {
	e := setup(t)
	r := e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: "123", Password: ""})
	e.expect(r, http.StatusBadRequest, shared.CodeValidationFailed)
	var v struct {
		Details []api.FieldError `json:"details"`
	}
	r.json(t, &v)
	if len(v.Details) != 2 || v.Details[0].Path != "phone" || v.Details[1].Path != "password" {
		t.Errorf("details = %+v", v.Details)
	}

	// SĐT không tồn tại và sai mật khẩu trả cùng một lỗi.
	r = e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: "0999999999", Password: "x"})
	e.expect(r, http.StatusUnauthorized, shared.CodeInvalidCredentials)
	if strings.Contains(string(r.body), "remainingAttempts") {
		t.Errorf("SĐT không tồn tại không được báo số lần thử: %s", r.body)
	}

	// Sai 5 lần liên tiếp thì khóa 15 phút; báo số lần thử còn lại (FN-09 AC-02).
	for i := 1; i <= 4; i++ {
		r = e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: managerB.phone, Password: "sai"})
		e.expect(r, http.StatusUnauthorized, shared.CodeInvalidCredentials)
		var b struct {
			Details struct {
				RemainingAttempts int `json:"remainingAttempts"`
			} `json:"details"`
		}
		r.json(t, &b)
		if b.Details.RemainingAttempts != 5-i {
			t.Errorf("lần %d: còn %d lần thử", i, b.Details.RemainingAttempts)
		}
	}
	r = e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: managerB.phone, Password: "sai"})
	e.expect(r, http.StatusLocked, shared.CodeAccountLocked)
	r = e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: managerB.phone, Password: password})
	e.expect(r, http.StatusLocked, shared.CodeAccountLocked)

	// Tài khoản bị khóa (BR-04) không đăng nhập được.
	if _, err := e.pool.Exec(context.Background(), `UPDATE "user" SET status = 'inactive' WHERE id = $1`, staffA.id); err != nil {
		t.Fatal(err)
	}
	r = e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: staffA.phone, Password: password})
	e.expect(r, http.StatusUnauthorized, shared.CodeInvalidCredentials)
}

func TestRefreshRotatesAndDetectsReuse(t *testing.T) {
	e := setup(t)
	first := e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: staffA.phone, Password: password, DeviceId: ptr("may-1")})
	e.expect(first, http.StatusOK, "")
	var login api.LoginResponse
	first.json(t, &login)

	r := e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: login.RefreshToken})
	e.expect(r, http.StatusOK, "")
	var rotated api.LoginResponse
	r.json(t, &rotated)
	if rotated.RefreshToken == login.RefreshToken || len(rotated.Memberships) != 1 {
		t.Fatalf("rotated = %+v", rotated)
	}
	// Gửi lại token cũ ngay sau khi xoay (request làm mới song song của cùng máy): chỉ từ chối, token mới vẫn dùng được.
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: login.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	r = e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: rotated.RefreshToken})
	e.expect(r, http.StatusOK, "")
	var latest api.LoginResponse
	r.json(t, &latest)

	// Quá thời gian ân hạn mà token đã bị thay còn được gửi lại: nghi lộ token, thu hồi mọi phiên của máy đó.
	e.agoRotated(login.RefreshToken, authmodule.RefreshReuseGrace+time.Second)
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: login.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: latest.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: "rac"}), http.StatusUnauthorized, shared.CodeUnauthenticated)
}

// agoRotated lùi mốc xoay của refresh token về quá khứ d (giả thời gian trôi).
func (e *env) agoRotated(refreshToken string, d time.Duration) {
	e.t.Helper()
	tag, err := e.pool.Exec(context.Background(),
		`UPDATE refresh_session SET rotated_at = rotated_at - $2::interval WHERE token_hash = $1 AND rotated_at IS NOT NULL`,
		auth.HashRefresh(refreshToken), d)
	if err != nil || tag.RowsAffected() != 1 {
		e.t.Fatalf("lùi rotated_at: %v (%d dòng)", err, tag.RowsAffected())
	}
}

// Token bị thu hồi vì đăng xuất (không phải bị thay) gửi lại sau khi đăng nhập lại cùng máy: chỉ từ chối, không thu
// hồi phiên mới (lỗi cũ: coi là lộ token và đăng xuất người dùng).
func TestRefreshWithLoggedOutTokenKeepsNewSession(t *testing.T) {
	e := setup(t)
	device := ptr("may-1")
	login := func() api.LoginResponse {
		r := e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: staffA.phone, Password: password, DeviceId: device})
		e.expect(r, http.StatusOK, "")
		var out api.LoginResponse
		r.json(t, &out)
		return out
	}
	old := login()
	e.expect(e.do(http.MethodPost, "/v1/auth/logout", old.AccessToken, nil, api.RefreshRequest{RefreshToken: old.RefreshToken}), http.StatusNoContent, "")
	fresh := login()

	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: old.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: fresh.RefreshToken}), http.StatusOK, "")
}

func TestLogoutRevokesOnlyOwnRefreshToken(t *testing.T) {
	e := setup(t)
	a := e.login(staffA.phone, password)
	b := e.login(managerB.phone, password)
	// Người khác gửi refresh token của A: không thu hồi được.
	e.expect(e.do(http.MethodPost, "/v1/auth/logout", b.AccessToken, nil, api.RefreshRequest{RefreshToken: a.RefreshToken}), http.StatusNoContent, "")
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: a.RefreshToken}), http.StatusOK, "")

	c := e.login(staffA.phone, password)
	e.expect(e.do(http.MethodPost, "/v1/auth/logout", "", nil, api.RefreshRequest{RefreshToken: c.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/logout", c.AccessToken, nil, api.RefreshRequest{RefreshToken: c.RefreshToken}), http.StatusNoContent, "")
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: c.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
}

func TestProtectedEndpointsRequireToken(t *testing.T) {
	e := setup(t)
	e.expect(e.do(http.MethodGet, "/v1/auth/memberships", "", nil, nil), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", "", &htxA, nil), http.StatusUnauthorized, shared.CodeUnauthenticated)
}

// Phân quyền 3 lớp: người của HTX khác không đọc/ghi được.
func TestAccessCrossHtx(t *testing.T) {
	e := setup(t)
	mA := e.login(managerA.phone, password).AccessToken
	sA := e.login(staffA.phone, password).AccessToken
	mB := e.login(managerB.phone, password).AccessToken
	adm := e.login(admin.phone, password).AccessToken

	level := func(r resp) string {
		var b struct {
			HtxID uuid.UUID `json:"htxId"`
			Level string    `json:"level"`
		}
		r.json(t, &b)
		return b.HtxID.String() + "/" + b.Level
	}

	// Lớp 1: người HTX B không đọc, không ghi được HTX A và ngược lại.
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", mB, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", mB, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", sA, &htxB, nil), http.StatusForbidden, shared.CodeForbidden)
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", mA, &htxB, nil), http.StatusForbidden, shared.CodeForbidden)
	unknown := uuid.Must(uuid.NewV7())
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", mA, &unknown, nil), http.StatusForbidden, shared.CodeForbidden)

	// Lớp 2: HTX tắt module thì cả quản lý cũng không vào được.
	e.expect(e.do(http.MethodGet, "/v1/probe/sales", mA, &htxA, nil), http.StatusForbidden, shared.CodeModuleDisabled)
	e.expect(e.do(http.MethodGet, "/v1/probe/sales", sA, &htxA, nil), http.StatusForbidden, shared.CodeModuleDisabled)

	// Lớp 3: cán bộ chỉ Xem thì đọc được, không ghi được; quản lý ghi được.
	r := e.do(http.MethodGet, "/v1/probe/staff", sA, &htxA, nil)
	e.expect(r, http.StatusOK, "")
	if got := level(r); got != htxA.String()+"/view" {
		t.Errorf("cán bộ đọc: %s", got)
	}
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", sA, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	// FN-12 ngoại lệ: HTX chưa đồng ý điều khoản thì quản lý chưa ghi được; đọc vẫn được.
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", mA, &htxA, nil), http.StatusForbidden, shared.CodeTermsNotAccepted)
	acceptTerms(t, e.pool, htxA, managerA.id)
	r = e.do(http.MethodPost, "/v1/probe/staff", mA, &htxA, nil)
	e.expect(r, http.StatusOK, "")
	if got := level(r); got != htxA.String()+"/edit" {
		t.Errorf("quản lý ghi: %s", got)
	}

	// Admin xem được mọi HTX, không sửa được (BRD v1.8 mục vai trò).
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", adm, &htxB, nil), http.StatusOK, "")
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", adm, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)

	// Thiếu hoặc sai X-Htx-Id.
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", sA, nil, nil), http.StatusBadRequest, shared.CodeValidationFailed)

	// Bỏ quyền, khóa tài khoản, ngừng HTX có hiệu lực ngay, không chờ access token hết hạn.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE "user" SET status = 'inactive' WHERE id = $1`, staffA.id); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", sA, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	if _, err := e.pool.Exec(ctx, `UPDATE htx SET status = 'inactive' WHERE id = $1`, htxA); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do(http.MethodPost, "/v1/probe/staff", mA, &htxA, nil), http.StatusForbidden, shared.CodeForbidden)
}

func TestOneActiveHtxPerUser(t *testing.T) {
	e := setup(t)
	_, err := e.pool.Exec(context.Background(),
		`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'staff')`,
		uuid.Must(uuid.NewV7()), staffA.id, htxB)
	if err == nil || !strings.Contains(err.Error(), "membership_user_id_key") {
		t.Fatalf("tài khoản thuộc 2 HTX phải bị chặn, err = %v", err)
	}
}

func TestTemporaryPasswordMustBeChanged(t *testing.T) {
	e := setup(t)
	login := e.login(tempUser.phone, password)
	if !login.User.MustChangePassword {
		t.Fatal("tài khoản mật khẩu tạm phải có mustChangePassword")
	}
	// FN-09 AC-03: chưa đổi mật khẩu thì không vào được app.
	e.expect(e.do(http.MethodGet, "/v1/auth/memberships", login.AccessToken, nil, nil), http.StatusForbidden, shared.CodePasswordChangeRequired)
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", login.AccessToken, &htxA, nil), http.StatusForbidden, shared.CodePasswordChangeRequired)

	change := func(cur, next string) resp {
		req := api.ChangePasswordRequest{NewPassword: next, DeviceId: ptr("may-moi")}
		if cur != "" {
			req.CurrentPassword = ptr(cur)
		}
		return e.do(http.MethodPost, "/v1/auth/password/change", login.AccessToken, nil, req)
	}
	e.expect(change(password, "ngan1"), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(change(password, "khongcoso"), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(change(password, password), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(change("sai-mat-khau", "MatKhauMoi9"), http.StatusUnauthorized, shared.CodeInvalidCredentials)
	// Mật khẩu tạm: không gửi mật khẩu hiện tại vẫn đổi được, nhưng mật khẩu mới phải khác mật khẩu tạm.
	e.expect(change("", password), http.StatusBadRequest, shared.CodeValidationFailed)

	r := change("", "MatKhauMoi9")
	e.expect(r, http.StatusOK, "")
	var after api.LoginResponse
	r.json(t, &after)
	if after.User.MustChangePassword {
		t.Error("đổi xong vẫn mustChangePassword")
	}
	e.expect(e.do(http.MethodGet, "/v1/probe/staff", after.AccessToken, &htxA, nil), http.StatusOK, "")
	// Phiên cũ bị thu hồi (FN-09 BR-02); mật khẩu tạm hết dùng được.
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: login.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: tempUser.phone, Password: password}), http.StatusUnauthorized, shared.CodeInvalidCredentials)
	again := e.login(tempUser.phone, "MatKhauMoi9")
	if again.User.MustChangePassword {
		t.Error("đăng nhập lại vẫn mustChangePassword")
	}
	// Hết mật khẩu tạm thì đổi mật khẩu phải nhập mật khẩu hiện tại.
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", again.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauKhac9"}), http.StatusBadRequest, shared.CodeValidationFailed)

	var audits int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE user_id = $1 AND action = 'password.change'`, tempUser.id).Scan(&audits); err != nil || audits != 1 {
		t.Errorf("audit_log password.change = %d, %v", audits, err)
	}
}

func TestForgotPasswordWithEmailOTP(t *testing.T) {
	e := setup(t)
	old := e.login(staffA.phone, password)

	forgot := func(login string) resp {
		return e.do(http.MethodPost, "/v1/auth/password/forgot", "", nil, api.ForgotPasswordRequest{Login: login})
	}
	// Không tiết lộ tài khoản có tồn tại, có email hay không: luôn 202, không gửi gì.
	e.expect(forgot("0999999999"), http.StatusAccepted, "")
	e.expect(forgot("khong-co@example.vn"), http.StatusAccepted, "")
	e.expect(forgot(managerB.phone), http.StatusAccepted, "") // chưa có email
	if n := e.mailer.count(); n != 0 {
		t.Fatalf("đã gửi %d email cho tài khoản không hợp lệ", n)
	}
	e.expect(forgot("abc"), http.StatusBadRequest, shared.CodeValidationFailed)

	// Nhập email (chữ hoa vẫn nhận) → gửi OTP tới email của tài khoản.
	e.expect(forgot("CanBo.A@Example.vn"), http.StatusAccepted, "")
	otp := e.mailer.lastOTP(t, staffA.email)
	// Gửi lại trong 60 giây: không gửi mã mới.
	e.expect(forgot(staffA.phone), http.StatusAccepted, "")
	if n := e.mailer.count(); n != 1 {
		t.Fatalf("gửi lại trong 60 giây: %d email", n)
	}

	verify := func(code string) resp {
		return e.do(http.MethodPost, "/v1/auth/password/verify-otp", "", nil, api.VerifyOtpRequest{Login: staffA.phone, Otp: code})
	}
	wrong := "000000"
	if otp == wrong {
		wrong = "111111"
	}
	e.expect(verify(wrong), http.StatusBadRequest, shared.CodeOtpInvalid)
	e.expect(verify("12ab"), http.StatusBadRequest, shared.CodeValidationFailed)
	r := verify(otp)
	e.expect(r, http.StatusOK, "")
	var v api.VerifyOtpResponse
	r.json(t, &v)
	if v.ResetToken == "" || v.ExpiresIn != 600 {
		t.Fatalf("verify = %+v", v)
	}
	// OTP dùng một lần.
	e.expect(verify(otp), http.StatusBadRequest, shared.CodeOtpInvalid)

	reset := func(token, pw string) resp {
		return e.do(http.MethodPost, "/v1/auth/password/reset", "", nil, api.ResetPasswordRequest{ResetToken: token, NewPassword: pw})
	}
	e.expect(reset(v.ResetToken, "yeu"), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(reset("ma-gia", "MatKhauMoi9"), http.StatusBadRequest, shared.CodeOtpInvalid)
	e.expect(reset(v.ResetToken, "MatKhauMoi9"), http.StatusNoContent, "")
	e.expect(reset(v.ResetToken, "MatKhauKhac9"), http.StatusBadRequest, shared.CodeOtpInvalid)

	// FN-10 BR-03: máy khác phải đăng nhập lại; mật khẩu cũ hết dùng được.
	e.expect(e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: old.RefreshToken}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(e.do(http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: staffA.phone, Password: password}), http.StatusUnauthorized, shared.CodeInvalidCredentials)
	e.login(staffA.phone, "MatKhauMoi9")
}

func TestOTPExpiresAndLocksAfterWrongAttempts(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	forgot := func() {
		e.expect(e.do(http.MethodPost, "/v1/auth/password/forgot", "", nil, api.ForgotPasswordRequest{Login: managerA.phone}), http.StatusAccepted, "")
	}
	verify := func(code string) resp {
		return e.do(http.MethodPost, "/v1/auth/password/verify-otp", "", nil, api.VerifyOtpRequest{Login: managerA.email, Otp: code})
	}
	// Cho phép gửi lại ngay: lùi thời điểm tạo các lần trước quá 60 giây.
	allowResend := func() {
		if _, err := e.pool.Exec(ctx, `UPDATE password_reset SET created_at = created_at - interval '2 minutes'`); err != nil {
			t.Fatal(err)
		}
	}

	forgot()
	otp := e.mailer.lastOTP(t, managerA.email)
	wrong := "000000"
	if otp == wrong {
		wrong = "111111"
	}
	for range 5 {
		e.expect(verify(wrong), http.StatusBadRequest, shared.CodeOtpInvalid)
	}
	e.expect(verify(otp), http.StatusBadRequest, shared.CodeOtpInvalid) // sai 5 lần thì mã đúng cũng hết dùng được

	allowResend()
	forgot()
	otp = e.mailer.lastOTP(t, managerA.email)
	if _, err := e.pool.Exec(ctx, `UPDATE password_reset SET otp_expires_at = now() - interval '1 second' WHERE consumed_at IS NULL`); err != nil {
		t.Fatal(err)
	}
	e.expect(verify(otp), http.StatusBadRequest, shared.CodeOtpInvalid) // quá 5 phút

	// Xin mã mới thì mã cũ hết hiệu lực.
	allowResend()
	forgot()
	first := e.mailer.lastOTP(t, managerA.email)
	allowResend()
	forgot()
	second := e.mailer.lastOTP(t, managerA.email)
	if first != second {
		e.expect(verify(first), http.StatusBadRequest, shared.CodeOtpInvalid)
	}
	e.expect(verify(second), http.StatusOK, "")

	// Tối đa 5 lần gửi mỗi giờ: đã gửi 4 lần, lần 5 được, lần 6 bị chặn.
	if _, err := e.pool.Exec(ctx, `UPDATE password_reset SET created_at = now() - interval '5 minutes'`); err != nil {
		t.Fatal(err)
	}
	before := e.mailer.count()
	forgot()
	if e.mailer.count() != before+1 {
		t.Fatal("lần gửi thứ 5 trong giờ phải được gửi")
	}
	allowResend()
	before = e.mailer.count()
	forgot()
	if e.mailer.count() != before {
		t.Error("đã vượt 5 lần/giờ vẫn gửi email")
	}
}

func TestForgotPasswordWithoutSMTP(t *testing.T) {
	e := setup(t)
	e.mailer.enabled = false
	r := e.do(http.MethodPost, "/v1/auth/password/forgot", "", nil, api.ForgotPasswordRequest{Login: staffA.phone})
	e.expect(r, http.StatusServiceUnavailable, shared.CodeEmailUnavailable)
}

func TestOtpSwitch(t *testing.T) {
	e := setup(t)
	adm := e.login(admin.phone, password).AccessToken
	mA := e.login(managerA.phone, password).AccessToken
	settings := func() bool {
		r := e.do(http.MethodGet, "/v1/auth/settings", "", nil, nil)
		e.expect(r, http.StatusOK, "")
		var s api.AuthSettings
		r.json(t, &s)
		return s.OtpEnabled
	}
	if !settings() {
		t.Fatal("công tắc OTP mặc định phải Bật (FN-08 BR-04)")
	}
	set := func(token string, body any) resp {
		return e.do(http.MethodPut, "/v1/admin/settings/otp", token, nil, body)
	}
	// Chỉ Admin đổi được, phải có lý do.
	e.expect(set(mA, api.SetOtpEnabledRequest{Enabled: false, Reason: "thử"}), http.StatusForbidden, shared.CodeForbidden)
	e.expect(set("", api.SetOtpEnabledRequest{Enabled: false, Reason: "thử"}), http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.expect(set(adm, api.SetOtpEnabledRequest{Enabled: false, Reason: "  "}), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(set(adm, api.SetOtpEnabledRequest{Enabled: false, Reason: "Cho HTX dùng thử"}), http.StatusOK, "")
	if settings() {
		t.Fatal("đã tắt mà vẫn Bật")
	}
	// Tắt thì quên mật khẩu bằng OTP tạm ẩn (FN-08 BR-05).
	e.expect(e.do(http.MethodPost, "/v1/auth/password/forgot", "", nil, api.ForgotPasswordRequest{Login: staffA.phone}), http.StatusForbidden, shared.CodeOtpDisabled)
	if e.mailer.count() != 0 {
		t.Error("công tắc Tắt vẫn gửi email")
	}
	var reason string
	if err := e.pool.QueryRow(context.Background(),
		`SELECT reason FROM audit_log WHERE action = 'setting.otp_enabled' AND user_id = $1`, admin.id).Scan(&reason); err != nil || reason != "Cho HTX dùng thử" {
		t.Errorf("audit_log = %q, %v", reason, err)
	}
	// Bật lại kèm "Yêu cầu đổi mật khẩu ở lần đăng nhập tới": chỉ tài khoản Admin đặt mật khẩu lúc Tắt (FN-08 luồng phụ).
	if _, err := e.pool.Exec(context.Background(), `UPDATE "user" SET activation = 'admin_set' WHERE id = $1`, staffA.id); err != nil {
		t.Fatal(err)
	}
	e.expect(set(adm, api.SetOtpEnabledRequest{Enabled: true, Reason: "Hết dùng thử", RequirePasswordChange: ptr(true)}), http.StatusOK, "")
	var staffMust, managerMust bool
	if err := e.pool.QueryRow(context.Background(), `
SELECT (SELECT must_change_password FROM "user" WHERE id = $1), (SELECT must_change_password FROM "user" WHERE id = $2)`,
		staffA.id, managerA.id).Scan(&staffMust, &managerMust); err != nil || !staffMust || managerMust {
		t.Errorf("bắt đổi mật khẩu: cán bộ %v, quản lý %v, %v", staffMust, managerMust, err)
	}
}

// acceptTerms ghi HTX đã đồng ý điều khoản giữ chỗ (FN-12 B1) để thử các route ghi.
func acceptTerms(t *testing.T, pool *pgxpool.Pool, htxID, userID uuid.UUID) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
SELECT $3, $1, $2, version, now() FROM terms_version ORDER BY published_at DESC LIMIT 1`, htxID, userID, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
}

// Đổi mật khẩu tạm không cần mật khẩu hiện tại chỉ khi vừa đăng nhập (trong 30 phút); access token cũ hơn thì phải
// nhập mật khẩu hiện tại.
func TestTemporaryPasswordSkipOnlyAfterFreshLogin(t *testing.T) {
	e := setup(t)
	login := e.login(tempUser.phone, password)
	e.oldPasswordLogin(tempUser.id)
	r := e.do(http.MethodPost, "/v1/auth/password/change", login.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauMoi9", DeviceId: ptr("may-moi")})
	e.expect(r, http.StatusBadRequest, shared.CodeValidationFailed)
	var b struct {
		Details []api.FieldError `json:"details"`
	}
	r.json(t, &b)
	if len(b.Details) != 1 || b.Details[0].Path != "currentPassword" || b.Details[0].Message != "Chưa nhập mật khẩu hiện tại" {
		t.Fatalf("lỗi đổi mật khẩu khi đăng nhập đã cũ: %s", r.body)
	}
	// Nhập mật khẩu tạm thì vẫn đổi được.
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", login.AccessToken, nil,
		api.ChangePasswordRequest{CurrentPassword: ptr(password), NewPassword: "MatKhauMoi9", DeviceId: ptr("may-moi")}), http.StatusOK, "")

	// Đăng nhập lại (vừa xong) với tài khoản mật khẩu tạm khác: bỏ qua mật khẩu hiện tại được.
	if _, err := e.pool.Exec(context.Background(), `UPDATE "user" SET must_change_password = true WHERE id = $1`, tempUser.id); err != nil {
		t.Fatal(err)
	}
	fresh := e.login(tempUser.phone, "MatKhauMoi9")
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", fresh.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauMoi10", DeviceId: ptr("may-moi")}), http.StatusOK, "")
}

// Admin đặt lại mật khẩu để chặn người đang giữ tài khoản: access token cấp trước đó còn hạn nhưng không được đặt mật khẩu
// mới khi không biết mật khẩu tạm, kể cả sau khi chủ tài khoản vừa đăng nhập bằng mật khẩu tạm.
func TestOldTokenCannotReplaceTemporaryPassword(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	// Như account.resetPasswords: mật khẩu tạm mới, bật cờ đổi mật khẩu, thu hồi mọi phiên.
	reset := func(temp string) {
		t.Helper()
		hash, err := auth.HashPassword(temp)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE "user" SET password_hash = $2, must_change_password = true WHERE id = $1`, staffA.id, hash); err != nil {
			t.Fatal(err)
		}
		if _, err := e.pool.Exec(ctx, `UPDATE refresh_session SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, staffA.id); err != nil {
			t.Fatal(err)
		}
	}
	denied := func(name, token string) {
		t.Helper()
		r := e.do(http.MethodPost, "/v1/auth/password/change", token, nil, api.ChangePasswordRequest{NewPassword: "KeXauDat99"})
		if r.code != http.StatusBadRequest || r.errCode(t) != shared.CodeValidationFailed {
			t.Fatalf("%s: muốn 400, có %d %s", name, r.code, r.body)
		}
	}
	old := e.login(staffA.phone, password)
	reset("MatKhauTam1")
	denied("token trước khi đặt lại", old.AccessToken)

	firstTemp := e.login(staffA.phone, "MatKhauTam1")
	denied("token cũ sau khi chủ tài khoản đăng nhập", old.AccessToken)
	reset("MatKhauTam2")
	denied("token của mật khẩu tạm lần trước", firstTemp.AccessToken)

	// Chủ tài khoản đăng nhập bằng mật khẩu tạm mới: đổi được, không phải nhập lại.
	owner := e.login(staffA.phone, "MatKhauTam2")
	denied("token của mật khẩu tạm lần trước, chủ đã đăng nhập", firstTemp.AccessToken)
	// Làm mới phiên khi chưa đổi mật khẩu: token mới vẫn đổi được.
	r := e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: owner.RefreshToken})
	e.expect(r, http.StatusOK, "")
	var renewed api.LoginResponse
	r.json(t, &renewed)
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", renewed.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauMoi9"}), http.StatusOK, "")
}

// Bật lại OTP kèm bắt đổi mật khẩu không thu hồi phiên: token đang dùng (cấp trước khi bật) vẫn phải nhập mật
// khẩu hiện tại.
func TestRequiredChangeKeepsCurrentPasswordForRunningSession(t *testing.T) {
	e := setup(t)
	login := e.login(staffA.phone, password)
	if _, err := e.pool.Exec(context.Background(), `UPDATE "user" SET must_change_password = true WHERE id = $1`, staffA.id); err != nil {
		t.Fatal(err)
	}
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", login.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauMoi9"}), http.StatusBadRequest, shared.CodeValidationFailed)
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", login.AccessToken, nil,
		api.ChangePasswordRequest{CurrentPassword: ptr(password), NewPassword: "MatKhauMoi9"}), http.StatusOK, "")
}

// oldPasswordLogin lùi mốc đăng nhập bằng mật khẩu của tài khoản và mọi phiên của nó quá TempPasswordWindow.
func (e *env) oldPasswordLogin(userID uuid.UUID) {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE "user" SET last_login_at = now() - interval '31 minutes' WHERE id = $1`, userID); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx,
		`UPDATE refresh_session SET password_login_at = now() - interval '31 minutes' WHERE user_id = $1`, userID); err != nil {
		e.t.Fatal(err)
	}
}

// Lỗi đã sửa: Admin bật OTP kèm bắt đổi mật khẩu (không thu hồi phiên). Phiên đăng nhập từ lâu làm mới token thì token
// mới mang cờ phải đổi mật khẩu; tài khoản vừa có lần đăng nhập khác cũng không được cho phiên cũ đó đổi mật khẩu mà
// không nhập mật khẩu hiện tại (người giữ refresh token cũ chiếm được tài khoản).
func TestOldSessionRefreshedAfterRequiredChangeNeedsCurrentPassword(t *testing.T) {
	e := setup(t)
	old := e.login(staffA.phone, password)
	e.oldPasswordLogin(staffA.id)
	if _, err := e.pool.Exec(context.Background(), `UPDATE "user" SET must_change_password = true WHERE id = $1`, staffA.id); err != nil {
		t.Fatal(err)
	}
	r := e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: old.RefreshToken})
	e.expect(r, http.StatusOK, "")
	var renewed api.LoginResponse
	r.json(t, &renewed)
	if !renewed.User.MustChangePassword {
		t.Fatal("token làm mới phải mang cờ đổi mật khẩu")
	}
	// Chủ tài khoản vừa đăng nhập ở máy khác: mốc đăng nhập của tài khoản mới, nhưng phiên cũ vẫn là đăng nhập cũ.
	fresh := e.login(staffA.phone, password)
	r = e.do(http.MethodPost, "/v1/auth/password/change", renewed.AccessToken, nil, api.ChangePasswordRequest{NewPassword: "KeXauDat99"})
	e.expect(r, http.StatusBadRequest, shared.CodeValidationFailed)
	var b struct {
		Details []api.FieldError `json:"details"`
	}
	r.json(t, &b)
	if len(b.Details) != 1 || b.Details[0].Path != "currentPassword" {
		t.Fatalf("phiên cũ đổi mật khẩu không cần mật khẩu hiện tại: %s", r.body)
	}
	// Phiên vừa đăng nhập vẫn đổi được không cần nhập lại, kể cả sau khi làm mới token.
	r = e.do(http.MethodPost, "/v1/auth/refresh", "", nil, api.RefreshRequest{RefreshToken: fresh.RefreshToken})
	e.expect(r, http.StatusOK, "")
	var freshRenewed api.LoginResponse
	r.json(t, &freshRenewed)
	e.expect(e.do(http.MethodPost, "/v1/auth/password/change", freshRenewed.AccessToken, nil,
		api.ChangePasswordRequest{NewPassword: "MatKhauMoi9"}), http.StatusOK, "")
}

func expectRateLimited(t *testing.T, r resp, retry string) {
	t.Helper()
	if r.code != http.StatusTooManyRequests || r.errCode(t) != shared.CodeRateLimited {
		t.Fatalf("muốn 429 RATE_LIMITED, có %d %s", r.code, r.body)
	}
	if retry == "" {
		t.Error("thiếu Retry-After")
	}
}

// stretchedRateLimits là DefaultRateLimits giữ nguyên luật và số lượt, cửa sổ dài gấp 60 lần. Bộ đếm hồi một lượt
// sau mỗi window/limit (đăng nhập: 3 giây); các lần đăng nhập băm Argon2id, chạy -race trên CI mất hơn 3 giây, nên
// lượt hồi giữa chừng làm lần vượt giới hạn lọt qua (test lúc qua lúc hỏng). Cửa sổ dài thì một lượt hồi sau 3 phút.
func stretchedRateLimits() []httpserver.RateLimit {
	limits := httpserver.DefaultRateLimits()
	for i := range limits {
		limits[i].Window *= 60
	}
	return limits
}

// H6: dội đăng nhập từ một IP (mỗi lần băm Argon2id ~19 MiB) bị chặn sau giới hạn, kèm Retry-After.
func TestLoginRateLimitedPerIP(t *testing.T) {
	e := setupWith(t, setupOptions{rateLimits: stretchedRateLimits()})
	const ip = "198.51.100.7:5000"
	login := func(remote string) (resp, string) {
		req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0999999999","password":"x"}`))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remote
		w := httptest.NewRecorder()
		e.router.ServeHTTP(w, req)
		return resp{code: w.Code, body: w.Body.Bytes()}, w.Header().Get("Retry-After")
	}
	for i := range httpserver.LoginPerIPPerMinute {
		if r, _ := login(ip); r.code != http.StatusUnauthorized {
			t.Fatalf("lần %d: %d %s", i+1, r.code, r.body)
		}
	}
	r, retry := login(ip)
	expectRateLimited(t, r, retry)
	if r, _ := login("198.51.100.8:5000"); r.code != http.StatusUnauthorized {
		t.Errorf("IP khác bị chặn: %d", r.code)
	}
}

// H6: giới hạn theo tài khoản (SĐT chuẩn hóa) chặn dò mật khẩu từ nhiều IP.
func TestLoginAndForgotRateLimitedPerAccount(t *testing.T) {
	e := setupWith(t, setupOptions{accountLimits: true})
	ip := func(i int) string { return "203.0.113." + strconv.Itoa(i+1) + ":4000" }
	for i := range authmodule.LoginPerAccountPerMinute {
		r := e.doFrom(ip(i), http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: managerA.phone, Password: password})
		e.expect(r, http.StatusOK, "")
	}
	// Viết SĐT kiểu khác vẫn là cùng tài khoản.
	req := httptest.NewRequest(http.MethodPost, "/v1/auth/login", strings.NewReader(`{"phone":"0900 000.101","password":"`+password+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip(50)
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	expectRateLimited(t, resp{code: w.Code, body: w.Body.Bytes()}, w.Header().Get("Retry-After"))
	// Tài khoản khác không bị ảnh hưởng.
	r := e.doFrom(ip(51), http.MethodPost, "/v1/auth/login", "", nil, api.LoginRequest{Phone: staffA.phone, Password: password})
	e.expect(r, http.StatusOK, "")

	for i := range authmodule.ForgotPasswordPerAccount {
		r := e.doFrom(ip(i), http.MethodPost, "/v1/auth/password/forgot", "", nil, api.ForgotPasswordRequest{Login: staffA.email})
		e.expect(r, http.StatusAccepted, "")
	}
	r = e.doFrom(ip(60), http.MethodPost, "/v1/auth/password/forgot", "", nil,
		api.ForgotPasswordRequest{Login: strings.ToUpper(staffA.email)})
	if r.code != http.StatusTooManyRequests || r.errCode(t) != shared.CodeRateLimited {
		t.Fatalf("quên mật khẩu lần %d: %d %s", authmodule.ForgotPasswordPerAccount+1, r.code, r.body)
	}
}
