//go:build integration

// Test e2e G6 FN-20 (BRD v1.8): phiếu dịch vụ, tiền dịch vụ (BR-01), lịch máy Của HTX (BR-02, AC-01), hủy trả lịch và
// hoàn tồn (AC-02), bán vật tư qua phiếu xuất (G6-05), công nợ dịch vụ (BR-03), báo cáo máy (BR-04, BR-05), quyền và
// cách ly dữ liệu giữa các HTX. Route dựng như cmd/api.
package service_test

import (
	"bytes"
	"context"
	"encoding/json"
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
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/service"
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

type debtProxy struct{ target inventory.ServiceDebts }

func (p *debtProxy) StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error) {
	return p.target.StaffDebts(ctx, htxID, staffID)
}

type env struct {
	t                 *testing.T
	pool              *pgxpool.Pool
	router            http.Handler
	admin, mA, sA, mB string
	plow, pump, drone api.MachineType
	thuoc             api.Material
	worker, other     api.StaffProfile
	team              api.Team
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
	// Cán bộ A: Dịch vụ chỉ xem.
	exec(`DELETE FROM user_permission WHERE membership_id = $1`, staffMembership)
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'service', 'view')`, staffMembership)
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)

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
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser := auth.RequireUser(tokens)
	cat := catalog.New(pool, nowFn)
	cat.Register(r, requireUser, guard.RequirePlatformAdmin())
	h := htx.New(pool, nowFn)
	prod := production.New(production.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Now: nowFn,
		Stocktakes: inventory.StocktakeChecker(pool)})
	st := staff.New(staff.Deps{Pool: pool, Htx: h.Service(), Plans: prod.Service(), Now: nowFn})
	st.Register(r, requireUser, staff.Guards{
		View: guard.Require(shared.ModuleStaff, shared.LevelView), Edit: guard.Require(shared.ModuleStaff, shared.LevelEdit), Idempotency: idem,
	})
	debts := &debtProxy{}
	inv := inventory.New(inventory.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Staff: st.Service(), Plans: prod.Service(),
		Services: debts, Now: nowFn})
	inv.Register(r, requireUser, inventory.Guards{
		View: guard.Require(shared.ModuleInventory, shared.LevelView), Edit: guard.Require(shared.ModuleInventory, shared.LevelEdit), Idempotency: idem,
	})
	svc := service.New(service.Deps{Pool: pool, Catalog: service.FromCatalog(cat.Service()), Staff: st.Service(), Stock: inv.Service(),
		Seasons: prod.Service(), Now: nowFn})
	debts.target = svc.Service()
	svc.Register(r, requireUser, service.Guards{
		View: guard.Require(shared.ModuleService, shared.LevelView), Edit: guard.Require(shared.ModuleService, shared.LevelEdit), Idempotency: idem,
	})
	e := &env{t: t, pool: pool, router: r, admin: sign(adminID, true), mA: sign(managerA, false), sA: sign(staffA, false), mB: sign(managerB, false)}
	machine := func(name string, stage api.FarmingStage) api.MachineType {
		var m api.MachineType
		e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/machine-types", token: e.admin, body: api.MachineTypeInput{Domain: api.MachineDomainCrop, Name: name,
			FarmingStage: stage, AllCrops: true, CropGroups: []api.CropGroup{}, WorkUnit: api.WorkUnitHa}}, 0, &m)
		return m
	}
	e.plow = machine("Máy cày", api.FarmingStageLandPrep)
	e.pump = machine("Máy bơm", api.FarmingStageIrrigation)
	e.drone = machine("Phun thuốc bằng drone", api.FarmingStageCareSpraying)
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/materials", token: e.admin, body: api.MaterialInput{Name: "Thuốc trừ sâu",
		Group: api.MaterialGroupPesticide, Unit: "chai"}}, 0, &e.thuoc)
	e.worker = e.staffProfile("Nguyễn Văn Máy", "0911000001", "079000000001")
	e.other = e.staffProfile("Lê Thị Ruộng", "0911000002", "079000000002")
	e.ok(write(http.MethodPost, "/v1/staff/teams", e.mA, htxA, api.TeamInput{Id: ptr(uuid.Must(uuid.NewV7())), Name: "Tổ Ấp 3",
		MemberIds: []uuid.UUID{e.worker.Id, e.other.Id}}), http.StatusCreated, &e.team)
	// Nhập 10 chai thuốc vào kho HTX A.
	price := "50000"
	e.ok(write(http.MethodPost, "/v1/inventory/receipts", e.mA, htxA, api.ReceiptInput{Id: ptr(uuid.Must(uuid.NewV7())), ReceivedOn: d("2026-12-01"),
		Source: api.StockSourcePurchase, SupplierName: ptr("Đại lý Thử"),
		Lines: []api.ReceiptLineInput{{MaterialId: e.thuoc.Id, Qty: "10", UnitPrice: &price}}}), http.StatusCreated, nil)
	return e
}

func (e *env) staffProfile(name, phone, cccd string) api.StaffProfile {
	e.t.Helper()
	var out api.StaffProfile
	e.ok(write(http.MethodPost, "/v1/staff", e.mA, htxA, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: name, Phone: &phone,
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
	code   int
	body   []byte
	header http.Header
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
	return resp{code: w.Code, body: w.Body.Bytes(), header: w.Header()}
}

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

// machineIn là phiếu thuê máy cho cán bộ.
func (e *env) machineIn(kind api.ServiceKind, mt api.MachineType, src api.MachineSource, on, days, price string) api.ServiceInput {
	return api.ServiceInput{Id: uuid.Must(uuid.NewV7()), Kind: kind, StaffId: &e.worker.Id, WorkOn: d(on), WorkDays: &days,
		MachineTypeId: &mt.Id, MachineSource: &src, UnitPrice: price, Payment: api.PaymentStatusDebt}
}

func (e *env) create(in api.ServiceInput) api.ServiceTicket {
	e.t.Helper()
	var out api.ServiceTicket
	e.ok(write(http.MethodPost, "/v1/services", e.mA, htxA, in), http.StatusCreated, &out)
	return out
}

func (e *env) stock() string {
	e.t.Helper()
	var o api.InventoryOverview
	e.ok(get("/v1/inventory", e.mA, htxA), http.StatusOK, &o)
	for _, it := range o.Items {
		if it.MaterialId == e.thuoc.Id {
			return it.Qty
		}
	}
	return ""
}

// FN-20 BR-01, BR-02, AC-01: tiền = ngày công × giá; máy Của HTX cùng loại không trùng ngày, máy thuê ngoài không kiểm;
// hủy dịch vụ thì lịch máy được trả (AC-02).
func TestMachineSchedule(t *testing.T) {
	e := setup(t)
	first := e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "2", "1200000"))
	if first.Amount != "2400000" || first.Code != "DV-2026-0001" || first.Status != api.ServiceStatusDone || first.Remaining == nil ||
		*first.Remaining != "2400000" || *first.MachineTypeName != "Máy cày" {
		t.Fatalf("phiếu đầu = %+v", first)
	}
	// Ngày công lẻ: 1,5 × 333.333 = 499.999,5 → 500.000 (làm tròn đồng).
	half := e.create(e.machineIn(api.ServiceKindPump, e.pump, api.MachineSourceOwn, "2026-12-08", "1.5", "333333"))
	if half.Amount != "500000" || half.Status != api.ServiceStatusRunning {
		t.Fatalf("ngày công lẻ = %+v", half)
	}

	clash := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "1", "1200000")
	got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, clash))
	if got["workOn"] != "Máy cày đã có lịch ngày này. Chọn ngày khác." {
		t.Fatalf("trùng lịch = %v", got)
	}
	// Máy thuê ngoài cùng loại cùng ngày: không kiểm lịch.
	e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-03", "1", "1300000"))
	// Loại máy khác cùng ngày: được.
	e.create(e.machineIn(api.ServiceKindPump, e.pump, api.MachineSourceOwn, "2026-12-03", "1", "300000"))

	// Sửa phiếu khác sang ngày đã có lịch: bị chặn; sửa chính phiếu giữ ngày: được.
	moved := e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-04", "1", "1200000"))
	in := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "1", "1200000")
	in.Id = moved.Id
	if got := e.invalid(write(http.MethodPut, "/v1/services/"+moved.Id.String(), e.mA, htxA, in)); got["workOn"] == "" {
		t.Fatalf("sửa trùng lịch = %v", got)
	}
	keep := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "3", "1000000")
	keep.Id = first.Id
	var updated api.ServiceTicket
	e.ok(write(http.MethodPut, "/v1/services/"+first.Id.String(), e.mA, htxA, keep), http.StatusOK, &updated)
	if updated.Amount != "3000000" || *updated.WorkDays != "3" {
		t.Fatalf("sửa = %+v", updated)
	}

	// AC-02: hủy thì lịch máy được trả; phiếu không xóa.
	e.invalid(write(http.MethodPost, "/v1/services/"+first.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: " "}))
	var cancelled api.ServiceTicket
	e.ok(write(http.MethodPost, "/v1/services/"+first.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Cán bộ không dùng nữa"}),
		http.StatusOK, &cancelled)
	if !cancelled.Cancelled || cancelled.Status != api.ServiceStatusCancelled || cancelled.Remaining != nil {
		t.Fatalf("đã hủy = %+v", cancelled)
	}
	e.create(clash)
	e.fail(write(http.MethodPost, "/v1/services/"+first.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Lần hai"}),
		http.StatusConflict, shared.CodeDocumentCancelled)
	e.fail(write(http.MethodPut, "/v1/services/"+first.Id.String(), e.mA, htxA, keep), http.StatusConflict, shared.CodeDocumentCancelled)
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity = 'service_ticket' AND entity_id = $1`,
		first.Id.String()).Scan(&n); err != nil || n != 3 {
		t.Fatalf("audit_log = %d, %v", n, err)
	}
	// Gửi trùng id: CONFLICT.
	e.fail(write(http.MethodPost, "/v1/services", e.mA, htxA, clash), http.StatusConflict, shared.CodeConflict)
}

// FN-20 AC-02, G6-05: bán vật tư lập phiếu xuất "Bán cho cán bộ", không bán quá tồn; hủy thì tồn quay lại số cũ.
func TestMaterialSale(t *testing.T) {
	e := setup(t)
	sale := func(qty string) api.ServiceInput {
		return api.ServiceInput{Id: uuid.Must(uuid.NewV7()), Kind: api.ServiceKindMaterial, StaffId: &e.worker.Id, WorkOn: d("2026-12-08"),
			MaterialId: &e.thuoc.Id, Qty: &qty, UnitPrice: "60000", Payment: api.PaymentStatusDebt}
	}
	got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, sale("12")))
	if got["qty"] != "Kho chỉ còn 10 chai. Nhập số nhỏ hơn hoặc lập phiếu nhập thêm." {
		t.Fatalf("bán quá tồn = %v", got)
	}
	if e.stock() != "10" {
		t.Fatalf("tồn sau lỗi = %s", e.stock())
	}
	sold := e.create(sale("4"))
	if sold.Amount != "240000" || sold.IssueId == nil || sold.IssueCode == nil || *sold.MaterialUnit != "chai" || e.stock() != "6" {
		t.Fatalf("bán = %+v, tồn %s", sold, e.stock())
	}
	var issue api.Issue
	e.ok(get("/v1/inventory/issues/"+sold.IssueId.String(), e.mA, htxA), http.StatusOK, &issue)
	if issue.Purpose != api.IssuePurposeSale || *issue.Total != "240000" || issue.StaffId != e.worker.Id || *issue.Payment != api.PaymentStatusDebt {
		t.Fatalf("phiếu xuất = %+v", issue)
	}
	// Phiếu xuất do dịch vụ lập không hủy ở màn kho: tồn, phiếu xuất và dịch vụ giữ nguyên.
	e.fail(write(http.MethodPost, "/v1/inventory/issues/"+sold.IssueId.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Hủy ở kho"}),
		http.StatusConflict, shared.CodeIssueFromService)
	e.ok(get("/v1/inventory/issues/"+sold.IssueId.String(), e.mA, htxA), http.StatusOK, &issue)
	var kept api.ServiceTicket
	e.ok(get("/v1/services/"+sold.Id.String(), e.mA, htxA), http.StatusOK, &kept)
	if e.stock() != "6" || issue.Cancelled || kept.Cancelled {
		t.Fatalf("sau hủy ở kho bị chặn: tồn %s, phiếu xuất hủy %v, dịch vụ hủy %v", e.stock(), issue.Cancelled, kept.Cancelled)
	}
	// Bán vật tư cho tổ: không cho (phiếu xuất theo cán bộ).
	team := sale("1")
	team.StaffId, team.TeamId, team.Payment = nil, &e.team.Id, api.PaymentStatusPaid
	if got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, team)); got["staffId"] == "" {
		t.Fatalf("bán cho tổ = %v", got)
	}

	// Sửa số lượng: phiếu xuất cũ hủy bằng chứng từ đảo, lập phiếu mới; tồn theo số mới.
	edit := sale("7")
	edit.Id = sold.Id
	var updated api.ServiceTicket
	e.ok(write(http.MethodPut, "/v1/services/"+sold.Id.String(), e.mA, htxA, edit), http.StatusOK, &updated)
	if e.stock() != "3" || *updated.IssueId == *sold.IssueId || updated.Amount != "420000" {
		t.Fatalf("sửa bán: tồn %s, %+v", e.stock(), updated)
	}
	var old api.Issue
	e.ok(get("/v1/inventory/issues/"+sold.IssueId.String(), e.mA, htxA), http.StatusOK, &old)
	if !old.Cancelled {
		t.Fatal("phiếu xuất cũ phải bị hủy")
	}
	// Công nợ: khoản bán vật tư nằm ở phiếu xuất (kind issue).
	var debt api.StaffDebt
	e.ok(get("/v1/inventory/debts?staffId="+e.worker.Id.String(), e.mA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "420000" || len(debt.Items) != 1 || debt.Items[0].Kind != api.DebtKindIssue || debt.Items[0].Id != *updated.IssueId {
		t.Fatalf("công nợ = %+v", debt)
	}
	// Ghi thu ở phiếu xuất rồi: dịch vụ không sửa được nữa (G6-23).
	e.ok(write(http.MethodPost, "/v1/inventory/issues/"+updated.IssueId.String()+"/payments", e.mA, htxA,
		api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "100000", PaidOn: d("2026-12-08")}), http.StatusCreated, nil)
	if got := e.invalid(write(http.MethodPut, "/v1/services/"+sold.Id.String(), e.mA, htxA, edit)); got["payment"] == "" {
		t.Fatalf("sửa khi đã thu = %v", got)
	}
	var after api.ServiceTicket
	e.ok(get("/v1/services/"+sold.Id.String(), e.mA, htxA), http.StatusOK, &after)
	if after.Paid != "100000" || *after.Remaining != "320000" {
		t.Fatalf("đã thu ở dịch vụ = %+v", after)
	}

	// AC-02: hủy dịch vụ thì tồn quay lại số cũ.
	e.ok(write(http.MethodPost, "/v1/services/"+sold.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Trả lại hàng"}),
		http.StatusOK, nil)
	if e.stock() != "10" {
		t.Fatalf("tồn sau hủy = %s", e.stock())
	}
}

// FN-20 BR-03, G6-03: dịch vụ thuê máy Ghi nợ cộng công nợ cán bộ, "Ghi đã thu" theo phiếu dịch vụ; dịch vụ cho tổ chỉ
// Đã thu; người nhận có tài khoản nhận thông báo kèm số tiền.
func TestDebtAndTeam(t *testing.T) {
	e := setup(t)
	svc := e.create(e.machineIn(api.ServiceKindHarvest, e.plow, api.MachineSourceRented, "2026-12-05", "2", "900000"))
	var debt api.StaffDebt
	e.ok(get("/v1/inventory/debts?staffId="+e.worker.Id.String(), e.mA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "1800000" || len(debt.Items) != 1 || debt.Items[0].Kind != api.DebtKindService || debt.Items[0].Id != svc.Id ||
		debt.Items[0].Code != svc.Code {
		t.Fatalf("công nợ dịch vụ = %+v", debt)
	}
	pay := func(amount string) req {
		return write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/payments", e.mA, htxA,
			api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: amount, PaidOn: d("2026-12-08")})
	}
	if got := e.invalid(pay("1800001")); got["amount"] != "Số tiền lớn hơn số còn nợ" {
		t.Fatalf("thu quá = %v", got)
	}
	var paid api.ServiceTicket
	e.ok(pay("800000"), http.StatusCreated, &paid)
	if paid.Paid != "800000" || *paid.Remaining != "1000000" {
		t.Fatalf("đã thu = %+v", paid)
	}
	e.ok(get("/v1/inventory/debts?staffId="+e.worker.Id.String(), e.mA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "1000000" {
		t.Fatalf("công nợ sau thu = %+v", debt)
	}
	// Hủy phiếu Ghi nợ: ra khỏi công nợ.
	e.ok(write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Nhập nhầm"}), http.StatusOK, nil)
	e.ok(get("/v1/inventory/debts?staffId="+e.worker.Id.String(), e.mA, htxA), http.StatusOK, &debt)
	if debt.Remaining != "0" || len(debt.Items) != 0 {
		t.Fatalf("công nợ sau hủy = %+v", debt)
	}

	// Thành viên HTX không dùng app: không gửi thông báo tiền dịch vụ (09/12).
	var notes int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM notification WHERE type = 'service_charge'`).Scan(&notes); err != nil {
		t.Fatal(err)
	}
	if notes != 0 {
		t.Fatalf("thông báo tiền dịch vụ = %d", notes)
	}

	// Tổ: Ghi nợ bị chặn, Đã thu được; tổ có 2 thành viên.
	team := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-10", "3", "1000000")
	team.StaffId, team.TeamId = nil, &e.team.Id
	if got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, team)); got["payment"] == "" {
		t.Fatalf("tổ ghi nợ = %v", got)
	}
	team.Payment = api.PaymentStatusPaid
	out := e.create(team)
	if out.RecipientName != "Tổ Ấp 3" || out.TeamMemberCount == nil || *out.TeamMemberCount != 2 || out.Paid != "3000000" {
		t.Fatalf("dịch vụ tổ = %+v", out)
	}

	// Kiểm form: thiếu người nhận, ngày công, tên loại tự tạo; loại máy không bắt buộc (D09-10).
	bad := api.ServiceInput{Id: uuid.Must(uuid.NewV7()), Kind: api.ServiceKindCustom, WorkOn: d("2026-12-08"), UnitPrice: "1", Payment: api.PaymentStatusPaid}
	got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, bad))
	for _, f := range []string{"staffId", "customName", "workDays"} {
		if got[f] == "" {
			t.Errorf("thiếu lỗi %s: %v", f, got)
		}
	}
	if got["machineTypeId"] != "" || got["machineSource"] != "" {
		t.Errorf("loại máy không bắt buộc: %v", got)
	}
	// Có loại máy mà thiếu nguồn máy thì vẫn báo lỗi nguồn.
	half := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-11", "1", "1000000")
	half.MachineSource = nil
	if got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, half)); got["machineSource"] == "" {
		t.Errorf("thiếu nguồn máy: %v", got)
	}
	// Thuê máy cày không chọn loại máy vẫn lưu được.
	noMachine := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-11", "2", "900000")
	noMachine.MachineTypeId, noMachine.MachineSource = nil, nil
	if out := e.create(noMachine); out.MachineTypeId != nil || out.Amount != "1800000" {
		t.Errorf("thuê máy không chọn loại máy = %+v", out)
	}
	if got["staffId"] != "Chưa chọn thành viên HTX nhận dịch vụ" {
		t.Errorf("câu lỗi người nhận = %q", got["staffId"])
	}
}

// DSDichVu: tab, số đếm, tổng ngày công và tiền (phiếu chưa hủy); BaoCaoMay: năm, chỉ phiếu chưa hủy, thuê ngoài,
// mọi loại máy kể cả 0 lần (BR-04, BR-05); xuất Excel.
func TestListAndReport(t *testing.T) {
	e := setup(t)
	e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "2", "1000000"))
	e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-03", "1", "1200000"))
	cancel := e.create(e.machineIn(api.ServiceKindPump, e.pump, api.MachineSourceOwn, "2026-12-04", "1", "500000"))
	e.ok(write(http.MethodPost, "/v1/services/"+cancel.Id.String()+"/cancel", e.mA, htxA, api.CancelInput{Reason: "Mưa"}), http.StatusOK, nil)
	custom := e.machineIn(api.ServiceKindCustom, e.pump, api.MachineSourceOwn, "2026-12-06", "1", "400000")
	custom.CustomName = ptr("Bơm nước tưới")
	e.create(custom)
	qty := "2"
	e.create(api.ServiceInput{Id: uuid.Must(uuid.NewV7()), Kind: api.ServiceKindMaterial, StaffId: &e.other.Id, WorkOn: d("2026-12-07"),
		MaterialId: &e.thuoc.Id, Qty: &qty, UnitPrice: "60000", Payment: api.PaymentStatusPaid})

	var all api.ServiceList
	e.ok(get("/v1/services", e.sA, htxA), http.StatusOK, &all)
	if all.Total != 5 || all.Counts != (api.ServiceCounts{All: 5, Material: 1, Machine: 3, Other: 1}) || all.WorkDays != "4" ||
		all.Amount != "3720000" {
		t.Fatalf("danh sách = %+v", all)
	}
	var tab api.ServiceList
	e.ok(get("/v1/services?tab=machine&q=m%C3%A1y%20c%C3%A0y", e.sA, htxA), http.StatusOK, &tab)
	if tab.Total != 2 || tab.Counts.All != 2 {
		t.Fatalf("tab Thuê máy, tìm máy cày = %+v", tab)
	}
	e.ok(get("/v1/services?tab=other", e.sA, htxA), http.StatusOK, &tab)
	if tab.Total != 1 || *tab.Items[0].CustomName != "Bơm nước tưới" {
		t.Fatalf("tab Khác = %+v", tab)
	}
	var opts api.ServiceOptions
	e.ok(get("/v1/services/options", e.sA, htxA), http.StatusOK, &opts)
	if len(opts.Staff) != 2 || len(opts.Teams) != 1 || opts.Teams[0].MemberCount != 2 || len(opts.MachineTypes) != 3 ||
		len(opts.Materials) != 1 || opts.Materials[0].Qty != "8" || opts.WarehouseName != "Kho HTX Thử A" {
		t.Fatalf("lựa chọn = %+v", opts)
	}

	var rep api.MachineReport
	e.ok(get("/v1/services/machine-report?year=2026", e.sA, htxA), http.StatusOK, &rep)
	if rep.Year != 2026 || rep.Count != 3 || rep.RentedCount != 1 || rep.Amount != "3600000" || len(rep.Items) != 3 {
		t.Fatalf("báo cáo = %+v", rep)
	}
	byName := map[string]api.MachineReportItem{}
	for _, it := range rep.Items {
		byName[it.Name] = it
	}
	if p := byName["Máy cày"]; p.Count != 2 || p.OwnCount != 1 || p.RentedCount != 1 || p.Amount != "3200000" || *p.AvgUnitPrice != "1066667" {
		t.Fatalf("máy cày = %+v", p)
	}
	if p := byName["Máy bơm"]; p.Count != 1 || p.Amount != "400000" {
		t.Fatalf("máy bơm (phiếu hủy không tính) = %+v", p)
	}
	if p := byName["Phun thuốc bằng drone"]; p.Count != 0 || p.AvgUnitPrice != nil {
		t.Fatalf("drone = %+v", p)
	}
	e.ok(get("/v1/services/machine-report?year=2025", e.sA, htxA), http.StatusOK, &rep)
	if rep.Count != 0 || rep.Amount != "0" {
		t.Fatalf("năm 2025 = %+v", rep)
	}
	r := e.send(get("/v1/services/machine-report/export?year=2026", e.sA, htxA))
	if r.code != http.StatusOK || !strings.HasPrefix(r.header.Get("Content-Type"), "application/vnd.openxmlformats") || len(r.body) < 100 {
		t.Fatalf("xuất Excel: %d %s", r.code, r.header)
	}
}

// Quyền và cách ly HTX: Cán bộ HTX chỉ xem thì không ghi; người HTX khác không đọc, không ghi phiếu của HTX A.
func TestPermissionAndIsolation(t *testing.T) {
	e := setup(t)
	svc := e.create(e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "1", "1000000"))
	e.fail(write(http.MethodPost, "/v1/services", e.sA, htxA, e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-03", "1", "1")),
		http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/cancel", e.sA, htxA, api.CancelInput{Reason: "x"}),
		http.StatusForbidden, shared.CodeForbidden)
	// Người HTX B gọi với X-Htx-Id của A: bị chặn ở quyền.
	e.fail(get("/v1/services/"+svc.Id.String(), e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	// Người HTX B trong HTX B: không thấy phiếu của A.
	e.fail(get("/v1/services/"+svc.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/cancel", e.mB, htxB, api.CancelInput{Reason: "x"}),
		http.StatusNotFound, shared.CodeNotFound)
	in := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceOwn, "2026-12-03", "1", "1")
	in.Id = svc.Id
	e.fail(write(http.MethodPut, "/v1/services/"+svc.Id.String(), e.mB, htxB, in), http.StatusBadRequest, shared.CodeValidationFailed)
	e.fail(write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/payments", e.mB, htxB,
		api.PaymentInput{Id: uuid.Must(uuid.NewV7()), Amount: "1", PaidOn: d("2026-12-08")}), http.StatusNotFound, shared.CodeNotFound)
	var list api.ServiceList
	e.ok(get("/v1/services", e.mB, htxB), http.StatusOK, &list)
	if list.Total != 0 {
		t.Fatalf("HTX B thấy %d phiếu", list.Total)
	}
	var rep api.MachineReport
	e.ok(get("/v1/services/machine-report", e.mB, htxB), http.StatusOK, &rep)
	if rep.Count != 0 {
		t.Fatalf("báo cáo HTX B = %+v", rep)
	}
	// Cán bộ của HTX A không chọn được ở HTX B.
	other := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-03", "1", "1")
	if got := e.invalid(write(http.MethodPost, "/v1/services", e.mB, htxB, other)); got["staffId"] == "" {
		t.Fatalf("cán bộ HTX khác = %v", got)
	}
	// Id phiếu, id khoản thu đã có ở HTX A: HTX B gửi cùng id bị CONFLICT, dữ liệu A giữ nguyên.
	var staffB api.StaffProfile
	e.ok(write(http.MethodPost, "/v1/staff", e.mB, htxB, api.StaffInput{Id: ptr(uuid.Must(uuid.NewV7())), FullName: "Trần Văn Bê",
		Phone: ptr("0911000009"), NationalId: ptr("079000000009")}), http.StatusCreated, &staffB)
	dup := e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-04", "1", "1")
	dup.Id, dup.StaffId = svc.Id, &staffB.Id
	e.fail(write(http.MethodPost, "/v1/services", e.mB, htxB, dup), http.StatusConflict, shared.CodeConflict)
	payA := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, "/v1/services/"+svc.Id.String()+"/payments", e.mA, htxA,
		api.PaymentInput{Id: payA, Amount: "1000", PaidOn: d("2026-12-08")}), http.StatusCreated, nil)
	dup.Id = uuid.Must(uuid.NewV7())
	var svcB api.ServiceTicket
	e.ok(write(http.MethodPost, "/v1/services", e.mB, htxB, dup), http.StatusCreated, &svcB)
	e.fail(write(http.MethodPost, "/v1/services/"+svcB.Id.String()+"/payments", e.mB, htxB,
		api.PaymentInput{Id: payA, Amount: "1", PaidOn: d("2026-12-08")}), http.StatusConflict, shared.CodeConflict)
	var a api.ServiceTicket
	e.ok(get("/v1/services/"+svc.Id.String(), e.mA, htxA), http.StatusOK, &a)
	if a.Cancelled || a.Paid != "1000" || a.StaffId == nil || *a.StaffId != e.worker.Id {
		t.Fatalf("phiếu HTX A bị đổi: %+v", a)
	}
	// Không có Idempotency-Key: bị chặn.
	q := write(http.MethodPost, "/v1/services", e.mA, htxA, e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-03", "1", "1"))
	q.key = ""
	e.fail(q, http.StatusBadRequest, shared.CodeIdempotencyKeyRequired)
}

// Thành tiền (ngày công hay số lượng × đơn giá) vượt trần tiền thì báo lỗi ở ô tương ứng, không lưu số tràn int64.
func TestAmountOverflow(t *testing.T) {
	e := setup(t)
	huge := "999999999999999"
	got := e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA,
		e.machineIn(api.ServiceKindPlow, e.plow, api.MachineSourceRented, "2026-12-08", "99999999999", huge)))
	if got["workDays"] != "Thành tiền quá lớn" {
		t.Errorf("ngày công tràn: %v", got)
	}
	qty := "5"
	got = e.invalid(write(http.MethodPost, "/v1/services", e.mA, htxA, api.ServiceInput{Id: uuid.Must(uuid.NewV7()),
		Kind: api.ServiceKindMaterial, StaffId: &e.worker.Id, WorkOn: d("2026-12-08"), MaterialId: &e.thuoc.Id, Qty: &qty, UnitPrice: huge,
		Payment: api.PaymentStatusDebt}))
	if got["qty"] != "Thành tiền quá lớn" {
		t.Errorf("bán vật tư tràn: %v", got)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM service_ticket) + (SELECT count(*) FROM stock_issue)`).
		Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 || e.stock() != "10" {
		t.Fatalf("đã lưu %d phiếu tràn, tồn %s", n, e.stock())
	}
}
