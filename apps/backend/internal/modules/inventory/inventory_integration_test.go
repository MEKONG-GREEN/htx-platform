//go:build integration

// Test e2e G5 (BRD v1.8): kho vật tư và kiểm kê (FN-17), phiếu nhập (FN-18), phiếu xuất và công nợ (FN-19, FN-13
// BR-03), cán bộ ngừng ở phiếu xuất (FN-13 AC-02), cách ly dữ liệu giữa các HTX. Route dựng như cmd/api; kho ảnh là
// bản giả trong bộ nhớ.
package inventory_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	adminID  = uuid.MustParse("0193c000-0000-7000-8000-000000000301")
	managerA = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193c000-0000-7000-8000-000000000102")
	managerB = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
)

// now: 10:00 ngày 08/12/2026 giờ Việt Nam.
var now = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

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
	store             *fakeStore
	winter            api.Season
	om18              api.Variety
	qtLua             api.ProcessDetail
	urea, thuoc, hidd api.Material
	worker, buyer     api.StaffProfile // cán bộ HTX A nhận hàng, mua vật tư
	svc               inventory.Service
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
	// Cán bộ A: Kho chỉ xem, Nhật ký nhập.
	exec(`DELETE FROM user_permission WHERE membership_id = $1`, staffMembership)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'inventory', 'view'), ($1, 'diary', 'edit')`, staffMembership)
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)
	v := uuid.Must(uuid.NewV7())
	exec(`INSERT INTO htx_land_version (id, htx_id, effective_on, total_area_ha, created_by, created_at) VALUES ($1, $2, '2026-11-01', 100, $3, now())`, v, htxA, managerA)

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
	nowFn := func() time.Time { return now }
	store := &fakeStore{objs: map[string]bool{}}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser := auth.RequireUser(tokens)
	cat := catalog.New(pool, nowFn)
	cat.Register(r, requireUser, guard.RequirePlatformAdmin())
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
	inv := inventory.New(inventory.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Staff: st.Service(), Plans: prod.Service(),
		Storage: store, Now: nowFn})
	inv.Register(r, requireUser, inventory.Guards{
		View: guard.Require(shared.ModuleInventory, shared.LevelView), Edit: guard.Require(shared.ModuleInventory, shared.LevelEdit), Idempotency: idem,
	})
	e := &env{t: t, pool: pool, router: r, store: store, svc: inv.Service(),
		admin: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false)}
	e.catalog()
	e.worker = e.staff("Nguyễn Văn Nhận", "0911000001", "079000000001")
	e.buyer = e.staff("Trần Thị Mua", "0911000002", "079000000002")
	return e
}

// catalog tạo qua API Admin: mùa vụ 2026, lúa OM18, vật tư Phân Urê (kg), Thuốc trừ sâu (chai), một vật tư bị ẩn,
// quy trình lúa 3 bước (bước 2 gợi ý Urê 50 kg/ha).
func (e *env) catalog() {
	t := e.t
	admin := func(method, path string, body, out any) {
		t.Helper()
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
	admin(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg"}, &e.urea)
	admin(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{Name: "Thuốc trừ sâu", Group: api.MaterialGroupPesticide, Unit: "chai"}, &e.thuoc)
	admin(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{Name: "Phân cũ", Group: api.MaterialGroupFertilizer, Unit: "kg"}, &e.hidd)
	if _, err := e.pool.Exec(context.Background(), `UPDATE material SET hidden = true WHERE id = $1`, e.hidd.Id); err != nil {
		t.Fatal(err)
	}
	step := func(name string, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: []api.ProcessStepMaterial{}}
	}
	fert := step("Bón phân", 5)
	fert.Materials = []api.ProcessStepMaterial{{MaterialId: e.urea.Id, QtyPerHa: "50"}}
	stages := []api.ProcessStage{
		{Name: "Làm đất", Steps: []api.ProcessStep{step("Cày ải", 0), fert}},
		{Name: "Thu hoạch", Steps: []api.ProcessStep{step("Thu hoạch", 95)}},
	}
	var p api.ProcessDetail
	admin(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{Name: "qt-lua", Code: ptr("qt-lua"), CropId: &rice.Id, VarietyId: &e.om18.Id,
		Stages: &[]string{"Làm đất", "Thu hoạch"}}, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	admin(http.MethodPut, path+"/content", api.SaveProcessContent{BaseVersion: 1, Stages: stages}, nil)
	admin(http.MethodPost, path+"/publish", nil, &e.qtLua)
}

func (e *env) staff(name, phone, cccd string) api.StaffProfile {
	e.t.Helper()
	return e.staffIn(e.mA, htxA, name, phone, cccd)
}

func (e *env) staffIn(token string, h uuid.UUID, name, phone, cccd string) api.StaffProfile {
	e.t.Helper()
	var out api.StaffProfile
	e.ok(write(http.MethodPost, "/v1/staff", token, h, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: name, Phone: &phone,
		NationalId: &cccd}), http.StatusCreated, &out)
	return out
}

type req struct {
	method, path, token string
	htx                 *uuid.UUID
	key                 string
	body                any
}

type resp struct {
	code int
	body []byte
}

func (e *env) send(q req) resp {
	var rd io.Reader
	if q.body != nil {
		buf, err := json.Marshal(q.body)
		if err != nil {
			panic(err)
		}
		rd = bytes.NewReader(buf)
	} else if q.method == http.MethodPost || q.method == http.MethodPut {
		rd = strings.NewReader("{}")
	}
	r := httptest.NewRequest(q.method, q.path, rd)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+q.token)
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

// ok gửi và kiểm status (0 là mọi 2xx).
func (e *env) ok(q req, status int, out any) {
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
}

type errBody struct {
	Code    shared.ErrorCode `json:"code"`
	Details []api.FieldError `json:"details"`
}

func (e *env) fail(q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	r := e.send(q)
	var b errBody
	if err := json.Unmarshal(r.body, &b); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
	if r.code != status || b.Code != code {
		e.t.Fatalf("%s %s: %d %s, muốn %d %s: %s", q.method, q.path, r.code, b.Code, status, code, r.body)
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

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

func newID() *uuid.UUID { return ptr(uuid.Must(uuid.NewV7())) }

func (e *env) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// stock trả tồn của vật tư trong màn Tồn vật tư của HTX h ("" khi không có dòng).
func (e *env) stock(h uuid.UUID, token string, m uuid.UUID) string {
	e.t.Helper()
	var o api.InventoryOverview
	e.ok(get("/v1/inventory", token, h), http.StatusOK, &o)
	for _, it := range o.Items {
		if it.MaterialId == m {
			return it.Qty
		}
	}
	return ""
}

func line(m uuid.UUID, qty, price string) api.ReceiptLineInput {
	l := api.ReceiptLineInput{MaterialId: m, Qty: qty}
	if price != "" {
		l.UnitPrice = &price
	}
	return l
}

func (e *env) receive(lines ...api.ReceiptLineInput) api.Receipt {
	e.t.Helper()
	var out api.Receipt
	e.ok(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, SupplierName: ptr("Đại lý Thử"), Lines: lines}), http.StatusCreated, &out)
	return out
}

func (e *env) other(m uuid.UUID, qty string) req {
	return write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"),
		Purpose: api.IssuePurposeOther, StaffId: &e.worker.Id, Reason: ptr("Cho mượn"), Lines: []api.IssueLineInput{{MaterialId: m, Qty: qty}}})
}

// FN-18 B2–B4, AC-01: phiếu nhập số PN tự sinh, tồn tăng đúng; nhà cung cấp gõ mới lưu danh bạ; quyền Xem không ghi được.
func TestReceipt(t *testing.T) {
	e := setup(t)
	var empty api.InventoryOverview
	e.ok(get("/v1/inventory", e.sA, htxA), http.StatusOK, &empty)
	if empty.WarehouseName != "Kho HTX Thử A" || empty.MaterialCount != 0 || len(empty.Items) != 0 {
		t.Fatalf("kho trống: %+v", empty)
	}
	e.fail(write(http.MethodPost, "/v1/inventory/receipts", e.sA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Lines: []api.ReceiptLineInput{line(e.urea.Id, "1", "1")}}), http.StatusForbidden, shared.CodeForbidden)

	got := e.invalid(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Lines: []api.ReceiptLineInput{line(e.urea.Id, "0", ""), line(uuid.Must(uuid.NewV7()), "1", "0"),
			line(e.hidd.Id, "1", "1000")}}))
	want := map[string]string{"lines.0.qty": "Số lượng phải lớn hơn 0", "lines.0.unitPrice": "Chưa nhập đơn giá",
		"lines.1.materialId": "Chọn vật tư", "lines.1.unitPrice": "Đơn giá phải lớn hơn 0", "lines.2.materialId": "Chọn vật tư"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, muốn %q (%v)", k, got[k], v, got)
		}
	}
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Lines: []api.ReceiptLineInput{}})); got["lines"] != "Thêm ít nhất một vật tư" {
		t.Errorf("phiếu trống: %v", got)
	}

	r := e.receive(line(e.urea.Id, "500", "12000"), line(e.thuoc.Id, "10.5", "85000"))
	if r.Code != "PN-2026-0001" || r.Total != "6892500" || len(r.Lines) != 2 || r.Lines[0].Amount != "6000000" ||
		r.SupplierName == nil || *r.SupplierName != "Đại lý Thử" || r.CreatedByName != "Quản lý A" {
		t.Fatalf("phiếu nhập: %+v", r)
	}
	if e.stock(htxA, e.sA, e.urea.Id) != "500" || e.stock(htxA, e.sA, e.thuoc.Id) != "10.5" {
		t.Errorf("tồn sau nhập: urê %s, thuốc %s", e.stock(htxA, e.sA, e.urea.Id), e.stock(htxA, e.sA, e.thuoc.Id))
	}
	var sup api.PartnerList
	e.ok(get("/v1/inventory/suppliers", e.sA, htxA), http.StatusOK, &sup)
	if len(sup.Items) != 1 || sup.Items[0].Code != "DT-0001" || sup.Items[0].Name != "Đại lý Thử" {
		t.Fatalf("danh bạ nhà cung cấp: %+v", sup)
	}
	// Được cấp: đơn giá để trống là 0; chọn nhà cung cấp có sẵn.
	var free api.Receipt
	e.ok(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourceSupplied, SupplierId: &sup.Items[0].Id, Lines: []api.ReceiptLineInput{line(e.urea.Id, "100", "")}}), http.StatusCreated, &free)
	if free.Code != "PN-2026-0002" || free.Total != "0" || e.stock(htxA, e.mA, e.urea.Id) != "600" {
		t.Errorf("phiếu được cấp: %+v", free)
	}
	var list api.ReceiptList
	e.ok(get("/v1/inventory/receipts?source=supplied", e.sA, htxA), http.StatusOK, &list)
	if list.Total != 1 || list.Items[0].Code != "PN-2026-0002" {
		t.Errorf("tab Được cấp: %+v", list)
	}
	if len(list.Items[0].Lines) != 1 || list.Items[0].Lines[0].Qty != "100" || list.Items[0].Lines[0].MaterialName != "Phân Urê" {
		t.Errorf("số lượng ở dòng phiếu được cấp: %+v", list.Items[0].Lines)
	}
	if list.Counts != (api.ReceiptTabCounts{All: 2, Purchase: 1, Supplied: 1}) {
		t.Errorf("số trên tab phiếu nhập: %+v", list.Counts)
	}
	e.ok(get("/v1/inventory/receipts?q=0001", e.sA, htxA), http.StatusOK, &list)
	if list.Total != 1 || strings.Join(list.Items[0].Materials, ",") != "Phân Urê,Thuốc trừ sâu" {
		t.Errorf("tìm phiếu: %+v", list)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE htx_id = $1 AND action = 'receipt.create'`, htxA); n != 2 {
		t.Errorf("audit phiếu nhập: %d", n)
	}
	// Ảnh hóa đơn: tối đa 5, chỉ hiện khi đã lên kho.
	photo := uuid.Must(uuid.NewV7())
	var ph api.ReceiptPhoto
	e.ok(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/photos", e.mA, htxA, api.PhotoInput{Id: photo}), http.StatusCreated, &ph)
	var up api.ReceiptPhotoUpload
	e.ok(write(http.MethodPost, "/v1/inventory/receipt-photos/"+photo.String()+"/upload-url", e.mA, htxA, nil), http.StatusOK, &up)
	e.store.put(strings.TrimPrefix(up.UploadUrl, "https://kho.test/put/"))
	e.ok(write(http.MethodPost, "/v1/inventory/receipt-photos/"+photo.String()+"/uploaded", e.mA, htxA, nil), http.StatusOK, &ph)
	if !ph.Uploaded || ph.Url == nil {
		t.Errorf("ảnh hóa đơn: %+v", ph)
	}
	// Xin link lại sau khi đã lên kho (app mất phản hồi, gửi lại): vẫn cấp, ảnh giữ trạng thái đã lên kho. Link chỉ ghi
	// vào khóa tạm nên không thay được ảnh đang dùng (storage.PresignPut).
	e.ok(write(http.MethodPost, "/v1/inventory/receipt-photos/"+photo.String()+"/upload-url", e.mA, htxA, nil), http.StatusOK, &up)
	if !up.Photo.Uploaded {
		t.Errorf("xin link lại sau khi đã lên kho: %+v", up)
	}
	for i := 0; i < 4; i++ {
		e.ok(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/photos", e.mA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusCreated, nil)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/photos", e.mA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}))["id"]; got != "Mỗi phiếu tối đa 5 ảnh" {
		t.Errorf("ảnh thứ 6: %q", got)
	}
}

// FN-18 AC-02, G5-12: hàng quá hạn sử dụng không nhập được; HSD cùng tháng ngày nhập vẫn nhập.
func TestReceiptExpired(t *testing.T) {
	e := setup(t)
	expired := line(e.urea.Id, "10", "1000")
	expired.Expiry, expired.LotNo = ptr("2026-11"), ptr("LO-01")
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Lines: []api.ReceiptLineInput{expired}}))["lines.0.expiry"]; got != "Hàng đã quá hạn sử dụng, không nhập được" {
		t.Errorf("hàng quá hạn: %q", got)
	}
	if e.stock(htxA, e.mA, e.urea.Id) != "" {
		t.Error("hàng quá hạn vẫn vào kho")
	}
	expired.Expiry = ptr("2026-12")
	r := e.receive(expired)
	if r.Lines[0].Expiry == nil || *r.Lines[0].Expiry != "2026-12" || *r.Lines[0].LotNo != "LO-01" {
		t.Errorf("HSD, số lô: %+v", r.Lines[0])
	}
}

// FN-18 BR-03, G5-14: sửa, hủy phiếu nhập ghi dòng đảo, không xóa; không làm âm kho khi hàng đã xuất.
func TestReceiptEditCancel(t *testing.T) {
	e := setup(t)
	r := e.receive(line(e.urea.Id, "100", "10000"))
	path := "/v1/inventory/receipts/" + r.Id.String()
	upd := api.ReceiptInput{ReceivedOn: d("2026-12-08"), Source: api.StockSourcePurchase, SupplierName: ptr("Đại lý Thử"),
		Lines: []api.ReceiptLineInput{line(e.urea.Id, "80", "10000")}}
	if got := e.invalid(write(http.MethodPut, path, e.mA, htxA, upd))["reason"]; got != "Nhập lý do sửa" {
		t.Errorf("sửa thiếu lý do: %q", got)
	}
	upd.Reason = ptr("Nhập sai số lượng")
	var out api.Receipt
	e.ok(write(http.MethodPut, path, e.mA, htxA, upd), http.StatusOK, &out)
	if out.Total != "800000" || e.stock(htxA, e.mA, e.urea.Id) != "80" {
		t.Errorf("sửa phiếu: %+v, tồn %s", out, e.stock(htxA, e.mA, e.urea.Id))
	}
	if n := e.count(`SELECT count(*) FROM stock_movement WHERE htx_id = $1 AND reverses_id IS NOT NULL`, htxA); n != 1 {
		t.Errorf("dòng đảo khi sửa: %d", n)
	}
	// Đã xuất 50: hủy phiếu (−80) hoặc sửa còn 20 làm âm kho.
	e.ok(e.other(e.urea.Id, "50"), http.StatusCreated, nil)
	upd.Lines = []api.ReceiptLineInput{line(e.urea.Id, "20", "10000")}
	e.fail(write(http.MethodPut, path, e.mA, htxA, upd), http.StatusConflict, shared.CodeStockNegative)
	e.fail(write(http.MethodPost, path+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Trả hàng"}), http.StatusConflict, shared.CodeStockNegative)
	if e.stock(htxA, e.mA, e.urea.Id) != "30" {
		t.Errorf("tồn sau lần bị chặn: %s", e.stock(htxA, e.mA, e.urea.Id))
	}
	// Nhập thêm rồi hủy được; phiếu đã hủy không sửa, không hủy lại.
	e.receive(line(e.urea.Id, "100", "10000"))
	if got := e.invalid(write(http.MethodPost, path+"/cancel", e.mA, htxA, api.CancelInput{Reason: " "}))["reason"]; got != "Nhập lý do hủy" {
		t.Errorf("hủy thiếu lý do: %q", got)
	}
	e.ok(write(http.MethodPost, path+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Trả hàng"}), http.StatusOK, &out)
	if !out.Cancelled || *out.CancelReason != "Trả hàng" || e.stock(htxA, e.mA, e.urea.Id) != "50" {
		t.Errorf("hủy phiếu: %+v, tồn %s", out, e.stock(htxA, e.mA, e.urea.Id))
	}
	e.fail(write(http.MethodPost, path+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Lần nữa"}), http.StatusConflict, shared.CodeDocumentCancelled)
	upd.Lines = []api.ReceiptLineInput{line(e.urea.Id, "100", "10000")}
	e.fail(write(http.MethodPut, path, e.mA, htxA, upd), http.StatusConflict, shared.CodeDocumentCancelled)
	if n := e.count(`SELECT count(*) FROM stock_receipt WHERE htx_id = $1`, htxA); n != 2 {
		t.Errorf("phiếu bị xóa: còn %d", n)
	}
}

// FN-19 AC-01, BR-01: không xuất quá tồn, kể cả hai phiếu gửi cùng lúc.
func TestIssueStock(t *testing.T) {
	e := setup(t)
	e.receive(line(e.urea.Id, "100", "10000"))
	if got := e.invalid(e.other(e.urea.Id, "100.5"))["lines.0.qty"]; got != "Kho chỉ còn 100 kg. Nhập số nhỏ hơn hoặc lập phiếu nhập thêm." {
		t.Errorf("xuất quá tồn: %q", got)
	}
	// Hai dòng cùng vật tư cộng lại vượt tồn.
	q := e.other(e.urea.Id, "60")
	in := q.body.(api.IssueInput)
	in.Lines = append(in.Lines, api.IssueLineInput{MaterialId: e.urea.Id, Qty: "50"})
	q.body = in
	if got := e.invalid(q); got["lines.0.qty"] == "" || got["lines.1.qty"] == "" {
		t.Errorf("hai dòng vượt tồn: %v", got)
	}
	var wg sync.WaitGroup
	codes := make([]int, 2)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes[i] = e.send(e.other(e.urea.Id, "60")).code
		}(i)
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusCreated+http.StatusBadRequest || codes[0] == codes[1] {
		t.Errorf("hai phiếu cùng lúc: %v", codes)
	}
	if e.stock(htxA, e.mA, e.urea.Id) != "40" {
		t.Errorf("tồn: %s", e.stock(htxA, e.mA, e.urea.Id))
	}
	got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"),
		Purpose: api.IssuePurposeOther, Lines: []api.IssueLineInput{}}))
	if got["staffId"] != "Chọn người nhận hàng" || got["reason"] != "Nhập lý do xuất" || got["lines"] != "Thêm ít nhất một vật tư" {
		t.Errorf("phiếu khác trống: %v", got)
	}
}

// FN-19 B2, AC-02; FN-17 BR-04: xuất cho kế hoạch theo bước; báo cáo tiêu thụ tách Định mức / Đã xuất / Ghi trong
// nhật ký; hủy phiếu xuất trả lại tồn.
func TestIssuePlanConsumption(t *testing.T) {
	e := setup(t)
	e.receive(line(e.urea.Id, "5000", "10000"))
	var plan api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{Id: newID(), SeasonId: e.winter.Id, VarietyId: &e.om18.Id,
		ProcessId: e.qtLua.Id, Members: []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("60")}}, StartsOn: d("2026-11-20"),
		EndsOn: d("2027-03-10"), ExpectedYield: "390"}), http.StatusCreated, &plan)
	var opts api.PlanOptionList
	e.ok(get("/v1/inventory/plan-options", e.sA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 1 || len(opts.Items[0].Steps) != 3 {
		t.Fatalf("kế hoạch để xuất: %+v", opts)
	}
	step := opts.Items[0].Steps[1]
	if step.Name != "Bón phân" || len(step.Materials) != 1 || step.Materials[0].Norm != "3000" {
		t.Fatalf("định mức bước: %+v", step)
	}
	issue := api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"), Purpose: api.IssuePurposePlan, StaffId: &e.worker.Id,
		Lines: []api.IssueLineInput{{MaterialId: e.urea.Id, Qty: "1500"}}}
	got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, issue))
	if got["planId"] != "Chọn kế hoạch" {
		t.Errorf("thiếu kế hoạch: %v", got)
	}
	issue.PlanId = &plan.Plan.Id
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, issue)); got["stepId"] != "Chọn bước quy trình" {
		t.Errorf("thiếu bước: %v", got)
	}
	issue.StepId = &step.Id
	var out api.Issue
	e.ok(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, issue), http.StatusCreated, &out)
	if out.Code != "PX-2026-0001" || *out.StepName != "Bón phân" || out.StaffName != "Nguyễn Văn Nhận" || out.Total != nil {
		t.Fatalf("phiếu xuất kế hoạch: %+v", out)
	}
	issue.Id, issue.Lines = newID(), []api.IssueLineInput{{MaterialId: e.urea.Id, Qty: "700"}}
	var second api.Issue
	e.ok(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, issue), http.StatusCreated, &second)

	// Nhật ký ghi 2.800 kg Urê ở bước Bón phân: không đổi tồn kho.
	var steps api.DiaryStepList
	e.ok(get("/v1/diary/plans/"+plan.Plan.Id.String()+"/steps", e.sA, htxA), http.StatusOK, &steps)
	w := api.DiaryWorkInput{StepId: steps.Steps[1].Id, AreaHa: "60", Materials: []api.MaterialUse{{MaterialId: e.urea.Id, Qty: "2800"}},
		Machines: []api.MachineUseInput{}}
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-08"), Items: []api.DiaryWorkInput{w}}), http.StatusOK, nil)
	if e.stock(htxA, e.mA, e.urea.Id) != "2800" {
		t.Errorf("tồn sau xuất: %s", e.stock(htxA, e.mA, e.urea.Id))
	}
	e.ok(write(http.MethodPost, "/v1/inventory/issues/"+second.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Xuất nhầm"}), http.StatusOK, &second)
	if !second.Cancelled || e.stock(htxA, e.mA, e.urea.Id) != "3500" {
		t.Errorf("hủy phiếu xuất: %+v, tồn %s", second, e.stock(htxA, e.mA, e.urea.Id))
	}
	var c api.Consumption
	e.ok(get("/v1/inventory/consumption?planId="+plan.Plan.Id.String(), e.sA, htxA), http.StatusOK, &c)
	if len(c.Items) != 1 || c.Items[0].Norm != "3000" || c.Items[0].Issued != "1500" || c.Items[0].Diary != "2800" {
		t.Errorf("báo cáo tiêu thụ: %+v", c.Items)
	}
	var list api.IssueList
	e.ok(get("/v1/inventory/issues?purpose=plan", e.sA, htxA), http.StatusOK, &list)
	if list.Total != 2 || list.Items[0].Target == "" || list.Items[0].Payment != nil {
		t.Errorf("danh sách phiếu xuất: %+v", list)
	}
	if list.Counts != (api.IssueTabCounts{All: 2, Plan: 2}) {
		t.Errorf("số trên tab phiếu xuất: %+v", list.Counts)
	}
}

// FN-19 B3, BR-02, FN-13 BR-03 (G5-06): bán vật tư cho cán bộ, Ghi nợ, thu tiền; FN-13 AC-02: cán bộ ngừng không chọn
// được ở phiếu mới, phiếu cũ vẫn hiện tên.
func TestSaleDebt(t *testing.T) {
	e := setup(t)
	e.receive(line(e.urea.Id, "100", "10000"), line(e.thuoc.Id, "10", "80000"))
	sale := api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"), Purpose: api.IssuePurposeSale, StaffId: &e.buyer.Id,
		Lines: []api.IssueLineInput{{MaterialId: e.urea.Id, Qty: "20"}, {MaterialId: e.thuoc.Id, Qty: "2", UnitPrice: ptr("95000")}}}
	got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, sale))
	if got["payment"] != "Chọn Đã thu hoặc Ghi nợ" || got["lines.0.unitPrice"] != "Nhập giá bán" {
		t.Errorf("phiếu bán thiếu: %v", got)
	}
	sale.Payment = ptr(api.PaymentStatusDebt)
	sale.Lines[0].UnitPrice = ptr("12500")
	var out api.Issue
	e.ok(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, sale), http.StatusCreated, &out)
	if *out.Total != "440000" || *out.Remaining != "440000" || *out.Lines[0].Amount != "250000" {
		t.Fatalf("phiếu bán: %+v", out)
	}
	var sales api.IssueList
	e.ok(get("/v1/inventory/issues?purpose=sale", e.sA, htxA), http.StatusOK, &sales)
	if len(sales.Items) != 1 || sales.Items[0].Payment == nil || *sales.Items[0].Payment != api.PaymentStatusDebt {
		t.Errorf("phiếu bán trong danh sách phải ghi nợ: %+v", sales.Items)
	}
	pay := "/v1/inventory/issues/" + out.Id.String() + "/payments"
	if got := e.invalid(write(http.MethodPost, pay, e.mA, htxA, api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "440001", PaidOn: d("2026-12-08")}))["amount"]; got != "Số tiền lớn hơn số còn nợ" {
		t.Errorf("thu quá nợ: %q", got)
	}
	e.ok(write(http.MethodPost, pay, e.mA, htxA, api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "140000", PaidOn: d("2026-12-08")}), http.StatusCreated, &out)
	if *out.Paid != "140000" || *out.Remaining != "300000" {
		t.Errorf("thu một phần: %+v", out)
	}
	// Phiếu Đã thu không ghi nợ.
	paid := sale
	paid.Id, paid.Payment = newID(), ptr(api.PaymentStatusPaid)
	var cash api.Issue
	e.ok(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, paid), http.StatusCreated, &cash)
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/issues/"+cash.Id.String()+"/payments", e.mA, htxA, api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "1", PaidOn: d("2026-12-08")}))["amount"]; got != "Phiếu này không ghi nợ" {
		t.Errorf("thu phiếu đã thu: %q", got)
	}
	var debt api.StaffDebt
	e.ok(get("/v1/inventory/debts?staffId="+e.buyer.Id.String(), e.sA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "300000" || len(debt.Items) != 1 || debt.Items[0].Code != out.Code {
		t.Errorf("công nợ: %+v", debt)
	}

	// FN-13 AC-02: ngừng cán bộ mua.
	e.ok(write(http.MethodPost, "/v1/staff/"+e.buyer.Id.String()+"/status", e.mA, htxA, api.StatusInput{Status: api.RecordStatusInactive}), http.StatusOK, nil)
	var opts api.StaffOptionList
	e.ok(get("/v1/inventory/staff-options", e.sA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 1 || opts.Items[0].Id != e.worker.Id {
		t.Errorf("cán bộ ngừng còn trong danh sách chọn: %+v", opts)
	}
	again := sale
	again.Id = newID()
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, again))["staffId"]; got != "Chọn thành viên HTX" {
		t.Errorf("chọn cán bộ ngừng: %q", got)
	}
	var old api.Issue
	e.ok(get("/v1/inventory/issues/"+out.Id.String(), e.sA, htxA), http.StatusOK, &old)
	if old.StaffName != "Trần Thị Mua" {
		t.Errorf("phiếu cũ mất tên cán bộ: %+v", old)
	}
	e.ok(get("/v1/inventory/debts?staffId="+e.buyer.Id.String(), e.sA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "300000" {
		t.Errorf("công nợ sau khi ngừng: %+v", debt)
	}
	// Hủy phiếu ghi nợ: không còn nợ.
	e.ok(write(http.MethodPost, "/v1/inventory/issues/"+out.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Trả hàng"}), http.StatusOK, nil)
	e.ok(get("/v1/inventory/debts?staffId="+e.buyer.Id.String(), e.sA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "0" || len(debt.Items) != 0 {
		t.Errorf("công nợ sau khi hủy phiếu: %+v", debt)
	}
}

// FN-17 B2–B4, AC-01..03: tồn dưới mức tối thiểu được đánh dấu; kiểm kê lệch phải chọn lý do; lưu thì điều chỉnh tồn,
// không sửa được nữa; một phiếu nháp một lúc.
func TestStocktake(t *testing.T) {
	e := setup(t)
	e.receive(line(e.urea.Id, "100", "10000"), line(e.thuoc.Id, "10", "80000"))
	var item api.StockItem
	e.ok(write(http.MethodPut, "/v1/inventory/minimums/"+e.urea.Id.String(), e.mA, htxA, api.MinStockInput{MinQty: ptr("150")}), http.StatusOK, &item)
	if !item.Low || !item.MinCustom || *item.MinQty != "150" {
		t.Errorf("mức tối thiểu: %+v", item)
	}
	var o api.InventoryOverview
	e.ok(get("/v1/inventory", e.sA, htxA), http.StatusOK, &o)
	if o.MaterialCount != 2 || o.LowCount != 1 || o.ReceiptsThisMonth != 1 || o.LastStocktakeOn != nil {
		t.Errorf("tổng quan kho: %+v", o)
	}

	var st api.Stocktake
	e.ok(write(http.MethodPost, "/v1/inventory/stocktakes", e.mA, htxA, api.StocktakeCreate{Id: uuid.Must(uuid.NewV7()), CountedOn: d("2026-12-08")}), http.StatusCreated, &st)
	if st.Status != api.StocktakeStatusDraft || st.Code != "KK-2026-0001" || len(st.Lines) != 2 {
		t.Fatalf("phiếu kiểm kê: %+v", st)
	}
	var again api.Stocktake
	e.ok(write(http.MethodPost, "/v1/inventory/stocktakes", e.mA, htxA, api.StocktakeCreate{Id: uuid.Must(uuid.NewV7()), CountedOn: d("2026-12-08")}), http.StatusCreated, &again)
	if again.Id != st.Id {
		t.Errorf("mở phiếu thứ hai khi còn nháp: %s", again.Id)
	}
	path := "/v1/inventory/stocktakes/" + st.Id.String()
	in := api.StocktakeInput{CountedOn: d("2026-12-08"), Lines: []api.StocktakeLineInput{
		{MaterialId: e.urea.Id, ActualQty: ptr("95")}, {MaterialId: e.thuoc.Id, ActualQty: ptr("10")}}}
	e.ok(write(http.MethodPut, path, e.mA, htxA, in), http.StatusOK, &st)
	if st.Status != api.StocktakeStatusDraft || st.DiffCount != 1 || st.CountedCount != 2 {
		t.Errorf("lưu nháp: %+v", st)
	}
	in.Save = true
	got := e.invalid(write(http.MethodPut, path, e.mA, htxA, in))
	if got["lines"] != "Còn 1 dòng lệch chưa chọn lý do" || got["lines."+e.urea.Id.String()+".reason"] != "Chọn lý do" {
		t.Errorf("lệch chưa có lý do: %v", got)
	}
	in.Lines[0].Reason = ptr(api.StocktakeReasonNaturalLoss)
	e.ok(write(http.MethodPut, path, e.mA, htxA, in), http.StatusOK, &st)
	if st.Status != api.StocktakeStatusSaved || st.SavedByName == nil || *st.Lines[0].Diff != "-5" {
		t.Errorf("lưu kiểm kê: %+v", st)
	}
	if e.stock(htxA, e.mA, e.urea.Id) != "95" || e.stock(htxA, e.mA, e.thuoc.Id) != "10" {
		t.Errorf("tồn sau kiểm kê: %s", e.stock(htxA, e.mA, e.urea.Id))
	}
	if n := e.count(`SELECT count(*) FROM stock_movement WHERE htx_id = $1 AND kind = 'adjustment'`, htxA); n != 1 {
		t.Errorf("dòng điều chỉnh: %d", n)
	}
	e.fail(write(http.MethodPut, path, e.mA, htxA, in), http.StatusConflict, shared.CodeStocktakeSaved)
	e.ok(get("/v1/inventory", e.sA, htxA), http.StatusOK, &o)
	if o.LastStocktakeOn == nil || o.LastStocktakeOn.String() != "2026-12-08" || o.DraftStocktakeId != nil {
		t.Errorf("tổng quan sau kiểm kê: %+v", o)
	}
	// Phiếu đã lưu giữ số hệ thống lúc lưu dù tồn đổi sau đó.
	e.receive(line(e.urea.Id, "5", "10000"))
	e.ok(get(path, e.sA, htxA), http.StatusOK, &st)
	if st.Lines[0].SystemQty != "100" {
		t.Errorf("số hệ thống của phiếu đã lưu: %+v", st.Lines[0])
	}
	var hist api.StocktakeList
	e.ok(get("/v1/inventory/stocktakes", e.sA, htxA), http.StatusOK, &hist)
	if len(hist.Items) != 1 || hist.Items[0].DiffCount != 1 {
		t.Errorf("lịch sử kiểm kê: %+v", hist)
	}
}

// Cách ly HTX: HTX B không đọc, không sửa, không hủy phiếu của HTX A; kho B không thấy tồn A.
func TestIsolation(t *testing.T) {
	e := setup(t)
	r := e.receive(line(e.urea.Id, "100", "10000"))
	var iss api.Issue
	e.ok(e.other(e.urea.Id, "10"), http.StatusCreated, &iss)
	var st api.Stocktake
	e.ok(write(http.MethodPost, "/v1/inventory/stocktakes", e.mA, htxA, api.StocktakeCreate{Id: uuid.Must(uuid.NewV7()), CountedOn: d("2026-12-08")}), http.StatusCreated, &st)

	e.fail(get("/v1/inventory/receipts/"+r.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/inventory/issues/"+iss.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/inventory/stocktakes/"+st.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/cancel", e.mB, htxB, api.CancelInput{Reason: "Thử"}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/inventory/issues/"+iss.Id.String()+"/cancel", e.mB, htxB, api.CancelInput{Reason: "Thử"}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPut, "/v1/inventory/stocktakes/"+st.Id.String(), e.mB, htxB, api.StocktakeInput{CountedOn: d("2026-12-08"), Lines: []api.StocktakeLineInput{}}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/inventory", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	// Cán bộ của HTX A không chọn được ở phiếu HTX B.
	e.ok(write(http.MethodPost, "/v1/inventory/receipts", e.mB, htxB, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Lines: []api.ReceiptLineInput{line(e.urea.Id, "5", "1000")}}), http.StatusCreated, nil)
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mB, htxB, api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"),
		Purpose: api.IssuePurposeOther, StaffId: &e.worker.Id, Reason: ptr("Thử"), Lines: []api.IssueLineInput{{MaterialId: e.urea.Id, Qty: "1"}}}))["staffId"]; got != "Chọn người nhận hàng" {
		t.Errorf("cán bộ HTX khác: %q", got)
	}
	if e.stock(htxB, e.mB, e.urea.Id) != "5" || e.stock(htxA, e.mA, e.urea.Id) != "90" {
		t.Errorf("tồn tách HTX: B %s, A %s", e.stock(htxB, e.mB, e.urea.Id), e.stock(htxA, e.mA, e.urea.Id))
	}
	var list api.ReceiptList
	e.ok(get("/v1/inventory/receipts", e.mB, htxB), http.StatusOK, &list)
	if list.Total != 1 || list.Items[0].Code != "PN-2026-0001" {
		t.Errorf("phiếu HTX B: %+v", list)
	}
	e.fail(write(http.MethodPut, "/v1/inventory/receipts/"+r.Id.String(), e.mB, htxB, api.ReceiptInput{ReceivedOn: d("2026-12-08"),
		Source: api.StockSourcePurchase, Reason: ptr("Thử"), Lines: []api.ReceiptLineInput{line(e.urea.Id, "1", "1")}}),
		http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/inventory/issues/"+iss.Id.String()+"/payments", e.mB, htxB,
		api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "1", PaidOn: d("2026-12-08")}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/photos", e.mB, htxB, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}),
		http.StatusNotFound, shared.CodeNotFound)
	photo := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, "/v1/inventory/receipts/"+r.Id.String()+"/photos", e.mA, htxA, api.PhotoInput{Id: photo}), http.StatusCreated, nil)
	e.store.put("htx/" + htxA.String() + "/receipt/" + r.Id.String() + "/" + photo.String() + ".jpg")
	e.fail(write(http.MethodPost, "/v1/inventory/receipt-photos/"+photo.String()+"/upload-url", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/inventory/receipt-photos/"+photo.String()+"/uploaded", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	// Cùng id ảnh của HTX A gửi từ phiếu HTX B: trùng id, không ghi đè ảnh của A.
	var rb api.Receipt
	e.ok(write(http.MethodPost, "/v1/inventory/receipts", e.mB, htxB, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
		Source: api.StockSourceSupplied, Lines: []api.ReceiptLineInput{line(e.thuoc.Id, "1", "")}}), http.StatusCreated, &rb)
	e.fail(write(http.MethodPost, "/v1/inventory/receipts/"+rb.Id.String()+"/photos", e.mB, htxB, api.PhotoInput{Id: photo}),
		http.StatusConflict, shared.CodeConflict)
	if n := e.count(`SELECT count(*) FROM stock_receipt_photo WHERE htx_id = $1 AND id = $2 AND receipt_id = $3 AND uploaded_at IS NULL`,
		htxA, photo, r.Id); n != 1 {
		t.Error("ảnh hóa đơn HTX A bị đổi")
	}
	// Mức tối thiểu lưu theo HTX: B đặt cho vật tư dùng chung không đổi mức của A.
	e.ok(write(http.MethodPut, "/v1/inventory/minimums/"+e.urea.Id.String(), e.mA, htxA, api.MinStockInput{MinQty: ptr("150")}), http.StatusOK, nil)
	e.ok(write(http.MethodPut, "/v1/inventory/minimums/"+e.urea.Id.String(), e.mB, htxB, api.MinStockInput{MinQty: ptr("7")}), http.StatusOK, nil)
	e.ok(write(http.MethodPut, "/v1/inventory/minimums/"+e.urea.Id.String(), e.mB, htxB, api.MinStockInput{}), http.StatusOK, nil)
	if n := e.count(`SELECT count(*) FROM stock_min_override WHERE htx_id = $1 AND material_id = $2 AND min_qty = 150`, htxA, e.urea.Id); n != 1 {
		t.Error("HTX B đổi mức tối thiểu của HTX A")
	}
	if n := e.count(`SELECT count(*) FROM debt_payment WHERE issue_id = $1`, iss.Id); n != 0 {
		t.Error("HTX B ghi thu vào phiếu HTX A")
	}
	var ra api.Receipt
	e.ok(get("/v1/inventory/receipts/"+r.Id.String(), e.mA, htxA), http.StatusOK, &ra)
	if ra.Cancelled || len(ra.Lines) != 1 || ra.Lines[0].Qty != "100" || len(ra.Photos) != 1 {
		t.Errorf("phiếu nhập HTX A bị đổi: %+v", ra)
	}
	staffB := e.staffIn(e.mB, htxB, "Lê Văn Bê", "0911000009", "079000000009")
	// Id phiếu đã có ở HTX A: HTX B tạo phiếu cùng id bị CONFLICT, phiếu A giữ nguyên.
	e.fail(write(http.MethodPost, "/v1/inventory/receipts", e.mB, htxB, api.ReceiptInput{Id: &r.Id, ReceivedOn: d("2026-12-08"),
		Source: api.StockSourceSupplied, Lines: []api.ReceiptLineInput{line(e.urea.Id, "3", "")}}), http.StatusConflict, shared.CodeConflict)
	e.fail(write(http.MethodPost, "/v1/inventory/issues", e.mB, htxB, api.IssueInput{Id: &iss.Id, IssuedOn: d("2026-12-08"),
		Purpose: api.IssuePurposeOther, StaffId: &staffB.Id, Reason: ptr("Thử"), Lines: []api.IssueLineInput{{MaterialId: e.thuoc.Id, Qty: "1"}}}),
		http.StatusConflict, shared.CodeConflict)
	e.fail(write(http.MethodPost, "/v1/inventory/stocktakes", e.mB, htxB, api.StocktakeCreate{Id: st.Id, CountedOn: d("2026-12-08")}),
		http.StatusConflict, shared.CodeConflict)
	if n := e.count(`SELECT count(*) FROM stock_receipt WHERE id = $1 AND htx_id = $2`, r.Id, htxA); n != 1 {
		t.Error("phiếu nhập HTX A bị đổi HTX")
	}
	if n := e.count(`SELECT count(*) FROM stock_receipt WHERE htx_id = $1`, htxB); n != 2 {
		t.Errorf("HTX B có %d phiếu nhập, muốn 2", n)
	}
}

// G7-12: giá nhập mua gần nhất theo vật tư cho liên kết HTX; bỏ phiếu đã hủy, phiếu trước mốc ngày, HTX khác.
func TestRecentPrices(t *testing.T) {
	e := setup(t)
	e.receive(line(e.urea.Id, "100", "10000"))
	e.receive(line(e.urea.Id, "50", "10500"))
	cancelled := e.receive(line(e.thuoc.Id, "5", "50000"))
	e.ok(write(http.MethodPost, "/v1/inventory/receipts/"+cancelled.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Nhập nhầm"}),
		http.StatusOK, nil)
	ctx := context.Background()
	got, err := e.svc.RecentPrices(ctx, htxA, time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].MaterialID != e.urea.Id || got[0].UnitPrice != 10500 || got[0].Unit != "kg" {
		t.Fatalf("giá nhập gần nhất: %+v", got)
	}
	if got, err = e.svc.RecentPrices(ctx, htxA, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)); err != nil || len(got) != 0 {
		t.Fatalf("phiếu trước mốc ngày: %+v %v", got, err)
	}
	if got, err = e.svc.RecentPrices(ctx, htxB, time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)); err != nil || len(got) != 0 {
		t.Fatalf("HTX B thấy giá HTX A: %+v %v", got, err)
	}
}

// Thành tiền (số lượng × đơn giá) hay tổng phiếu vượt trần tiền thì báo lỗi ở ô số lượng, không lưu số tràn int64.
func TestAmountOverflow(t *testing.T) {
	e := setup(t)
	receipt := func(lines ...api.ReceiptLineInput) req {
		return write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: newID(), ReceivedOn: d("2026-12-08"),
			Source: api.StockSourcePurchase, SupplierName: ptr("Đại lý Thử"), Lines: lines})
	}
	if got := e.invalid(receipt(line(e.urea.Id, "99999999999", "999999999999999"))); got["lines.0.qty"] != "Thành tiền quá lớn" {
		t.Errorf("dòng tràn: %v", got)
	}
	// Mỗi dòng 6×10^14 đồng hợp lệ, tổng 1,2×10^15 vượt trần.
	if got := e.invalid(receipt(line(e.urea.Id, "600000", "1000000000"), line(e.thuoc.Id, "600000", "1000000000"))); got["lines.1.qty"] != "Thành tiền quá lớn" ||
		got["lines.0.qty"] != "" {
		t.Errorf("tổng tràn: %v", got)
	}
	if n := e.count(`SELECT count(*) FROM stock_receipt WHERE htx_id = $1`, htxA); n != 0 {
		t.Fatalf("đã lưu %d phiếu nhập tràn", n)
	}

	e.receive(line(e.urea.Id, "100", "10000"))
	sale := api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"), Purpose: api.IssuePurposeSale, StaffId: &e.buyer.Id, Payment: ptr(api.PaymentStatusDebt),
		Lines: []api.IssueLineInput{{MaterialId: e.urea.Id, Qty: "10", UnitPrice: ptr("999999999999999")}}}
	if got := e.invalid(write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, sale)); got["lines.0.qty"] != "Thành tiền quá lớn" {
		t.Errorf("phiếu bán tràn: %v", got)
	}
	if n := e.count(`SELECT count(*) FROM stock_issue WHERE htx_id = $1`, htxA); n != 0 {
		t.Fatalf("đã lưu %d phiếu xuất tràn", n)
	}
}

// Xuất cho kế hoạch: kế hoạch cây trồng không nhận Thức ăn, Vắc-xin/Thuốc; kế hoạch vật nuôi chỉ nhận Thức ăn,
// Vắc-xin/Thuốc, Nhiên liệu (Diệu chốt 10/12). Nhập kho nhận mọi nhóm.
func TestIssueMaterialGroupByPlanKind(t *testing.T) {
	e := setup(t)
	admin := func(path string, body, out any) {
		t.Helper()
		e.ok(req{method: http.MethodPost, path: path, token: e.admin, body: body}, 0, out)
	}
	var feed, diesel api.Material
	admin("/v1/admin/catalog/materials", api.MaterialInput{Name: "Cám heo", Group: api.MaterialGroupFeed, Unit: "kg"}, &feed)
	admin("/v1/admin/catalog/materials", api.MaterialInput{Name: "Dầu diesel", Group: api.MaterialGroupFuel, Unit: "lít"}, &diesel)
	var pig api.Livestock
	var breed api.LivestockBreed
	admin("/v1/admin/catalog/livestock", api.LivestockInput{Name: "Heo"}, &pig)
	admin("/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{LivestockId: pig.Id, Name: "Yorkshire", YieldUnit: api.YieldUnitKg}, &breed)
	var proc api.ProcessDetail
	admin("/v1/admin/catalog/processes", api.CreateProcess{Name: "qt-heo", Code: ptr("qt-heo"), LivestockId: &pig.Id, Stages: &[]string{"Nuôi"}}, &proc)
	path := "/v1/admin/catalog/processes/" + proc.Id.String()
	e.ok(req{method: http.MethodPut, path: path + "/content", token: e.admin, body: api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{
		Name: "Nuôi", Steps: []api.ProcessStep{{Name: "Cho ăn", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart,
			Guide: "Cho ăn ngày 2 lần", Materials: []api.ProcessStepMaterial{{MaterialId: feed.Id, QtyPerHa: "1"}}}},
	}}}}, 0, nil)
	admin(path+"/publish", nil, &proc)
	e.receive(line(e.urea.Id, "100", "10000"), line(feed.Id, "100", "8000"), line(diesel.Id, "100", "20000"))

	kind, heads := api.PlanKindLivestock, 20
	var pigPlan, ricePlan api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{Id: newID(), SeasonId: e.winter.Id, Kind: &kind, LivestockBreedId: &breed.Id,
		ProcessId: proc.Id, Members: []api.PlanMemberInput{{StaffId: e.worker.Id, HeadCount: &heads}}, StartsOn: d("2026-11-20"),
		EndsOn: d("2027-03-10"), ExpectedYield: "2000"}), http.StatusCreated, &pigPlan)
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{Id: newID(), SeasonId: e.winter.Id, VarietyId: &e.om18.Id,
		ProcessId: e.qtLua.Id, Members: []api.PlanMemberInput{{StaffId: e.worker.Id, AreaHa: ptr("60")}}, StartsOn: d("2026-11-20"),
		EndsOn: d("2027-03-10"), ExpectedYield: "390"}), http.StatusCreated, &ricePlan)
	var opts api.PlanOptionList
	e.ok(get("/v1/inventory/plan-options", e.sA, htxA), http.StatusOK, &opts)
	stepOf := map[uuid.UUID]uuid.UUID{}
	for _, p := range opts.Items {
		stepOf[p.Id] = p.Steps[0].Id
	}
	issue := func(plan uuid.UUID, mats ...uuid.UUID) req {
		lines := make([]api.IssueLineInput, 0, len(mats))
		for _, m := range mats {
			lines = append(lines, api.IssueLineInput{MaterialId: m, Qty: "1"})
		}
		step := stepOf[plan]
		return write(http.MethodPost, "/v1/inventory/issues", e.mA, htxA, api.IssueInput{Id: newID(), IssuedOn: d("2026-12-08"),
			Purpose: api.IssuePurposePlan, StaffId: &e.worker.Id, PlanId: &plan, StepId: &step, Lines: lines})
	}
	cropMsg, livestockMsg := "Vật tư nhóm Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi", "Vật nuôi chỉ dùng vật tư nhóm Thức ăn, Vắc-xin/Thuốc, Nhiên liệu"
	if got := e.invalid(issue(ricePlan.Plan.Id, e.urea.Id, feed.Id)); got["lines.1.materialId"] != cropMsg || got["lines.0.materialId"] != "" {
		t.Errorf("Thức ăn cho kế hoạch lúa: %v", got)
	}
	if got := e.invalid(issue(pigPlan.Plan.Id, feed.Id, e.urea.Id)); got["lines.1.materialId"] != livestockMsg || got["lines.0.materialId"] != "" {
		t.Errorf("Phân bón cho kế hoạch vật nuôi: %v", got)
	}
	e.ok(issue(pigPlan.Plan.Id, feed.Id, diesel.Id), http.StatusCreated, nil)
	e.ok(issue(ricePlan.Plan.Id, e.urea.Id, diesel.Id), http.StatusCreated, nil)
	// Xuất khác không theo kế hoạch: mọi nhóm.
	e.ok(e.other(feed.Id, "1"), http.StatusCreated, nil)
	if e.stock(htxA, e.mA, feed.Id) != "98" {
		t.Errorf("tồn Thức ăn: %s", e.stock(htxA, e.mA, feed.Id))
	}
}
