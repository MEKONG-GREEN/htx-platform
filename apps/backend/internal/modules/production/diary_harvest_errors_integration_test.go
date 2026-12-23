//go:build integration

// Test e2e FN-15, FN-16 luồng ngoại lệ: kiểm việc đã làm (diện tích, vật tư, máy), bước chưa xác nhận hoặc bước Thu
// hoạch không sửa ở nhật ký, kế hoạch đã bỏ, phiếu điều chỉnh sau chốt; đợt thu sai dữ liệu, sửa, xóa đợt xuất chuồng.
package production_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

func (e *env) confirm(on string, items ...api.DiaryWorkInput) req {
	return write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d(on), Items: items})
}

// Xác nhận bước: từng dữ liệu sai báo đúng câu ở đúng trường, không bước nào được lưu.
func TestConfirmValidation(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	other := e.createPlan(e.mangoInput())
	steps, mangoSteps := e.steps(plan.Plan.Id), e.steps(other.Plan.Id)
	withMat := func(ms ...api.MaterialUse) api.DiaryWorkInput {
		w := work(steps[0].Id, "60")
		w.Materials = ms
		return w
	}
	withMachine := func(m api.MachineUseInput) api.DiaryWorkInput {
		w := work(steps[0].Id, "60")
		w.Machines = []api.MachineUseInput{m}
		return w
	}
	good := api.MachineUseInput{MachineTypeId: e.harvester.Id, MachineCount: 1, Source: api.MachineSourceOwn, Workload: "1"}
	bad := func(edit func(m *api.MachineUseInput)) api.MachineUseInput {
		m := good
		edit(&m)
		return m
	}

	cases := []struct {
		name        string
		items       []api.DiaryWorkInput
		field, want string
	}{
		{"không chọn bước", []api.DiaryWorkInput{}, "items", "Chọn ít nhất một bước"},
		{"hai kế hoạch", []api.DiaryWorkInput{work(steps[0].Id, "60"), work(mangoSteps[0].Id, "10")}, "items[1].stepId", "Các bước phải cùng một kế hoạch"},
		{"chọn trùng", []api.DiaryWorkInput{work(steps[0].Id, "60"), work(steps[0].Id, "60")}, "items[1].stepId", "Bước bị chọn trùng"},
		{"diện tích chữ", []api.DiaryWorkInput{work(steps[0].Id, "abc")}, "items[0].areaHa", "Nhập diện tích đã làm lớn hơn 0"},
		{"vật tư không có", []api.DiaryWorkInput{withMat(api.MaterialUse{MaterialId: uuid.Must(uuid.NewV7()), Qty: "1"})},
			"items[0].materials[0].materialId", "Chọn vật tư trong danh mục"},
		{"vật tư trùng", []api.DiaryWorkInput{withMat(api.MaterialUse{MaterialId: e.urea.Id, Qty: "1"}, api.MaterialUse{MaterialId: e.urea.Id, Qty: "2"})},
			"items[0].materials[1].materialId", "Vật tư bị trùng"},
		{"số lượng vật tư 0", []api.DiaryWorkInput{withMat(api.MaterialUse{MaterialId: e.urea.Id, Qty: "0"})},
			"items[0].materials[0].qty", "Nhập số lượng lớn hơn 0"},
		{"loại máy không có", []api.DiaryWorkInput{withMachine(bad(func(m *api.MachineUseInput) { m.MachineTypeId = uuid.Must(uuid.NewV7()) }))},
			"items[0].machines[0].machineTypeId", "Chọn loại máy áp dụng cho nhóm cây của kế hoạch"},
		{"số máy 0", []api.DiaryWorkInput{withMachine(bad(func(m *api.MachineUseInput) { m.MachineCount = 0 }))},
			"items[0].machines[0].machineCount", "Nhập số máy lớn hơn 0"},
		{"nguồn máy lạ", []api.DiaryWorkInput{withMachine(bad(func(m *api.MachineUseInput) { m.Source = "borrowed" }))},
			"items[0].machines[0].source", "Chọn nguồn máy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.invalid(e.confirm("2026-12-01", tc.items...))[tc.field]; got != tc.want {
				t.Errorf("%s = %q, muốn %q", tc.field, got, tc.want)
			}
		})
	}
	if n := e.count(`SELECT count(*) FROM diary_step WHERE htx_id = $1 AND status = 'confirmed'`, htxA); n != 0 {
		t.Errorf("dữ liệu sai vẫn lưu bước: %d", n)
	}
	e.fail(e.confirm("2026-12-01", work(uuid.Must(uuid.NewV7()), "1")), http.StatusNotFound, shared.CodeNotFound)
}

// Sửa nội dung, bỏ xác nhận chỉ với bước đã xác nhận, không phải bước Thu hoạch; kế hoạch đã bỏ thì không còn bước.
func TestDiaryEditErrors(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	steps := e.steps(plan.Plan.Id)
	upd := api.UpdateDiaryStep{BaseUpdatedAt: noConflict, DoneOn: d("2026-12-01"), AreaHa: "60", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
	for _, c := range []struct {
		name string
		step uuid.UUID
		want string
	}{
		{"bước chưa xác nhận", steps[0].Id, "Bước chưa xác nhận"},
		{"bước Thu hoạch", steps[17].Id, "Bước Thu hoạch sửa ở màn Sản lượng thu hoạch"},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := "/v1/diary/steps/" + c.step.String()
			if got := e.invalid(write(http.MethodPut, path, e.sA, htxA, upd))["id"]; got != c.want {
				t.Errorf("sửa nội dung: %q, muốn %q", got, c.want)
			}
			if got := e.invalid(write(http.MethodPost, path+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}))["id"]; got != c.want {
				t.Errorf("bỏ xác nhận: %q, muốn %q", got, c.want)
			}
		})
	}
	missing := "/v1/diary/steps/" + uuid.Must(uuid.NewV7()).String()
	e.fail(get(missing, e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPut, missing, e.sA, htxA, upd), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, missing+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, missing+"/photos", e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusNotFound, shared.CodeNotFound)

	// Sửa nội dung: ngày làm sau hôm nay, diện tích vượt kế hoạch.
	e.ok(e.confirm("2026-12-01", work(steps[0].Id, "60")), http.StatusOK, nil)
	path := "/v1/diary/steps/" + steps[0].Id.String()
	wrong := upd
	wrong.DoneOn, wrong.AreaHa = d("2026-12-09"), "70"
	errs := e.invalid(write(http.MethodPut, path, e.sA, htxA, wrong))
	if errs["doneOn"] != "Ngày làm không được sau hôm nay" || errs["areaHa"] != "Diện tích đã làm không vượt diện tích kế hoạch (60 ha)" {
		t.Errorf("sửa nội dung sai: %v", errs)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/diary/steps/"+steps[2].Id.String()+"/photos", e.sA, htxA, api.PhotoInput{}))["id"]; got != "Thiếu id ảnh" {
		t.Errorf("ảnh thiếu id: %q", got)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/diary/steps/"+steps[2].Id.String()+"/photos", e.sA, htxA,
		api.PhotoInput{Id: uuid.Must(uuid.NewV7()), Lat: ptr("91"), Lng: ptr("105")}))["lat"]; got != "Vị trí ảnh không hợp lệ" {
		t.Errorf("vĩ độ ngoài khoảng: %q", got)
	}

	// Kế hoạch chưa có nhật ký bị bỏ: bước, nhật ký, sản lượng của nó không còn.
	gone := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m2, AreaHa: ptr("10")}))
	goneStep := e.steps(gone.Plan.Id)[0]
	e.ok(write(http.MethodPost, "/v1/plans/"+gone.Plan.Id.String()+"/remove", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(get("/v1/diary/plans/"+gone.Plan.Id.String()+"/steps", e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/diary/steps/"+goneStep.Id.String(), e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(e.confirm("2026-12-01", work(goneStep.Id, "10")), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/harvests/plans/"+gone.Plan.Id.String(), e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	if n := e.count(`SELECT count(*) FROM diary_step WHERE plan_id = $1`, gone.Plan.Id); n != 0 {
		t.Errorf("bước của kế hoạch đã bỏ còn lại: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'plan.remove' AND entity_id = $1`, gone.Plan.Id.String()); n != 1 {
		t.Errorf("audit bỏ kế hoạch: %d", n)
	}
}

// Kế hoạch đã chốt: Quản lý HTX bỏ xác nhận bằng phiếu điều chỉnh có lý do; vật nuôi sửa nhật ký với máy Chăn nuôi.
func TestUnconfirmAfterClose(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	plan := e.createPlan(e.cowInput(c, heads(m1, 10)))
	steps := e.steps(plan.Plan.Id)
	e.ok(e.confirm("2026-11-25", work(steps[0].Id, ""), work(steps[1].Id, "")), http.StatusOK, nil)

	// Sửa nội dung bước vật nuôi: chỉ máy Chăn nuôi; diện tích gửi lên bị bỏ qua.
	path := "/v1/diary/steps/" + steps[1].Id.String()
	upd := api.UpdateDiaryStep{BaseUpdatedAt: noConflict, DoneOn: d("2026-11-26"), AreaHa: "5", Materials: []api.MaterialUse{}, Machines: machine(e.harvester.Id)}
	if got := e.invalid(write(http.MethodPut, path, e.sA, htxA, upd))["machines[0].machineTypeId"]; got != "Chọn loại máy lĩnh vực Chăn nuôi" {
		t.Errorf("máy Trồng trọt khi sửa nhật ký vật nuôi: %q", got)
	}
	upd.Machines = machine(c.feeder.Id)
	var st api.DiaryStep
	e.ok(write(http.MethodPut, path, e.sA, htxA, upd), http.StatusOK, &st)
	if st.AreaHa != nil || len(st.Machines) != 1 || st.Machines[0].MachineTypeName != "Máy trộn thức ăn" || st.DoneOn.String() != "2026-11-26" {
		t.Errorf("sửa nhật ký vật nuôi: %+v", st)
	}

	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, "/v1/plans/"+plan.Plan.Id.String()+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	unconfirm := "/v1/diary/steps/" + steps[0].Id.String() + "/unconfirm"
	if got := e.invalid(write(http.MethodPost, unconfirm, e.mA, htxA, api.ReasonInput{BaseUpdatedAt: base(), Reason: ptr("  ")}))["reason"]; got != "Nhập lý do điều chỉnh" {
		t.Errorf("bỏ xác nhận sau chốt thiếu lý do: %q", got)
	}
	var back api.DiaryStep
	e.ok(write(http.MethodPost, unconfirm, e.mA, htxA, api.ReasonInput{BaseUpdatedAt: base(), Reason: ptr("Ghi nhầm bước")}), http.StatusOK, &back)
	if back.Status != api.DiaryStepStatusPending || back.DoneOn != nil || !back.AdjustedAfterClose {
		t.Errorf("bỏ xác nhận sau chốt: %+v", back)
	}
	if n := e.count(`SELECT count(*) FROM plan_adjustment WHERE plan_id = $1 AND entity = 'diary_step' AND entity_id = $2
	  AND reason = 'Ghi nhầm bước' AND after IS NULL AND before->>'status' = 'confirmed'`, plan.Plan.Id, steps[0].Id); n != 1 {
		t.Errorf("phiếu điều chỉnh bỏ xác nhận: %d", n)
	}
	var after api.PlanDetail
	e.ok(get("/v1/plans/"+plan.Plan.Id.String(), e.mA, htxA), http.StatusOK, &after)
	if after.Plan.Status != api.PlanStatusClosed || !after.Plan.AdjustedAfterClose {
		t.Errorf("kế hoạch sau phiếu điều chỉnh: %+v", after.Plan)
	}
}

// Đợt thu: dữ liệu sai, kế hoạch hoặc đợt không có, kết thúc thu hoạch lặp lại hoặc sau chốt; xóa đợt sau chốt bằng
// phiếu điều chỉnh.
func TestHarvestErrors(t *testing.T) {
	e := setup(t)
	mango := e.createPlan(e.mangoInput())
	pid := mango.Plan.Id
	batch := func(on, qty string) api.HarvestInput {
		return api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid, HarvestedOn: d(on), Quantity: qty, Machines: []api.MachineUseInput{}}
	}
	errs := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, api.HarvestInput{HarvestedOn: d("2026-12-01"), Quantity: "1"}))
	if errs["id"] != "Thiếu id đợt thu" || errs["planId"] != "Chọn kế hoạch" {
		t.Errorf("thiếu id, kế hoạch: %v", errs)
	}
	missingPlan := batch("2026-12-01", "1")
	missingPlan.PlanId = ptr(uuid.Must(uuid.NewV7()))
	e.fail(write(http.MethodPost, "/v1/harvests", e.sA, htxA, missingPlan), http.StatusNotFound, shared.CodeNotFound)

	cases := []struct {
		name        string
		edit        func(in *api.HarvestInput)
		field, want string
	}{
		{"ngày sau hôm nay", func(in *api.HarvestInput) { in.HarvestedOn = d("2026-12-09") }, "harvestedOn", "Ngày thu hoạch không được sau hôm nay"},
		{"diện tích chữ", func(in *api.HarvestInput) { in.AreaHa = ptr("abc") }, "areaHa", "Nhập diện tích lớn hơn 0"},
		{"sản lượng âm", func(in *api.HarvestInput) { in.Quantity = "-5" }, "quantity", "Sản lượng phải là số lớn hơn 0"},
		{"máy Trồng trọt khác nhóm cây", func(in *api.HarvestInput) { in.Machines = machine(e.harvester.Id) },
			"machines[0].machineTypeId", "Chọn loại máy áp dụng cho nhóm cây của kế hoạch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := batch("2026-12-01", "100")
			tc.edit(&in)
			if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, in))[tc.field]; got != tc.want {
				t.Errorf("%s = %q, muốn %q", tc.field, got, tc.want)
			}
		})
	}

	// Xoài thu nhiều đợt: diện tích không bắt buộc, có thì ghi lại.
	b1 := batch("2026-12-01", "100")
	b1.AreaHa = ptr("4")
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, b1), http.StatusCreated, &ov)
	if ov.HarvestedHa != "4" || ov.TotalQuantity != "100" || ov.HeadCount != nil {
		t.Errorf("đợt thu xoài: %+v", ov)
	}
	missing := "/v1/harvests/" + uuid.Must(uuid.NewV7()).String()
	e.fail(write(http.MethodPut, missing, e.sA, htxA, edited(b1)), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, missing+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusNotFound, shared.CodeNotFound)
	b1bad := b1
	b1bad.Quantity = "0"
	if got := e.invalid(write(http.MethodPut, "/v1/harvests/"+b1.Id.String(), e.sA, htxA, edited(b1bad)))["quantity"]; got != "Sản lượng phải là số lớn hơn 0" {
		t.Errorf("sửa đợt sản lượng 0: %q", got)
	}

	// Kết thúc thu hoạch: lặp lại không lỗi, không ghi thêm lịch sử.
	finish := "/v1/harvests/plans/" + pid.String() + "/finish"
	e.ok(write(http.MethodPost, finish, e.sA, htxA, api.ReasonInput{}), http.StatusOK, &ov)
	e.ok(write(http.MethodPost, finish, e.sA, htxA, api.ReasonInput{}), http.StatusOK, &ov)
	if !ov.Finished || e.count(`SELECT count(*) FROM audit_log WHERE action = 'harvest.finish' AND entity_id = $1`, pid.String()) != 1 {
		t.Errorf("kết thúc thu hoạch lặp lại: %+v", ov)
	}
	e.fail(write(http.MethodPost, "/v1/harvests/plans/"+uuid.Must(uuid.NewV7()).String()+"/finish", e.sA, htxA, api.ReasonInput{}), http.StatusNotFound, shared.CodeNotFound)

	// Sau chốt: kết thúc thu hoạch, ghi đợt mới bị chặn; Quản lý xóa đợt bằng phiếu điều chỉnh.
	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, "/v1/plans/"+pid.String()+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)
	e.fail(write(http.MethodPost, finish, e.mA, htxA, api.ReasonInput{}), http.StatusConflict, shared.CodePlanClosed)
	e.fail(write(http.MethodPost, "/v1/harvests", e.mA, htxA, batch("2026-12-02", "5")), http.StatusConflict, shared.CodePlanClosed)
	if got := e.invalid(write(http.MethodPost, "/v1/harvests/"+b1.Id.String()+"/delete", e.mA, htxA, api.ReasonInput{BaseUpdatedAt: base()}))["reason"]; got != "Nhập lý do điều chỉnh" {
		t.Errorf("xóa đợt sau chốt thiếu lý do: %q", got)
	}
	e.ok(write(http.MethodPost, "/v1/harvests/"+b1.Id.String()+"/delete", e.mA, htxA, api.ReasonInput{BaseUpdatedAt: base(), Reason: ptr("Ghi trùng phiếu cân")}), http.StatusOK, &ov)
	if len(ov.Items) != 0 || ov.TotalQuantity != "0" || !ov.Plan.AdjustedAfterClose || !ov.Finished {
		t.Errorf("xóa đợt sau chốt: %+v", ov)
	}
	if n := e.count(`SELECT count(*) FROM plan_adjustment WHERE plan_id = $1 AND entity = 'harvest_batch' AND entity_id = $2 AND after IS NULL
	  AND reason = 'Ghi trùng phiếu cân'`, pid, *b1.Id); n != 1 {
		t.Errorf("phiếu điều chỉnh xóa đợt: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM harvest_batch WHERE id = $1 AND deleted_at IS NOT NULL AND adjusted_after_close`, *b1.Id); n != 1 {
		t.Errorf("đợt xóa sau chốt phải xóa mềm, gắn cờ điều chỉnh: %d", n)
	}
}

// Xuất chuồng: xóa, sửa đợt mở lại hoặc đóng lại bước Xuất chuồng theo số con; kế hoạch giảm số con dưới số đã xuất
// thì đợt mới báo còn 0 con.
func TestLivestockHarvestEdit(t *testing.T) {
	e := setup(t)
	c := e.livestockCatalog()
	plan := e.createPlan(e.cowInput(c, heads(m1, 30)))
	pid := plan.Plan.Id
	out := func(n int, qty string) api.HarvestInput {
		return api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &pid, HarvestedOn: d("2026-12-01"), Quantity: qty, HeadCount: &n,
			Machines: []api.MachineUseInput{}}
	}
	harvestStep := func() api.DiaryStep {
		t.Helper()
		s := e.steps(pid)
		return s[len(s)-1]
	}
	a, b := out(20, "6"), out(10, "3")
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, a), http.StatusCreated, nil)
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, b), http.StatusCreated, &ov)
	if !ov.Finished || *ov.HeadOut != 30 || harvestStep().Status != api.DiaryStepStatusConfirmed {
		t.Fatalf("xuất đủ 30 con: %+v", ov)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, out(1, "1")))["planId"]; got != "Kế hoạch đã kết thúc thu hoạch" {
		t.Errorf("xuất thêm sau khi đủ: %q", got)
	}

	// Xóa đợt 10 con: mở lại; sửa đợt 20 con thành 30 con: đủ lại, kèm máy Chăn nuôi.
	e.ok(write(http.MethodPost, "/v1/harvests/"+b.Id.String()+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusOK, &ov)
	if ov.Finished || *ov.HeadOut != 20 || len(ov.Items) != 1 || harvestStep().Status != api.DiaryStepStatusPending {
		t.Errorf("xóa đợt mở lại xuất chuồng: %+v", ov)
	}
	edit := out(30, "9.25")
	edit.Machines = machine(c.feeder.Id)
	e.ok(write(http.MethodPut, "/v1/harvests/"+a.Id.String(), e.sA, htxA, edited(edit)), http.StatusOK, &ov)
	if !ov.Finished || *ov.HeadOut != 30 || ov.TotalQuantity != "9.25" || len(ov.Items[0].Machines) != 1 || ov.Items[0].Machines[0].WorkUnit != api.WorkUnitMachineHour {
		t.Errorf("sửa đợt đủ số con: %+v", ov)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE entity = 'harvest_batch' AND action IN ('harvest.update', 'harvest.delete')`); n != 2 {
		t.Errorf("lịch sử sửa, xóa đợt: %d", n)
	}

	// Số con của kế hoạch nhỏ hơn số đã xuất (dữ liệu cũ): còn 0 con, không báo số âm.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE plan SET head_count = 25, harvest_finished_at = NULL WHERE id = $1`, pid); err != nil {
		t.Fatal(err)
	}
	if got := e.invalid(write(http.MethodPost, "/v1/harvests", e.sA, htxA, out(1, "1")))["headCount"]; got != "Tổng số con xuất chuồng vượt số con của kế hoạch (còn 0 con)" {
		t.Errorf("số con còn lại âm: %q", got)
	}
}
