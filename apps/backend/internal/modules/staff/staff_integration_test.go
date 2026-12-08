//go:build integration

// Test e2e G5 (BRD v1.8 FN-13): hồ sơ Cán bộ HTX, thửa phụ trách, tổ và cách ly dữ liệu giữa các HTX. Route dựng như
// cmd/api.
package staff_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/staff"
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
	managerA = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193c000-0000-7000-8000-000000000102")
	managerB = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
	landLua  = uuid.MustParse("01938a00-0000-7000-8000-000000000001")
	p1       = uuid.MustParse("0193d000-0000-7000-8000-000000000001")
	p2       = uuid.MustParse("0193d000-0000-7000-8000-000000000002")
)

// now: 10:00 ngày 08/12/2026 giờ Việt Nam.
var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type env struct {
	t          *testing.T
	pool       *pgxpool.Pool
	router     http.Handler
	mA, sA, mB string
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
	exec(`INSERT INTO htx (id, name, registration_no, address, household_count, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', 42, now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', NULL, now())`, htxA, htxB)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, true, now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
		[]uuid.UUID{htxA, htxB})
	user := func(id uuid.UUID, phone, name string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', false, 'active', now())`, id, name, phone)
	}
	user(managerA, "0900000101", "Quản lý A")
	user(staffA, "0900000102", "Cán bộ A")
	user(managerB, "0900000201", "Quản lý B")
	staffMembership := uuid.Must(uuid.NewV7())
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff'), ($6, $7, $8, 'manager')`,
		uuid.Must(uuid.NewV7()), managerA, htxA, staffMembership, staffA, uuid.Must(uuid.NewV7()), managerB, htxB)
	// Cán bộ A: module Cán bộ HTX quyền Nhập.
	exec(`DELETE FROM user_permission WHERE membership_id = $1`, staffMembership)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'staff', 'edit')`, staffMembership)
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)
	exec(`INSERT INTO refresh_session (id, user_id, device_id, token_hash, expires_at) VALUES ($1, $2, 'may-1', 'hash-thu', now() + interval '1 day')`,
		uuid.Must(uuid.NewV7()), staffA)
	for i, p := range []uuid.UUID{p1, p2} {
		exec(`INSERT INTO parcel (id, htx_id, seq, code, name, land_type_id, area_ha, created_by, created_at, updated_by, updated_at)
		      VALUES ($1, $2, $3, $4, $5, $6, 10, $7, now(), $7, now())`, p, htxA, i+1, fmt.Sprintf("T%03d", i+1),
			fmt.Sprintf("Thửa %d", i+1), landLua, managerA)
	}

	secret := []byte("khoa-ky-token-cho-test-du-32-ky-tu!!")
	tokens, err := auth.NewTokens(secret, 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(id uuid.UUID) string {
		s, err := tokens.SignAccess(auth.Principal{UserID: id})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	nowFn := func() time.Time { return now }
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser := auth.RequireUser(tokens)
	cat := catalog.New(pool, nowFn)
	h := htx.New(pool, nowFn, cat.Service())
	prod := production.New(production.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Now: nowFn,
		Stocktakes: inventory.StocktakeChecker(pool)})
	staff.New(staff.Deps{Pool: pool, Htx: h.Service(), Plans: prod.Service(), Now: nowFn}).Register(r, requireUser, staff.Guards{
		View: guard.Require(shared.ModuleStaff, shared.LevelView), Edit: guard.Require(shared.ModuleStaff, shared.LevelEdit), Idempotency: idem,
	})
	return &env{t: t, pool: pool, router: r, mA: sign(managerA), sA: sign(staffA), mB: sign(managerB)}
}

type req struct {
	method, path, token string
	htx                 uuid.UUID
	write               bool
	body                any
}

func (e *env) send(q req) (int, []byte) {
	e.t.Helper()
	var rd io.Reader = strings.NewReader("")
	if q.body != nil {
		buf, err := json.Marshal(q.body)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(buf)
	}
	r := httptest.NewRequest(q.method, q.path, rd)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+q.token)
	r.Header.Set("X-Htx-Id", q.htx.String())
	if q.write {
		r.Header.Set("Idempotency-Key", uuid.Must(uuid.NewV7()).String())
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

func (e *env) ok(q req, status int, out any) {
	e.t.Helper()
	code, body := e.send(q)
	if code != status {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", q.method, q.path, code, status, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			e.t.Fatalf("body %q: %v", body, err)
		}
	}
}

type errBody struct {
	Code    shared.ErrorCode `json:"code"`
	Details json.RawMessage  `json:"details"`
}

func (e *env) fail(q req, status int, code shared.ErrorCode) json.RawMessage {
	e.t.Helper()
	c, body := e.send(q)
	var b errBody
	if err := json.Unmarshal(body, &b); err != nil {
		e.t.Fatalf("body %q: %v", body, err)
	}
	if c != status || b.Code != code {
		e.t.Fatalf("%s %s: %d %s, muốn %d %s: %s", q.method, q.path, c, b.Code, status, code, body)
	}
	return b.Details
}

func (e *env) invalid(q req) map[string]string {
	e.t.Helper()
	var fields []api.FieldError
	if err := json.Unmarshal(e.fail(q, http.StatusBadRequest, shared.CodeValidationFailed), &fields); err != nil {
		e.t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range fields {
		out[f.Path] = f.Message
	}
	return out
}

func post(path, token string, h uuid.UUID, body any) req {
	return req{method: http.MethodPost, path: path, token: token, htx: h, write: true, body: body}
}

func put(path, token string, h uuid.UUID, body any) req {
	return req{method: http.MethodPut, path: path, token: token, htx: h, write: true, body: body}
}

func get(path, token string, h uuid.UUID) req {
	return req{method: http.MethodGet, path: path, token: token, htx: h}
}

func ptr[T any](v T) *T { return &v }

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func input(name, phone, cccd string) api.StaffInput {
	return api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: name, Phone: ptr(phone), NationalId: ptr(cccd),
		Hamlet: ptr("Ấp 3"), CropAreaHa: ptr("2.0"), ParcelIds: []uuid.UUID{}}
}

func (e *env) create(token string, h uuid.UUID, in api.StaffInput) api.StaffProfile {
	e.t.Helper()
	var out api.StaffProfile
	e.ok(post("/v1/staff", token, h, in), http.StatusCreated, &out)
	return out
}

// FN-13 B3, B4, ngoại lệ, AC-01: thêm hồ sơ, mã CB-xxxx, trùng CCCD, SĐT trong một HTX bị chặn, khác HTX thì được.
func TestCreateUnique(t *testing.T) {
	e := setup(t)
	got := e.invalid(post("/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: " ", Phone: ptr("09"),
		NationalId: ptr("123"), CropAreaHa: ptr("abc"), ParcelIds: []uuid.UUID{}}))
	want := map[string]string{"fullName": "Nhập họ tên", "phone": "Số điện thoại phải đủ 10 số", "nationalId": "CCCD phải đủ 12 số",
		"cropAreaHa": "Diện tích không hợp lệ"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, muốn %q", k, got[k], v)
		}
	}
	if got := e.invalid(post("/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: "Thử", ParcelIds: []uuid.UUID{}})); got["phone"] != "Nhập số điện thoại" || got["nationalId"] != "Nhập số CCCD" {
		t.Errorf("thiếu SĐT, CCCD: %v", got)
	}

	// Diện tích không bắt buộc (cán bộ văn phòng).
	office := input("Nguyễn Văn Thử", "0911 000 001", "079000000001")
	office.CropAreaHa = nil
	a := e.create(e.mA, htxA, office)
	if a.Code != "CB-0001" || *a.Phone != "0911000001" || a.CropAreaHa != nil || a.Status != api.RecordStatusActive || a.HasAccount {
		t.Fatalf("hồ sơ: %+v", a)
	}
	b := e.create(e.sA, htxA, input("Trần Thị Mẫu", "0911000002", "079000000002"))
	if b.Code != "CB-0002" || *b.CropAreaHa != "2" {
		t.Fatalf("hồ sơ 2: %+v", b)
	}
	// AC-01: trùng CCCD trong một HTX.
	dup := input("Lê Văn Trùng", "0911000003", "079000000001")
	if got := e.invalid(post("/v1/staff", e.mA, htxA, dup))["nationalId"]; got != "Số này đã đăng ký ở cán bộ Nguyễn Văn Thử. Mỗi cán bộ chỉ một số." {
		t.Errorf("trùng CCCD: %q", got)
	}
	// Trùng SĐT cũng chặn.
	if got := e.invalid(post("/v1/staff", e.mA, htxA, input("Lê Văn Trùng", "0911000002", "079000000009")))["phone"]; !strings.Contains(got, "Trần Thị Mẫu") {
		t.Errorf("trùng SĐT: %q", got)
	}
	// Sửa sang CCCD của người khác cũng chặn.
	upd := input("Trần Thị Mẫu", "0911000002", "079000000001")
	if got := e.invalid(put("/v1/staff/"+b.Id.String(), e.mA, htxA, upd))["nationalId"]; got == "" {
		t.Error("sửa trùng CCCD không bị chặn")
	}
	// HTX khác được dùng cùng CCCD, SĐT; mã CB đếm riêng theo HTX.
	if other := e.create(e.mB, htxB, input("Hồ sơ HTX B", "0911000001", "079000000001")); other.Code != "CB-0001" {
		t.Errorf("mã HTX B: %s", other.Code)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'staff.create' AND htx_id = $1`, htxA); n != 2 {
		t.Errorf("audit staff.create: %d", n)
	}
	// audit_log không lưu SĐT, CCCD.
	if n := e.count(`SELECT count(*) FROM audit_log WHERE htx_id = $1 AND (after::text LIKE '%0911000001%' OR after::text LIKE '%079000000001%')`, htxA); n != 0 {
		t.Errorf("audit_log có SĐT, CCCD")
	}
}

// FN-13 B2, BR-04: danh sách che SĐT, tìm theo mã, tên, CCCD, SĐT, tab trạng thái, lọc ấp; chi tiết hiện đủ và ghi nhật
// ký truy cập.
func TestListAndDetail(t *testing.T) {
	e := setup(t)
	var empty api.StaffProfileList
	e.ok(get("/v1/staff", e.sA, htxA), http.StatusOK, &empty)
	if empty.AllCount != 0 || empty.DeclaredCount == nil || *empty.DeclaredCount != 42 {
		t.Fatalf("danh sách trống: %+v", empty)
	}
	a := e.create(e.mA, htxA, input("Nguyễn Văn Thử", "0911000001", "079000000001"))
	b := input("Trần Thị Mẫu", "0911000002", "079000000002")
	b.Hamlet = ptr("Ấp 5")
	e.create(e.mA, htxA, b)

	var list api.StaffProfileList
	e.ok(get("/v1/staff", e.sA, htxA), http.StatusOK, &list)
	if list.AllCount != 2 || list.ActiveCount != 2 || len(list.Items) != 2 || *list.Items[0].Phone != "091****001" ||
		strings.Join(list.Hamlets, ",") != "Ấp 3,Ấp 5" {
		t.Fatalf("danh sách: %+v", list)
	}
	for q, n := range map[string]int{"CB-0002": 1, "thử": 1, "000000002": 1, "0911": 2, "khong-co": 0} {
		e.ok(get("/v1/staff?q="+q, e.sA, htxA), http.StatusOK, &list)
		if list.Total != n {
			t.Errorf("tìm %q: %d, muốn %d", q, list.Total, n)
		}
	}
	e.ok(get("/v1/staff?hamlet=%E1%BA%A4p%205", e.sA, htxA), http.StatusOK, &list)
	if list.Total != 1 || list.Items[0].FullName != "Trần Thị Mẫu" {
		t.Errorf("lọc ấp: %+v", list)
	}

	var d api.StaffProfile
	e.ok(get("/v1/staff/"+a.Id.String(), e.sA, htxA), http.StatusOK, &d)
	if *d.Phone != "0911000001" || *d.NationalId != "079000000001" || d.CanEditIdentity {
		t.Errorf("chi tiết: %+v", d)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.view' AND entity = 'staff_profile' AND entity_id = $1 AND user_id = $2`,
		a.Id.String(), staffA); n != 1 {
		t.Errorf("nhật ký truy cập: %d", n)
	}
	// Cách ly HTX: HTX B không đọc, không sửa được hồ sơ HTX A; không gửi id HTX A thay cho HTX mình.
	e.fail(get("/v1/staff/"+a.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(put("/v1/staff/"+a.Id.String(), e.mB, htxB, input("Đổi", "0911000009", "079000000009")), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/staff", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.ok(get("/v1/staff", e.mB, htxB), http.StatusOK, &list)
	if list.AllCount != 0 {
		t.Errorf("HTX B thấy hồ sơ HTX A: %+v", list)
	}
}

// BR-07, G5-20: Cán bộ HTX có quyền Nhập sửa được trường khác nhưng không sửa SĐT, CCCD của người khác; hồ sơ của chính
// mình thì được. Tự liên kết tài khoản theo SĐT (G5-19).
func TestEditRights(t *testing.T) {
	e := setup(t)
	other := e.create(e.mA, htxA, input("Nguyễn Văn Thử", "0911000001", "079000000001"))
	own := e.create(e.mA, htxA, input("Cán bộ A", "0900000102", "079000000002"))
	if !own.HasAccount || other.HasAccount {
		t.Fatalf("liên kết tài khoản theo SĐT: %+v / %+v", own, other)
	}
	in := input("Nguyễn Văn Thử", "0911000099", "079000000001")
	if got := e.invalid(put("/v1/staff/"+other.Id.String(), e.sA, htxA, in))["phone"]; got != "Chỉ Quản lý HTX sửa được số điện thoại của cán bộ khác" {
		t.Errorf("cán bộ sửa SĐT người khác: %q", got)
	}
	in.Phone, in.Hamlet = ptr("0911000001"), ptr("Ấp 7")
	var p api.StaffProfile
	e.ok(put("/v1/staff/"+other.Id.String(), e.sA, htxA, in), http.StatusOK, &p)
	if *p.Hamlet != "Ấp 7" {
		t.Errorf("sửa ấp: %+v", p)
	}
	mine := input("Cán bộ A", "0900000102", "079000000022")
	e.ok(put("/v1/staff/"+own.Id.String(), e.sA, htxA, mine), http.StatusOK, &p)
	if *p.NationalId != "079000000022" || !p.CanEditIdentity {
		t.Errorf("sửa CCCD của mình: %+v", p)
	}
	in.Phone = ptr("0911000099")
	e.ok(put("/v1/staff/"+other.Id.String(), e.mA, htxA, in), http.StatusOK, &p)
	if *p.Phone != "0911000099" {
		t.Errorf("Quản lý sửa SĐT: %+v", p)
	}
	// Chỉ Quản lý HTX ngừng cán bộ.
	e.fail(post("/v1/staff/"+other.Id.String()+"/status", e.sA, htxA, api.StatusInput{Status: api.RecordStatusInactive}), http.StatusForbidden, shared.CodeForbidden)
}

// BR-02, AC-02 (phần hồ sơ): ngừng làm việc giữ hồ sơ, bỏ thửa đang phụ trách, khóa tài khoản liên kết và thu hồi phiên;
// Quản lý HTX cuối cùng không khóa được.
func TestDeactivate(t *testing.T) {
	e := setup(t)
	own := input("Cán bộ A", "0900000102", "079000000002")
	own.ParcelIds = []uuid.UUID{p1}
	s := e.create(e.mA, htxA, own)
	var p api.StaffProfile
	e.ok(post("/v1/staff/"+s.Id.String()+"/status", e.mA, htxA, api.StatusInput{Status: api.RecordStatusInactive}), http.StatusOK, &p)
	if p.Status != api.RecordStatusInactive || len(p.Parcels) != 0 {
		t.Fatalf("ngừng: %+v", p)
	}
	if n := e.count(`SELECT count(*) FROM "user" WHERE id = $1 AND status = 'inactive'`, staffA); n != 1 {
		t.Error("tài khoản liên kết chưa bị khóa")
	}
	if n := e.count(`SELECT count(*) FROM refresh_session WHERE user_id = $1 AND revoked_at IS NULL`, staffA); n != 0 {
		t.Error("phiên đăng nhập chưa bị thu hồi")
	}
	var list api.StaffProfileList
	e.ok(get("/v1/staff?status=inactive", e.mA, htxA), http.StatusOK, &list)
	if list.Total != 1 || list.InactiveCount != 1 {
		t.Errorf("tab Ngừng: %+v", list)
	}
	// Quản lý HTX cuối cùng.
	mgr := e.create(e.mA, htxA, input("Quản lý A", "0900000101", "079000000001"))
	e.fail(post("/v1/staff/"+mgr.Id.String()+"/status", e.mA, htxA, api.StatusInput{Status: api.RecordStatusInactive}), http.StatusConflict, shared.CodeLastManager)
}

// BR-06, G5-04: một thửa một cán bộ đang phụ trách; chuyển thửa phải xác nhận; lịch sử giữ theo ngày.
func TestParcels(t *testing.T) {
	e := setup(t)
	in := input("Nguyễn Văn Thử", "0911000001", "079000000001")
	in.ParcelIds = []uuid.UUID{p1}
	a := e.create(e.mA, htxA, in)
	if len(a.Parcels) != 1 || a.Parcels[0].Code != "T001" {
		t.Fatalf("thửa phụ trách: %+v", a.Parcels)
	}
	in2 := input("Trần Thị Mẫu", "0911000002", "079000000002")
	in2.ParcelIds = []uuid.UUID{p1, p2}
	var taken []api.ParcelAssigned
	if err := json.Unmarshal(e.fail(post("/v1/staff", e.mA, htxA, in2), http.StatusConflict, shared.CodeParcelAssigned), &taken); err != nil {
		t.Fatal(err)
	}
	if len(taken) != 1 || taken[0].ParcelId != p1 || taken[0].StaffName != "Nguyễn Văn Thử" {
		t.Fatalf("thửa đã có người: %+v", taken)
	}
	in2.TransferParcels = ptr(true)
	b := e.create(e.mA, htxA, in2)
	if len(b.Parcels) != 2 {
		t.Fatalf("chuyển thửa: %+v", b.Parcels)
	}
	var opts api.StaffParcelOptionList
	e.ok(get("/v1/staff/parcel-options", e.sA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 2 || *opts.Items[0].StaffName != "Trần Thị Mẫu" {
		t.Errorf("thửa và người phụ trách: %+v", opts)
	}
	if n := e.count(`SELECT count(*) FROM parcel_assignment WHERE parcel_id = $1`, p1); n != 2 {
		t.Errorf("lịch sử thửa: %d", n)
	}
	var d api.StaffProfile
	e.ok(get("/v1/staff/"+a.Id.String(), e.mA, htxA), http.StatusOK, &d)
	if len(d.Parcels) != 0 {
		t.Errorf("người cũ còn thửa: %+v", d.Parcels)
	}
	// Thửa của HTX khác không chọn được.
	other := input("Hồ sơ HTX B", "0911000001", "079000000001")
	other.ParcelIds = []uuid.UUID{p1}
	if got := e.invalid(post("/v1/staff", e.mB, htxB, other))["parcelIds"]; got != "Thửa không hợp lệ" {
		t.Errorf("thửa HTX khác: %q", got)
	}
}

// G5-05: tổ gồm tên, tổ trưởng, thành viên; chỉ Quản lý HTX thêm, sửa; cán bộ thuộc nhiều tổ.
func TestTeams(t *testing.T) {
	e := setup(t)
	a := e.create(e.mA, htxA, input("Nguyễn Văn Thử", "0911000001", "079000000001"))
	b := e.create(e.mA, htxA, input("Trần Thị Mẫu", "0911000002", "079000000002"))
	team := api.TeamInput{Id: ptr(uuid.Must(uuid.NewV7())), Name: "Tổ kỹ thuật", LeaderId: &a.Id, MemberIds: []uuid.UUID{b.Id}}
	e.fail(post("/v1/staff/teams", e.sA, htxA, team), http.StatusForbidden, shared.CodeForbidden)
	var tm api.Team
	e.ok(post("/v1/staff/teams", e.mA, htxA, team), http.StatusCreated, &tm)
	if tm.Leader == nil || tm.Leader.Id != a.Id || len(tm.Members) != 2 {
		t.Fatalf("tổ: %+v", tm)
	}
	e.ok(post("/v1/staff/teams", e.mA, htxA, api.TeamInput{Id: ptr(uuid.Must(uuid.NewV7())), Name: "Tổ máy", MemberIds: []uuid.UUID{a.Id}}), http.StatusCreated, nil)
	if got := e.invalid(post("/v1/staff/teams", e.mA, htxA, api.TeamInput{Id: ptr(uuid.Must(uuid.NewV7())), Name: "tổ KỸ THUẬT", MemberIds: []uuid.UUID{}}))["name"]; got != "Đã có tổ tên này" {
		t.Errorf("trùng tên tổ: %q", got)
	}
	e.ok(put("/v1/staff/teams/"+tm.Id.String(), e.mA, htxA, api.TeamInput{Name: "Tổ kỹ thuật", MemberIds: []uuid.UUID{b.Id}}), http.StatusOK, &tm)
	if tm.Leader != nil || len(tm.Members) != 1 {
		t.Errorf("sửa tổ: %+v", tm)
	}
	var d api.StaffProfile
	e.ok(get("/v1/staff/"+a.Id.String(), e.mA, htxA), http.StatusOK, &d)
	if len(d.Teams) != 1 || d.Teams[0].Name != "Tổ máy" {
		t.Errorf("tổ của cán bộ: %+v", d.Teams)
	}
	// Thành viên của HTX khác không thêm được; tổ HTX khác không sửa được.
	if got := e.invalid(post("/v1/staff/teams", e.mB, htxB, api.TeamInput{Id: ptr(uuid.Must(uuid.NewV7())), Name: "Tổ B", MemberIds: []uuid.UUID{a.Id}}))["memberIds"]; got != "Thành viên không hợp lệ" {
		t.Errorf("thành viên HTX khác: %q", got)
	}
	e.fail(put("/v1/staff/teams/"+tm.Id.String(), e.mB, htxB, api.TeamInput{Name: "Đổi", MemberIds: []uuid.UUID{}}), http.StatusNotFound, shared.CodeNotFound)
	var teams api.TeamList
	e.ok(get("/v1/staff/teams", e.mB, htxB), http.StatusOK, &teams)
	if len(teams.Items) != 0 {
		t.Errorf("HTX B thấy tổ HTX A: %+v", teams)
	}
}
