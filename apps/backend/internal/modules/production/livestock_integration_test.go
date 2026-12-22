//go:build integration

// Test e2e kế hoạch vật nuôi (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần C, D): lập, sửa, chép kế hoạch; chọn
// quy trình theo vật nuôi; máy theo lĩnh vực ở nhật ký và xuất chuồng; xuất chuồng theo số con; kế hoạch cây trồng
// giữ nguyên; HTX khác không đọc, ghi được; danh mục không xóa được vật nuôi, giống đã có kế hoạch.
package production_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// livestockCatalog là danh mục vật nuôi của test: bò, hai giống, quy trình chung và quy trình riêng của giống Vàng,
// máy Chăn nuôi.
type livestockCatalog struct {
	cow              api.Livestock
	sind, yellow     api.LivestockBreed
	common, yellowQT api.ProcessDetail
	feeder           api.MachineType
}

func (e *env) livestockCatalog() livestockCatalog {
	e.t.Helper()
	var c livestockCatalog
	admin := func(path string, body, out any) {
		e.t.Helper()
		e.ok(req{method: http.MethodPost, path: path, token: e.admin, body: body}, 0, out)
	}
	admin("/v1/admin/catalog/livestock", api.LivestockInput{Name: "Bò"}, &c.cow)
	admin("/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{
		LivestockId: c.cow.Id, Name: "Lai Sind", YieldUnit: api.YieldUnitTon, RaisingDaysMin: ptr(180), RaisingDaysMax: ptr(240),
	}, &c.sind)
	admin("/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{LivestockId: c.cow.Id, Name: "Bò vàng", YieldUnit: api.YieldUnitKg}, &c.yellow)
	admin("/v1/admin/catalog/machine-types", api.MachineTypeInput{Domain: api.MachineDomainLivestock, Name: "Máy trộn thức ăn",
		FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitMachineHour}, &c.feeder)
	step := func(name string, kind api.ProcessStepKind, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: kind, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day,
			Guide: "Làm theo hướng dẫn thú y", Materials: []api.ProcessStepMaterial{}}
	}
	vaccine := step("Tiêm phòng", api.ProcessStepKindOther, 5)
	vaccine.MachineTypeId = &c.feeder.Id
	c.common = e.publishLivestock("qt-bo", c.cow.Id, nil, []api.ProcessStage{
		{Name: "Nuôi", Steps: []api.ProcessStep{step("Nhập chuồng", api.ProcessStepKindOther, 0), vaccine}},
		{Name: "Xuất chuồng", Steps: []api.ProcessStep{step("Xuất chuồng", api.ProcessStepKindHarvest, 10)}},
	})
	c.yellowQT = e.publishLivestock("qt-bo-vang", c.cow.Id, &c.yellow.Id, []api.ProcessStage{
		{Name: "Nuôi", Steps: []api.ProcessStep{step("Nhập chuồng", api.ProcessStepKindOther, 0)}},
	})
	return c
}

func (e *env) publishLivestock(code string, livestock uuid.UUID, breed *uuid.UUID, stages []api.ProcessStage) api.ProcessDetail {
	e.t.Helper()
	names := make([]string, len(stages))
	for i, s := range stages {
		names[i] = s.Name
	}
	var p api.ProcessDetail
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/processes", token: e.admin,
		body: api.CreateProcess{Name: code, Code: ptr(code), LivestockId: &livestock, LivestockBreedId: breed, Stages: &names}}, 0, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	e.ok(req{method: http.MethodPut, path: path + "/content", token: e.admin, body: api.SaveProcessContent{BaseVersion: 1, Stages: stages}}, 0, nil)
	e.ok(req{method: http.MethodPost, path: path + "/publish", token: e.admin}, 0, &p)
	return p
}

func heads(staff uuid.UUID, n int) api.PlanMemberInput {
	return api.PlanMemberInput{StaffId: staff, HeadCount: &n}
}

func (e *env) cowInput(c livestockCatalog, members ...api.PlanMemberInput) api.PlanInput {
	kind := api.PlanKindLivestock
	return api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, Kind: &kind, LivestockBreedId: &c.sind.Id, ProcessId: c.common.Id,
		Members: members, StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "15",
	}
}

func machine(id uuid.UUID) []api.MachineUseInput {
	return []api.MachineUseInput{{MachineTypeId: id, MachineCount: 1, Source: api.MachineSourceOwn, Workload: "2"}}
}

// Kế hoạch vật nuôi: quy trình theo vật nuôi và giống, lập không chiếm đất, kiểm dữ liệu, sửa, chép.
func TestLivestockPlan(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	if _, err := e.pool.Exec(context.Background(), `UPDATE staff_profile SET livestock_area_ha = 0.5 WHERE id = $1`, m1); err != nil {
		t.Fatal(err)
	}

	// Gợi ý chuồng trại đã khai của thành viên.
	var members api.PlanMemberOptionList
	e.ok(get("/v1/plans/member-options", e.sA, htxA), http.StatusOK, &members)
	for _, m := range members.Items {
		if (m.Id == m1) != (m.LivestockAreaHa != nil && *m.LivestockAreaHa == "0.5") {
			t.Errorf("chuồng trại đã khai: %+v", m)
		}
	}

	// Quy trình theo giống vật nuôi: quy trình chung của bò, không có quy trình riêng của giống khác.
	var opts api.PlanProcessOptionList
	e.ok(get("/v1/plans/process-options?livestockBreedId="+c.sind.Id.String(), e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 1 || opts.Items[0].Id != c.common.Id || opts.Items[0].Suggested || opts.Items[0].StepCount != 3 {
		t.Errorf("quy trình giống Lai Sind: %+v", opts.Items)
	}
	e.ok(get("/v1/plans/process-options?livestockBreedId="+c.yellow.Id.String(), e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Items) != 2 || opts.Items[0].Id != c.yellowQT.Id || !opts.Items[0].Suggested ||
		opts.Items[0].VarietyId == nil || *opts.Items[0].VarietyId != c.yellow.Id {
		t.Errorf("quy trình giống Bò vàng: %+v", opts.Items)
	}
	e.invalid(get("/v1/plans/process-options?livestockBreedId="+c.sind.Id.String()+"&varietyId="+e.om18.Id.String(), e.mA, htxA))
	e.invalid(get("/v1/plans/process-options", e.mA, htxA))
	if got := e.invalid(get("/v1/plans/process-options?livestockBreedId="+uuid.NewString(), e.mA, htxA))["livestockBreedId"]; got != "Chọn giống" {
		t.Errorf("giống vật nuôi lạ: %q", got)
	}

	// Đất HTX đã kín bởi kế hoạch lúa: kế hoạch vật nuôi vẫn lập được (không chiếm đất).
	e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m3, AreaHa: ptr("110")}))
	plan := e.createPlan(e.cowInput(c, heads(m1, 30), heads(m2, 20)))
	p := plan.Plan
	if p.Kind != api.PlanKindLivestock || p.HeadCount == nil || *p.HeadCount != 50 || p.AreaHa != "0" || p.CropName != "Bò" ||
		p.VarietyName != "Lai Sind" || p.CropGroup != "" || p.CropId != nil || p.VarietyId != nil || p.LivestockId == nil ||
		*p.LivestockId != c.cow.Id || p.LivestockBreedId == nil || *p.LivestockBreedId != c.sind.Id ||
		p.YieldUnit != api.YieldUnitTon || p.HarvestMode != api.HarvestModeMultiple || p.StepCount != 3 {
		t.Fatalf("kế hoạch vật nuôi: %+v", p)
	}
	if len(plan.Members) != 2 || plan.Members[0].HeadCount == nil || plan.Members[0].AreaHa != "0" {
		t.Errorf("thành viên kế hoạch vật nuôi: %+v", plan.Members)
	}
	if plan.LandFree.UsedHa != "110" {
		t.Errorf("kế hoạch vật nuôi chiếm đất: %+v", plan.LandFree)
	}
	var season api.PlanSeasonDetail
	e.ok(get("/v1/plans/seasons/"+e.winter.Id.String(), e.mA, htxA), http.StatusOK, &season)
	if season.Season.PlanCount != 2 || season.Season.CropCount != 1 || season.Season.UsedHa != "110" {
		t.Errorf("thẻ mùa vụ: %+v", season.Season)
	}

	// Kiểm dữ liệu.
	bad := e.cowInput(c, api.PlanMemberInput{StaffId: m1, AreaHa: ptr("1")}, heads(m2, 0))
	bad.VarietyId = &e.om18.Id
	errs := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, bad))
	if errs["varietyId"] != "Kế hoạch vật nuôi không chọn giống cây" || errs["members[0].areaHa"] == "" ||
		errs["members[0].headCount"] != "Nhập số con lớn hơn 0" || errs["members[1].headCount"] != "Nhập số con lớn hơn 0" {
		t.Errorf("kiểm kế hoạch vật nuôi: %v", errs)
	}
	noBreed := e.cowInput(c, heads(m1, 1))
	noBreed.LivestockBreedId = nil
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, noBreed))["livestockBreedId"]; got != "Chọn giống" {
		t.Errorf("thiếu giống: %q", got)
	}
	for _, pid := range []uuid.UUID{e.qtLua.Id, c.yellowQT.Id} { // quy trình của lúa, quy trình riêng giống khác
		in := e.cowInput(c, heads(m1, 1))
		in.ProcessId = pid
		if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, in))["processId"]; got != "Chưa chọn quy trình" {
			t.Errorf("quy trình không khớp %s: %q", pid, got)
		}
	}
	rice := e.riceInput(heads(m1, 3))
	rice.LivestockBreedId = &c.sind.Id
	errs = e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, rice))
	if errs["livestockBreedId"] == "" || errs["members[0].headCount"] == "" || errs["members[0].areaHa"] != "Nhập diện tích lớn hơn 0" {
		t.Errorf("kế hoạch cây trồng nhập số con: %v", errs)
	}
	strange := api.PlanKind("fish")
	odd := e.cowInput(c, heads(m1, 1))
	odd.Kind = &strange
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mA, htxA, odd))["kind"]; got != "Chọn cây trồng hoặc vật nuôi" {
		t.Errorf("loại kế hoạch lạ: %q", got)
	}

	// Sửa: đổi số con; chép kế hoạch sang kế hoạch mới.
	upd := e.cowInput(c, heads(m1, 40))
	var after api.PlanDetail
	e.ok(write(http.MethodPut, "/v1/plans/"+p.Id.String(), e.mA, htxA, upd), http.StatusOK, &after)
	if *after.Plan.HeadCount != 40 || len(after.Members) != 1 || *after.Members[0].HeadCount != 40 {
		t.Errorf("sửa số con: %+v %+v", after.Plan, after.Members)
	}
	cp := e.cowInput(c, heads(m2, 12))
	cp.CopiedFromId = &p.Id
	copied := e.createPlan(cp)
	if *copied.Plan.HeadCount != 12 || copied.Plan.Kind != api.PlanKindLivestock {
		t.Errorf("chép kế hoạch vật nuôi: %+v", copied.Plan)
	}

	// Danh mục: không xóa được giống, vật nuôi đã có kế hoạch.
	e.fail(req{method: http.MethodDelete, path: "/v1/admin/catalog/livestock-breeds/" + c.sind.Id.String(), token: e.admin},
		http.StatusConflict, shared.CodeConflict)
	e.fail(req{method: http.MethodDelete, path: "/v1/admin/catalog/livestock/" + c.cow.Id.String(), token: e.admin},
		http.StatusConflict, shared.CodeConflict)
	var breeds api.LivestockBreedList
	e.ok(req{method: http.MethodGet, path: "/v1/admin/catalog/livestock-breeds?livestockId=" + c.cow.Id.String(), token: e.admin}, http.StatusOK, &breeds)
	for _, b := range breeds.Items {
		if b.Id == c.sind.Id && !b.InUse {
			t.Errorf("giống có kế hoạch chưa báo đang dùng: %+v", b)
		}
	}
	// Kế hoạch đã có nhật ký chỉ sửa thời gian: đổi số con bị chặn.
	steps := e.steps(p.Id)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-20"),
		Items: []api.DiaryWorkInput{work(steps[0].Id, "")}}), http.StatusOK, nil)
	if got := e.invalid(write(http.MethodPut, "/v1/plans/"+p.Id.String(), e.mA, htxA, e.cowInput(c, heads(m1, 41))))["members"]; got != "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian" {
		t.Errorf("sửa số con khi đã có nhật ký: %q", got)
	}
	keep := e.cowInput(c, heads(m1, 40))
	keep.EndsOn = d("2027-03-20")
	e.ok(write(http.MethodPut, "/v1/plans/"+p.Id.String(), e.mA, htxA, keep), http.StatusOK, nil)
}

// Nhật ký và xuất chuồng: máy theo lĩnh vực, số con bắt buộc, không vượt số con kế hoạch, tự kết thúc khi xuất đủ.
func TestLivestockDiaryHarvest(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	plan := e.createPlan(e.cowInput(c, heads(m1, 30), heads(m2, 10)))
	pid := plan.Plan.Id
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m3, AreaHa: ptr("60")}))
	steps := e.steps(pid)

	// Nhật ký: kế hoạch vật nuôi chỉ nhận máy Chăn nuôi, không có diện tích.
	w := work(steps[1].Id, "")
	w.Machines = machine(e.harvester.Id)
	if got := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-25"),
		Items: []api.DiaryWorkInput{w}}))["items[0].machines[0].machineTypeId"]; got != "Chọn loại máy lĩnh vực Chăn nuôi" {
		t.Errorf("máy Trồng trọt ở kế hoạch vật nuôi: %q", got)
	}
	w.Machines = machine(c.feeder.Id)
	var res api.ConfirmResult
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-25"),
		Items: []api.DiaryWorkInput{w}}), http.StatusOK, &res)
	if n := e.count(`SELECT count(*) FROM diary_step WHERE id = $1 AND status = 'confirmed' AND area_ha IS NULL`, steps[1].Id); n != 1 {
		t.Errorf("bước nhật ký vật nuôi: %d", n)
	}
	// Kế hoạch cây trồng không nhận máy Chăn nuôi.
	rw := work(e.steps(rice.Plan.Id)[0].Id, "60")
	rw.Machines = machine(c.feeder.Id)
	if got := e.invalid(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-25"),
		Items: []api.DiaryWorkInput{rw}}))["items[0].machines[0].machineTypeId"]; got != "Chọn loại máy áp dụng cho nhóm cây của kế hoạch" {
		t.Errorf("máy Chăn nuôi ở kế hoạch lúa: %q", got)
	}

	// Xuất chuồng (bước Thu hoạch ngày 30/11 đã tới).
	var list api.PlanSummaryList
	e.ok(get("/v1/harvests/plans", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != pid {
		t.Errorf("kế hoạch tới xuất chuồng: %+v", list.Items)
	}
	out := func(n *int, qty string) api.HarvestInput {
		return api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid, HarvestedOn: d("2026-12-01"), Quantity: qty,
			HeadCount: n, Machines: []api.MachineUseInput{}}
	}
	bad := out(nil, "9")
	bad.AreaHa, bad.MoisturePct, bad.Machines = ptr("1"), ptr("20"), machine(e.harvester.Id)
	errs := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, bad))
	if errs["headCount"] != "Nhập số con xuất chuồng lớn hơn 0" || errs["areaHa"] != "Xuất chuồng không ghi diện tích" ||
		errs["moisturePct"] != "Độ ẩm chỉ ghi với lúa" || errs["machines[0].machineTypeId"] != "Chọn loại máy lĩnh vực Chăn nuôi" {
		t.Errorf("kiểm xuất chuồng: %v", errs)
	}
	first := out(ptr(25), "9.5")
	first.Machines = machine(c.feeder.Id)
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, first), http.StatusCreated, &ov)
	if ov.HeadCount == nil || *ov.HeadCount != 40 || ov.HeadOut == nil || *ov.HeadOut != 25 || ov.Finished ||
		ov.TotalQuantity != "9.5" || len(ov.Items) != 1 || *ov.Items[0].HeadCount != 25 || ov.Items[0].AreaHa != nil {
		t.Fatalf("đợt xuất chuồng đầu: %+v", ov)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, out(ptr(16), "5")))["headCount"]; got != "Tổng số con xuất chuồng vượt số con của kế hoạch (còn 15 con)" {
		t.Errorf("vượt số con: %q", got)
	}
	last := out(ptr(15), "5")
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, last), http.StatusCreated, &ov)
	if !ov.Finished || *ov.HeadOut != 40 {
		t.Errorf("xuất đủ số con chưa tự kết thúc: %+v", ov)
	}
	// Sửa đợt cuối còn 10 con: mở lại; sửa vượt số con bị chặn.
	edit := out(ptr(10), "4")
	e.ok(write(http.MethodPut, "/v1/harvests/"+last.Id.String(), e.sA, htxA, edited(edit)), http.StatusOK, &ov)
	if ov.Finished || *ov.HeadOut != 35 {
		t.Errorf("sửa thiếu số con chưa mở lại: %+v", ov)
	}
	if got := e.invalid(write(http.MethodPut, "/v1/harvests/"+last.Id.String(), e.sA, htxA, edited(out(ptr(20), "4"))))["headCount"]; got != "Tổng số con xuất chuồng vượt số con của kế hoạch (còn 15 con)" {
		t.Errorf("sửa vượt số con: %q", got)
	}

	// Đợt thu lúa không ghi số con.
	if _, err := e.pool.Exec(context.Background(), `UPDATE diary_step SET due_on = '2026-12-01' WHERE plan_id = $1 AND is_harvest`, rice.Plan.Id); err != nil {
		t.Fatal(err)
	}
	ricePID := rice.Plan.Id
	rh := api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &ricePID, HarvestedOn: d("2026-12-01"), Quantity: "100",
		AreaHa: ptr("20"), HeadCount: ptr(3), Machines: []api.MachineUseInput{}}
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, rh))["headCount"]; got != "Chỉ ghi số con khi xuất chuồng" {
		t.Errorf("số con ở đợt thu lúa: %q", got)
	}
}

// HTX khác không đọc, ghi được kế hoạch vật nuôi, nhật ký, xuất chuồng của HTX A.
func TestLivestockIsolation(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	plan := e.createPlan(e.cowInput(c, heads(m1, 10)))
	pid := plan.Plan.Id
	planPath := "/v1/plans/" + pid.String()
	step := e.steps(pid)[0]
	for _, p := range []string{planPath, "/v1/diary/plans/" + pid.String() + "/steps", "/v1/harvests/plans/" + pid.String()} {
		e.fail(get(p, e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	}
	e.fail(write(http.MethodPut, planPath, e.mB, htxB, e.cowInput(c, heads(mB, 5))), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.mB, htxB, api.ConfirmSteps{DoneOn: d("2026-12-01"),
		Items: []api.DiaryWorkInput{work(step.Id, "")}}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/harvests", e.mB, htxB, api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid,
		HarvestedOn: d("2026-12-01"), Quantity: "1", HeadCount: ptr(1), Machines: []api.MachineUseInput{}}), http.StatusNotFound, shared.CodeNotFound)
	// Thành viên của HTX A không dùng được ở kế hoạch vật nuôi của HTX B.
	if got := e.invalid(write(http.MethodPost, "/v1/plans", e.mB, htxB, e.cowInput(c, heads(m1, 5))))["members[0].staffId"]; got != "Chọn thành viên HTX đang tham gia" {
		t.Errorf("thành viên HTX khác: %q", got)
	}
	var opts api.PlanMemberOptionList
	e.ok(get("/v1/plans/member-options", e.mB, htxB), http.StatusOK, &opts)
	if len(opts.Items) != 1 || opts.Items[0].Id != mB {
		t.Errorf("thành viên để chọn của HTX B: %+v", opts.Items)
	}
	// Cán bộ chỉ xem kế hoạch không lập được kế hoạch vật nuôi.
	e.fail(write(http.MethodPost, "/v1/plans", e.sA, htxA, e.cowInput(c, heads(m1, 5))), http.StatusForbidden, shared.CodeForbidden)
}

// Liên kết HTX: diện tích lúa, giống chính, bước đang chờ chỉ tính kế hoạch cây trồng; sản lượng có cả vật nuôi.
func TestLivestockLinkFacts(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	ctx := context.Background()
	today := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	e.createPlan(e.cowInput(c, heads(m1, 30)))
	only, err := e.svc.LinkFacts(ctx, htxA, e.winter.Id, today)
	if err != nil {
		t.Fatal(err)
	}
	if only.RiceAreaHa != "0" || only.MainVariety != nil || only.CurrentStep != nil || only.SownPct != nil ||
		len(only.Yields) != 1 || only.Yields[0].Crop != "Bò" || only.Yields[0].Expected != "15" {
		t.Fatalf("chỉ có kế hoạch vật nuôi: %+v", only)
	}
	e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("20")}))
	f, err := e.svc.LinkFacts(ctx, htxA, e.winter.Id, today)
	if err != nil {
		t.Fatal(err)
	}
	if f.RiceAreaHa != "20" || f.MainVariety == nil || *f.MainVariety != "OM18" || f.SownPct == nil || *f.SownPct != 100 ||
		f.CurrentStep == nil || len(f.Yields) != 2 {
		t.Fatalf("lúa và bò: %+v", f)
	}
}

// Nhật ký: kế hoạch vật nuôi chỉ ghi vật tư nhóm Thức ăn, Vắc-xin/Thuốc, Nhiên liệu; kế hoạch cây trồng không ghi
// Thức ăn, Vắc-xin/Thuốc (Diệu chốt 10/12).
func TestDiaryMaterialGroupByPlanKind(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	var feed, vaccine api.Material
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/materials", token: e.admin,
		body: api.MaterialInput{Name: "Cám bò", Group: api.MaterialGroupFeed, Unit: "kg"}}, 0, &feed)
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/materials", token: e.admin,
		body: api.MaterialInput{Name: "Vắc-xin LMLM", Group: api.MaterialGroupVetMedicine, Unit: "liều"}}, 0, &vaccine)
	cow := e.createPlan(e.cowInput(c, heads(m1, 30)))
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m3, AreaHa: ptr("60")}))
	confirm := func(w api.DiaryWorkInput) req {
		return write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-25"), Items: []api.DiaryWorkInput{w}})
	}
	use := func(ids ...uuid.UUID) []api.MaterialUse {
		out := make([]api.MaterialUse, 0, len(ids))
		for _, id := range ids {
			out = append(out, api.MaterialUse{MaterialId: id, Qty: "2"})
		}
		return out
	}

	cw := work(e.steps(cow.Plan.Id)[1].Id, "")
	cw.Materials = use(feed.Id, e.urea.Id)
	if got := e.invalid(confirm(cw)); got["items[0].materials[1].materialId"] != "Vật nuôi chỉ dùng vật tư nhóm Thức ăn, Vắc-xin/Thuốc, Nhiên liệu" ||
		got["items[0].materials[0].materialId"] != "" {
		t.Errorf("Phân bón ở kế hoạch vật nuôi: %v", got)
	}
	cw.Materials = use(feed.Id, vaccine.Id)
	e.ok(confirm(cw), http.StatusOK, nil)
	if n := e.count(`SELECT count(*) FROM diary_material WHERE step_id = $1`, cw.StepId); n != 2 {
		t.Errorf("vật tư nhật ký vật nuôi: %d", n)
	}

	rw := work(e.steps(rice.Plan.Id)[0].Id, "60")
	rw.Materials = use(e.urea.Id, feed.Id)
	if got := e.invalid(confirm(rw)); got["items[0].materials[1].materialId"] != "Vật tư nhóm Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi" ||
		got["items[0].materials[0].materialId"] != "" {
		t.Errorf("Thức ăn ở kế hoạch lúa: %v", got)
	}
	rw.Materials = use(vaccine.Id)
	if got := e.invalid(confirm(rw))["items[0].materials[0].materialId"]; got != "Vật tư nhóm Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi" {
		t.Errorf("Vắc-xin/Thuốc ở kế hoạch lúa: %q", got)
	}
	rw.Materials = use(e.urea.Id)
	e.ok(confirm(rw), http.StatusOK, nil)
}
