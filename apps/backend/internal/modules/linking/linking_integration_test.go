//go:build integration

// Test e2e G7 FN-26, FN-27, FN-07 B4 (BRD v1.8): HTX xin, HTX kia đồng ý (chỉ bớt), Admin duyệt (chỉ bớt) hoặc từ
// chối có lý do, chưa duyệt thì không xem được (FN-26 AC-01), chỉ loại đã duyệt (AC-02), thu hồi mất quyền ngay
// (FN-27 AC-01), quá hạn tự Hết hạn (AC-02), xin trùng (G7-19), xin thêm (G7-16), người xem do Admin chọn (FN-07 BR-03),
// cách ly với HTX khác. Số liệu so sánh lấy qua interface nên test dùng bản giả; SQL của từng module có test riêng.
package linking_test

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
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/account"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/linking"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/sales"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA     = uuid.MustParse("0193c000-0000-7000-8000-00000000000a") // xin xem
	htxB     = uuid.MustParse("0193c000-0000-7000-8000-00000000000b") // có dữ liệu
	htxC     = uuid.MustParse("0193c000-0000-7000-8000-00000000000c") // HTX khác
	htxD     = uuid.MustParse("0193c000-0000-7000-8000-00000000000d") // chưa bật module Liên kết HTX
	adminID  = uuid.MustParse("0193c000-0000-7000-8000-000000000301")
	managerA = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193c000-0000-7000-8000-000000000102") // quyền Xem module Liên kết HTX
	plainA   = uuid.MustParse("0193c000-0000-7000-8000-000000000103") // không có quyền module Liên kết HTX
	managerB = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
	managerC = uuid.MustParse("0193c000-0000-7000-8000-000000000401")
)

// start: 10:00 ngày 08/12/2026 giờ Việt Nam.
var start = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

var season = uuid.MustParse("0193c000-0000-7000-8000-000000000901")

type fakePlans struct{}

func (fakePlans) CurrentSeason(_ context.Context, _ uuid.UUID) (*api.SeasonWindow, error) {
	return &api.SeasonWindow{SeasonId: season, Kind: api.SeasonKindWinterSpring, Year: 2026,
		StartsOn: d("2026-11-01"), EndsOn: d("2027-03-31")}, nil
}

func (fakePlans) LinkFacts(_ context.Context, htxID, seasonID uuid.UUID, _ time.Time) (production.LinkFacts, error) {
	if seasonID != season {
		return production.LinkFacts{}, nil
	}
	day := func(s string) *time.Time { t := d(s).Time; return &t }
	if htxID == htxB {
		return production.LinkFacts{StartsOn: day("2026-11-18"), RiceAreaHa: "142", MainVariety: ptr("OM18"), SownPct: ptr(71),
			CurrentStep: ptr("Bón đợt 1"), StepsDone: 3, StepsTotal: 10,
			Yields: []production.YieldFact{{Crop: "Lúa", Unit: "ton", Expected: "800", Harvested: ptr("120")}}}, nil
	}
	return production.LinkFacts{StartsOn: day("2026-11-20"), RiceAreaHa: "86.5", MainVariety: ptr("OM18"), SownPct: ptr(62),
		Yields: []production.YieldFact{{Crop: "Lúa", Unit: "ton", Expected: "500"}, {Crop: "Ớt", Unit: "kg", Expected: "900"}}}, nil
}

var urea, ddp = uuid.MustParse("0193c000-0000-7000-8000-000000000a01"), uuid.MustParse("0193c000-0000-7000-8000-000000000a02")

type fakeMaterials struct{}

func (fakeMaterials) RecentPrices(_ context.Context, htxID uuid.UUID, since time.Time) ([]inventory.MaterialPrice, error) {
	if !since.Equal(time.Date(2026, 9, 9, 0, 0, 0, 0, time.UTC)) {
		return nil, nil
	}
	if htxID == htxB {
		return []inventory.MaterialPrice{{MaterialID: urea, Name: "Phân Urê", Unit: "kg", UnitPrice: 12000}}, nil
	}
	return []inventory.MaterialPrice{{MaterialID: ddp, Name: "DAP", Unit: "kg", UnitPrice: 18000},
		{MaterialID: urea, Name: "Phân Urê", Unit: "kg", UnitPrice: 12500}}, nil
}

type fakeSales struct{}

func (fakeSales) RecentPrices(_ context.Context, _ uuid.UUID) ([]sales.SalePrice, error) {
	return []sales.SalePrice{{Product: "Lúa OM18", Unit: "kg", Price: 7500}}, nil
}

type fakeLots struct{}

func (fakeLots) List(_ context.Context, htxID uuid.UUID, _ *string) (api.QrContractList, error) {
	if htxID != htxB {
		return api.QrContractList{Items: []api.QrContract{}}, nil
	}
	t1, t2 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	return api.QrContractList{Items: []api.QrContract{
		{ProductName: "Lúa OM18", QrCode: ptr("QR0001"), QrCreatedAt: &t1, BuyerName: "Bên mua thử"},
		{ProductName: "Rơm", QrCode: ptr("QR0002"), QrCreatedAt: &t2, BuyerName: "Bên mua thử"},
		{ProductName: "Lúa OM18"},
	}}, nil
}

type env struct {
	t                         *testing.T
	pool                      *pgxpool.Pool
	router                    http.Handler
	clock                     *time.Time
	admin, mA, sA, pA, mB, mC string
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
	exec(`INSERT INTO adm_unit (code, name, level, effective_from, updated_at) VALUES ('86', 'Vĩnh Long', 'province', '2025-07-01', now())
	      ON CONFLICT (code) DO NOTHING`)
	exec(`INSERT INTO htx (id, name, registration_no, address, province_code, updated_at) VALUES
	  ($1, 'HTX Cây Trôm', 'DK-A', 'Ấp 1', '86', now()), ($2, 'HTX Long Thạnh', 'DK-B', 'Ấp 2', '86', now()),
	  ($3, 'HTX Mỹ An', 'DK-C', 'Ấp 3', NULL, now()), ($4, 'HTX Tắt Liên Kết', 'DK-D', 'Ấp 4', NULL, now())`, htxA, htxB, htxC, htxD)
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, NOT (h = $2 AND m = 'linking'), now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
		[]uuid.UUID{htxA, htxB, htxC, htxD}, htxD)
	user := func(id uuid.UUID, phone, name string, admin bool) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, 'active', now())`, id, name, phone, admin)
	}
	user(adminID, "0900000301", "Admin", true)
	user(managerA, "0900000101", "Quản lý A", false)
	user(staffA, "0900000102", "Cán bộ Xem", false)
	user(plainA, "0900000103", "Cán bộ Khác", false)
	user(managerB, "0900000201", "Quản lý B", false)
	user(managerC, "0900000401", "Quản lý C", false)
	member := func(u, h uuid.UUID, role string, perm string) {
		id := uuid.Must(uuid.NewV7())
		exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, $4)`, id, u, h, role)
		exec(`DELETE FROM user_permission WHERE membership_id = $1`, id)
		if perm != "" {
			exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'linking', $2)`, id, perm)
		} else if role == "staff" {
			exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'diary', 'view')`, id)
		}
	}
	member(managerA, htxA, "manager", "")
	member(staffA, htxA, "staff", "view")
	member(plainA, htxA, "staff", "")
	member(managerB, htxB, "manager", "")
	member(managerC, htxC, "manager", "")
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid), ($5::uuid, $6::uuid)) AS x(h, u)`,
		htxA, managerA, htxB, managerB, htxC, managerC)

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
	clock := start
	nowFn := func() time.Time { return clock }
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))
	r := httpserver.NewRouter(httpserver.Options{Logger: quiet})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser, requireAdmin := auth.RequireUser(tokens), guard.RequirePlatformAdmin()
	h := htx.New(pool, nowFn)
	notes := notification.New(pool, nowFn)
	lk := linking.New(linking.Deps{Pool: pool, Managers: h.Service(), Plans: fakePlans{}, Materials: fakeMaterials{}, Sales: fakeSales{},
		Lots: fakeLots{}, Notify: notes.Service(), Logger: quiet, Now: nowFn, WebURL: "https://htx.test"})
	lk.Register(r, requireUser, linking.Guards{
		View: guard.Require(shared.ModuleLinking, shared.LevelView), Edit: guard.Require(shared.ModuleLinking, shared.LevelEdit),
		Idempotency: idem, Admin: requireAdmin,
	})
	account.New(account.Deps{Pool: pool, Htx: h.Service(), Links: lk.Service(), Logger: quiet, Now: nowFn}).
		Register(r, requireUser, requireAdmin)
	return &env{t: t, pool: pool, router: r, clock: &clock, admin: sign(adminID, true), mA: sign(managerA, false),
		sA: sign(staffA, false), pA: sign(plainA, false), mB: sign(managerB, false), mC: sign(managerC, false)}
}

type req struct {
	method, path, token string
	htx                 *uuid.UUID
	key                 string
	body                any
}

func (e *env) send(q req) (int, []byte) {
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
	return w.Code, w.Body.Bytes()
}

func (e *env) ok(q req, status int, out any) {
	e.t.Helper()
	code, body := e.send(q)
	if (status == 0 && (code < 200 || code > 299)) || (status != 0 && code != status) {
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
	Details []api.FieldError `json:"details"`
}

func (e *env) fail(q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	got, body := e.send(q)
	var b errBody
	if err := json.Unmarshal(body, &b); err != nil {
		e.t.Fatalf("body %q: %v", body, err)
	}
	if got != status || b.Code != code {
		e.t.Fatalf("%s %s: %d %s, muốn %d %s: %s", q.method, q.path, got, b.Code, status, code, body)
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

func admin(method, path, token string, body any) req {
	return req{method: method, path: path, token: token, body: body}
}

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

func types(ts ...api.LinkDataType) []api.LinkDataType { return ts }

func (e *env) request(token string, h, owner uuid.UUID, months api.LinkMonths, ts ...api.LinkDataType) api.Link {
	e.t.Helper()
	var out api.Link
	e.ok(write(http.MethodPost, "/v1/links", token, h, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: owner, DataTypes: ts,
		Months: months, Reason: ptr("Cùng làm vụ Đông Xuân")}), http.StatusCreated, &out)
	return out
}

func (e *env) adminCreate(viewer, owner uuid.UUID, months api.LinkMonths, ts ...api.LinkDataType) api.Link {
	e.t.Helper()
	var out api.Link
	e.ok(admin(http.MethodPost, "/v1/admin/links", e.admin, api.AdminLinkInput{ViewerHtxId: viewer, OwnerHtxId: owner, DataTypes: ts,
		Months: months}), http.StatusCreated, &out)
	return out
}

func (e *env) grant(user, owner uuid.UUID) {
	e.t.Helper()
	var acc api.Account
	e.ok(admin(http.MethodGet, "/v1/admin/accounts/"+user.String(), e.admin, nil), http.StatusOK, &acc)
	e.ok(admin(http.MethodPut, "/v1/admin/accounts/"+user.String(), e.admin, api.AccountUpdate{FullName: acc.FullName, Role: acc.Role,
		Position: acc.Position, ViewHtxIds: &[]uuid.UUID{owner}}), http.StatusOK, nil)
}

func (e *env) notes(user uuid.UUID, typ api.NotificationType) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM notification WHERE user_id = $1 AND type = $2`,
		user, string(typ)).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func viewPath(id uuid.UUID, typ api.LinkDataType) string {
	return "/v1/links/" + id.String() + "/view?type=" + string(typ)
}

// FN-26 B1-B3, AC-01, G7-14, G7-17, G7-19, G7-20; FN-27 B2-B3, BR-04.
func TestRequestConsentApprove(t *testing.T) {
	e := setup(t)
	var opts api.LinkHtxOptionList
	e.ok(get("/v1/links/options", e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 2 || opts.Items[0].Name != "HTX Long Thạnh" || *opts.Items[0].ProvinceName != "Vĩnh Long" || opts.Items[1].Id != htxC {
		t.Fatalf("HTX chọn được = %+v", opts.Items)
	}
	// Cán bộ HTX chỉ xem (G7-20); thiếu loại dữ liệu; HTX chưa bật module.
	e.fail(write(http.MethodPost, "/v1/links", e.sA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(api.LinkDataTypeDiary), Months: 6}), http.StatusForbidden, shared.CodeForbidden)
	if got := e.invalid(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(), Months: 6}))["dataTypes"]; got != "Chọn ít nhất một loại dữ liệu" {
		t.Fatalf("thiếu loại dữ liệu = %q", got)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxD,
		DataTypes: types(api.LinkDataTypeDiary), Months: 6}))["ownerHtxId"]; got == "" {
		t.Fatal("xin HTX chưa bật module")
	}

	l := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeSalePrice, api.LinkDataTypePlanCalendar, api.LinkDataTypeMaterialPrice)
	if l.Status != api.LinkStatusPendingOwner || !l.Outgoing || len(l.DataTypes) != 3 || l.DataTypes[0] != api.LinkDataTypePlanCalendar ||
		*l.RequestedByName != "Quản lý A" || l.Actions.Decide {
		t.Fatalf("yêu cầu = %+v", l)
	}
	if e.notes(managerB, api.NotificationTypeLinkRequest) != 1 {
		t.Fatal("HTX kia chưa nhận thông báo")
	}
	if got := e.invalid(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(api.LinkDataTypeDiary), Months: 3}))["ownerHtxId"]; got != "Đã gửi yêu cầu cho HTX này, đang chờ duyệt." {
		t.Fatalf("xin trùng khi đang chờ = %q", got)
	}
	var list api.LinkList
	e.ok(get("/v1/links?tab=sent", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Counts.Sent != 1 || list.Counts.Incoming != 0 {
		t.Fatalf("Đã gửi = %+v", list)
	}
	e.ok(get("/v1/links?tab=incoming", e.mB, htxB), http.StatusOK, &list)
	if len(list.Items) != 1 || !list.Items[0].Actions.Decide || list.Items[0].Outgoing {
		t.Fatalf("Chờ duyệt = %+v", list)
	}
	// AC-01: chưa duyệt thì không xem được.
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mA, htxA), http.StatusConflict, shared.CodeLinkStatus)

	// HTX xin không tự đồng ý; HTX khác không thấy.
	e.fail(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mA, htxA, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mC, htxC, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusNotFound, shared.CodeNotFound)
	// G7-14: HTX có dữ liệu chỉ bớt.
	if got := e.invalid(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mB, htxB, api.LinkDecisionInput{
		Decision: api.LinkDecisionApprove, DataTypes: ptr(types(api.LinkDataTypeDiary))}))["dataTypes"]; got == "" {
		t.Fatal("HTX kia thêm loại dữ liệu")
	}
	var agreed api.Link
	e.ok(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove,
		DataTypes: ptr(types(api.LinkDataTypePlanCalendar, api.LinkDataTypeMaterialPrice)), Months: ptr(api.LinkMonths(12))}), http.StatusOK, &agreed)
	if agreed.Status != api.LinkStatusPendingAdmin || len(agreed.DataTypes) != 2 || agreed.Months != 12 || agreed.OwnerDecidedAt == nil {
		t.Fatalf("đồng ý = %+v", agreed)
	}
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mA, htxA), http.StatusConflict, shared.CodeLinkStatus)

	// Admin: chỉ Admin vào được; chỉ bớt (BR-04); từ chối cần lý do.
	e.fail(admin(http.MethodGet, "/v1/admin/links", e.mA, nil), http.StatusForbidden, shared.CodeForbidden)
	var al api.AdminLinkList
	e.ok(admin(http.MethodGet, "/v1/admin/links?tab=pending_admin", e.admin, nil), http.StatusOK, &al)
	if al.Total != 1 || al.Counts.PendingAdmin != 1 || al.Items[0].Viewer.Name != "HTX Cây Trôm" {
		t.Fatalf("Admin chờ duyệt = %+v", al)
	}
	if got := e.invalid(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/decision", e.admin, api.LinkDecisionInput{
		Decision: api.LinkDecisionApprove, DataTypes: ptr(types(api.LinkDataTypeSalePrice))}))["dataTypes"]; got == "" {
		t.Fatal("Admin thêm loại HTX kia đã bỏ")
	}
	if got := e.invalid(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/decision", e.admin, api.LinkDecisionInput{
		Decision: api.LinkDecisionReject}))["reason"]; got != "Từ chối thì cần ghi lý do để hai HTX biết" {
		t.Fatalf("từ chối không lý do = %q", got)
	}
	var approved api.Link
	e.ok(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/decision", e.admin, api.LinkDecisionInput{
		Decision: api.LinkDecisionApprove, DataTypes: ptr(types(api.LinkDataTypePlanCalendar))}), http.StatusOK, &approved)
	if approved.Status != api.LinkStatusActive || approved.StartsOn.String() != "2026-12-08" || approved.EndsOn.String() != "2027-12-07" ||
		len(approved.DataTypes) != 1 {
		t.Fatalf("duyệt = %+v", approved)
	}
	if e.notes(managerA, api.NotificationTypeLinkResult) != 1 || e.notes(managerB, api.NotificationTypeLinkResult) != 1 {
		t.Fatal("hai HTX chưa nhận kết quả")
	}
	e.fail(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/decision", e.admin, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusConflict, shared.CodeLinkStatus)
	// D09-11: duyệt xong người dùng HTX xin xem xem được ngay, không cần Admin chọn từng người.
	e.ok(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mA, htxA), http.StatusOK, nil)
	// G7-19: đang liên kết thì không xin mới.
	if got := e.invalid(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(api.LinkDataTypeDiary), Months: 3}))["ownerHtxId"]; got != "Đã liên kết với HTX này. Mở liên kết cũ để thêm dữ liệu." {
		t.Fatalf("xin trùng khi đang chạy = %q", got)
	}
	e.ok(get("/v1/links", e.mB, htxB), http.StatusOK, &list)
	if list.Counts.Active != 1 || list.Items[0].Outgoing || list.Items[0].Actions.View {
		t.Fatalf("HTX có dữ liệu thấy liên kết = %+v", list)
	}
}

// Xin 4 loại, một bên chỉ cho 2: hai loại được cho vẫn đi tiếp và xem được, hai loại kia bị chặn.
func TestPartialApproval(t *testing.T) {
	four := types(api.LinkDataTypePlanCalendar, api.LinkDataTypeDiary, api.LinkDataTypeYield, api.LinkDataTypeMaterialPrice)
	two := types(api.LinkDataTypePlanCalendar, api.LinkDataTypeYield)
	for name, tc := range map[string]struct{ owner, admin []api.LinkDataType }{
		"HTX có dữ liệu chỉ cho 2": {owner: two, admin: two},
		"Admin chỉ cho 2":          {owner: four, admin: two},
	} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			l := e.request(e.mA, htxA, htxB, 3, four...)
			var agreed api.Link
			e.ok(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mB, htxB,
				api.LinkDecisionInput{Decision: api.LinkDecisionApprove, DataTypes: &tc.owner}), http.StatusOK, &agreed)
			if agreed.Status != api.LinkStatusPendingAdmin || !slices.Equal(agreed.DataTypes, tc.owner) || !slices.Equal(agreed.RequestedTypes, four) {
				t.Fatalf("HTX kia duyệt = %+v", agreed)
			}
			var approved api.Link
			e.ok(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/decision", e.admin,
				api.LinkDecisionInput{Decision: api.LinkDecisionApprove, DataTypes: &tc.admin}), http.StatusOK, &approved)
			if approved.Status != api.LinkStatusActive || !slices.Equal(approved.DataTypes, two) || !slices.Equal(approved.RequestedTypes, four) {
				t.Fatalf("Admin duyệt = %+v", approved)
			}
			for _, u := range []uuid.UUID{managerA, managerB} {
				var body string
				if err := e.pool.QueryRow(context.Background(), `
SELECT body FROM notification WHERE user_id = $1 AND type = $2 ORDER BY created_at DESC LIMIT 1`,
					u, string(api.NotificationTypeLinkResult)).Scan(&body); err != nil || !strings.HasSuffix(body, ". Không cho xem: Nhật ký sản xuất, Giá vật tư") {
					t.Fatalf("thông báo kết quả = %q, %v", body, err)
				}
			}
			for _, typ := range four {
				if slices.Contains(two, typ) {
					e.ok(get(viewPath(l.Id, typ), e.mA, htxA), http.StatusOK, nil)
					continue
				}
				e.fail(get(viewPath(l.Id, typ), e.mA, htxA), http.StatusForbidden, shared.CodeForbidden)
			}
		})
	}
}

// Từ chối ở HTX có dữ liệu và ở Admin: HTX xin được báo, xin lại được.
func TestReject(t *testing.T) {
	e := setup(t)
	l := e.request(e.mA, htxA, htxB, 3, api.LinkDataTypeYield)
	var out api.Link
	e.ok(write(http.MethodPost, "/v1/links/"+l.Id.String()+"/decision", e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionReject,
		Reason: ptr("Chưa cần")}), http.StatusOK, &out)
	if out.Status != api.LinkStatusRejected || out.RejectedByAdmin || *out.RejectReason != "Chưa cần" || e.notes(managerA, api.NotificationTypeLinkResult) != 1 {
		t.Fatalf("HTX từ chối = %+v", out)
	}
	l2 := e.request(e.mA, htxA, htxB, 3, api.LinkDataTypeYield)
	e.ok(write(http.MethodPost, "/v1/links/"+l2.Id.String()+"/decision", e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusOK, nil)
	e.ok(admin(http.MethodPost, "/v1/admin/links/"+l2.Id.String()+"/decision", e.admin, api.LinkDecisionInput{Decision: api.LinkDecisionReject,
		Reason: ptr("Thiếu thông tin")}), http.StatusOK, &out)
	if out.Status != api.LinkStatusRejected || !out.RejectedByAdmin || e.notes(managerB, api.NotificationTypeLinkResult) != 1 {
		t.Fatalf("Admin từ chối = %+v", out)
	}
	var list api.LinkList
	e.ok(get("/v1/links?tab=sent", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 2 || list.Counts.Active != 0 {
		t.Fatalf("Đã gửi sau từ chối = %+v", list)
	}
	var al api.AdminLinkList
	e.ok(admin(http.MethodGet, "/v1/admin/links?tab=closed&q=long", e.admin, nil), http.StatusOK, &al)
	if al.Total != 2 {
		t.Fatalf("Admin tab Đã đóng = %+v", al)
	}
}

// FN-26 AC-02, B5, G7-12: chỉ tab đã duyệt; số liệu hai cột. D09-11: mọi người dùng HTX xin xem đều xem được, không cần
// Admin chọn từng người (mục "Được xem dữ liệu của HTX" FN-07 B4 tạm giữ, chỉ lưu).
func TestViewAndGrants(t *testing.T) {
	e := setup(t)
	l := e.adminCreate(htxA, htxB, 6, api.LinkDataTypePlanCalendar, api.LinkDataTypeYield, api.LinkDataTypeMaterialPrice, api.LinkDataTypeQrTrace)
	if l.Status != api.LinkStatusActive || !l.ByAdmin || e.notes(managerA, api.NotificationTypeLinkResult) != 1 {
		t.Fatalf("Admin tạo = %+v", l)
	}
	var viewable api.HtxRefList
	e.ok(admin(http.MethodGet, "/v1/admin/htx/"+htxA.String()+"/viewable", e.admin, nil), http.StatusOK, &viewable)
	if len(viewable.Items) != 1 || viewable.Items[0].Id != htxB {
		t.Fatalf("HTX được xem = %+v", viewable)
	}
	// Chỉ chọn được HTX đang liên kết.
	if got := e.invalid(admin(http.MethodPut, "/v1/admin/accounts/"+staffA.String(), e.admin, api.AccountUpdate{FullName: "Cán bộ Xem",
		Role: api.AccountRoleStaff, ViewHtxIds: &[]uuid.UUID{htxC}}))["viewHtxIds"]; got == "" {
		t.Fatal("chọn HTX không liên kết")
	}
	e.ok(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mA, htxA), http.StatusOK, nil)
	e.grant(staffA, htxB)
	var acc api.Account
	e.ok(admin(http.MethodGet, "/v1/admin/accounts/"+staffA.String(), e.admin, nil), http.StatusOK, &acc)
	if len(acc.ViewHtx) != 1 || acc.ViewHtx[0].Name != "HTX Long Thạnh" {
		t.Fatalf("Xem dữ liệu HTX = %+v", acc.ViewHtx)
	}
	var accs api.AccountList
	e.ok(admin(http.MethodGet, "/v1/admin/accounts?htxId="+htxA.String(), e.admin, nil), http.StatusOK, &accs)
	for _, a := range accs.Items {
		if (a.Id == staffA) != (len(a.ViewHtx) == 1) {
			t.Fatalf("cột Xem dữ liệu HTX của %s = %+v", a.FullName, a.ViewHtx)
		}
	}

	var got api.Link
	e.ok(get("/v1/links/"+l.Id.String(), e.sA, htxA), http.StatusOK, &got)
	if !got.Actions.View || got.Actions.RequestMore {
		t.Fatalf("thao tác Cán bộ được chọn = %+v", got.Actions)
	}
	e.ok(get("/v1/links/"+l.Id.String(), e.mA, htxA), http.StatusOK, &got)
	if !got.Actions.View || !got.Actions.RequestMore {
		t.Fatalf("thao tác Quản lý không cần chọn = %+v", got.Actions)
	}

	var v api.LinkView
	e.ok(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.sA, htxA), http.StatusOK, &v)
	if v.Season == nil || len(v.Rows) != 5 || v.Rows[0].Metric != api.LinkMetricSeasonStart || *v.Rows[0].Owner != "2026-11-18" ||
		*v.Rows[0].Mine != "2026-11-20" || *v.Rows[1].Owner != "142" || *v.Rows[3].Owner != "71" || v.Rows[4].Mine != nil {
		t.Fatalf("Lịch vụ = %+v", v)
	}
	e.ok(get(viewPath(l.Id, api.LinkDataTypeYield), e.sA, htxA), http.StatusOK, &v)
	if len(v.Rows) != 4 || *v.Rows[0].Label != "Lúa" || *v.Rows[0].Owner != "800" || *v.Rows[1].Owner != "120" || v.Rows[1].Mine != nil ||
		*v.Rows[2].Label != "Ớt" || v.Rows[2].Owner != nil {
		t.Fatalf("Sản lượng = %+v", v.Rows)
	}
	e.ok(get(viewPath(l.Id, api.LinkDataTypeMaterialPrice), e.sA, htxA), http.StatusOK, &v)
	if len(v.Rows) != 2 || *v.Rows[0].Label != "DAP" || v.Rows[0].Owner != nil || *v.Rows[1].Owner != "12000" || *v.Rows[1].Mine != "12500" {
		t.Fatalf("Giá vật tư = %+v", v.Rows)
	}
	e.ok(get(viewPath(l.Id, api.LinkDataTypeQrTrace), e.sA, htxA), http.StatusOK, &v)
	if len(v.Lots) != 2 || v.Lots[0].Code != "QR0002" || v.Lots[0].Url != "https://htx.test/t/QR0002" || *v.Rows[0].Owner != "2" || *v.Rows[0].Mine != "0" {
		t.Fatalf("Truy xuất QR = %+v", v)
	}
	// AC-02: loại chưa duyệt thì không có.
	e.fail(get(viewPath(l.Id, api.LinkDataTypeSalePrice), e.sA, htxA), http.StatusForbidden, shared.CodeForbidden)
	// Không có quyền module; HTX có dữ liệu không xem ngược; HTX khác không thấy.
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.pA, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mB, htxB), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.mC, htxC), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/links/"+l.Id.String(), e.mC, htxC), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.sA, htxB), http.StatusForbidden, shared.CodeForbidden)
	// G7-17: HTX có dữ liệu tắt module thì liên kết ngừng có hiệu lực.
	if _, err := e.pool.Exec(context.Background(), `UPDATE htx_module SET enabled = false WHERE htx_id = $1 AND module = 'linking'`, htxB); err != nil {
		t.Fatal(err)
	}
	e.fail(get(viewPath(l.Id, api.LinkDataTypePlanCalendar), e.sA, htxA), http.StatusConflict, shared.CodeLinkStatus)
}

// FN-27 AC-01, AC-02: thu hồi mất quyền ngay; quá hạn tự Hết hạn; sau đó xin mới được.
func TestRevokeAndExpire(t *testing.T) {
	e := setup(t)
	l := e.adminCreate(htxA, htxB, 3, api.LinkDataTypeDiary)
	e.grant(staffA, htxB)
	e.ok(get(viewPath(l.Id, api.LinkDataTypeDiary), e.sA, htxA), http.StatusOK, nil)
	e.fail(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/revoke", e.mA, nil), http.StatusForbidden, shared.CodeForbidden)
	var out api.Link
	e.ok(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/revoke", e.admin, api.ReasonInput{Reason: ptr("Hết hợp tác")}), http.StatusOK, &out)
	if out.Status != api.LinkStatusRevoked || out.RevokedAt == nil {
		t.Fatalf("thu hồi = %+v", out)
	}
	e.fail(get(viewPath(l.Id, api.LinkDataTypeDiary), e.sA, htxA), http.StatusConflict, shared.CodeLinkStatus)
	e.fail(admin(http.MethodPost, "/v1/admin/links/"+l.Id.String()+"/revoke", e.admin, nil), http.StatusConflict, shared.CodeLinkStatus)

	// Liên kết mới 3 tháng: còn xem tới 07/03/2027, sang 08/03/2027 là Hết hạn mà không cần job.
	l2 := e.adminCreate(htxA, htxB, 3, api.LinkDataTypeDiary)
	if l2.EndsOn.String() != "2027-03-07" {
		t.Fatalf("ngày cuối = %s", l2.EndsOn)
	}
	*e.clock = time.Date(2027, 3, 7, 16, 59, 0, 0, time.UTC) // 23:59 ngày 07/03 giờ VN
	e.ok(get(viewPath(l2.Id, api.LinkDataTypeDiary), e.sA, htxA), http.StatusOK, nil)
	*e.clock = time.Date(2027, 3, 7, 17, 0, 0, 0, time.UTC) // 00:00 ngày 08/03 giờ VN
	e.fail(get(viewPath(l2.Id, api.LinkDataTypeDiary), e.sA, htxA), http.StatusConflict, shared.CodeLinkStatus)
	var got api.Link
	e.ok(get("/v1/links/"+l2.Id.String(), e.mA, htxA), http.StatusOK, &got)
	if got.Status != api.LinkStatusExpired || got.Actions.View || got.Actions.RequestMore {
		t.Fatalf("hết hạn = %+v", got)
	}
	var al api.AdminLinkList
	e.ok(admin(http.MethodGet, "/v1/admin/links?tab=closed", e.admin, nil), http.StatusOK, &al)
	if al.Counts.Closed != 2 || al.Counts.Active != 0 {
		t.Fatalf("Admin sau hết hạn = %+v", al.Counts)
	}
	var viewable api.HtxRefList
	e.ok(admin(http.MethodGet, "/v1/admin/htx/"+htxA.String()+"/viewable", e.admin, nil), http.StatusOK, &viewable)
	if len(viewable.Items) != 0 {
		t.Fatalf("còn HTX được xem sau hết hạn: %+v", viewable)
	}
	// Quyền đã chọn được giữ khi sửa người dùng dù liên kết đã hết.
	e.grant(staffA, htxB)
	l3 := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeDiary)
	if l3.Status != api.LinkStatusPendingOwner {
		t.Fatalf("xin lại sau hết hạn = %+v", l3)
	}
}

// G7-16: "Xin thêm dữ liệu" đi lại hai bước, duyệt xong gộp vào liên kết cũ, giữ thời hạn cũ.
func TestRequestMore(t *testing.T) {
	e := setup(t)
	l := e.adminCreate(htxA, htxB, 6, api.LinkDataTypePlanCalendar)
	more := func(ts ...api.LinkDataType) req {
		return write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB, DataTypes: ts,
			ParentId: &l.Id})
	}
	if got := e.invalid(more(api.LinkDataTypePlanCalendar))["dataTypes"]; got != "Chọn loại dữ liệu chưa có trong liên kết" {
		t.Fatalf("xin thêm loại đã có = %q", got)
	}
	var extra api.Link
	e.ok(more(api.LinkDataTypePlanCalendar, api.LinkDataTypeYield), http.StatusCreated, &extra)
	if extra.ParentId == nil || len(extra.DataTypes) != 1 || extra.DataTypes[0] != api.LinkDataTypeYield || extra.Months != 6 {
		t.Fatalf("xin thêm = %+v", extra)
	}
	if got := e.invalid(more(api.LinkDataTypeDiary))["dataTypes"]; got != "Đã có yêu cầu xin thêm dữ liệu đang chờ duyệt" {
		t.Fatalf("xin thêm lần hai = %q", got)
	}
	var parent api.Link
	e.ok(get("/v1/links/"+l.Id.String(), e.mA, htxA), http.StatusOK, &parent)
	if parent.PendingExtra == nil || parent.PendingExtra.Id != extra.Id || parent.Actions.RequestMore {
		t.Fatalf("liên kết cha = %+v", parent)
	}
	var list api.LinkList
	e.ok(get("/v1/links?tab=incoming", e.mB, htxB), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != extra.Id {
		t.Fatalf("HTX kia thấy yêu cầu xin thêm = %+v", list)
	}
	e.ok(write(http.MethodPost, "/v1/links/"+extra.Id.String()+"/decision", e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusOK, nil)
	var merged api.Link
	e.ok(admin(http.MethodPost, "/v1/admin/links/"+extra.Id.String()+"/decision", e.admin, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusOK, &merged)
	if merged.Status != api.LinkStatusMerged {
		t.Fatalf("xin thêm sau duyệt = %+v", merged)
	}
	e.ok(get("/v1/links/"+l.Id.String(), e.mA, htxA), http.StatusOK, &parent)
	if len(parent.DataTypes) != 2 || parent.DataTypes[1] != api.LinkDataTypeYield || parent.EndsOn.String() != l.EndsOn.String() ||
		parent.PendingExtra != nil {
		t.Fatalf("liên kết sau gộp = %+v", parent)
	}
	e.ok(get("/v1/links?tab=active", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Counts.Active != 1 {
		t.Fatalf("Đang liên kết sau gộp = %+v", list)
	}
}
