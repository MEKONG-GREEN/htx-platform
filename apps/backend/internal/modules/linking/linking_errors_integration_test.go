//go:build integration

// Test nhánh lỗi của Liên kết HTX (FN-26, FN-27, FN-07 B4): kiểm form phía HTX và Admin, sai trạng thái, xin thêm khi
// liên kết cha đã hết, thu hồi đóng cả yêu cầu xin thêm, Admin xem chi tiết, lỗi nguồn số liệu khi xem, thông báo lỗi
// không chặn việc chính, chọn HTX được xem cho tài khoản Admin.
package linking_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/linking"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/sales"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
)

var errFake = errors.New("lỗi giả")

// brokenSource là nguồn số liệu giả: err khác nil thì mọi lần đọc lỗi; noSeason là HTX chưa có mùa đang chạy.
type brokenSource struct {
	err      error
	noSeason bool
}

func (b brokenSource) CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error) {
	if b.noSeason {
		return nil, b.err
	}
	if b.err != nil {
		return nil, b.err
	}
	return fakePlans{}.CurrentSeason(ctx, htxID)
}

func (b brokenSource) LinkFacts(context.Context, uuid.UUID, uuid.UUID, time.Time) (production.LinkFacts, error) {
	return production.LinkFacts{}, b.err
}

func (b brokenSource) RecentPrices(context.Context, uuid.UUID, time.Time) ([]inventory.MaterialPrice, error) {
	return nil, b.err
}

func (b brokenSource) List(context.Context, uuid.UUID, *string) (api.QrContractList, error) {
	return api.QrContractList{}, b.err
}

type brokenSales struct{ err error }

func (b brokenSales) RecentPrices(context.Context, uuid.UUID) ([]sales.SalePrice, error) {
	return nil, b.err
}

type failingManagers struct{}

func (failingManagers) ManagerIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, errFake
}

type failingNotifier struct{ calls int }

func (f *failingNotifier) Create(context.Context, uuid.UUID, notification.Draft) (api.Notification, error) {
	f.calls++
	return api.Notification{}, errFake
}

// rewire dựng lại router liên kết trên cùng DB, đồng hồ, khóa ký token với phụ thuộc khác; trả Service mới.
func (e *env) rewire(d linking.Deps) linking.Service {
	e.t.Helper()
	clock := e.clock
	d.Pool, d.Now, d.WebURL = e.pool, func() time.Time { return *clock }, "https://htx.test"
	quiet := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if d.Logger == nil {
		d.Logger = quiet
	}
	tokens, err := auth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, 24*time.Hour)
	if err != nil {
		e.t.Fatal(err)
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: quiet})
	guard := access.NewGuard(e.pool)
	lk := linking.New(d)
	lk.Register(r, auth.RequireUser(tokens), linking.Guards{
		View: guard.Require(shared.ModuleLinking, shared.LevelView), Edit: guard.Require(shared.ModuleLinking, shared.LevelEdit),
		Idempotency: idempotency.NewStore(e.pool).Require(), Admin: guard.RequirePlatformAdmin(),
	})
	e.router = r
	return lk.Service()
}

func (e *env) defaults() linking.Deps {
	return linking.Deps{Managers: htx.New(e.pool, nil).Service(), Plans: fakePlans{}, Materials: fakeMaterials{}, Sales: fakeSales{},
		Lots: fakeLots{}, Notify: notification.New(e.pool, func() time.Time { return *e.clock }).Service()}
}

func linkPath(id uuid.UUID, action string) string {
	p := "/v1/links/" + id.String()
	if action != "" {
		p += "/" + action
	}
	return p
}

func adminLinkPath(id uuid.UUID, action string) string {
	p := "/v1/admin/links/" + id.String()
	if action != "" {
		p += "/" + action
	}
	return p
}

// Admin xem chi tiết liên kết bất kỳ; id không có là NOT_FOUND; người không phải Admin bị chặn.
func TestAdminGet(t *testing.T) {
	e := setup(t)
	l := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeDiary)
	var got api.Link
	e.ok(admin(http.MethodGet, adminLinkPath(l.Id, ""), e.admin, nil), http.StatusOK, &got)
	if got.Id != l.Id || got.Status != api.LinkStatusPendingOwner || got.Outgoing || got.Actions.Decide {
		t.Fatalf("Admin xem = %+v", got)
	}
	e.fail(admin(http.MethodGet, adminLinkPath(uuid.Must(uuid.NewV7()), ""), e.admin, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(admin(http.MethodGet, adminLinkPath(l.Id, ""), e.mB, nil), http.StatusForbidden, shared.CodeForbidden)
	e.fail(admin(http.MethodGet, "/v1/admin/links?tab=khong_co", e.admin, nil), http.StatusBadRequest, shared.CodeValidationFailed)
}

// WebTaoLienKet: loại dữ liệu, thời hạn, lý do, HTX chưa bật module hoặc không có, hai HTX trùng nhau, cặp đã có
// liên kết đang chờ hoặc đang chạy.
func TestAdminCreateValidation(t *testing.T) {
	e := setup(t)
	valid := func() api.AdminLinkInput {
		return api.AdminLinkInput{ViewerHtxId: htxA, OwnerHtxId: htxB, DataTypes: types(api.LinkDataTypeDiary), Months: 6}
	}
	cases := []struct {
		name, field, message string
		edit                 func(in *api.AdminLinkInput)
	}{
		{"loại dữ liệu sai", "dataTypes", "Loại dữ liệu không hợp lệ", func(in *api.AdminLinkInput) { in.DataTypes = types("tien_luong") }},
		{"thời hạn sai", "months", "Chọn thời hạn 3 tháng, 6 tháng hoặc 1 năm", func(in *api.AdminLinkInput) { in.Months = 5 }},
		{"lý do quá dài", "reason", "Lý do tối đa 500 ký tự", func(in *api.AdminLinkInput) { in.Reason = ptr(strings.Repeat("l", 501)) }},
		{"HTX chưa bật module", "ownerHtxId", "Chọn HTX đang hoạt động đã bật Liên kết HTX", func(in *api.AdminLinkInput) { in.OwnerHtxId = htxD }},
		{"HTX không có", "viewerHtxId", "Chọn HTX đang hoạt động đã bật Liên kết HTX", func(in *api.AdminLinkInput) { in.ViewerHtxId = uuid.Must(uuid.NewV7()) }},
		{"hai HTX trùng", "ownerHtxId", "Chọn hai HTX khác nhau", func(in *api.AdminLinkInput) { in.OwnerHtxId = htxA }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := valid()
			tc.edit(&in)
			if got := e.invalid(admin(http.MethodPost, "/v1/admin/links", e.admin, in)); got[tc.field] != tc.message {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	e.fail(admin(http.MethodPost, "/v1/admin/links", e.mA, valid()), http.StatusForbidden, shared.CodeForbidden)
	e.adminCreate(htxA, htxB, 6, api.LinkDataTypeDiary)
	if got := e.invalid(admin(http.MethodPost, "/v1/admin/links", e.admin, valid()))["ownerHtxId"]; got != "Hai HTX này đã có liên kết đang chờ hoặc đang chạy" {
		t.Fatalf("cặp đã liên kết = %q", got)
	}
	// Chiều ngược lại là liên kết khác, tạo được.
	e.adminCreate(htxB, htxA, 3, api.LinkDataTypeYield)
}

// FN-26 B1-B2: lý do, loại dữ liệu, thời hạn, xin chính mình; id yêu cầu đã dùng là xung đột; xin thêm cho liên kết
// chưa chạy hoặc không có.
func TestCreateErrors(t *testing.T) {
	e := setup(t)
	send := func(in api.LinkInput) req { return write(http.MethodPost, "/v1/links", e.mA, htxA, in) }
	valid := func() api.LinkInput {
		return api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB, DataTypes: types(api.LinkDataTypeDiary), Months: 6}
	}
	cases := []struct {
		name, field string
		edit        func(in *api.LinkInput)
	}{
		{"lý do quá dài", "reason", func(in *api.LinkInput) { in.Reason = ptr(strings.Repeat("l", 501)) }},
		{"loại dữ liệu sai", "dataTypes", func(in *api.LinkInput) { in.DataTypes = types("tien_luong") }},
		{"thời hạn sai", "months", func(in *api.LinkInput) { in.Months = 2 }},
		{"xin chính mình", "ownerHtxId", func(in *api.LinkInput) { in.OwnerHtxId = htxA }},
		{"HTX không có", "ownerHtxId", func(in *api.LinkInput) { in.OwnerHtxId = uuid.Must(uuid.NewV7()) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := valid()
			tc.edit(&in)
			if got := e.invalid(send(in)); got[tc.field] == "" {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	// Cán bộ HTX không có quyền module: chặn ở guard.
	e.fail(write(http.MethodPost, "/v1/links", e.pA, htxA, valid()), http.StatusForbidden, shared.CodeForbidden)

	first := valid()
	e.ok(send(first), http.StatusCreated, nil)
	e.ok(write(http.MethodPost, linkPath(first.Id, "decision"), e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionReject}),
		http.StatusOK, nil)
	// Đã từ chối thì xin lại được, nhưng gửi lại id cũ với Idempotency-Key mới là xung đột.
	e.fail(send(first), http.StatusConflict, shared.CodeConflict)

	pending := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeDiary)
	more := valid()
	more.ParentId = &pending.Id
	more.DataTypes = types(api.LinkDataTypeYield)
	e.fail(send(more), http.StatusConflict, shared.CodeLinkStatus)
	more.Id, more.ParentId = uuid.Must(uuid.NewV7()), ptr(uuid.Must(uuid.NewV7()))
	e.fail(send(more), http.StatusNotFound, shared.CodeNotFound)
	// Liên kết của HTX khác: như không có.
	foreign := e.adminCreate(htxC, htxB, 6, api.LinkDataTypeDiary)
	more.Id, more.ParentId = uuid.Must(uuid.NewV7()), &foreign.Id
	e.fail(send(more), http.StatusNotFound, shared.CodeNotFound)
}

// FN-26 B3: quyết định, lý do, thời hạn, loại ngoài yêu cầu; đã quyết thì không quyết lại; từ chối không lý do vẫn báo.
func TestDecideErrors(t *testing.T) {
	e := setup(t)
	l := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeDiary, api.LinkDataTypeYield)
	decide := func(in api.LinkDecisionInput) req {
		return write(http.MethodPost, linkPath(l.Id, "decision"), e.mB, htxB, in)
	}
	cases := []struct {
		name, field string
		in          api.LinkDecisionInput
	}{
		{"quyết định sai", "decision", api.LinkDecisionInput{Decision: "de_sau"}},
		{"lý do quá dài", "reason", api.LinkDecisionInput{Decision: api.LinkDecisionReject, Reason: ptr(strings.Repeat("l", 501))}},
		{"thời hạn sai", "months", api.LinkDecisionInput{Decision: api.LinkDecisionApprove, Months: ptr(api.LinkMonths(7))}},
		{"loại dữ liệu sai", "dataTypes", api.LinkDecisionInput{Decision: api.LinkDecisionApprove, DataTypes: ptr(types("x"))}},
		{"bỏ hết loại", "dataTypes", api.LinkDecisionInput{Decision: api.LinkDecisionApprove, DataTypes: &[]api.LinkDataType{}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.invalid(decide(tc.in)); got[tc.field] == "" {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	e.fail(write(http.MethodPost, linkPath(uuid.Must(uuid.NewV7()), "decision"), e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}),
		http.StatusNotFound, shared.CodeNotFound)
	var out api.Link
	e.ok(decide(api.LinkDecisionInput{Decision: api.LinkDecisionReject}), http.StatusOK, &out)
	if out.Status != api.LinkStatusRejected || out.RejectReason != nil {
		t.Fatalf("từ chối không lý do = %+v", out)
	}
	var body string
	if err := e.pool.QueryRow(context.Background(), `SELECT body FROM notification WHERE user_id = $1 AND type = $2`,
		managerA, string(api.NotificationTypeLinkResult)).Scan(&body); err != nil || body != "Không có lý do" {
		t.Fatalf("thông báo từ chối = %q, %v", body, err)
	}
	e.fail(decide(api.LinkDecisionInput{Decision: api.LinkDecisionApprove}), http.StatusConflict, shared.CodeLinkStatus)
	var audits int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_log WHERE entity = 'htx_link' AND entity_id = $1`,
		l.Id.String()).Scan(&audits); err != nil || audits != 2 {
		t.Fatalf("audit = %d, %v", audits, err)
	}
}

// FN-27 B2-B3: Admin kiểm quyết định, lý do, thời hạn; đổi thời hạn khi duyệt; xin thêm khi liên kết cha đã hết hạn thì
// không gộp; thu hồi chỉ áp cho liên kết gốc đang chạy và đóng cả yêu cầu xin thêm đang chờ.
func TestAdminDecideAndRevokeErrors(t *testing.T) {
	e := setup(t)
	l := e.request(e.mA, htxA, htxB, 6, api.LinkDataTypeDiary)
	e.ok(write(http.MethodPost, linkPath(l.Id, "decision"), e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}), http.StatusOK, nil)
	decide := func(id uuid.UUID, in api.LinkDecisionInput) req {
		return admin(http.MethodPost, adminLinkPath(id, "decision"), e.admin, in)
	}
	cases := []struct {
		name, field string
		in          api.LinkDecisionInput
	}{
		{"quyết định sai", "decision", api.LinkDecisionInput{Decision: "de_sau"}},
		{"lý do quá dài", "reason", api.LinkDecisionInput{Decision: api.LinkDecisionApprove, Reason: ptr(strings.Repeat("l", 501))}},
		{"thời hạn sai", "months", api.LinkDecisionInput{Decision: api.LinkDecisionApprove, Months: ptr(api.LinkMonths(9))}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.invalid(decide(l.Id, tc.in)); got[tc.field] == "" {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	e.fail(decide(uuid.Must(uuid.NewV7()), api.LinkDecisionInput{Decision: api.LinkDecisionApprove}), http.StatusNotFound, shared.CodeNotFound)
	var out api.Link
	e.ok(decide(l.Id, api.LinkDecisionInput{Decision: api.LinkDecisionApprove, Months: ptr(api.LinkMonths(3))}), http.StatusOK, &out)
	if out.Months != 3 || out.EndsOn.String() != "2027-03-07" {
		t.Fatalf("Admin đổi thời hạn = %+v", out)
	}

	// Xin thêm, HTX kia đồng ý, rồi liên kết cha hết hạn trước khi Admin duyệt: không gộp được.
	var extra api.Link
	e.ok(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(api.LinkDataTypeYield), ParentId: &l.Id}), http.StatusCreated, &extra)
	e.ok(write(http.MethodPost, linkPath(extra.Id, "decision"), e.mB, htxB, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}), http.StatusOK, nil)
	e.fail(admin(http.MethodPost, adminLinkPath(extra.Id, "revoke"), e.admin, nil), http.StatusConflict, shared.CodeLinkStatus)
	*e.clock = time.Date(2027, 3, 8, 3, 0, 0, 0, time.UTC)
	e.fail(decide(extra.Id, api.LinkDecisionInput{Decision: api.LinkDecisionApprove}), http.StatusConflict, shared.CodeLinkStatus)
	e.fail(admin(http.MethodPost, adminLinkPath(l.Id, "revoke"), e.admin, nil), http.StatusConflict, shared.CodeLinkStatus)
	e.fail(admin(http.MethodPost, adminLinkPath(uuid.Must(uuid.NewV7()), "revoke"), e.admin, nil), http.StatusNotFound, shared.CodeNotFound)

	// Thu hồi liên kết đang chạy đóng luôn yêu cầu xin thêm đang chờ HTX kia.
	*e.clock = start
	l2 := e.adminCreate(htxA, htxC, 6, api.LinkDataTypeDiary)
	var extra2 api.Link
	e.ok(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxC,
		DataTypes: types(api.LinkDataTypeYield), ParentId: &l2.Id}), http.StatusCreated, &extra2)
	e.ok(admin(http.MethodPost, adminLinkPath(l2.Id, "revoke"), e.admin, api.ReasonInput{}), http.StatusOK, nil)
	var got api.Link
	e.ok(admin(http.MethodGet, adminLinkPath(extra2.Id, ""), e.admin, nil), http.StatusOK, &got)
	if got.Status != api.LinkStatusRevoked {
		t.Fatalf("xin thêm sau thu hồi = %+v", got)
	}
	var body string
	if err := e.pool.QueryRow(context.Background(), `SELECT body FROM notification WHERE user_id = $1 AND title LIKE 'Admin đã thu hồi%'`,
		managerC).Scan(&body); err != nil || body != "Không còn xem được dữ liệu" {
		t.Fatalf("thông báo thu hồi = %q, %v", body, err)
	}
}

// XemLienKet: tham số type thiếu hoặc sai; xem yêu cầu xin thêm (không phải liên kết gốc); Nhật ký, Giá bán; chưa có mùa
// đang chạy; nguồn số liệu lỗi trả lỗi máy chủ, không lộ lỗi thô.
func TestViewErrors(t *testing.T) {
	e := setup(t)
	all := types(api.LinkDataTypePlanCalendar, api.LinkDataTypeDiary, api.LinkDataTypeYield, api.LinkDataTypeMaterialPrice,
		api.LinkDataTypeSalePrice)
	l := e.adminCreate(htxA, htxB, 6, all...)
	e.invalid(get(linkPath(l.Id, "view"), e.mA, htxA))
	e.invalid(get(viewPath(l.Id, "khong_co"), e.mA, htxA))
	var v api.LinkView
	e.ok(get(viewPath(l.Id, api.LinkDataTypeDiary), e.mA, htxA), http.StatusOK, &v)
	if len(v.Rows) != 3 || v.Rows[0].Metric != api.LinkMetricStepsDone || *v.Rows[0].Owner != "3/10" || v.Rows[0].Mine != nil {
		t.Fatalf("Nhật ký = %+v", v.Rows)
	}
	e.ok(get(viewPath(l.Id, api.LinkDataTypeSalePrice), e.mA, htxA), http.StatusOK, &v)
	if len(v.Rows) != 1 || *v.Rows[0].Owner != "7500" || *v.Rows[0].Mine != "7500" {
		t.Fatalf("Giá bán = %+v", v.Rows)
	}
	// Yêu cầu xin thêm không xem trực tiếp được.
	var extra api.Link
	e.ok(write(http.MethodPost, "/v1/links", e.mA, htxA, api.LinkInput{Id: uuid.Must(uuid.NewV7()), OwnerHtxId: htxB,
		DataTypes: types(api.LinkDataTypeQrTrace), ParentId: &l.Id}), http.StatusCreated, &extra)
	e.fail(get(viewPath(extra.Id, api.LinkDataTypeDiary), e.mA, htxA), http.StatusForbidden, shared.CodeForbidden)

	d := e.defaults()
	d.Plans = brokenSource{noSeason: true}
	e.rewire(d)
	e.ok(get(viewPath(l.Id, api.LinkDataTypeYield), e.mA, htxA), http.StatusOK, &v)
	if v.Season != nil || len(v.Rows) != 0 {
		t.Fatalf("chưa có mùa = %+v", v)
	}

	bad := brokenSource{err: errFake}
	cases := []struct {
		name string
		typ  api.LinkDataType
		edit func(d *linking.Deps)
	}{
		{"lỗi mùa", api.LinkDataTypePlanCalendar, func(d *linking.Deps) { d.Plans = bad }},
		{"lỗi số liệu", api.LinkDataTypeYield, func(d *linking.Deps) { d.Plans = factsOnlyBroken{} }},
		{"lỗi giá vật tư", api.LinkDataTypeMaterialPrice, func(d *linking.Deps) { d.Materials = bad }},
		{"lỗi giá bán", api.LinkDataTypeSalePrice, func(d *linking.Deps) { d.Sales = brokenSales{err: errFake} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := e.defaults()
			tc.edit(&d)
			e.rewire(d)
			e.fail(get(viewPath(l.Id, tc.typ), e.mA, htxA), http.StatusInternalServerError, shared.CodeInternalError)
		})
	}
}

// factsOnlyBroken có mùa đang chạy nhưng đọc số liệu lỗi.
type factsOnlyBroken struct{ fakePlans }

func (factsOnlyBroken) LinkFacts(context.Context, uuid.UUID, uuid.UUID, time.Time) (production.LinkFacts, error) {
	return production.LinkFacts{}, errFake
}

// Lô QR: nguồn lỗi trả lỗi máy chủ.
func TestViewQrError(t *testing.T) {
	e := setup(t)
	l := e.adminCreate(htxA, htxB, 6, api.LinkDataTypeQrTrace)
	d := e.defaults()
	d.Lots = brokenSource{err: errFake}
	e.rewire(d)
	e.fail(get(viewPath(l.Id, api.LinkDataTypeQrTrace), e.mA, htxA), http.StatusInternalServerError, shared.CodeInternalError)
}

// Thông báo lỗi (đọc Quản lý lỗi, tạo thông báo lỗi) hoặc chưa cấu hình không chặn việc chính; lỗi chỉ ghi log.
func TestNotifyFailureDoesNotBlock(t *testing.T) {
	e := setup(t)
	cases := []struct {
		name string
		edit func(d *linking.Deps)
	}{
		{"đọc Quản lý lỗi", func(d *linking.Deps) { d.Managers = failingManagers{} }},
		{"tạo thông báo lỗi", func(d *linking.Deps) { d.Notify = &failingNotifier{} }},
		{"không có thông báo", func(d *linking.Deps) { d.Notify = nil }},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := e.defaults()
			tc.edit(&d)
			e.rewire(d)
			owner := []uuid.UUID{htxB, htxC, htxB}[i]
			viewer := []uuid.UUID{htxA, htxA, htxC}[i]
			var out api.Link
			e.ok(admin(http.MethodPost, "/v1/admin/links", e.admin, api.AdminLinkInput{ViewerHtxId: viewer, OwnerHtxId: owner,
				DataTypes: types(api.LinkDataTypeDiary), Months: 3}), http.StatusCreated, &out)
			if out.Status != api.LinkStatusActive {
				t.Fatalf("liên kết = %+v", out)
			}
			if f, ok := d.Notify.(*failingNotifier); ok && f.calls == 0 {
				t.Fatal("chưa gọi tạo thông báo")
			}
		})
	}
	if n := e.notes(managerA, api.NotificationTypeLinkResult) + e.notes(managerB, api.NotificationTypeLinkResult); n != 0 {
		t.Fatalf("thông báo khi lỗi = %d", n)
	}
	if linking.New(linking.Deps{Pool: e.pool}).Service() == nil {
		t.Fatal("New với Now, Logger mặc định")
	}
}

// FN-07 B4: tài khoản Admin không chọn HTX được xem; danh sách rỗng là bỏ hết; không có người dùng thì không đọc.
func TestGrantsEdgeCases(t *testing.T) {
	e := setup(t)
	svc := e.rewire(e.defaults())
	ctx := context.Background()
	if err := svc.CheckGrants(ctx, adminID, nil, []uuid.UUID{htxB}); err == nil {
		t.Fatal("Admin chọn HTX được xem: muốn lỗi")
	}
	if err := svc.CheckGrants(ctx, staffA, ptr(htxA), nil); err != nil {
		t.Fatalf("không chọn HTX nào: %v", err)
	}
	if err := svc.SetGrants(ctx, adminID, adminID, nil, []uuid.UUID{htxB}); err == nil {
		t.Fatal("SetGrants cho Admin: muốn lỗi")
	}
	if g, err := svc.Grants(ctx, nil); err != nil || len(g) != 0 {
		t.Fatalf("Grants rỗng = %v, %v", g, err)
	}
	e.adminCreate(htxA, htxB, 6, api.LinkDataTypeDiary)
	if err := svc.SetGrants(ctx, adminID, staffA, ptr(htxA), []uuid.UUID{htxB}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetGrants(ctx, adminID, staffA, ptr(htxA), nil); err != nil {
		t.Fatal(err)
	}
	g, err := svc.Grants(ctx, []uuid.UUID{staffA})
	if err != nil || len(g[staffA]) != 0 {
		t.Fatalf("sau bỏ hết = %v, %v", g, err)
	}
	// Lỗi Postgres được bọc và trả ra.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := svc.Grants(cancelled, []uuid.UUID{staffA}); err == nil {
		t.Fatal("Grants với ctx đã hủy: muốn lỗi")
	}
	if err := svc.CheckGrants(cancelled, staffA, ptr(htxA), []uuid.UUID{htxB}); err == nil {
		t.Fatal("CheckGrants với ctx đã hủy: muốn lỗi")
	}
	if _, err := svc.AdminList(cancelled, linking.Filter{}); err == nil {
		t.Fatal("AdminList với ctx đã hủy: muốn lỗi")
	}
	if _, err := svc.Options(cancelled, htxA, nil); err == nil {
		t.Fatal("Options với ctx đã hủy: muốn lỗi")
	}
}
