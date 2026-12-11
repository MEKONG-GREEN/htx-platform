//go:build integration

package htx_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
)

// Dữ liệu giả, không phải người thật.
var (
	htxB       = uuid.MustParse("0193b000-0000-7000-8000-00000000000b")
	managerB   = uuid.MustParse("0193b000-0000-7000-8000-000000000201")
	cropRice   = uuid.MustParse("0193b000-0000-7000-8000-000000000401")
	cropMelon  = uuid.MustParse("0193b000-0000-7000-8000-000000000402")
	cropHidden = uuid.MustParse("0193b000-0000-7000-8000-000000000403")
)

// profileEnv là env của htx_integration_test.go kèm route /v1/htx (FN-12) và Service để module khác gọi.
type profileEnv struct {
	*env
	svc      htx.Service
	managerB string
}

func setupProfile(t *testing.T) *profileEnv {
	t.Helper()
	e := setup(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO crop (id, name, crop_group, hidden, created_by, updated_by) VALUES
	  ($1, 'Lúa', 'rice', false, $4, $4), ($2, 'Dưa hấu', 'vegetable', false, $4, $4), ($3, 'Cây đã ẩn', 'fruit', true, $4, $4)`,
		cropRice, cropMelon, cropHidden, adminID)
	exec(`INSERT INTO htx (id, name, registration_no, address, status, updated_at) VALUES ($1, 'Bình Minh', 'DK-B', 'Ấp 2', 'inactive', now())`, htxB)
	exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
	      VALUES ($1, 'Quản lý B', '0900000201', 'x', false, 'active', now())`, managerB)
	exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'manager')`, uuid.Must(uuid.NewV7()), managerB, htxB)

	// Cùng khóa ký với setup nên token của env dùng được ở router này.
	tokens, err := auth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	mB, err := tokens.SignAccess(auth.Principal{UserID: managerB})
	if err != nil {
		t.Fatal(err)
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard := access.NewGuard(e.pool)
	h := htx.New(e.pool, func() time.Time { return now })
	h.Register(r, auth.RequireUser(tokens), guard.RequirePlatformAdmin())
	h.RegisterProfile(r, auth.RequireUser(tokens), htx.HtxGuards{
		View: guard.RequireMember(shared.LevelView), Edit: guard.RequireMember(shared.LevelEdit),
		AcceptTerms: guard.RequireManagerBeforeTerms(), Idempotency: idempotency.NewStore(e.pool).Require(),
	})
	e.router = r
	return &profileEnv{env: e, svc: h.Service(), managerB: mB}
}

func ptr[T any](v T) *T { return &v }

func newKey() string { return uuid.Must(uuid.NewV7()).String() }

// call gửi request tới /v1/htx của HTX A; key rỗng là không gửi Idempotency-Key.
func (e *profileEnv) call(method, path, token string, body any, key string) resp {
	e.t.Helper()
	h := []string{access.HtxHeader, htxA.String()}
	if key != "" {
		h = append(h, idempotency.Header, key)
	}
	return e.do(method, path, token, body, h...)
}

func (e *profileEnv) okHtx(method, path, token string, body, out any) {
	e.t.Helper()
	r := e.call(method, path, token, body, newKey())
	if r.code != http.StatusOK {
		e.t.Fatalf("%s %s: status %d: %s", method, path, r.code, r.body)
	}
	if out != nil {
		if err := json.Unmarshal(r.body, out); err != nil {
			e.t.Fatalf("body %q: %v", r.body, err)
		}
	}
}

func (e *profileEnv) failHtx(method, path, token string, body any, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	r := e.call(method, path, token, body, newKey())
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

func (e *profileEnv) acceptTerms() api.Terms {
	e.t.Helper()
	var terms api.Terms
	e.okHtx(http.MethodGet, "/v1/htx/terms", e.manager, nil, &terms)
	var got api.Terms
	e.okHtx(http.MethodPost, "/v1/htx/terms", e.manager, api.AcceptTermsInput{Version: " " + terms.Version + " "}, &got)
	return got
}

func profileInput(areas ...api.LandUseAreaInput) api.HtxProfileInput {
	return api.HtxProfileInput{
		RegistrationNo: "DK-A", ProvinceCode: "92", CommuneCode: "92001", Hamlet: ptr("Ấp Tân Thạnh"),
		StreetAddress: ptr("12 Đường Thử"), Representative: "Người Đại Diện", RepresentativePhone: "0912 345 678",
		HouseholdCount: ptr(42), HqLat: ptr("10.035000"), HqLng: ptr("105.78"), Areas: areas,
	}
}

func TestProfileTermsFlow(t *testing.T) {
	e := setupProfile(t)
	// Chưa đồng ý điều khoản: xem được hồ sơ, chưa lưu được.
	var p api.HtxProfile
	e.okHtx(http.MethodGet, "/v1/htx/profile", e.manager, nil, &p)
	if p.TermsAccepted || p.DeclaredAt != nil || p.TotalAreaHa != "0" || p.LandEffectiveOn != nil || len(p.Areas) != 0 || !p.CanEdit {
		t.Fatalf("hồ sơ ban đầu: %+v", p)
	}
	if p.Address != "Ấp 1, xã cũ" {
		t.Errorf("địa chỉ cũ gõ tự do = %q", p.Address)
	}
	e.failHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"}),
		http.StatusForbidden, shared.CodeTermsNotAccepted)
	// Phiên bản cũ: CONFLICT để app tải lại.
	e.failHtx(http.MethodPost, "/v1/htx/terms", e.manager, api.AcceptTermsInput{Version: "cu"}, http.StatusConflict, shared.CodeConflict)
	got := e.acceptTerms()
	if got.AcceptedAt == nil || !got.AcceptedAt.Equal(now) || got.AcceptedVersion == nil || *got.AcceptedVersion != got.Version {
		t.Fatalf("sau khi đồng ý: %+v", got)
	}
	// Đồng ý lại cùng phiên bản: không ghi thêm.
	e.acceptTerms()
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM terms_acceptance WHERE htx_id = $1`, htxA).Scan(&n); err != nil || n != 1 {
		t.Errorf("terms_acceptance = %d, %v", n, err)
	}
	st, err := e.svc.ProfileStatus(context.Background(), htxA)
	if err != nil || !st.TermsAccepted || st.Declared || st.Name != "HTX Thử A" || st.HqLat != nil {
		t.Errorf("ProfileStatus = %+v, %v", st, err)
	}
}

func TestProfileSaveVersionsLandArea(t *testing.T) {
	e := setupProfile(t)
	e.acceptTerms()
	var p api.HtxProfile
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(
		api.LandUseAreaInput{CropId: cropMelon, AreaHa: "12.500"},
		api.LandUseAreaInput{CropId: cropRice, AreaHa: " 86.5 "},
	), &p)
	if p.TotalAreaHa != "99" || p.LandEffectiveOn == nil || p.DeclaredAt == nil || !p.CanEdit {
		t.Fatalf("sau khi lưu: %+v", p)
	}
	if *p.HqLat != "10.035" || *p.HqLng != "105.78" || *p.RepresentativePhone != "0912345678" || *p.HouseholdCount != 42 {
		t.Errorf("hồ sơ: lat %s lng %s phone %s", *p.HqLat, *p.HqLng, *p.RepresentativePhone)
	}
	wantAreas := []string{"86.5", "12.5"} // sắp theo nhóm cây: lúa trước rau màu
	var gotAreas []string
	for _, a := range p.Areas {
		gotAreas = append(gotAreas, a.AreaHa)
	}
	if !slices.Equal(gotAreas, wantAreas) || p.Areas[0].CropId != cropRice {
		t.Errorf("diện tích theo loại = %v, muốn %v", gotAreas, wantAreas)
	}
	if p.Address != "Ấp Tân Thạnh, Xã Thử, Tỉnh Thử" {
		t.Errorf("địa chỉ = %q", p.Address)
	}

	// Lưu lại cùng diện tích (khác cách viết, khác thứ tự): không thêm phiên bản.
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(
		api.LandUseAreaInput{CropId: cropRice, AreaHa: "86.50"},
		api.LandUseAreaInput{CropId: cropMelon, AreaHa: "12.5"},
	), nil)
	// Đổi diện tích: thêm phiên bản.
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "100"}), &p)
	if p.TotalAreaHa != "100" || len(p.Areas) != 1 {
		t.Errorf("sau khi đổi: %+v", p)
	}
	var hist api.LandAreaHistory
	e.okHtx(http.MethodGet, "/v1/htx/land-areas/history", e.staff, nil, &hist)
	if len(hist.Items) != 2 || hist.Items[0].TotalHa != "100" || hist.Items[1].TotalHa != "99" || hist.Items[0].CreatedByName != "Quản lý A" {
		t.Errorf("lịch sử diện tích: %+v", hist.Items)
	}
	// Cán bộ xem được, không sửa được (BR-02, AC-03).
	var sp api.HtxProfile
	e.okHtx(http.MethodGet, "/v1/htx/profile", e.staff, nil, &sp)
	if sp.CanEdit {
		t.Error("cán bộ không được canEdit")
	}
	e.failHtx(http.MethodPut, "/v1/htx/profile", e.staff, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"}),
		http.StatusForbidden, shared.CodeForbidden)

	st, err := e.svc.ProfileStatus(context.Background(), htxA)
	if err != nil || !st.Declared || st.HqLat == nil || st.HqLng == nil {
		t.Errorf("ProfileStatus = %+v, %v", st, err)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(),
		`SELECT count(*) FROM audit_log WHERE htx_id = $1 AND action = 'htx.profile_save'`, htxA).Scan(&n); err != nil || n != 3 {
		t.Errorf("audit_log htx.profile_save = %d, %v", n, err)
	}
}

// Cây đã ẩn vẫn nhận nếu đã có trong phiên bản hiện hành; cây ẩn mới thêm thì chặn.
func TestProfileHiddenCropKeptIfAlreadyDeclared(t *testing.T) {
	e := setupProfile(t)
	e.acceptTerms()
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(api.LandUseAreaInput{CropId: cropMelon, AreaHa: "3"}), nil)
	if _, err := e.pool.Exec(context.Background(), `UPDATE crop SET hidden = true WHERE id = $1`, cropMelon); err != nil {
		t.Fatal(err)
	}
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(api.LandUseAreaInput{CropId: cropMelon, AreaHa: "4"}), nil)
	got := e.failHtx(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(
		api.LandUseAreaInput{CropId: cropMelon, AreaHa: "4"}, api.LandUseAreaInput{CropId: cropHidden, AreaHa: "1"}),
		http.StatusBadRequest, shared.CodeValidationFailed)
	if got["areas.1.cropId"] != "Cây trồng không có trong danh mục" {
		t.Errorf("lỗi = %v", got)
	}
}

func TestProfileValidation(t *testing.T) {
	e := setupProfile(t)
	e.acceptTerms()
	tooLong := func(n int) string {
		b := make([]rune, n)
		for i := range b {
			b[i] = 'a'
		}
		return string(b)
	}
	rice := api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"}
	for _, tc := range []struct {
		name  string
		edit  func(*api.HtxProfileInput)
		field string
		msg   string
	}{
		{"thiếu ĐKKD", func(in *api.HtxProfileInput) { in.RegistrationNo = " " }, "registrationNo", "Nhập số ĐKKD"},
		{"ĐKKD dài", func(in *api.HtxProfileInput) { in.RegistrationNo = tooLong(51) }, "registrationNo", "Số ĐKKD tối đa 50 ký tự"},
		{"thiếu tỉnh", func(in *api.HtxProfileInput) { in.ProvinceCode = "" }, "provinceCode", "Chọn tỉnh"},
		{"thiếu xã", func(in *api.HtxProfileInput) { in.CommuneCode = "" }, "communeCode", "Chọn xã/phường"},
		{"ấp dài", func(in *api.HtxProfileInput) { in.Hamlet = ptr(tooLong(201)) }, "hamlet", "Ấp tối đa 200 ký tự"},
		{"số nhà dài", func(in *api.HtxProfileInput) { in.StreetAddress = ptr(tooLong(201)) }, "streetAddress", "Số nhà tối đa 200 ký tự"},
		{"thiếu đại diện", func(in *api.HtxProfileInput) { in.Representative = "" }, "representative", "Nhập người đại diện"},
		{"đại diện dài", func(in *api.HtxProfileInput) { in.Representative = tooLong(201) }, "representative", "Tên người đại diện tối đa 200 ký tự"},
		{"SĐT sai", func(in *api.HtxProfileInput) { in.RepresentativePhone = "09123" }, "representativePhone", "Số điện thoại phải đủ 10 số"},
		{"số hộ âm", func(in *api.HtxProfileInput) { in.HouseholdCount = ptr(-1) }, "householdCount", "Số nông hộ không hợp lệ"},
		{"số hộ quá lớn", func(in *api.HtxProfileInput) { in.HouseholdCount = ptr(1_000_001) }, "householdCount", "Số nông hộ không hợp lệ"},
		{"chỉ có vĩ độ", func(in *api.HtxProfileInput) { in.HqLng = nil }, "hqLng", "Tọa độ không hợp lệ"},
		{"vĩ độ ngoài khoảng", func(in *api.HtxProfileInput) { in.HqLat = ptr("91") }, "hqLat", "Tọa độ không hợp lệ"},
		{"kinh độ ngoài khoảng", func(in *api.HtxProfileInput) { in.HqLng = ptr("-180.5") }, "hqLng", "Tọa độ không hợp lệ"},
		{"tọa độ sai dạng", func(in *api.HtxProfileInput) { in.HqLat = ptr("10,5") }, "hqLat", "Tọa độ không hợp lệ"},
		{"không có diện tích", func(in *api.HtxProfileInput) { in.Areas = nil }, "areas", "Nhập diện tích ít nhất một loại"},
		{"diện tích trống", func(in *api.HtxProfileInput) { in.Areas[0].AreaHa = " " }, "areas.0.areaHa", "Nhập diện tích"},
		{"diện tích bằng 0", func(in *api.HtxProfileInput) { in.Areas[0].AreaHa = "0" }, "areas.0.areaHa", "Diện tích phải là số lớn hơn 0, tối đa 3 chữ số lẻ"},
		{"diện tích 4 số lẻ", func(in *api.HtxProfileInput) { in.Areas[0].AreaHa = "1.2345" }, "areas.0.areaHa", "Diện tích phải là số lớn hơn 0, tối đa 3 chữ số lẻ"},
		{"cây không có", func(in *api.HtxProfileInput) { in.Areas[0].CropId = uuid.Must(uuid.NewV7()) }, "areas.0.cropId", "Cây trồng không có trong danh mục"},
		{"xã khác tỉnh", func(in *api.HtxProfileInput) { in.CommuneCode = "94001" }, "communeCode", "Xã/phường không thuộc tỉnh đã chọn hoặc đã hết hiệu lực"},
		{"trùng ĐKKD HTX khác", func(in *api.HtxProfileInput) { in.RegistrationNo = "dk-b" }, "registrationNo", "Số ĐKKD này đã có HTX Bình Minh đăng ký"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := profileInput(rice)
			tc.edit(&in)
			got := e.failHtx(http.MethodPut, "/v1/htx/profile", e.manager, in, http.StatusBadRequest, shared.CodeValidationFailed)
			if got[tc.field] != tc.msg {
				t.Errorf("lỗi %s = %q, muốn %q (tất cả: %v)", tc.field, got[tc.field], tc.msg, got)
			}
		})
	}
	// Tọa độ cả hai trống là chưa có vị trí: hợp lệ.
	in := profileInput(rice)
	in.HqLat, in.HqLng = ptr(" "), nil
	var p api.HtxProfile
	e.okHtx(http.MethodPut, "/v1/htx/profile", e.manager, in, &p)
	if p.HqLat != nil || p.HqLng != nil {
		t.Errorf("tọa độ trống: lat %v lng %v", p.HqLat, p.HqLng)
	}
}

func TestProfileRequiresIdempotencyKeyAndMembership(t *testing.T) {
	e := setupProfile(t)
	e.acceptTerms()
	r := e.call(http.MethodPut, "/v1/htx/profile", e.manager, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"}), "")
	if r.code != http.StatusBadRequest {
		t.Errorf("thiếu Idempotency-Key: %d %s", r.code, r.body)
	}
	// Người của HTX khác không đọc/ghi được hồ sơ HTX A.
	for _, q := range []struct{ method, path string }{
		{http.MethodGet, "/v1/htx/profile"},
		{http.MethodGet, "/v1/htx/terms"},
		{http.MethodGet, "/v1/htx/land-areas/history"},
		{http.MethodPut, "/v1/htx/profile"},
		{http.MethodPost, "/v1/htx/terms"},
	} {
		r := e.call(q.method, q.path, e.managerB, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"}), newKey())
		if r.code != http.StatusForbidden {
			t.Errorf("%s %s của HTX khác: %d %s", q.method, q.path, r.code, r.body)
		}
	}
}

func TestServiceForOtherModules(t *testing.T) {
	e := setupProfile(t)
	ctx := context.Background()

	info, err := e.svc.Info(ctx, htxA)
	if err != nil || info == nil || info.Name != "HTX Thử A" || !info.Active || len(info.EnabledModules) != len(shared.Modules()) {
		t.Fatalf("Info(A) = %+v, %v", info, err)
	}
	if !slices.Equal(info.EnabledModules, shared.Modules()) {
		t.Errorf("module phải theo thứ tự shared.json: %v", info.EnabledModules)
	}
	if info, err := e.svc.Info(ctx, htxB); err != nil || info == nil || info.Active || len(info.EnabledModules) != 0 {
		t.Errorf("Info(B) = %+v, %v", info, err)
	}
	if info, err := e.svc.Info(ctx, uuid.Must(uuid.NewV7())); err != nil || info != nil {
		t.Errorf("Info(không có) = %+v, %v", info, err)
	}

	ids, err := e.svc.IDsByRegistration(ctx)
	if err != nil || len(ids) != 2 || ids["dk-a"] != htxA || ids["dk-b"] != htxB {
		t.Errorf("IDsByRegistration = %v, %v", ids, err)
	}

	// Chỉ HTX đang hoạt động, xếp theo tên.
	if _, err := e.pool.Exec(ctx, `INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES ($1, 'An Phú', 'DK-C', '', now())`,
		uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	opts, err := e.svc.RegistrationOptions(ctx)
	want := []htx.RegistrationOption{{Code: "DK-C", Name: "An Phú"}, {Code: "DK-A", Name: "HTX Thử A"}}
	if err != nil || !slices.Equal(opts, want) {
		t.Errorf("RegistrationOptions = %v, %v; muốn %v", opts, err, want)
	}

	// Chỉ Quản lý đang hoạt động; tài khoản bị khóa thì bỏ.
	mgrs, err := e.svc.ManagerIDs(ctx, htxA)
	if err != nil || !slices.Equal(mgrs, []uuid.UUID{managerID}) {
		t.Errorf("ManagerIDs(A) = %v, %v", mgrs, err)
	}
	if _, err := e.pool.Exec(ctx, `UPDATE "user" SET status = 'inactive' WHERE id = $1`, managerID); err != nil {
		t.Fatal(err)
	}
	if mgrs, err := e.svc.ManagerIDs(ctx, htxA); err != nil || len(mgrs) != 0 {
		t.Errorf("ManagerIDs sau khi khóa = %v, %v", mgrs, err)
	}

	// HTX không tồn tại.
	missing := uuid.Must(uuid.NewV7())
	if _, err := e.svc.ProfileStatus(ctx, missing); err == nil {
		t.Error("ProfileStatus HTX không có phải lỗi")
	}
	if _, err := e.svc.Profile(ctx, missing, false); err == nil {
		t.Error("Profile HTX không có phải lỗi")
	}
	if _, err := e.svc.SaveProfile(ctx, missing, adminID, profileInput(api.LandUseAreaInput{CropId: cropRice, AreaHa: "1"})); err == nil {
		t.Error("SaveProfile HTX không có phải lỗi")
	}
	if h, err := e.svc.LandAreaHistory(ctx, missing); err != nil || len(h.Items) != 0 {
		t.Errorf("LandAreaHistory HTX không có = %+v, %v", h, err)
	}
}

func TestAdminErrorBranches(t *testing.T) {
	e := setupProfile(t)
	missing := uuid.Must(uuid.NewV7()).String()
	// id sai dạng: coi như không tìm thấy.
	e.fail(http.MethodGet, "/v1/admin/htx/khong-phai-uuid", e.admin, nil, http.StatusNotFound, shared.CodeNotFound)
	e.fail(http.MethodPut, "/v1/admin/htx/"+missing, e.admin, input("HTX Lạ", "DK-X"), http.StatusNotFound, shared.CodeNotFound)
	e.fail(http.MethodPut, "/v1/admin/htx/"+missing+"/status", e.admin, api.StatusInput{Status: api.RecordStatusInactive},
		http.StatusNotFound, shared.CodeNotFound)
	if got := e.invalid(http.MethodPut, "/v1/admin/htx/"+htxA.String()+"/status", api.StatusInput{Status: "rac"}); got["status"] == "" {
		t.Errorf("trạng thái sai: %v", got)
	}
	// Sửa HTX A sang số ĐKKD của HTX B: chặn, tên HTX đã có "HTX" thì không lặp.
	if got := e.invalid(http.MethodPut, "/v1/admin/htx/"+htxA.String(), input("HTX Thử A", "DK-B"))["registrationNo"]; got != "Số ĐKKD này đã có HTX Bình Minh đăng ký" {
		t.Errorf("trùng ĐKKD khi sửa = %q", got)
	}
	// Sửa với xã không thuộc tỉnh.
	bad := input("HTX Thử A", "DK-A")
	bad.CommuneCode = "94001"
	if got := e.invalid(http.MethodPut, "/v1/admin/htx/"+htxA.String(), bad); got["communeCode"] == "" {
		t.Errorf("xã khác tỉnh khi sửa: %v", got)
	}
	// Đặt lại đúng trạng thái hiện tại: không đổi, không ghi audit.
	var d api.HtxDetail
	e.ok(http.MethodPut, "/v1/admin/htx/"+htxA.String()+"/status", http.StatusOK, api.StatusInput{Status: api.RecordStatusActive}, &d)
	if d.Status != api.RecordStatusActive {
		t.Errorf("trạng thái = %s", d.Status)
	}
	// Hoạt động lại HTX B: audit htx.activate.
	e.ok(http.MethodPut, "/v1/admin/htx/"+htxB.String()+"/status", http.StatusOK, api.StatusInput{Status: api.RecordStatusActive}, &d)
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE action IN ('htx.activate', 'htx.deactivate')`).Scan(&n); err != nil || n != 1 {
		t.Errorf("audit đổi trạng thái = %d, %v", n, err)
	}
	// Độ dài tối đa và module sai.
	long := input("", "DK-Z")
	long.Name = "HTX " + string(slices.Repeat([]rune("a"), 200))
	long.RegistrationNo = string(slices.Repeat([]rune("1"), 51))
	long.Representative = string(slices.Repeat([]rune("a"), 201))
	long.Hamlet = ptr(string(slices.Repeat([]rune("a"), 201)))
	long.StreetAddress = ptr(string(slices.Repeat([]rune("a"), 201)))
	long.Modules = []api.ModuleKey{"rac"}
	got := e.invalid(http.MethodPost, "/v1/admin/htx", long)
	for _, f := range []string{"name", "registrationNo", "representative", "hamlet", "streetAddress", "modules"} {
		if got[f] == "" {
			t.Errorf("thiếu lỗi %s: %v", f, got)
		}
	}
	noRep := input("HTX Z", "DK-Z")
	noRep.Representative, noRep.ProvinceCode = "", ""
	got = e.invalid(http.MethodPost, "/v1/admin/htx", noRep)
	if got["representative"] != "Nhập người đại diện" || got["provinceCode"] != "Chọn tỉnh" {
		t.Errorf("thiếu đại diện, tỉnh: %v", got)
	}
}
