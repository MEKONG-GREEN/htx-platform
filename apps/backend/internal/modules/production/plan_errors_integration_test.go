//go:build integration

// Test e2e FN-14 luồng ngoại lệ: khung vụ, chép từ vụ năm trước, xem quy trình, kiểm kế hoạch (mùa vụ, giống, quy
// trình, số con), giống đã ẩn giữ được khi sửa, đổi loại kế hoạch khi chưa và đã có nhật ký, góp ý quy trình.
package production_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// seasonOf trả mùa vụ loại kind của năm year (tạo mùa vụ năm đó qua API Admin nếu chưa có).
func (e *env) seasonOf(year int, kind api.SeasonKind) api.Season {
	e.t.Helper()
	var l api.SeasonList
	path := fmt.Sprintf("/v1/admin/catalog/seasons?year=%d", year)
	e.ok(req{method: http.MethodGet, path: path, token: e.admin}, http.StatusOK, &l)
	if len(l.Items) == 0 {
		var defaults api.CreateSeasonYear
		e.ok(req{method: http.MethodGet, path: fmt.Sprintf("/v1/admin/catalog/seasons/defaults?year=%d", year), token: e.admin}, http.StatusOK, &defaults)
		e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/seasons/year", token: e.admin, body: defaults}, 0, nil)
		e.ok(req{method: http.MethodGet, path: path, token: e.admin}, http.StatusOK, &l)
	}
	i := slices.IndexFunc(l.Items, func(s api.Season) bool { return s.Kind == kind })
	if i < 0 {
		e.t.Fatalf("không có mùa vụ %s năm %d", kind, year)
	}
	return l.Items[i]
}

// Bước 1 khung vụ: mùa vụ không có, đã đóng, ngoài khung chuẩn; khung mùa Cả năm đổi khoảng chiếm đất của kế hoạch.
func TestSaveSeasonErrors(t *testing.T) {
	e := setup(t)
	autumn := e.seasonOf(2026, api.SeasonKindAutumnWinter)
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/seasons/" + autumn.Id.String() + "/close", token: e.admin}, http.StatusOK, nil)
	ok := api.HtxSeasonInput{StartsOn: d("2026-11-20"), EndsOn: d("2027-03-15")}
	e.fail(write(http.MethodPut, "/v1/plans/seasons/"+uuid.Must(uuid.NewV7()).String(), e.mA, htxA, ok), http.StatusNotFound, shared.CodeNotFound)
	if got := e.invalid(write(http.MethodPut, "/v1/plans/seasons/"+autumn.Id.String(), e.mA, htxA, ok))["seasonId"]; got != "Mùa vụ đã đóng, không lập thêm kế hoạch" {
		t.Errorf("mùa vụ đã đóng: %q", got)
	}
	outside := api.HtxSeasonInput{StartsOn: d("2020-01-01"), EndsOn: d("2030-01-01")}
	if got := e.invalid(write(http.MethodPut, "/v1/plans/seasons/"+e.winter.Id.String(), e.mA, htxA, outside))["startsOn"]; got != "Chọn ngày trong khung chuẩn của mùa vụ" {
		t.Errorf("ngoài khung chuẩn: %q", got)
	}

	// Mùa Cả năm: kế hoạch chiếm đất cả khung vụ, đổi khung vụ thì khoảng chiếm đất đổi theo.
	mango := e.createPlan(e.mangoInput())
	from, to := e.whole.StartsOn.AddDate(0, 0, 10), e.whole.EndsOn.AddDate(0, 0, -10)
	var sum api.PlanSeasonSummary
	e.ok(write(http.MethodPut, "/v1/plans/seasons/"+e.whole.Id.String(), e.mA, htxA,
		api.HtxSeasonInput{StartsOn: d(from.Format("2006-01-02")), EndsOn: d(to.Format("2006-01-02"))}), http.StatusOK, &sum)
	if sum.StartsOn == nil || !sum.StartsOn.Equal(from) || sum.PlanCount != 1 || sum.Status != api.SeasonPlanStatusPlanned {
		t.Errorf("khung mùa Cả năm: %+v", sum)
	}
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1 AND occupied_from = $2 AND occupied_to = $3`, mango.Plan.Id, from, to); n != 1 {
		t.Errorf("khoảng chiếm đất chưa theo khung vụ mới: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'plan.season' AND htx_id = $1`, htxA); n != 1 {
		t.Errorf("audit khung vụ: %d", n)
	}
}

// Màn lập kế hoạch: xem quy trình, chép từ cùng vụ năm trước, danh sách kế hoạch của nhật ký.
func TestPlanReadRoutes(t *testing.T) {
	e := setup(t)

	var p api.ProcessDetail
	e.ok(get("/v1/plans/process-options/"+e.qtLua.Id.String(), e.sA, htxA), http.StatusOK, &p)
	if p.Id != e.qtLua.Id || stepTotal(p) != 18 {
		t.Errorf("xem quy trình: %+v", p)
	}
	e.fail(get("/v1/plans/process-options/"+uuid.Must(uuid.NewV7()).String(), e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/plans/process-options/khong-phai-id", e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	// Quy trình Admin đã ngừng dùng: không chọn được nữa.
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/processes/" + e.qtXoai.Id.String() + "/close", token: e.admin}, http.StatusOK, nil)
	e.fail(get("/v1/plans/process-options/"+e.qtXoai.Id.String(), e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)

	// Chép: thiếu vụ, vụ không có; năm trước chưa có mùa vụ thì danh sách rỗng.
	e.invalid(get("/v1/plans/copy-sources", e.mA, htxA))
	e.fail(get("/v1/plans/copy-sources?seasonId="+uuid.Must(uuid.NewV7()).String(), e.mA, htxA), http.StatusNotFound, shared.CodeNotFound)
	var src api.PlanDetailList
	e.ok(get("/v1/plans/copy-sources?seasonId="+e.winter.Id.String(), e.mA, htxA), http.StatusOK, &src)
	if len(src.Items) != 0 {
		t.Errorf("chưa có vụ năm trước: %+v", src.Items)
	}
	prev := e.seasonOf(2025, api.SeasonKindWinterSpring)
	e.ok(get("/v1/plans/copy-sources?seasonId="+e.winter.Id.String(), e.mA, htxA), http.StatusOK, &src)
	if len(src.Items) != 0 {
		t.Errorf("vụ năm trước chưa có kế hoạch: %+v", src.Items)
	}
	old := e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("30")})
	old.SeasonId, old.StartsOn, old.EndsOn = prev.Id, d("2025-11-20"), d("2026-03-10")
	oldPlan := e.createPlan(old)
	e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")})) // vụ năm nay: không phải nguồn chép
	e.ok(get("/v1/plans/copy-sources?seasonId="+e.winter.Id.String(), e.mA, htxA), http.StatusOK, &src)
	if len(src.Items) != 1 || src.Items[0].Plan.Id != oldPlan.Plan.Id || len(src.Items[0].Members) != 1 ||
		src.Items[0].Members[0].StaffId != m2 || src.Items[0].Members[0].AreaHa != "30" {
		t.Errorf("nguồn chép cùng vụ năm trước: %+v", src.Items)
	}
	e.ok(get("/v1/plans/copy-sources?seasonId="+e.winter.Id.String(), e.mB, htxB), http.StatusOK, &src)
	if len(src.Items) != 0 {
		t.Errorf("HTX B thấy nguồn chép của HTX A: %+v", src.Items)
	}

	// Nhật ký: kế hoạch theo vụ.
	e.invalid(get("/v1/diary/plans", e.sA, htxA))
	var list api.PlanSummaryList
	e.ok(get("/v1/diary/plans?seasonId="+e.winter.Id.String(), e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].SeasonYear != 2026 {
		t.Errorf("kế hoạch của vụ năm nay: %+v", list.Items)
	}
	e.ok(get("/v1/diary/plans?seasonId="+prev.Id.String(), e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != oldPlan.Plan.Id {
		t.Errorf("kế hoạch của vụ năm trước: %+v", list.Items)
	}
	e.ok(get("/v1/diary/plans?seasonId="+e.winter.Id.String(), e.mB, htxB), http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Errorf("HTX B thấy kế hoạch nhật ký của HTX A: %+v", list.Items)
	}
}

func stepTotal(p api.ProcessDetail) int {
	n := 0
	for _, s := range p.Stages {
		n += len(s.Steps)
	}
	return n
}

// Kiểm kế hoạch: từng trường sai báo đúng câu ở đúng trường.
func TestPlanValidation(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	autumn := e.seasonOf(2026, api.SeasonKindAutumnWinter)
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/seasons/" + autumn.Id.String() + "/close", token: e.admin}, http.StatusOK, nil)
	one := api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}

	cases := []struct {
		name        string
		edit        func(in *api.PlanInput)
		field, want string
	}{
		{"thiếu id", func(in *api.PlanInput) { in.Id = nil }, "id", "Thiếu id kế hoạch"},
		{"id rỗng", func(in *api.PlanInput) { in.Id = &uuid.Nil }, "id", "Thiếu id kế hoạch"},
		{"mùa vụ không có", func(in *api.PlanInput) { in.SeasonId = uuid.Must(uuid.NewV7()) }, "seasonId", "Chọn mùa vụ"},
		{"mùa vụ đã đóng", func(in *api.PlanInput) { in.SeasonId = autumn.Id }, "seasonId", "Mùa vụ đã đóng, không lập thêm kế hoạch"},
		{"thiếu giống", func(in *api.PlanInput) { in.VarietyId = nil }, "varietyId", "Chọn giống"},
		{"giống không có", func(in *api.PlanInput) { in.VarietyId = ptr(uuid.Must(uuid.NewV7())) }, "varietyId", "Chọn giống"},
		{"quy trình của cây khác", func(in *api.PlanInput) { in.ProcessId = e.qtXoai.Id }, "processId", "Chưa chọn quy trình"},
		{"quy trình vật nuôi", func(in *api.PlanInput) { in.ProcessId = c.common.Id }, "processId", "Chưa chọn quy trình"},
		{"sản lượng không phải số", func(in *api.PlanInput) { in.ExpectedYield = "nhiều" }, "expectedYield", "Nhập sản lượng dự kiến lớn hơn 0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := e.riceInput(one)
			tc.edit(&in)
			if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, in))[tc.field]; got != tc.want {
				t.Errorf("%s = %q, muốn %q", tc.field, got, tc.want)
			}
		})
	}

	// Số con: mỗi thành viên và cả kế hoạch tối đa 10 000 000 con.
	headCases := []struct {
		name    string
		members []api.PlanMemberInput
		want    map[string]string
	}{
		{"một thành viên quá số con", []api.PlanMemberInput{heads(m1, 10_000_001)},
			map[string]string{"members[0].headCount": "Số con tối đa 10000000"}},
		{"tổng quá số con", []api.PlanMemberInput{heads(m1, 6_000_000), heads(m2, 4_000_001)},
			map[string]string{"members": "Tổng số con tối đa 10000000"}},
		{"nhập diện tích ở kế hoạch vật nuôi", []api.PlanMemberInput{{StaffId: m1, AreaHa: ptr("1"), HeadCount: ptr(3)}},
			map[string]string{"members[0].areaHa": "Kế hoạch vật nuôi nhập số con, không nhập diện tích"}},
	}
	for _, tc := range headCases {
		t.Run(tc.name, func(t *testing.T) {
			errs := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, e.cowInput(c, tc.members...)))
			for k, want := range tc.want {
				if errs[k] != want {
					t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], want, errs)
				}
			}
		})
	}
	// Đúng giới hạn thì lập được.
	plan := e.createPlan(e.cowInput(c, heads(m1, 6_000_000), heads(m2, 4_000_000)))
	if plan.Plan.HeadCount == nil || *plan.Plan.HeadCount != 10_000_000 {
		t.Errorf("kế hoạch đúng giới hạn số con: %+v", plan.Plan)
	}
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1`, plan.Plan.Id); n != 1 {
		t.Errorf("kế hoạch chưa lưu: %d", n)
	}
}

// Sửa, bỏ, chốt kế hoạch: không có, đổi mùa vụ, kế hoạch đã chốt.
func TestPlanUpdateErrors(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}))
	path := "/v1/plans/" + plan.Plan.Id.String()
	missing := "/v1/plans/" + uuid.Must(uuid.NewV7()).String()
	e.fail(write(http.MethodPut, missing, e.mA, htxA, e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")})), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, missing+"/remove", e.mA, htxA, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, missing+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)

	moved := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")})
	moved.SeasonId = e.whole.Id
	if got := e.invalid(write(http.MethodPut, path, e.mA, htxA, moved))["seasonId"]; got != "Không đổi mùa vụ của kế hoạch; bỏ kế hoạch rồi lập lại" {
		t.Errorf("đổi mùa vụ: %q", got)
	}

	// Đổi quy trình khi chưa có nhật ký: sinh lại bước theo quy trình mới.
	short := e.publish("qt-lua-ngan", *e.qtLua.CropId, nil, []api.ProcessStage{{Name: "Gọn", Steps: []api.ProcessStep{
		{Name: "Sạ", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, Guide: "Sạ đều", Materials: []api.ProcessStepMaterial{}},
		{Name: "Gặt", Kind: api.ProcessStepKindHarvest, DayRef: api.ProcessDayRefStart, DayOffset: 90, Guide: "Gặt", Materials: []api.ProcessStepMaterial{}},
	}}})
	in := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("12")})
	in.ProcessId = short.Id
	var upd api.PlanDetail
	e.ok(write(http.MethodPut, path, e.mA, htxA, in), http.StatusOK, &upd)
	if upd.Plan.ProcessId != short.Id || upd.Plan.StepCount != 2 || upd.Plan.AreaHa != "12" {
		t.Errorf("đổi quy trình: %+v", upd.Plan)
	}
	if s := e.steps(plan.Plan.Id); len(s) != 2 || s[0].Name != "Sạ" || !s[1].IsHarvest || s[1].DueOn.String() != "2027-02-18" {
		t.Errorf("bước sinh lại theo quy trình mới: %+v", s)
	}

	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, path+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(write(http.MethodPost, path+"/remove", e.mA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, path+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1 AND status = 'closed'`, plan.Plan.Id); n != 1 {
		t.Errorf("kế hoạch đã chốt bị đổi: %d", n)
	}
}

// Admin ẩn giống sau khi đã lập kế hoạch: kế hoạch đang có giữ được giống khi sửa; lập mới thì không chọn được.
func TestHiddenSubjectKeptOnUpdate(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("10")}))
	cow := e.createPlan(e.cowInput(c, heads(m2, 20)))
	hide := func(kind string, id uuid.UUID) {
		t.Helper()
		e.ok(req{method: http.MethodPut, path: "/v1/admin/catalog/" + kind + "/" + id.String() + "/visibility", token: e.admin,
			body: api.Visibility{Hidden: true}}, http.StatusOK, nil)
	}
	hide("varieties", e.om18.Id)
	hide("livestock-breeds", c.sind.Id)

	cases := []struct {
		name   string
		id     uuid.UUID
		in     api.PlanInput
		field  string
		check  func(api.PlanDetail) bool
		create api.PlanInput
	}{
		{
			name: "giống lúa đã ẩn", id: rice.Plan.Id, field: "varietyId",
			in:     withYield(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("15")}), "400"),
			create: e.riceInput(api.PlanMemberInput{StaffId: m3, AreaHa: ptr("1")}),
			check: func(p api.PlanDetail) bool {
				return p.Plan.VarietyName == "OM18" && p.Plan.AreaHa == "15" && p.Plan.ExpectedYield == "400" && p.Plan.CropGroup == api.CropGroupRice
			},
		},
		{
			name: "giống bò đã ẩn", id: cow.Plan.Id, field: "livestockBreedId",
			in:     withYield(e.cowInput(c, heads(m2, 25)), "20"),
			create: e.cowInput(c, heads(m3, 1)),
			check: func(p api.PlanDetail) bool {
				return p.Plan.VarietyName == "Lai Sind" && *p.Plan.HeadCount == 25 && p.Plan.YieldUnit == api.YieldUnitTon &&
					p.Plan.LivestockBreedId != nil && *p.Plan.LivestockBreedId == c.sind.Id
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out api.PlanDetail
			e.ok(write(http.MethodPut, "/v1/plans/"+tc.id.String(), e.mA, htxA, tc.in), http.StatusOK, &out)
			if !tc.check(out) {
				t.Errorf("sửa kế hoạch giữ giống đã ẩn: %+v", out.Plan)
			}
			if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, tc.create))[tc.field]; got != "Chọn giống" {
				t.Errorf("lập mới với giống đã ẩn: %q", got)
			}
		})
	}
	// Giống đã ẩn không giữ được khi kế hoạch đổi sang loại khác: kế hoạch lúa đổi sang bò giống đã ẩn.
	swap := e.cowInput(c, heads(m1, 5))
	if got := e.invalid(write(http.MethodPut, "/v1/plans/"+rice.Plan.Id.String(), e.mA, htxA, swap))["livestockBreedId"]; got != "Chọn giống" {
		t.Errorf("đổi sang giống đã ẩn: %q", got)
	}
	if got := e.invalid(get("/v1/plans/process-options?livestockBreedId="+c.sind.Id.String(), e.mA, htxA))["livestockBreedId"]; got != "Chọn giống" {
		t.Errorf("quy trình của giống đã ẩn: %q", got)
	}
}

func withYield(in api.PlanInput, y string) api.PlanInput {
	in.ExpectedYield = y
	return in
}

// Đổi loại kế hoạch (cây trồng ↔ vật nuôi): chưa có nhật ký thì sinh lại bước theo quy trình mới, không chiếm đất;
// đã có nhật ký thì bị chặn ở mọi trường khác thời gian.
func TestPlanKindSwitch(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("100")}))
	path := "/v1/plans/" + plan.Plan.Id.String()

	toCow := e.cowInput(c, heads(m1, 30))
	var out api.PlanDetail
	e.ok(write(http.MethodPut, path, e.mA, htxA, toCow), http.StatusOK, &out)
	if out.Plan.Kind != api.PlanKindLivestock || *out.Plan.HeadCount != 30 || out.Plan.AreaHa != "0" || out.Plan.VarietyId != nil ||
		out.Plan.CropName != "Bò" || out.Plan.StepCount != 3 || out.LandFree.UsedHa != "0" {
		t.Fatalf("đổi sang vật nuôi: %+v %+v", out.Plan, out.LandFree)
	}
	if s := e.steps(plan.Plan.Id); len(s) != 3 || s[0].Name != "Nhập chuồng" || !s[2].IsHarvest {
		t.Errorf("bước theo quy trình vật nuôi: %+v", s)
	}
	// Đất trống lại: kế hoạch lúa khác dùng được 110 ha.
	e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("110")}))

	// Đổi lại sang cây trồng: kiểm đất còn trống.
	back := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("1")})
	if got := e.invalid(write(http.MethodPut, path, e.mA, htxA, back))["members"]; !strings.HasPrefix(got, "Diện tích vượt đất còn trống (0 ha)") {
		t.Errorf("đổi lại cây trồng khi hết đất: %q", got)
	}

	// Có nhật ký: đổi loại bị chặn.
	steps := e.steps(plan.Plan.Id)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-20"),
		Items: []api.DiaryWorkInput{work(steps[0].Id, "")}}), http.StatusOK, nil)
	errs := e.invalid(write(http.MethodPut, path, e.mA, htxA, e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("1")})))
	const msg = "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian"
	for _, k := range []string{"kind", "varietyId", "livestockBreedId", "processId", "members"} {
		if errs[k] != msg {
			t.Errorf("%s = %q, muốn %q (%v)", k, errs[k], msg, errs)
		}
	}
	if n := e.count(`SELECT count(*) FROM plan WHERE id = $1 AND kind = 'livestock' AND head_count = 30`, plan.Plan.Id); n != 1 {
		t.Errorf("kế hoạch bị đổi dù bị chặn: %d", n)
	}
}

// Góp ý quy trình: nội dung dài, quy trình không có, bản không hợp lệ; gửi lại cùng id không tạo bản trùng.
func TestProcessFeedbackErrors(t *testing.T) {
	e := setup(t)
	cases := []struct {
		name        string
		in          api.ProcessFeedbackInput
		field, want string
	}{
		{"quá 2000 ký tự", api.ProcessFeedbackInput{ProcessId: e.qtLua.Id, Version: 1, Content: strings.Repeat("ạ", 2001)}, "content", "Góp ý tối đa 2000 ký tự"},
		{"quy trình không có", api.ProcessFeedbackInput{ProcessId: uuid.Must(uuid.NewV7()), Version: 1, Content: "Ý kiến"}, "processId", "Chọn quy trình"},
		{"bản chưa phát hành", api.ProcessFeedbackInput{ProcessId: e.qtLua.Id, Version: 9, Content: "Ý kiến"}, "version", "Bản quy trình không hợp lệ"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.invalid(write(http.MethodPost, "/v1/process-feedback", e.mA, htxA, tc.in))[tc.field]; got != tc.want {
				t.Errorf("%s = %q, muốn %q", tc.field, got, tc.want)
			}
		})
	}
	id := uuid.Must(uuid.NewV7())
	in := api.ProcessFeedbackInput{Id: &id, ProcessId: e.qtLua.Id, Version: 1, Content: strings.Repeat("ạ", 2000)}
	for range 2 {
		var out api.Removed
		e.ok(write(http.MethodPost, "/v1/process-feedback", e.mA, htxA, in), http.StatusCreated, &out)
		if out.Id != id {
			t.Errorf("id góp ý: %s, muốn %s", out.Id, id)
		}
	}
	if n := e.count(`SELECT count(*) FROM process_feedback WHERE id = $1 AND htx_id = $2 AND created_by = $3`, id, htxA, managerA); n != 1 {
		t.Errorf("góp ý gửi lại tạo bản trùng: %d", n)
	}
}

// Cùng id kế hoạch, Idempotency-Key khác: báo 409 CONFLICT (không phải lỗi diện tích hay 500); HTX khác dùng lại id cũng
// nhận 409 và kế hoạch của HTX A giữ nguyên.
func TestCreatePlanDuplicateID(t *testing.T) {
	e := setup(t)
	in := e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")})
	plan := e.createPlan(in)
	// Gửi lại cùng thân với key mới: diện tích 60 ha lần hai sẽ vượt đất còn trống nếu không kiểm id trước.
	e.fail(write(http.MethodPost, "/v1/plans", e.mA, htxA, in), http.StatusConflict, shared.CodeConflict)
	other := e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("5")})
	other.Id = in.Id
	e.fail(write(http.MethodPost, "/v1/plans", e.mA, htxA, other), http.StatusConflict, shared.CodeConflict)

	cross := e.riceInput(api.PlanMemberInput{StaffId: mB, AreaHa: ptr("5")})
	cross.Id = in.Id
	e.fail(write(http.MethodPost, "/v1/plans", e.mB, htxB, cross), http.StatusConflict, shared.CodeConflict)
	if n := e.count(`SELECT count(*) FROM plan WHERE htx_id = $1`, htxB); n != 0 {
		t.Errorf("HTX B có %d kế hoạch", n)
	}
	var after api.PlanDetail
	e.ok(get("/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA), http.StatusOK, &after)
	if after.Plan.AreaHa != "60" || len(after.Members) != 1 || after.Members[0].StaffId != m1 {
		t.Errorf("kế hoạch HTX A bị đổi: %+v", after)
	}
}
