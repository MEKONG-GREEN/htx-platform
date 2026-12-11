//go:build integration

package account_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/account"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA        = uuid.MustParse("0193b000-0000-7000-8000-00000000000a")
	htxB        = uuid.MustParse("0193b000-0000-7000-8000-00000000000b")
	adminID     = uuid.MustParse("0193b000-0000-7000-8000-000000000301")
	lockedAdmin = uuid.MustParse("0193b000-0000-7000-8000-000000000302")
	managerID   = uuid.MustParse("0193b000-0000-7000-8000-000000000101")
	staffID     = uuid.MustParse("0193b000-0000-7000-8000-000000000102")
	managerB    = uuid.MustParse("0193b000-0000-7000-8000-000000000201")
)

var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

// fakeMailer giữ email đã gửi; fail = true thì mọi lần gửi lỗi.
type fakeMailer struct {
	mu   sync.Mutex
	sent []mail.Message
	fail bool
}

func (m *fakeMailer) Enabled() bool { return true }

func (m *fakeMailer) Send(_ context.Context, msg mail.Message) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("smtp hỏng")
	}
	m.sent = append(m.sent, msg)
	return nil
}

type env struct {
	t                             *testing.T
	pool                          *pgxpool.Pool
	router                        http.Handler
	mailer                        *fakeMailer
	admin, manager, staff, locked string
	sign                          func(id uuid.UUID) string
}

// setupOptions thay bộ gửi email và thời gian chờ gửi email (mặc định fakeMailer, 20 giây).
type setupOptions struct {
	mailer   mail.Sender
	mailWait time.Duration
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	// HTX A bật mọi module trừ report; HTX B chỉ bật module lõi.
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT $1, m, m <> 'report', now() FROM unnest(enum_range(NULL::module_key)) AS m`, htxA)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT $1, m, m IN ('plan', 'diary', 'inventory'), now() FROM unnest(enum_range(NULL::module_key)) AS m`, htxB)
	user := func(id uuid.UUID, phone, name string, admin bool, status string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, $5, now())`, id, name, phone, admin, status)
	}
	user(adminID, "0900000301", "Admin", true, "active")
	user(lockedAdmin, "0900000302", "Admin đã khóa", true, "inactive")
	user(managerID, "0900000101", "Quản lý A", false, "active")
	user(staffID, "0900000102", "Cán bộ A", false, "active")
	user(managerB, "0900000201", "Quản lý B", false, "active")
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff'), ($6, $7, $8, 'manager')`,
		uuid.Must(uuid.NewV7()), managerID, htxA, uuid.Must(uuid.NewV7()), staffID, uuid.Must(uuid.NewV7()), managerB, htxB)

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
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	r := httpserver.NewRouter(httpserver.Options{Logger: logger})
	requireUser, requireAdmin := auth.RequireUser(tokens), access.NewGuard(pool).RequirePlatformAdmin()
	clock := func() time.Time { return now }
	h := htx.New(pool, clock)
	h.Register(r, requireUser, requireAdmin)
	mailer := &fakeMailer{}
	var sender mail.Sender = mailer
	if opts.mailer != nil {
		sender = opts.mailer
	}
	account.New(account.Deps{Pool: pool, Htx: h.Service(), Mailer: sender, Logger: logger, Now: clock, MailWait: opts.mailWait}).
		Register(r, requireUser, requireAdmin)
	// Route nghiệp vụ giả để kiểm quyền đã cấp có hiệu lực với người dùng HTX (FN-07 AC-01, AC-02).
	guard := access.NewGuard(pool)
	probe := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	r.GET("/v1/test/sales", requireUser, guard.Require(shared.ModuleSales, shared.LevelView), probe)
	r.POST("/v1/test/sales", requireUser, guard.Require(shared.ModuleSales, shared.LevelEdit), probe)
	r.GET("/v1/test/plan", requireUser, guard.Require(shared.ModulePlan, shared.LevelView), probe)
	return &env{
		t: t, pool: pool, router: r, mailer: mailer, sign: func(id uuid.UUID) string { return sign(id, false) },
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

// setOtp đổi công tắc OTP thẳng trong DB (route đổi công tắc thuộc module auth).
func (e *env) setOtp(on bool) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), `UPDATE system_setting SET otp_enabled = $1 WHERE id`, on); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) hash(id uuid.UUID) string {
	e.t.Helper()
	var h string
	if err := e.pool.QueryRow(context.Background(), `SELECT password_hash FROM "user" WHERE id = $1`, id).Scan(&h); err != nil {
		e.t.Fatal(err)
	}
	return h
}

func (e *env) passwordWorks(id uuid.UUID, pw string) bool {
	e.t.Helper()
	ok, err := auth.VerifyPassword(e.hash(id), pw)
	if err != nil {
		e.t.Fatal(err)
	}
	return ok
}

func ptr[T any](v T) *T { return &v }

func staffInput(phone string) api.AccountInput {
	return api.AccountInput{
		FullName: "Cán Bộ Mới", Phone: phone, Email: ptr("can.bo.moi@example.vn"), Role: api.AccountRoleStaff,
		HtxId: &htxA, Position: ptr(api.PositionStorekeeper),
	}
}

func TestOnlyActivePlatformAdmin(t *testing.T) {
	e := setup(t)
	id := managerID.String()
	for _, tok := range []string{e.manager, e.staff, e.locked} {
		e.fail(http.MethodGet, "/v1/admin/accounts?htxId="+htxA.String(), tok, nil, http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPost, "/v1/admin/accounts", tok, staffInput("0911111111"), http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPut, "/v1/admin/accounts/"+id+"/status", tok, api.StatusInput{Status: api.RecordStatusInactive},
			http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPost, "/v1/admin/accounts/reset-password", tok, api.ResetPasswordsInput{AccountIds: []uuid.UUID{managerID}},
			http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodGet, "/v1/admin/settings/otp/history", tok, nil, http.StatusForbidden, shared.CodeForbidden)
	}
}

func TestCreateWithOtpOnSendsTempPassword(t *testing.T) {
	e := setup(t)
	in := staffInput("0911 111 111")
	in.Email = nil
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["email"] == "" {
		t.Errorf("công tắc Bật mà thiếu email: %v", errs)
	}
	var out api.AccountCreated
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, staffInput("0911 111 111"), &out)
	a := out.Account
	if !out.EmailSent || out.Password != nil || a.Phone != "0911111111" || !a.MustChangePassword ||
		a.Activation == nil || *a.Activation != api.ActivationEmail || a.ActivationEmailFailed {
		t.Fatalf("kết quả tạo: %+v", out)
	}
	// Chức vụ thủ kho gợi ý quyền inventory edit, diary view (shared.json).
	if a.Permissions["inventory"] != api.PermissionLevelEdit || a.Permissions["diary"] != api.PermissionLevelView || len(a.Permissions) != 2 {
		t.Errorf("quyền gợi ý: %v", a.Permissions)
	}
	if len(e.mailer.sent) != 1 || e.mailer.sent[0].To != "can.bo.moi@example.vn" {
		t.Fatalf("email: %+v", e.mailer.sent)
	}
	body := e.mailer.sent[0].Body
	i := strings.Index(body, "Mật khẩu tạm: ")
	pw := strings.TrimSpace(strings.SplitN(body[i+len("Mật khẩu tạm: "):], "\n", 2)[0])
	if !e.passwordWorks(a.Id, pw) || !strings.Contains(body, "0911111111") {
		t.Errorf("mật khẩu trong email không đăng nhập được: %q", body)
	}
	// Không ghi mật khẩu vào audit_log.
	var leaked bool
	if err := e.pool.QueryRow(context.Background(),
		`SELECT EXISTS (SELECT 1 FROM audit_log WHERE after::text LIKE '%' || $1 || '%' OR after::text LIKE '%password_hash%')`, pw).Scan(&leaked); err != nil || leaked {
		t.Errorf("audit_log chứa mật khẩu: %v %v", leaked, err)
	}
	// AC-01: tài khoản hiện ở tab Người dùng của HTX.
	var l api.AccountList
	e.ok(http.MethodGet, "/v1/admin/accounts?htxId="+htxA.String(), http.StatusOK, nil, &l)
	if l.Total != 3 || l.Counts.All != 3 {
		t.Errorf("tab Người dùng HTX A: %+v", l)
	}
}

func TestCreateWithOtpOffReturnsPasswordOnce(t *testing.T) {
	e := setup(t)
	e.setOtp(false)
	in := staffInput("0922222222")
	in.Email = nil
	in.Password = ptr("abc")
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["password"] == "" {
		t.Errorf("mật khẩu yếu: %v", errs)
	}
	in.Password = ptr("matkhau123")
	var out api.AccountCreated
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, in, &out)
	if out.EmailSent || out.Password == nil || *out.Password != "matkhau123" || !out.Account.MustChangePassword ||
		*out.Account.Activation != api.ActivationAdminSet || len(e.mailer.sent) != 0 {
		t.Fatalf("công tắc Tắt: %+v, email %d", out, len(e.mailer.sent))
	}
	// Bỏ trống mật khẩu: hệ thống tạo ngẫu nhiên, có chữ và số.
	in = staffInput("0933333333")
	in.Email = nil
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, in, &out)
	if out.Password == nil || len(auth.CheckNewPassword("p", *out.Password)) > 0 || !e.passwordWorks(out.Account.Id, *out.Password) {
		t.Errorf("mật khẩu ngẫu nhiên: %v", out.Password)
	}
}

func TestCreateValidation(t *testing.T) {
	e := setup(t)
	// Trùng SĐT: báo tên và HTX của người đang dùng.
	errs := e.invalid(http.MethodPost, "/v1/admin/accounts", staffInput("0900000101"))
	if errs["phone"] != "Số này đã là người dùng Quản lý A (HTX HTX Thử A)" {
		t.Errorf("trùng SĐT: %v", errs)
	}
	// Quyền trên module HTX chưa bật (report), mức lạ.
	in := staffInput("0944444444")
	in.Permissions = &api.PermissionGrants{"report": api.PermissionLevelView, "plan": "rac"}
	errs = e.invalid(http.MethodPost, "/v1/admin/accounts", in)
	if errs["permissions.report"] != "HTX chưa bật module này" || errs["permissions.plan"] == "" {
		t.Errorf("quyền: %v", errs)
	}
	// Chưa cấp quyền module nào.
	in.Permissions = &api.PermissionGrants{"plan": api.PermissionLevelNone}
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["permissions"] != "Chọn ít nhất một module được xem hoặc nhập" {
		t.Errorf("không quyền: %v", errs)
	}
	// Chức vụ khác không gợi ý quyền nào.
	in = staffInput("0944444444")
	in.Position = ptr(api.PositionOther)
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["permissions"] == "" {
		t.Errorf("chức vụ khác: %v", errs)
	}
	// Vai trò HTX phải chọn HTX; thiếu vai trò.
	in = staffInput("0944444444")
	in.HtxId = nil
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["htxId"] == "" {
		t.Errorf("thiếu HTX: %v", errs)
	}
	in.Role = ""
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["role"] != "Chọn một vai trò" {
		t.Errorf("thiếu vai trò: %v", errs)
	}
	// Quyền gợi ý chỉ lấy module HTX đã bật: HTX B chỉ bật lõi.
	in = staffInput("0955555555")
	in.Email = ptr("b@example.vn")
	in.HtxId = &htxB
	in.Position = ptr(api.PositionAccountant)
	var out api.AccountCreated
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, in, &out)
	if len(out.Account.Permissions) != 1 || out.Account.Permissions["inventory"] != api.PermissionLevelEdit {
		t.Errorf("quyền gợi ý HTX B: %v", out.Account.Permissions)
	}
	// Trùng email.
	in = staffInput("0966666666")
	in.Email = ptr("B@Example.vn")
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); !strings.HasPrefix(errs["email"], "Email này đã dùng cho tài khoản Cán Bộ Mới") {
		t.Errorf("trùng email: %v", errs)
	}
}

func TestLastManagerAndLock(t *testing.T) {
	e := setup(t)
	path := "/v1/admin/accounts/" + managerID.String()
	e.fail(http.MethodPut, path+"/status", e.admin, api.StatusInput{Status: api.RecordStatusInactive}, http.StatusConflict, shared.CodeLastManager)
	e.fail(http.MethodPut, path, e.admin, api.AccountUpdate{FullName: "Quản lý A", Role: api.AccountRoleStaff,
		Permissions: &api.PermissionGrants{"plan": api.PermissionLevelView}}, http.StatusConflict, shared.CodeLastManager)
	// Không đổi giữa Admin và vai trò HTX.
	if errs := e.invalid(http.MethodPut, path, api.AccountUpdate{FullName: "Quản lý A", Role: api.AccountRoleAdmin}); errs["role"] == "" {
		t.Errorf("đổi sang Admin: %v", errs)
	}
	// Admin không tự khóa mình.
	if errs := e.invalid(http.MethodPut, "/v1/admin/accounts/"+adminID.String()+"/status", api.StatusInput{Status: api.RecordStatusInactive}); errs["status"] == "" {
		t.Errorf("tự khóa: %v", errs)
	}

	// Nâng Cán bộ lên Quản lý: quyền tính theo vai trò, bảng quyền bị xóa.
	var a api.Account
	e.ok(http.MethodPut, "/v1/admin/accounts/"+staffID.String(), http.StatusOK, api.AccountUpdate{FullName: "Cán bộ A", Role: api.AccountRoleManager}, &a)
	if a.Role != api.AccountRoleManager || len(a.Permissions) != 0 || a.EffectivePermissions["sales"] != api.PermissionLevelEdit ||
		a.EffectivePermissions["report"] != "" {
		t.Errorf("sau khi nâng: %+v", a)
	}
	// Giờ khóa được Quản lý A; phiên đăng nhập bị thu hồi.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO refresh_session (id, user_id, device_id, token_hash, expires_at) VALUES ($1, $2, 'may', 'h', now() + interval '1 day')`,
		uuid.Must(uuid.NewV7()), managerID); err != nil {
		t.Fatal(err)
	}
	e.ok(http.MethodPut, path+"/status", http.StatusOK, api.StatusInput{Status: api.RecordStatusInactive}, &a)
	var live int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM refresh_session WHERE user_id = $1 AND revoked_at IS NULL`, managerID).Scan(&live); err != nil || live != 0 {
		t.Errorf("phiên còn sống: %d %v", live, err)
	}
	var l api.AccountList
	e.ok(http.MethodGet, "/v1/admin/accounts?htxId="+htxA.String()+"&status=inactive", http.StatusOK, nil, &l)
	if l.Total != 1 || l.Items[0].Id != managerID || l.Counts.Active != 1 {
		t.Errorf("lọc đã khóa: %+v", l)
	}
	// Quản lý còn lại (Cán bộ A vừa nâng) không hạ được.
	e.fail(http.MethodPut, "/v1/admin/accounts/"+staffID.String(), e.admin, api.AccountUpdate{FullName: "Cán bộ A", Role: api.AccountRoleStaff,
		Permissions: &api.PermissionGrants{"plan": api.PermissionLevelView}}, http.StatusConflict, shared.CodeLastManager)
}

func TestUpdateKeepsPermissionsWhenOmitted(t *testing.T) {
	e := setup(t)
	path := "/v1/admin/accounts/" + staffID.String()
	var a api.Account
	e.ok(http.MethodPut, path, http.StatusOK, api.AccountUpdate{FullName: "Cán bộ A", Email: ptr("a@example.vn"), Role: api.AccountRoleStaff,
		Permissions: &api.PermissionGrants{"sales": api.PermissionLevelEdit, "plan": api.PermissionLevelView}}, &a)
	e.ok(http.MethodPut, path, http.StatusOK, api.AccountUpdate{FullName: "Cán bộ A đổi tên", Email: ptr("a@example.vn"), Role: api.AccountRoleStaff}, &a)
	if a.FullName != "Cán bộ A đổi tên" || len(a.Permissions) != 2 || a.EffectivePermissions["plan"] != api.PermissionLevelView {
		t.Errorf("giữ quyền: %+v", a)
	}
	// Công tắc Bật: sửa mà xóa email thì chặn.
	if errs := e.invalid(http.MethodPut, path, api.AccountUpdate{FullName: "Cán bộ A", Role: api.AccountRoleStaff}); errs["email"] == "" {
		t.Errorf("xóa email khi Bật: %v", errs)
	}
}

func TestResetPasswordsAndResend(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE "user" SET failed_login_count = 3, locked_until = now() + interval '5 minutes' WHERE id = $1`, staffID); err != nil {
		t.Fatal(err)
	}
	// Công tắc Tắt: mật khẩu chung, trả một lần; là mật khẩu tạm nên lần đầu phải đổi.
	e.setOtp(false)
	var res api.PasswordResults
	e.ok(http.MethodPost, "/v1/admin/accounts/reset-password", http.StatusOK,
		api.ResetPasswordsInput{AccountIds: []uuid.UUID{staffID, managerID, staffID}, Password: ptr("chung12345")}, &res)
	if len(res.Items) != 2 || res.Items[0].Password == nil || *res.Items[0].Password != "chung12345" || !e.passwordWorks(staffID, "chung12345") {
		t.Fatalf("đặt lại khi Tắt: %+v", res)
	}
	var failed int
	if err := e.pool.QueryRow(ctx, `SELECT failed_login_count FROM "user" WHERE id = $1 AND locked_until IS NULL`, staffID).Scan(&failed); err != nil || failed != 0 {
		t.Errorf("chưa xóa đếm sai: %d %v", failed, err)
	}
	var mustChange bool
	if err := e.pool.QueryRow(ctx, `SELECT must_change_password FROM "user" WHERE id = $1`, staffID).Scan(&mustChange); err != nil || !mustChange {
		t.Errorf("đặt lại khi Tắt chưa bắt đổi mật khẩu: %v %v", mustChange, err)
	}
	e.fail(http.MethodPost, "/v1/admin/accounts/"+staffID.String()+"/resend-activation", e.admin, nil, http.StatusForbidden, shared.CodeOtpDisabled)
	e.fail(http.MethodPost, "/v1/admin/accounts/reset-password", e.admin,
		api.ResetPasswordsInput{AccountIds: []uuid.UUID{uuid.Must(uuid.NewV7())}}, http.StatusNotFound, shared.CodeNotFound)

	// Công tắc Bật, tài khoản chưa có email: chặn.
	e.setOtp(true)
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts/reset-password", api.ResetPasswordsInput{AccountIds: []uuid.UUID{staffID}}); errs["accountIds"] == "" {
		t.Errorf("thiếu email: %v", errs)
	}
	// Gửi email lỗi: ghi lại để Admin gửi lại.
	var out api.AccountCreated
	e.mailer.fail = true
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, staffInput("0977777777"), &out)
	if out.EmailSent || !out.Account.ActivationEmailFailed {
		t.Fatalf("gửi lỗi: %+v", out)
	}
	e.mailer.fail = false
	var r api.PasswordResult
	e.ok(http.MethodPost, "/v1/admin/accounts/"+out.Account.Id.String()+"/resend-activation", http.StatusOK, nil, &r)
	var a api.Account
	e.ok(http.MethodGet, "/v1/admin/accounts/"+out.Account.Id.String(), http.StatusOK, nil, &a)
	if !r.EmailSent || r.Password != nil || a.ActivationEmailFailed || !a.MustChangePassword || len(e.mailer.sent) != 1 {
		t.Errorf("gửi lại: %+v %+v", r, a)
	}
}

func TestOtpHistoryAndRequireChange(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	_, err := e.pool.Exec(ctx, `
INSERT INTO audit_log (user_id, action, entity, entity_id, reason, before, after, created_at) VALUES
  ($1, 'setting.otp_enabled', 'system_setting', 'otp_enabled', 'Cho dùng thử', '{"otpEnabled": true}', '{"otpEnabled": false}', now() - interval '1 day'),
  ($1, 'setting.otp_enabled', 'system_setting', 'otp_enabled', 'Hết dùng thử', '{"otpEnabled": false}', '{"otpEnabled": true}', now())`, adminID)
	if err != nil {
		t.Fatal(err)
	}
	var h api.OtpSettingHistory
	e.ok(http.MethodGet, "/v1/admin/settings/otp/history", http.StatusOK, nil, &h)
	if len(h.Items) != 2 || !h.Items[0].Enabled || *h.Items[0].Reason != "Hết dùng thử" || *h.Items[0].ChangedBy != "Admin" {
		t.Errorf("lịch sử: %+v", h)
	}
}

func TestListAccounts(t *testing.T) {
	e := setup(t)
	var l api.AccountList
	e.ok(http.MethodGet, "/v1/admin/accounts?role=admin", http.StatusOK, nil, &l)
	if l.Total != 2 || l.Items[0].HtxId != nil {
		t.Errorf("lọc Admin: %+v", l)
	}
	e.ok(http.MethodGet, "/v1/admin/accounts?q="+url.QueryEscape("quản lý b"), http.StatusOK, nil, &l)
	if l.Total != 1 || *l.Items[0].HtxName != "HTX Thử B" || l.Items[0].EffectivePermissions["plan"] != api.PermissionLevelEdit ||
		l.Items[0].EffectivePermissions["sales"] != "" {
		t.Errorf("tìm theo tên: %+v", l)
	}
	e.invalid(http.MethodGet, "/v1/admin/accounts?htxId=rac", nil)
}

// accessLogs đếm dòng nhật ký truy cập Admin cho một đối tượng.
func (e *env) accessLogs(entity string, id uuid.UUID) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log
	  WHERE action = 'access.view' AND entity = $1 AND entity_id = $2 AND user_id = $3`, entity, id.String(), adminID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// createViewer tạo Cán bộ HTX A chỉ có quyền Xem module sales, Không với mọi module khác.
func (e *env) createViewer() api.Account {
	e.t.Helper()
	e.setOtp(false)
	in := staffInput("0912000001")
	in.Password = ptr("matkhau123")
	in.Permissions = &api.PermissionGrants{"sales": api.PermissionLevelView, "plan": api.PermissionLevelNone}
	var out api.AccountCreated
	e.ok(http.MethodPost, "/v1/admin/accounts", http.StatusCreated, in, &out)
	return out.Account
}

func (e *env) status(method, path string, id uuid.UUID) int {
	e.t.Helper()
	return e.do(method, path, e.sign(id), nil, access.HtxHeader, htxA.String()).code
}

// FN-07 AC-01: người dùng chỉ thấy các module được cấp Xem/Nhập trong module HTX đã bật.
func TestFN07AC01OnlySeesGrantedEnabledModules(t *testing.T) {
	e := setup(t)
	a := e.createViewer()
	if len(a.EffectivePermissions) != 1 || a.EffectivePermissions["sales"] != api.PermissionLevelView {
		t.Errorf("quyền hiệu lực = %v, muốn chỉ sales: view", a.EffectivePermissions)
	}
	if c := e.status(http.MethodGet, "/v1/test/sales", a.Id); c != http.StatusNoContent {
		t.Errorf("module được Xem: %d", c)
	}
	if c := e.status(http.MethodGet, "/v1/test/plan", a.Id); c != http.StatusForbidden {
		t.Errorf("module quyền Không vẫn vào được: %d", c)
	}
	// Module HTX chưa bật (report) không cấp được.
	in := staffInput("0912000002")
	in.Permissions = &api.PermissionGrants{"report": api.PermissionLevelView}
	if errs := e.invalid(http.MethodPost, "/v1/admin/accounts", in); errs["permissions.report"] != "HTX chưa bật module này" {
		t.Errorf("cấp quyền module chưa bật: %v", errs)
	}
}

// FN-07 AC-02: người dùng quyền Xem không thêm/sửa/xóa được trong module đó.
func TestFN07AC02ViewCannotWrite(t *testing.T) {
	e := setup(t)
	a := e.createViewer()
	if c := e.status(http.MethodPost, "/v1/test/sales", a.Id); c != http.StatusForbidden {
		t.Errorf("quyền Xem vẫn ghi được: %d", c)
	}
}

// FN-08 AC-01: tài khoản tạo ở FN-08 có trong tab Người dùng của HTX (FN-07) và ngược lại.
func TestFN08AC01AccountsShowInHtxUsersTab(t *testing.T) {
	e := setup(t)
	a := e.createViewer()
	var l api.AccountList
	e.ok(http.MethodGet, "/v1/admin/accounts?htxId="+htxA.String(), http.StatusOK, nil, &l)
	ids := map[uuid.UUID]bool{}
	for _, it := range l.Items {
		ids[it.Id] = true
	}
	if !ids[a.Id] || !ids[staffID] || !ids[managerID] || ids[managerB] {
		t.Errorf("tab Người dùng HTX A = %v", ids)
	}
	e.ok(http.MethodGet, "/v1/admin/accounts", http.StatusOK, nil, &l)
	ids = map[uuid.UUID]bool{}
	for _, it := range l.Items {
		ids[it.Id] = true
	}
	if !ids[a.Id] || !ids[staffID] || !ids[managerB] || !ids[adminID] {
		t.Errorf("danh sách mọi tài khoản = %v", ids)
	}
}

// NĐ 13/2023: danh sách che SĐT, kể cả với Admin; xem chi tiết hiện đủ và ghi nhật ký truy cập.
func TestListMasksPhoneAndDetailIsLogged(t *testing.T) {
	e := setup(t)
	var l api.AccountList
	e.ok(http.MethodGet, "/v1/admin/accounts?q=0900000102", http.StatusOK, nil, &l)
	if l.Total != 1 || l.Items[0].Phone != "090****102" {
		t.Errorf("danh sách chưa che SĐT: %+v", l.Items)
	}
	if n := e.accessLogs("user", staffID); n != 0 {
		t.Errorf("xem danh sách đã ghi nhật ký chi tiết: %d", n)
	}
	var a api.Account
	e.ok(http.MethodGet, "/v1/admin/accounts/"+staffID.String(), http.StatusOK, nil, &a)
	if a.Phone != "0900000102" {
		t.Errorf("chi tiết SĐT = %q", a.Phone)
	}
	if n := e.accessLogs("user", staffID); n != 1 {
		t.Errorf("nhật ký truy cập = %d, muốn 1", n)
	}
}
