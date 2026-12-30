//go:build integration

package catalog_test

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

// Đồng hồ cố định: 07/12/2026 10:00 giờ Việt Nam.
var now = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)

type env struct {
	t                     *testing.T
	pool                  *pgxpool.Pool
	router                http.Handler
	admin, manager, staff string
	locked                string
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
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now())`, htxA)
	user := func(id uuid.UUID, phone, name string, admin bool, status string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', $4, $5, now())`, id, name, phone, admin, status)
	}
	user(adminID, "0900000301", "Admin", true, "active")
	user(lockedAdmin, "0900000302", "Admin đã khóa", true, "inactive")
	user(managerID, "0900000101", "Quản lý A", false, "active")
	user(staffID, "0900000102", "Cán bộ A", false, "active")
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager'), ($4, $5, $3, 'staff')`,
		uuid.Must(uuid.NewV7()), managerID, htxA, uuid.Must(uuid.NewV7()), staffID)
	exec(`INSERT INTO adm_unit (code, name, level, parent_code, effective_from, updated_at) VALUES
	  ('92', 'Tỉnh Thử', 'province', NULL, '2025-07-01', now()), ('92001', 'Xã Thử', 'commune', '92', '2025-07-01', now()),
	  ('93', 'Tỉnh Đã Gộp', 'province', NULL, '2020-01-01', now())`)
	exec(`UPDATE adm_unit SET expired_on = '2025-07-01', replaced_by = '92' WHERE code = '93'`)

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
	catalog.New(pool, func() time.Time { return now }).
		Register(r, auth.RequireUser(tokens), access.NewGuard(pool).RequirePlatformAdmin())
	return &env{
		t: t, pool: pool, router: r,
		admin: sign(adminID, true), locked: sign(lockedAdmin, true),
		manager: sign(managerID, false), staff: sign(staffID, false),
	}
}

type resp struct {
	code int
	body []byte
}

func (e *env) do(method, path, token string, body any) resp {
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
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return resp{code: w.Code, body: w.Body.Bytes()}
}

// ok gọi route, đòi status và đọc body vào out (nil thì bỏ qua).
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

// fail gọi route bằng token, đòi status và mã lỗi; trả chi tiết lỗi theo trường.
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

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *env) auditCount(action string) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE action = $1 AND htx_id IS NULL AND user_id = $2`, action, adminID).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func date(y int, m time.Month, d int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

func ptr[T any](v T) *T { return &v }

func TestOnlyActivePlatformAdminWrites(t *testing.T) {
	e := setup(t)
	crop := api.CropInput{Name: "Lúa", CropGroup: api.CropGroupRice}
	for _, tok := range []string{e.manager, e.staff, e.locked} {
		e.fail(http.MethodPost, "/v1/admin/catalog/crops", tok, crop, http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodGet, "/v1/admin/catalog/crops", tok, nil, http.StatusForbidden, shared.CodeForbidden)
	}
	e.fail(http.MethodGet, "/v1/admin/catalog/crops", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)
	e.fail(http.MethodGet, "/v1/catalog/seasons", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)

	// Người của HTX nào cũng đọc được danh mục dùng chung (ADR 0010).
	for _, tok := range []string{e.manager, e.staff} {
		if r := e.do(http.MethodGet, "/v1/catalog/seasons", tok, nil); r.code != http.StatusOK {
			t.Fatalf("đọc mùa vụ: %d %s", r.code, r.body)
		}
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, crop, nil)
	if got := e.auditCount("crop.create"); got != 1 {
		t.Errorf("audit crop.create = %d", got)
	}
	// Q-17 (đổi 09/12): nhóm cây phải có trong danh mục nhóm; API và DB đều chặn nhóm lạ.
	if errs := e.invalid(http.MethodPost, "/v1/admin/catalog/crops", map[string]string{"name": "Mía", "cropGroup": "industrial"}); errs["cropGroup"] != "Chọn nhóm cây" {
		t.Errorf("nhóm cây industrial vẫn nhận: %v", errs)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE crop SET crop_group = 'industrial'`); err == nil {
		t.Error("DB nhận nhóm cây industrial")
	}
	for _, tok := range []string{e.manager, e.staff} {
		e.fail(http.MethodPost, "/v1/admin/catalog/crop-groups", tok, api.CropGroupInput{Name: "Thủy sản"}, http.StatusForbidden, shared.CodeForbidden)
	}
}

// FN-02 B1, Q-17 đổi 09/12: Admin thêm nhóm cây; ba nhóm gốc đứng đầu, nhóm mới nối cuối và dùng được cho cây trồng, loại máy.
func TestCropGroups(t *testing.T) {
	e := setup(t)
	var groups api.CropGroupList
	e.ok(http.MethodGet, "/v1/admin/catalog/crop-groups", http.StatusOK, nil, &groups)
	if len(groups.Items) != 3 || groups.Items[0].Code != api.CropGroupRice || !groups.Items[2].Builtin || groups.Items[2].Name != "Cây ăn trái" {
		t.Fatalf("nhóm gốc: %+v", groups)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/crop-groups", api.CropGroupInput{Name: "  "})["name"]; got != "Nhập tên nhóm cây" {
		t.Errorf("tên rỗng: %q", got)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/crop-groups", api.CropGroupInput{Name: "hoa  MÀU"})["name"]; got != "Nhóm hoa MÀU đã có" {
		t.Errorf("trùng tên: %q", got)
	}
	var fish api.CropGroupItem
	e.ok(http.MethodPost, "/v1/admin/catalog/crop-groups", http.StatusCreated, api.CropGroupInput{Name: " Thủy sản "}, &fish)
	if fish.Name != "Thủy sản" || fish.Builtin || fish.Code == "" {
		t.Fatalf("nhóm mới: %+v", fish)
	}
	if got := e.auditCount("crop_group.create"); got != 1 {
		t.Errorf("audit crop_group.create = %d", got)
	}
	r := e.do(http.MethodGet, "/v1/catalog/crop-groups", e.staff, nil)
	if err := json.Unmarshal(r.body, &groups); err != nil || len(groups.Items) != 4 || groups.Items[3].Code != fish.Code {
		t.Fatalf("danh mục công khai: %d %s", r.code, r.body)
	}

	var shrimp api.Crop
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: "Tôm", CropGroup: fish.Code}, &shrimp)
	if shrimp.CropGroupName != "Thủy sản" {
		t.Errorf("tên nhóm của cây: %+v", shrimp)
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: "Lúa", CropGroup: api.CropGroupRice}, nil)
	var crops api.CropList
	e.ok(http.MethodGet, "/v1/admin/catalog/crops", http.StatusOK, nil, &crops)
	if len(crops.Items) != 2 || crops.Items[0].Name != "Lúa" || crops.Items[0].CropGroupName != "Lúa" || crops.Items[1].Name != "Tôm" {
		t.Errorf("thứ tự theo nhóm: %+v", crops.Items)
	}

	machine := api.MachineTypeInput{Domain: api.MachineDomainCrop, Name: "Máy cho ăn", FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitMachineHour, CropGroups: []api.CropGroup{fish.Code, "lạ"}}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", machine)["cropGroups"]; got != "Nhóm cây không hợp lệ" {
		t.Errorf("loại máy nhóm lạ: %q", got)
	}
	machine.CropGroups = []api.CropGroup{fish.Code}
	var m api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, machine, &m)

	// Đổi tên: mọi nhóm, kể cả nhóm gốc (mã giữ nguyên); trùng tên nhóm khác bị chặn.
	var rice api.CropGroupItem
	e.ok(http.MethodPut, "/v1/admin/catalog/crop-groups/rice", http.StatusOK, api.CropGroupInput{Name: "Lúa gạo"}, &rice)
	if rice.Code != api.CropGroupRice || rice.Name != "Lúa gạo" || !rice.Builtin || rice.CropCount != 1 {
		t.Errorf("đổi tên nhóm gốc: %+v", rice)
	}
	if got := e.auditCount("crop_group.update"); got != 1 {
		t.Errorf("audit crop_group.update = %d", got)
	}
	if got := e.invalid(http.MethodPut, "/v1/admin/catalog/crop-groups/"+fish.Code, api.CropGroupInput{Name: "hoa màu"})["name"]; got != "Nhóm hoa màu đã có" {
		t.Errorf("đổi tên trùng: %q", got)
	}
	e.fail(http.MethodPut, "/v1/admin/catalog/crop-groups/khong-co", e.admin, api.CropGroupInput{Name: "X"}, http.StatusNotFound, shared.CodeNotFound)

	// Xóa: nhóm gốc không xóa; nhóm còn cây hoặc loại máy không xóa; nhóm trống xóa được.
	for _, code := range []string{api.CropGroupFruit, fish.Code} {
		e.fail(http.MethodDelete, "/v1/admin/catalog/crop-groups/"+code, e.admin, nil, http.StatusConflict, shared.CodeConflict)
	}
	e.ok(http.MethodDelete, "/v1/admin/catalog/crops/"+shrimp.Id.String(), http.StatusNoContent, nil, nil)
	e.fail(http.MethodDelete, "/v1/admin/catalog/crop-groups/"+fish.Code, e.admin, nil, http.StatusConflict, shared.CodeConflict)
	machine.AllCrops, machine.CropGroups = true, nil
	e.ok(http.MethodPut, "/v1/admin/catalog/machine-types/"+m.Id.String(), http.StatusOK, machine, nil)
	e.ok(http.MethodDelete, "/v1/admin/catalog/crop-groups/"+fish.Code, http.StatusNoContent, nil, nil)
	e.ok(http.MethodGet, "/v1/admin/catalog/crop-groups", http.StatusOK, nil, &groups)
	if len(groups.Items) != 3 || e.auditCount("crop_group.delete") != 1 {
		t.Errorf("sau khi xóa: %+v", groups)
	}
}

// FN-02: sửa cây trồng (tên, nhóm khi chưa có giống), ẩn/hiện, xóa khi chưa dùng ở đâu.
func TestCropEdit(t *testing.T) {
	e := setup(t)
	var mango, durian api.Crop
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: "Xoài", CropGroup: api.CropGroupFruit}, &mango)
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: "Sầu riêng", CropGroup: api.CropGroupVegetable}, &durian)
	if mango.VarietyCount != 0 || mango.InUse {
		t.Errorf("cây mới: %+v", mango)
	}

	var got api.Crop
	e.ok(http.MethodPut, "/v1/admin/catalog/crops/"+durian.Id.String(), http.StatusOK, api.CropInput{Name: " Sầu  riêng Ri6 ", CropGroup: api.CropGroupFruit}, &got)
	if got.Name != "Sầu riêng Ri6" || got.CropGroup != api.CropGroupFruit || got.CropGroupName != "Cây ăn trái" {
		t.Errorf("sửa cây: %+v", got)
	}
	if e.auditCount("crop.update") != 1 {
		t.Error("thiếu audit crop.update")
	}
	if msg := e.invalid(http.MethodPut, "/v1/admin/catalog/crops/"+durian.Id.String(), api.CropInput{Name: "xoài", CropGroup: api.CropGroupFruit})["name"]; msg != "Cây xoài đã có" {
		t.Errorf("trùng tên: %q", msg)
	}
	e.fail(http.MethodPut, "/v1/admin/catalog/crops/"+uuid.New().String(), e.admin, api.CropInput{Name: "X", CropGroup: api.CropGroupFruit}, http.StatusNotFound, shared.CodeNotFound)

	e.ok(http.MethodPost, "/v1/admin/catalog/varieties", http.StatusCreated, api.VarietyInput{
		CropId: mango.Id, Name: "Cát Hòa Lộc", Lifecycle: api.CropLifecyclePerennial,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWholeYear}, YieldUnit: api.YieldUnitKg, HarvestMode: api.HarvestModeMultiple,
	}, nil)
	if msg := e.invalid(http.MethodPut, "/v1/admin/catalog/crops/"+mango.Id.String(), api.CropInput{Name: "Xoài", CropGroup: api.CropGroupRice})["cropGroup"]; msg != "Cây đã có 1 giống, không đổi nhóm được" {
		t.Errorf("đổi nhóm khi có giống: %q", msg)
	}
	e.ok(http.MethodPut, "/v1/admin/catalog/crops/"+mango.Id.String(), http.StatusOK, api.CropInput{Name: "Xoài cát", CropGroup: api.CropGroupFruit}, &got)
	if got.Name != "Xoài cát" || got.VarietyCount != 1 || !got.InUse {
		t.Errorf("đổi tên khi có giống: %+v", got)
	}
	e.fail(http.MethodDelete, "/v1/admin/catalog/crops/"+mango.Id.String(), e.admin, nil, http.StatusConflict, shared.CodeConflict)

	e.ok(http.MethodPut, "/v1/admin/catalog/crops/"+mango.Id.String()+"/visibility", http.StatusOK, api.Visibility{Hidden: true}, &got)
	if !got.Hidden || e.auditCount("crop.hide") != 1 {
		t.Errorf("ẩn cây: %+v", got)
	}
	var public api.CropList
	r := e.do(http.MethodGet, "/v1/catalog/crops", e.staff, nil)
	if err := json.Unmarshal(r.body, &public); err != nil || len(public.Items) != 1 || public.Items[0].Id != durian.Id {
		t.Errorf("cây ẩn vẫn hiện cho HTX: %s", r.body)
	}

	e.ok(http.MethodDelete, "/v1/admin/catalog/crops/"+durian.Id.String(), http.StatusNoContent, nil, nil)
	if e.auditCount("crop.delete") != 1 {
		t.Error("thiếu audit crop.delete")
	}
	for _, tok := range []string{e.manager, e.staff} {
		e.fail(http.MethodDelete, "/v1/admin/catalog/crops/"+mango.Id.String(), tok, nil, http.StatusForbidden, shared.CodeForbidden)
		e.fail(http.MethodPut, "/v1/admin/catalog/crops/"+mango.Id.String(), tok, api.CropInput{Name: "X", CropGroup: api.CropGroupFruit}, http.StatusForbidden, shared.CodeForbidden)
	}
}

// FN-01: mỗi năm đủ 3 mùa và Cả năm; ba mùa trong năm không chồng ngày; đóng mùa thì HTX không chọn được.
func TestSeasons(t *testing.T) {
	e := setup(t)
	var defaults api.CreateSeasonYear
	e.ok(http.MethodGet, "/v1/admin/catalog/seasons/defaults?year=2026", http.StatusOK, nil, &defaults)
	if len(defaults.Seasons) != 4 {
		t.Fatalf("khung mặc định: %+v", defaults)
	}

	bad := defaults
	bad.Seasons = append([]api.SeasonDates(nil), defaults.Seasons...)
	for i, s := range bad.Seasons {
		if s.Kind == api.SeasonKindSummerAutumn {
			bad.Seasons[i].StartsOn = date(2027, 3, 1)
		}
	}
	errs := e.invalid(http.MethodPost, "/v1/admin/catalog/seasons/year", bad)
	found := false
	for _, m := range errs {
		found = found || m == "Hè Thu bắt đầu trước khi Đông Xuân kết thúc"
	}
	if !found {
		t.Errorf("chồng ngày: %v", errs)
	}

	var list api.SeasonList
	e.ok(http.MethodPost, "/v1/admin/catalog/seasons/year", http.StatusCreated, defaults, &list)
	if len(list.Items) != 4 {
		t.Fatalf("tạo năm: %+v", list)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/seasons/year", defaults)["year"]; got != "Năm 2026 – 2027 đã có đủ 3 mùa vụ" {
		t.Errorf("trùng năm: %q", got)
	}

	byKind := map[api.SeasonKind]api.Season{}
	for _, s := range list.Items {
		byKind[s.Kind] = s
	}
	ws := byKind[api.SeasonKindWinterSpring]
	if ws.Status != api.SeasonStatusRunning {
		t.Errorf("Đông Xuân 2026 ngày 07/12/2026: %s", ws.Status)
	}
	if byKind[api.SeasonKindSummerAutumn].Status != api.SeasonStatusUpcoming {
		t.Errorf("Hè Thu: %s", byKind[api.SeasonKindSummerAutumn].Status)
	}

	// Kéo Đông Xuân lấn sang Hè Thu thì báo lỗi; sửa trong khung thì được.
	ha := byKind[api.SeasonKindSummerAutumn]
	e.invalid(http.MethodPut, "/v1/admin/catalog/seasons/"+ws.Id.String(),
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: date(2027, 4, 15)})
	var updated api.Season
	e.ok(http.MethodPut, "/v1/admin/catalog/seasons/"+ws.Id.String(), http.StatusOK,
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: date(2027, 3, 20)}, &updated)
	if updated.EndsOn != date(2027, 3, 20) {
		t.Errorf("sửa mùa: %+v", updated)
	}

	var closed api.Season
	e.ok(http.MethodPost, "/v1/admin/catalog/seasons/"+ha.Id.String()+"/close", http.StatusOK, nil, &closed)
	if closed.Status != api.SeasonStatusClosed {
		t.Errorf("đóng mùa: %s", closed.Status)
	}
	var public api.SeasonList
	r := e.do(http.MethodGet, "/v1/catalog/seasons", e.manager, nil)
	if err := json.Unmarshal(r.body, &public); err != nil {
		t.Fatal(err)
	}
	for _, s := range public.Items {
		if s.Id == ha.Id {
			t.Error("HTX vẫn thấy mùa đã đóng")
		}
	}
	if len(public.Items) != 3 {
		t.Errorf("HTX thấy %d mùa", len(public.Items))
	}
	e.fail(http.MethodPut, "/v1/admin/catalog/seasons/"+uuid.Must(uuid.NewV7()).String(), e.admin,
		api.UpdateSeason{StartsOn: ws.StartsOn, EndsOn: ws.EndsOn}, http.StatusNotFound, shared.CodeNotFound)
}

func (e *env) crop(name string, group api.CropGroup) api.Crop {
	e.t.Helper()
	var c api.Crop
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: name, CropGroup: group}, &c)
	return c
}

// FN-02: hệ số rơm (tấn/ha) bắt buộc với lúa, không dùng cho cây khác; tên giống không trùng trong một cây; ẩn
// giống thì HTX không thấy.
func TestVarieties(t *testing.T) {
	e := setup(t)
	rice := e.crop("Lúa", api.CropGroupRice)
	mango := e.crop("Xoài", api.CropGroupFruit)
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/crops", api.CropInput{Name: " lúa ", CropGroup: api.CropGroupRice})["name"]; got != "Cây lúa đã có" {
		t.Errorf("trùng cây: %q", got)
	}
	// HTX đọc danh mục cây trồng (khai diện tích sản xuất), sắp theo nhóm cây.
	var crops api.CropList
	if err := json.Unmarshal(e.do(http.MethodGet, "/v1/catalog/crops", e.staff, nil).body, &crops); err != nil {
		t.Fatal(err)
	}
	if len(crops.Items) != 2 || crops.Items[0].Id != rice.Id || crops.Items[1].Id != mango.Id {
		t.Errorf("danh mục cây trồng cho HTX: %+v", crops.Items)
	}

	in := api.VarietyInput{
		CropId: rice.Id, Name: "OM18", Lifecycle: api.CropLifecycleShort,
		GrowthDaysMin: ptr(95), GrowthDaysMax: ptr(100),
		SeasonKinds: []api.SeasonKind{api.SeasonKindWinterSpring, api.SeasonKindSummerAutumn},
		YieldUnit:   api.YieldUnitTon, HarvestMode: api.HarvestModeSingle,
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", in)["strawTonPerHa"]; got != "Chưa nhập hệ số rơm" {
		t.Errorf("thiếu hệ số rơm: %q", got)
	}
	in.StrawTonPerHa = ptr(api.Quantity("4.5"))
	var om18 api.Variety
	e.ok(http.MethodPost, "/v1/admin/catalog/varieties", http.StatusCreated, in, &om18)
	if om18.StrawTonPerHa == nil || *om18.StrawTonPerHa != "4.5" || om18.CropGroup != api.CropGroupRice {
		t.Errorf("giống: %+v", om18)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", in)["name"]; got != "Giống OM18 đã có" {
		t.Errorf("trùng giống: %q", got)
	}

	fruit := api.VarietyInput{
		CropId: mango.Id, Name: "Cát Hòa Lộc", Lifecycle: api.CropLifecyclePerennial,
		SeasonKinds: []api.SeasonKind{api.SeasonKindWholeYear}, YieldUnit: api.YieldUnitKg,
		HarvestMode: api.HarvestModeMultiple, StrawTonPerHa: ptr(api.Quantity("1")),
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/varieties", fruit)["strawTonPerHa"]; got != "Hệ số rơm chỉ dùng cho lúa" {
		t.Errorf("hệ số rơm cây ăn trái: %q", got)
	}
	fruit.StrawTonPerHa = nil
	e.ok(http.MethodPost, "/v1/admin/catalog/varieties", http.StatusCreated, fruit, nil)

	var list api.VarietyList
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?cropGroup=rice", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Counts.All != 2 || list.Counts.Groups[api.CropGroupFruit] != 1 || list.Items[0].Name != "OM18" {
		t.Errorf("lọc theo nhóm: %+v", list)
	}
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?cropGroup=lua", http.StatusOK, nil, &list)
	if list.Total != 0 || len(list.Items) != 0 || list.Counts.All != 2 {
		t.Errorf("nhóm lạ: %+v", list)
	}
	// Lọc theo cây (cột phải màn Admin): total, items chỉ của cây đó; counts vẫn đếm mọi nhóm.
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?cropId="+mango.Id.String(), http.StatusOK, nil, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Name != "Cát Hòa Lộc" || list.Counts.All != 2 ||
		list.Counts.Groups[api.CropGroupRice] != 1 {
		t.Errorf("lọc theo cây: %+v", list)
	}
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?cropGroup=rice&cropId="+mango.Id.String(), http.StatusOK, nil, &list)
	if list.Total != 0 || len(list.Items) != 0 || list.Counts.All != 2 {
		t.Errorf("cây khác nhóm: %+v", list)
	}
	e.ok(http.MethodGet, "/v1/admin/catalog/varieties?q=OM&cropId="+rice.Id.String(), http.StatusOK, nil, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Id != om18.Id {
		t.Errorf("lọc theo cây và tên: %+v", list)
	}
	if got := e.invalid(http.MethodGet, "/v1/admin/catalog/varieties?cropId=abc", nil)["cropId"]; got != "Giá trị không hợp lệ" {
		t.Errorf("cropId sai dạng: %q", got)
	}

	e.ok(http.MethodPut, "/v1/admin/catalog/varieties/"+om18.Id.String()+"/visibility", http.StatusOK, api.Visibility{Hidden: true}, nil)
	r := e.do(http.MethodGet, "/v1/catalog/varieties", e.staff, nil)
	var public api.VarietyList
	if err := json.Unmarshal(r.body, &public); err != nil {
		t.Fatal(err)
	}
	if len(public.Items) != 1 || public.Items[0].Name != "Cát Hòa Lộc" {
		t.Errorf("HTX thấy giống đã ẩn: %+v", public.Items)
	}
	if e.auditCount("variety.hide") != 1 {
		t.Error("thiếu audit variety.hide")
	}
}

// FN-03: vật tư có đơn vị, giá tham khảo; loại máy gắn nhóm cây hoặc Mọi cây.
func TestMaterialsAndMachineTypes(t *testing.T) {
	e := setup(t)
	var urea api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated, api.MaterialInput{
		Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg",
		ReferencePrice: ptr(api.Money("12500")), MinStock: ptr(api.Quantity("100")),
	}, &urea)
	if urea.ReferencePrice == nil || *urea.ReferencePrice != "12500" {
		t.Errorf("vật tư: %+v", urea)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/materials", api.MaterialInput{
		Name: "Thuốc", Group: api.MaterialGroupPesticide, Unit: "chai", ReferencePrice: ptr(api.Money("12.5")),
	}); got["referencePrice"] == "" {
		t.Errorf("giá lẻ: %v", got)
	}

	// Số kg mỗi đơn vị: lưu, sửa, xóa được; chặn số không dương và đơn vị kg khai khác 1.
	bag := api.MaterialInput{Name: "Phân NPK", Group: api.MaterialGroupFertilizer, Unit: "Bao 20kg", KgPerUnit: ptr(api.Quantity("20"))}
	var npk api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated, bag, &npk)
	if npk.KgPerUnit == nil || *npk.KgPerUnit != "20" {
		t.Errorf("số kg mỗi đơn vị: %+v", npk)
	}
	// Tìm không dấu, chữ hoa, hay gõ đủ dấu đều ra; ký tự đặc biệt của LIKE vẫn được thoát.
	for q, want := range map[string]int{"phan": 2, "PHAN+URE": 1, "Ph%C3%A2n+NPK": 1, "ph_n": 0, "%25": 0} {
		var found api.MaterialList
		e.ok(http.MethodGet, "/v1/admin/catalog/materials?q="+q, http.StatusOK, nil, &found)
		if len(found.Items) != want {
			t.Errorf("tìm vật tư %q: %d, muốn %d", q, len(found.Items), want)
		}
	}
	path := "/v1/admin/catalog/materials/" + npk.Id.String()
	bag.KgPerUnit = ptr(api.Quantity("25.5"))
	e.ok(http.MethodPut, path, http.StatusOK, bag, &npk)
	if npk.KgPerUnit == nil || *npk.KgPerUnit != "25.5" {
		t.Errorf("sửa số kg mỗi đơn vị: %+v", npk)
	}
	bag.KgPerUnit = ptr(api.Quantity("0"))
	if got := e.invalid(http.MethodPut, path, bag); got["kgPerUnit"] == "" {
		t.Errorf("số kg bằng 0: %v", got)
	}
	bag.Unit, bag.KgPerUnit = "KG", ptr(api.Quantity("20"))
	if got := e.invalid(http.MethodPut, path, bag); got["kgPerUnit"] == "" {
		t.Errorf("đơn vị kg khai 20: %v", got)
	}
	// Không gửi ô này (trang Admin mở từ bản cũ): giữ số đang lưu. Chỉ xóa khi yêu cầu xóa, hoặc khi đổi đơn vị tính.
	bag.Unit, bag.KgPerUnit = "Bao 20kg", nil
	var kept, cleared, changed api.Material
	e.ok(http.MethodPut, path, http.StatusOK, bag, &kept)
	if kept.KgPerUnit == nil || *kept.KgPerUnit != "25.5" {
		t.Errorf("mất số kg khi không gửi: %+v", kept)
	}
	bag.ClearKgPerUnit = ptr(true)
	e.ok(http.MethodPut, path, http.StatusOK, bag, &cleared)
	if cleared.KgPerUnit != nil {
		t.Errorf("xóa số kg mỗi đơn vị: %+v", cleared)
	}
	bag.ClearKgPerUnit, bag.KgPerUnit = nil, ptr(api.Quantity("20"))
	e.ok(http.MethodPut, path, http.StatusOK, bag, nil)
	bag.Unit, bag.KgPerUnit = "Bao 50kg", nil
	e.ok(http.MethodPut, path, http.StatusOK, bag, &changed)
	if changed.KgPerUnit != nil {
		t.Errorf("đổi đơn vị tính mà giữ số kg cũ: %+v", changed)
	}

	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{Domain: api.MachineDomainCrop,
		Name: "Máy gặt", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa, CropGroups: []api.CropGroup{},
	})["cropGroups"]; got != "Chọn ít nhất một nhóm cây hoặc Mọi cây" {
		t.Errorf("thiếu nhóm cây: %q", got)
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{Domain: api.MachineDomainCrop,
		Name: "Máy gặt đập liên hợp", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, nil)
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{Domain: api.MachineDomainCrop,
		Name: "Drone phun thuốc", FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitHa,
		AllCrops: true, CropGroups: []api.CropGroup{},
	}, nil)
	var fruitMachines api.MachineTypeList
	r := e.do(http.MethodGet, "/v1/catalog/machine-types?cropGroup=fruit", e.manager, nil)
	if err := json.Unmarshal(r.body, &fruitMachines); err != nil {
		t.Fatal(err)
	}
	if len(fruitMachines.Items) != 1 || fruitMachines.Items[0].Name != "Drone phun thuốc" {
		t.Errorf("loại máy cho cây ăn trái: %+v", fruitMachines.Items)
	}
}

// Vật tư trùng cả tên, nhóm, đơn vị thì chặn khi thêm và khi sửa; khác một trong ba thì vẫn lưu được.
func TestMaterialDuplicate(t *testing.T) {
	e := setup(t)
	const base = "/v1/admin/catalog/materials"
	in := func(name string, group api.MaterialGroup, unit string) api.MaterialInput {
		return api.MaterialInput{Name: name, Group: group, Unit: unit}
	}
	var npk, other api.Material
	e.ok(http.MethodPost, base, http.StatusCreated, in("Phân NPK", api.MaterialGroupFertilizer, "bao"), &npk)
	dup := "Vật tư phân npk (Bao) đã có trong nhóm này"
	if got := e.invalid(http.MethodPost, base, in(" phân  npk ", api.MaterialGroupFertilizer, "Bao"))["name"]; got != dup {
		t.Errorf("thêm trùng: %q", got)
	}
	// Dấu gõ kiểu tổ hợp (dán từ máy Mac) nhìn giống hệt: vẫn là trùng.
	if got := e.invalid(http.MethodPost, base, in("Pha\u0302n NPK", api.MaterialGroupFertilizer, "bao"))["name"]; got == "" {
		t.Error("trùng tên gõ dấu tổ hợp mà vẫn lưu")
	}
	e.ok(http.MethodPost, base, http.StatusCreated, in("Phân NPK", api.MaterialGroupFertilizer, "kg"), &other)
	e.ok(http.MethodPost, base, http.StatusCreated, in("Phân NPK", api.MaterialGroupPesticide, "bao"), nil)
	path := base + "/" + other.Id.String()
	if got := e.invalid(http.MethodPut, path, in("Phân NPK", api.MaterialGroupFertilizer, "bao"))["name"]; got == "" {
		t.Error("sửa thành trùng mà vẫn lưu")
	}
	// Đang ẩn vẫn tính là trùng, câu báo chỉ cách hiện lại.
	e.exec(`UPDATE material SET hidden = true WHERE id = $1`, npk.Id)
	if got := e.invalid(http.MethodPost, base, in("Phân NPK", api.MaterialGroupFertilizer, "bao"))["name"]; !strings.Contains(got, "đang ẩn") {
		t.Errorf("trùng vật tư đang ẩn: %q", got)
	}
	// Hai dòng đã trùng từ trước: vẫn sửa được giá mà không phải đổi tên.
	e.exec(`UPDATE material SET unit = 'bao' WHERE id = $1`, other.Id)
	old := in("Phân NPK", api.MaterialGroupFertilizer, "bao")
	old.ReferencePrice = ptr(api.Money("350000"))
	e.ok(http.MethodPut, path, http.StatusOK, old, nil)
}

// Hai lượt thêm cùng lúc: chỉ một lượt lưu được.
func TestMaterialDuplicateRace(t *testing.T) {
	e := setup(t)
	const n = 6
	codes := make(chan int, n)
	for range n {
		go func() {
			codes <- e.do(http.MethodPost, "/v1/admin/catalog/materials", e.admin,
				api.MaterialInput{Name: "Urê thử", Group: api.MaterialGroupFertilizer, Unit: "bao"}).code
		}()
	}
	created := 0
	for range n {
		if <-codes == http.StatusCreated {
			created++
		}
	}
	if created != 1 {
		t.Errorf("lưu được %d vật tư trùng, muốn 1", created)
	}
}

// FN-04: thông số kiểm mẫu có lịch sử; bảng giá theo tỉnh, điểm giao, ngày áp dụng.
func TestByproductParamsAndPrices(t *testing.T) {
	e := setup(t)
	var straw api.Byproduct
	e.ok(http.MethodPost, "/v1/admin/catalog/byproducts", http.StatusCreated,
		api.ByproductInput{Name: "Rơm cuộn", SourceGroup: "Lúa", Unit: "cuộn"}, &straw)
	base := "/v1/admin/catalog/byproducts/" + straw.Id.String() + "/params"
	if got := e.invalid(http.MethodPost, base, api.ByproductParamInput{UnitWeightMinKg: "15", UnitWeightMaxKg: "14"})["unitWeightMaxKg"]; got != "Phải lớn hơn mức “từ” (15,0 kg)" {
		t.Errorf("khoảng khối lượng: %q", got)
	}
	e.ok(http.MethodPost, base, http.StatusCreated, api.ByproductParamInput{
		UnitWeightMinKg: "15", UnitWeightMaxKg: "20", AvgKgPerUnit: ptr(api.Quantity("17.5")),
		EquivalencePct: ptr(api.Quantity("10")), MinSamples: ptr(5),
	}, nil)
	e.ok(http.MethodPost, base, http.StatusCreated, api.ByproductParamInput{UnitWeightMinKg: "16", UnitWeightMaxKg: "21"}, nil)
	var params api.ByproductParamList
	e.ok(http.MethodGet, base, http.StatusOK, nil, &params)
	if len(params.Items) != 2 {
		t.Fatalf("lịch sử thông số: %+v", params)
	}
	var got api.ByproductList
	e.ok(http.MethodGet, "/v1/admin/catalog/byproducts", http.StatusOK, nil, &got)
	if cp := got.Items[0].CurrentParam; cp == nil || cp.UnitWeightMinKg != "16" {
		t.Errorf("thông số đang dùng: %+v", got.Items[0])
	}

	price := api.ByproductPriceInput{
		ByproductId: straw.Id, ProvinceCode: "92", DeliveryPoint: api.DeliveryPointField,
		Price: "25000", EffectiveOn: date(2026, 12, 15),
	}
	var p api.ByproductPrice
	e.ok(http.MethodPost, "/v1/admin/catalog/byproduct-prices", http.StatusCreated, price, &p)
	if !p.Upcoming || p.ProvinceName != "Tỉnh Thử" {
		t.Errorf("giá sắp áp dụng: %+v", p)
	}
	if e.invalid(http.MethodPost, "/v1/admin/catalog/byproduct-prices", price)["effectiveOn"] == "" {
		t.Error("trùng ngày áp dụng không báo lỗi")
	}
	price.EffectiveOn = date(2026, 12, 1)
	for _, code := range []string{"92001", "93"} {
		price.ProvinceCode = code
		if e.invalid(http.MethodPost, "/v1/admin/catalog/byproduct-prices", price)["provinceCode"] == "" {
			t.Errorf("mã %s (xã hoặc tỉnh hết hiệu lực) được dùng làm tỉnh", code)
		}
	}
	var provinces api.AdmUnitList
	e.ok(http.MethodGet, "/v1/admin/catalog/provinces", http.StatusOK, nil, &provinces)
	if len(provinces.Items) != 1 || provinces.Items[0].Code != "92" {
		t.Errorf("tỉnh còn hiệu lực: %+v", provinces.Items)
	}
	var prices api.ByproductPriceList
	e.ok(http.MethodGet, "/v1/admin/catalog/byproduct-prices?provinceCode=92", http.StatusOK, nil, &prices)
	if len(prices.Items) != 1 {
		t.Errorf("bảng giá: %+v", prices)
	}
}

func (e *env) process(t *testing.T) (api.ProcessDetail, api.Material, api.MachineType) {
	t.Helper()
	rice := e.crop("Lúa", api.CropGroupRice)
	var m api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated,
		api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupFertilizer, Unit: "kg"}, &m)
	var mt api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{Domain: api.MachineDomainCrop,
		Name: "Drone phun thuốc", FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitHa, AllCrops: true,
		CropGroups: []api.CropGroup{},
	}, &mt)
	var p api.ProcessDetail
	e.ok(http.MethodPost, "/v1/admin/catalog/processes", http.StatusCreated, api.CreateProcess{
		Name: "qt-lua-dx", Code: ptr("qt-lua-dx"), CropId: &rice.Id, Stages: &[]string{"Làm đất", "Chăm sóc"},
	}, &p)
	return p, m, mt
}

func step(name string, day int, materials ...api.ProcessStepMaterial) api.ProcessStep {
	if materials == nil {
		materials = []api.ProcessStepMaterial{}
	}
	return api.ProcessStep{Name: name, Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day, Guide: "Làm theo hướng dẫn kỹ thuật", Materials: materials}
}

// FN-05: quy trình có phiên bản; sửa bản đã phát hành tạo bản mới, bản cũ giữ nguyên (BR-01); HTX chỉ thấy quy
// trình Đang dùng.
func TestProcessVersions(t *testing.T) {
	e := setup(t)
	p, urea, drone := e.process(t)
	if p.Code != "QT-LUA-DX" || p.Version != 1 || p.Published || p.Status != api.ProcessStatusDraft || len(p.Stages) != 2 {
		t.Fatalf("tạo quy trình: %+v", p)
	}
	path := "/v1/admin/catalog/processes/" + p.Id.String()

	// Bản nháp không có bước thì không phát hành được; HTX không thấy bản nháp.
	e.invalid(http.MethodPost, path+"/publish", nil)
	e.fail(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.manager, nil, http.StatusNotFound, shared.CodeNotFound)

	bad := api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{Name: "Làm đất", Steps: []api.ProcessStep{
		{Name: " ", DayOffset: -1, Materials: []api.ProcessStepMaterial{{MaterialId: uuid.Must(uuid.NewV7()), QtyPerHa: "0"}}},
	}}}}
	errs := e.invalid(http.MethodPut, path+"/content", bad)
	for k, want := range map[string]string{
		"stages[0].steps[0].name":                    "Nhập tên việc",
		"stages[0].steps[0].kind":                    "Chọn loại việc",
		"stages[0].steps[0].dayRef":                  "Chọn cách tính ngày",
		"stages[0].steps[0].guide":                   "Cần hướng dẫn để HTX làm đúng",
		"stages[0].steps[0].materials[0].qtyPerHa":   "Định mức/ha phải là số lớn hơn 0",
		"stages[0].steps[0].materials[0].materialId": "Chọn vật tư trong danh mục",
	} {
		if errs[k] != want {
			t.Errorf("%s = %q, muốn %q", k, errs[k], want)
		}
	}

	spray := step("Phun thuốc", 20)
	spray.MachineTypeId = &drone.Id
	spray.PhotoRequired = true
	content := api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{
		{Name: "Làm đất", Steps: []api.ProcessStep{step("Cày ải", 0)}},
		{Name: "Chăm sóc", Steps: []api.ProcessStep{
			step("Bón thúc", 10, api.ProcessStepMaterial{MaterialId: urea.Id, QtyPerHa: "50.5"}), spray,
		}},
	}}
	var draft api.ProcessDetail
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &draft)
	if draft.Version != 1 || draft.Published || len(draft.Versions) != 1 {
		t.Errorf("sửa bản nháp không tạo bản mới: %+v", draft)
	}
	var published api.ProcessDetail
	e.ok(http.MethodPost, path+"/publish", http.StatusOK, nil, &published)
	if !published.Published || published.Status != api.ProcessStatusActive {
		t.Fatalf("phát hành: %+v", published)
	}
	m := published.Stages[1].Steps[0].Materials[0]
	if m.QtyPerHa != "50.5" || m.Unit == nil || *m.Unit != "kg" {
		t.Errorf("vật tư gợi ý: %+v", m)
	}
	if mt := published.Stages[1].Steps[1].MachineTypeName; mt == nil || *mt != "Drone phun thuốc" {
		t.Errorf("loại máy gợi ý: %v", mt)
	}

	// Bản đã phát hành không sửa được, kể cả bằng SQL trực tiếp.
	if _, err := e.pool.Exec(context.Background(),
		`UPDATE process_step SET name = 'Sửa lén' WHERE version_id = (SELECT id FROM process_version WHERE process_id = $1)`, p.Id); err == nil ||
		!strings.Contains(err.Error(), "phát hành") && !strings.Contains(err.Error(), "published") {
		t.Errorf("DB cho sửa bản đã phát hành: %v", err)
	}

	// Lưu dựa trên bản cũ thì CONFLICT; lưu đúng thì thành bản nháp 2 (Thư viện SOP: sửa tạo bản mới, HTX chỉ thấy
	// khi "Phát hành bản mới"), bản 1 giữ nguyên.
	content.Stages[0].Steps[0].DayOffset, content.Stages[0].Steps[0].DayTo = 2, ptr(2)
	e.fail(http.MethodPut, path+"/content", e.admin, api.SaveProcessContent{BaseVersion: 0, Stages: content.Stages},
		http.StatusConflict, shared.CodeConflict)
	var v2 api.ProcessDetail
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &v2)
	if v2.Version != 2 || v2.Published || len(v2.Versions) != 2 || v2.Stages[0].Steps[0].DayOffset != 2 {
		t.Errorf("bản nháp 2: %+v", v2)
	}
	r := e.do(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.staff, nil)
	var public api.ProcessDetail
	if err := json.Unmarshal(r.body, &public); err != nil || public.Version != 1 {
		t.Errorf("HTX phải còn thấy bản 1 khi bản 2 là nháp: %s %v", r.body, err)
	}
	content.BaseVersion = 2
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &v2)
	if v2.Version != 2 || len(v2.Versions) != 2 {
		t.Errorf("lưu tiếp bản nháp 2 không tạo bản mới: %+v", v2)
	}
	e.ok(http.MethodPost, path+"/publish", http.StatusOK, nil, &v2)
	if !v2.Published || v2.Status != api.ProcessStatusActive {
		t.Errorf("phát hành bản 2: %+v", v2)
	}
	var oldDay int
	if err := e.pool.QueryRow(context.Background(), `
SELECT s.day_offset FROM process_step s JOIN process_version v ON v.id = s.version_id
WHERE v.process_id = $1 AND v.version = 1 AND s.position = 1`, p.Id).Scan(&oldDay); err != nil || oldDay != 0 {
		t.Errorf("bản 1 bị đổi: %d %v", oldDay, err)
	}

	r = e.do(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.staff, nil)
	if err := json.Unmarshal(r.body, &public); err != nil || public.Version != 2 {
		t.Errorf("HTX đọc quy trình: %s %v", r.body, err)
	}
	// Màn xem chi tiết: Admin đọc đúng bản cũ (nội dung bản 1 giữ nguyên), bản không có NOT_FOUND, version sai dạng
	// VALIDATION_FAILED, cán bộ HTX không gọi được route Admin.
	var v1 api.ProcessDetail
	e.ok(http.MethodGet, path+"?version=1", http.StatusOK, nil, &v1)
	if v1.Version != 1 || !v1.Published || len(v1.Versions) != 2 || v1.Stages[0].Steps[0].DayOffset != 0 {
		t.Errorf("xem bản 1: %+v", v1)
	}
	var latest api.ProcessDetail
	e.ok(http.MethodGet, path+"?version=2", http.StatusOK, nil, &latest)
	if latest.Version != 2 || latest.Stages[0].Steps[0].DayOffset != 2 {
		t.Errorf("xem bản 2: %+v", latest)
	}
	e.fail(http.MethodGet, path+"?version=9", e.admin, nil, http.StatusNotFound, shared.CodeNotFound)
	if got := e.invalid(http.MethodGet, path+"?version=abc", nil)["version"]; got == "" {
		t.Errorf("version sai dạng phải báo lỗi ở version")
	}
	e.fail(http.MethodGet, path+"?version=1", e.staff, nil, http.StatusForbidden, shared.CodeForbidden)

	var list api.ProcessList
	e.ok(http.MethodGet, "/v1/admin/catalog/processes?status=active", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].StepCount != 3 || list.Items[0].PublishedVersion == nil || *list.Items[0].PublishedVersion != 2 {
		t.Errorf("danh sách quy trình: %+v", list)
	}

	e.ok(http.MethodPost, path+"/close", http.StatusOK, nil, nil)
	e.fail(http.MethodGet, "/v1/catalog/processes/"+p.Id.String(), e.staff, nil, http.StatusNotFound, shared.CodeNotFound)
	for _, action := range []string{"process.create", "process.content", "process.publish", "process.close"} {
		if e.auditCount(action) == 0 {
			t.Errorf("thiếu audit %s", action)
		}
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{
		Name: "QT-LUA-DX", Code: ptr("QT-LUA-DX"), CropId: p.CropId, Stages: &[]string{"Làm đất"},
	})["code"]; got != "Mã quy trình QT-LUA-DX đã có" {
		t.Errorf("trùng mã: %q", got)
	}
}

// Thư viện SOP: tạo SOP bằng tên quy trình (mã tự đặt), một giai đoạn sẵn; khoảng ngày giai đoạn, cách tính ngày của
// bước; "Hủy" bỏ bản nháp hoặc xóa SOP chưa phát hành.
func TestProcessSop(t *testing.T) {
	e := setup(t)
	p, _, _ := e.process(t)
	var sop api.ProcessDetail
	e.ok(http.MethodPost, "/v1/admin/catalog/processes", http.StatusCreated, api.CreateProcess{
		Name: "  Lúa -  Quy trình  chuẩn ", AnchorName: ptr("Ngày xuống giống"), CropId: p.CropId,
	}, &sop)
	if sop.Name != "Lúa - Quy trình chuẩn" || sop.AnchorName != "Ngày xuống giống" || !strings.HasPrefix(sop.Code, "QT-") ||
		len(sop.Stages) != 1 || sop.Stages[0].Name != "Giai đoạn 1" {
		t.Fatalf("tạo SOP: %+v", sop)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{Name: " ", CropId: p.CropId})["name"]; got != "Nhập tên quy trình" {
		t.Errorf("thiếu tên: %q", got)
	}
	path := "/v1/admin/catalog/processes/" + sop.Id.String()

	stepOf := func(name string, kind api.ProcessStepKind, ref api.ProcessDayRef, from int, to *int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: kind, DayRef: ref, DayOffset: from, DayTo: to, Guide: "Làm đúng kỹ thuật",
			Materials: []api.ProcessStepMaterial{}}
	}
	// "Theo giai đoạn" cần giai đoạn có khoảng ngày; "Đến" của giai đoạn cần "Từ".
	bad := api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{
		{Name: "Làm đất", DayTo: ptr(3), Steps: []api.ProcessStep{stepOf("Cày", api.ProcessStepKindLandPrep, api.ProcessDayRefStage, 0, nil)}},
	}}
	errs := e.invalid(http.MethodPut, path+"/content", bad)
	if errs["stages[0].dayFrom"] == "" || errs["stages[0].steps[0].dayRef"] == "" {
		t.Errorf("lỗi khoảng ngày: %v", errs)
	}

	content := api.SaveProcessContent{BaseVersion: 1, Name: ptr("Lúa OM18"), AnchorName: ptr("Ngày sạ"), Stages: []api.ProcessStage{
		{Name: "Làm đất", DayFrom: ptr(-15), DayTo: ptr(-1), Steps: []api.ProcessStep{
			stepOf("Cày ải", api.ProcessStepKindLandPrep, api.ProcessDayRefStage, 99, ptr(100)),
			stepOf("Ngâm ủ giống", api.ProcessStepKindPlanting, api.ProcessDayRefStart, -3, ptr(-1)),
		}},
		{Name: "Thu hoạch", Steps: []api.ProcessStep{
			stepOf("Thu hoạch", api.ProcessStepKindHarvest, api.ProcessDayRefExpectedHarvest, -2, ptr(3)),
			stepOf("Xử lý rơm", api.ProcessStepKindOther, api.ProcessDayRefActualHarvest, 0, ptr(7)),
			stepOf("Ghi chép", api.ProcessStepKindMonitor, api.ProcessDayRefNone, 5, ptr(9)),
		}},
	}}
	var d api.ProcessDetail
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &d)
	if d.Name != "Lúa OM18" || d.AnchorName != "Ngày sạ" {
		t.Errorf("đổi tên, mốc gốc: %+v", d)
	}
	st := d.Stages[0]
	if st.DayFrom == nil || *st.DayFrom != -15 || st.DayTo == nil || *st.DayTo != -1 {
		t.Errorf("khoảng ngày giai đoạn: %+v", st)
	}
	if s := st.Steps[0]; s.DayRef != api.ProcessDayRefStage || s.DayOffset != -15 || s.DayTo == nil || *s.DayTo != -1 ||
		s.Kind != api.ProcessStepKindLandPrep {
		t.Errorf("bước theo giai đoạn lấy khoảng của giai đoạn: %+v", s)
	}
	if s := d.Stages[1].Steps[2]; s.DayOffset != 0 || s.DayTo != nil {
		t.Errorf("bước không ngày: %+v", s)
	}

	// Phát hành rồi sửa: bản nháp 2; "Hủy" bỏ bản nháp, giữ bản 1.
	e.ok(http.MethodPost, path+"/publish", http.StatusOK, nil, nil)
	e.ok(http.MethodPut, path+"/content", http.StatusOK, content, &d)
	if d.Version != 2 || d.Published {
		t.Fatalf("bản nháp 2: %+v", d)
	}
	e.fail(http.MethodDelete, path+"/draft", e.manager, nil, http.StatusForbidden, shared.CodeForbidden)
	e.ok(http.MethodDelete, path+"/draft", http.StatusNoContent, nil, nil)
	e.ok(http.MethodGet, path, http.StatusOK, nil, &d)
	if d.Version != 1 || !d.Published || len(d.Versions) != 1 {
		t.Errorf("hủy bản nháp: %+v", d)
	}
	e.fail(http.MethodDelete, path+"/draft", e.admin, nil, http.StatusConflict, shared.CodeConflict)

	// SOP mới tạo chưa phát hành: "Hủy" xóa hẳn.
	e.ok(http.MethodDelete, "/v1/admin/catalog/processes/"+p.Id.String()+"/draft", http.StatusNoContent, nil, nil)
	e.fail(http.MethodGet, "/v1/admin/catalog/processes/"+p.Id.String(), e.admin, nil, http.StatusNotFound, shared.CodeNotFound)
	if e.auditCount("process.delete") == 0 || e.auditCount("process.discard_draft") == 0 {
		t.Error("thiếu audit hủy bản nháp")
	}
}

// whileLocked chạy call trong lúc tx đang giữ khóa, chờ câu SQL của call (nhận ra qua đoạn chữ match trong câu lệnh)
// bị chặn vì khóa rồi commit tx và trả kết quả của call.
func (e *env) whileLocked(tx interface{ Commit(context.Context) error }, match string, call func() resp) resp {
	e.t.Helper()
	done := make(chan resp, 1)
	go func() { done <- call() }()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var waiting int
		if err := e.pool.QueryRow(context.Background(), `
SELECT count(*) FROM pg_stat_activity
WHERE datname = current_database() AND wait_event_type = 'Lock' AND pid <> pg_backend_pid() AND strpos(query, $1) > 0`,
			match).Scan(&waiting); err != nil {
			e.t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			e.t.Fatal("lệnh không chờ khóa")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(context.Background()); err != nil {
		e.t.Fatal(err)
	}
	return <-done
}

func (e *env) expectCode(r resp, status int, code shared.ErrorCode) {
	e.t.Helper()
	var b struct {
		Code shared.ErrorCode `json:"code"`
	}
	if r.code != status || json.Unmarshal(r.body, &b) != nil || b.Code != code {
		e.t.Fatalf("status %d, muốn %d %s: %s", r.code, status, code, r.body)
	}
}

// Nhóm cây bị xóa (hoặc được dùng) đồng thời: trả CONFLICT hoặc lỗi nhập, không lỗi hệ thống 500.
func TestCropGroupDeleteRace(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	newGroup := func(name string) string {
		var g api.CropGroupItem
		e.ok(http.MethodPost, "/v1/admin/catalog/crop-groups", http.StatusCreated, api.CropGroupInput{Name: name}, &g)
		return g.Code
	}

	// Thêm cây vào nhóm đang bị xóa: khóa ngoại báo vi phạm → CONFLICT.
	g1 := newGroup("Thủy sản")
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(ctx, `DELETE FROM crop_group WHERE code = $1`, g1); err != nil {
		t.Fatal(err)
	}
	r := e.whileLocked(tx, "INSERT INTO crop", func() resp {
		return e.do(http.MethodPost, "/v1/admin/catalog/crops", e.admin, api.CropInput{Name: "Tôm", CropGroup: g1})
	})
	e.expectCode(r, http.StatusConflict, shared.CodeConflict)

	// Lưu loại máy với nhóm đang bị xóa: kiểm lại trong transaction → lỗi nhập cropGroups.
	g2 := newGroup("Nấm")
	tx2, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx2.Rollback(context.Background()) })
	if _, err := tx2.Exec(ctx, `DELETE FROM crop_group WHERE code = $1`, g2); err != nil {
		t.Fatal(err)
	}
	r = e.whileLocked(tx2, "FROM crop_group WHERE code = ANY", func() resp {
		return e.do(http.MethodPost, "/v1/admin/catalog/machine-types", e.admin, api.MachineTypeInput{Domain: api.MachineDomainCrop, Name: "Máy sấy nấm",
			FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitMachineHour, CropGroups: []api.CropGroup{g2}})
	})
	e.expectCode(r, http.StatusBadRequest, shared.CodeValidationFailed)
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM machine_type WHERE $1 = ANY(crop_groups)`, g2).Scan(&n); err != nil || n != 0 {
		t.Fatalf("loại máy trỏ nhóm đã xóa: %d, %v", n, err)
	}

	// Xóa nhóm trong lúc có cây đang thêm vào nhóm: CONFLICT, nhóm còn nguyên.
	g3 := newGroup("Dược liệu")
	tx3, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx3.Rollback(context.Background()) })
	if _, err := tx3.Exec(ctx, `
INSERT INTO crop (id, name, crop_group, created_by, created_at, updated_by, updated_at) VALUES ($1, 'Sâm', $2, $3, now(), $3, now())`,
		uuid.Must(uuid.NewV7()), g3, adminID); err != nil {
		t.Fatal(err)
	}
	r = e.whileLocked(tx3, "FOR UPDATE OF g", func() resp {
		return e.do(http.MethodDelete, "/v1/admin/catalog/crop-groups/"+g3, e.admin, nil)
	})
	e.expectCode(r, http.StatusConflict, shared.CodeConflict)
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM crop_group WHERE code = $1`, g3).Scan(&n); err != nil || n != 1 {
		t.Fatalf("nhóm còn cây bị xóa: %d, %v", n, err)
	}
}

// Xóa cây trong lúc có giống đang thêm vào cây: đếm lại sau khi khóa → CONFLICT (không 500), cây còn nguyên.
func TestCropDeleteRace(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	var c api.Crop
	e.ok(http.MethodPost, "/v1/admin/catalog/crops", http.StatusCreated, api.CropInput{Name: "Đậu xanh", CropGroup: api.CropGroupVegetable}, &c)

	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(ctx, `
INSERT INTO variety (id, crop_id, name, lifecycle, season_kinds, yield_unit, harvest_mode, created_by, updated_by)
VALUES ($1, $2, 'ĐX 208', 'short', '{}', 'kg', 'single', $3, $3)`, uuid.Must(uuid.NewV7()), c.Id, adminID); err != nil {
		t.Fatal(err)
	}
	r := e.whileLocked(tx, "FOR UPDATE OF c", func() resp {
		return e.do(http.MethodDelete, "/v1/admin/catalog/crops/"+c.Id.String(), e.admin, nil)
	})
	e.expectCode(r, http.StatusConflict, shared.CodeConflict)
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM crop WHERE id = $1`, c.Id).Scan(&n); err != nil || n != 1 {
		t.Fatalf("cây đang có giống bị xóa: %d, %v", n, err)
	}
}
