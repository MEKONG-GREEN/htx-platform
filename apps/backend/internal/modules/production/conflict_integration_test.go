//go:build integration

package production_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// editedByOther gửi q, muốn 409 EDITED_BY_OTHER, trả details.
func (e *env) editedByOther(q req) api.EditedByOther {
	e.t.Helper()
	r := e.send(q)
	var b struct {
		Code    shared.ErrorCode  `json:"code"`
		Details api.EditedByOther `json:"details"`
	}
	if err := json.Unmarshal(r.body, &b); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
	if r.code != http.StatusConflict || b.Code != shared.CodeEditedByOther {
		e.t.Fatalf("%s %s: %d %s, muốn 409 EDITED_BY_OTHER: %s", q.method, q.path, r.code, b.Code, r.body)
	}
	return b.Details
}

// BRD yêu cầu phi chức năng "Làm việc khi mất mạng": bản ghi đã bị người khác sửa trên máy chủ sau lần app tải về thì
// giữ bản máy chủ và báo người dùng xem lại; chính người đó sửa liên tiếp (hàng đợi offline) không tính là xung đột.
func TestDiaryStepEditedByOther(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	e.ok(e.confirm("2026-12-01", work(e.steps(plan.Plan.Id)[0].Id, "60")), http.StatusOK, nil)
	loaded := e.steps(plan.Plan.Id)[0] // bản cán bộ tải về trước khi mất mạng
	path := "/v1/diary/steps/" + loaded.Id.String()
	upd := func(area string, at time.Time) api.UpdateDiaryStep {
		return api.UpdateDiaryStep{BaseUpdatedAt: at, DoneOn: d("2026-12-01"), AreaHa: area, Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
	}

	// Thiếu mốc (app cũ): không cho sửa mù.
	if got := e.invalid(write(http.MethodPost, path+"/unconfirm", e.sA, htxA, api.ReasonInput{}))["baseUpdatedAt"]; got == "" {
		t.Errorf("bỏ xác nhận thiếu baseUpdatedAt không bị chặn")
	}

	// Quản lý HTX sửa trên máy chủ.
	*e.clock = now.Add(time.Hour)
	var server api.DiaryStep
	e.ok(write(http.MethodPut, path, e.mA, htxA, upd("55", loaded.UpdatedAt)), http.StatusOK, &server)
	if !server.UpdatedAt.After(loaded.UpdatedAt) {
		t.Fatalf("updatedAt không đổi sau khi sửa: %v → %v", loaded.UpdatedAt, server.UpdatedAt)
	}

	// Cán bộ gửi bản sửa và bỏ xác nhận làm lúc mất mạng: giữ bản máy chủ, báo ai sửa lúc nào.
	*e.clock = now.Add(2 * time.Hour)
	got := e.editedByOther(write(http.MethodPut, path, e.sA, htxA, upd("50", loaded.UpdatedAt)))
	if got.Entity != api.EditedByOtherEntityDiaryStep || got.EntityId != loaded.Id || got.Deleted ||
		got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(server.UpdatedAt) {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	e.editedByOther(write(http.MethodPost, path+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}))
	if st := e.steps(plan.Plan.Id)[0]; st.AreaHa == nil || *st.AreaHa != "55" || st.Status != api.DiaryStepStatusConfirmed {
		t.Errorf("bản máy chủ bị ghi đè: %+v", st)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'diary.update'`, loaded.Id.String()); n != 1 {
		t.Errorf("audit sửa bước: %d, muốn 1 (chỉ lần của Quản lý)", n)
	}

	// Tải lại rồi sửa: được. Cùng người sửa tiếp với mốc cũ (hàng đợi gửi lần lượt): được.
	e.ok(write(http.MethodPut, path, e.sA, htxA, upd("50", server.UpdatedAt)), http.StatusOK, nil)
	*e.clock = now.Add(3 * time.Hour)
	e.ok(write(http.MethodPost, path+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &server.UpdatedAt}), http.StatusOK, nil)

	// HTX khác không dò được bước qua lỗi xung đột.
	e.fail(write(http.MethodPut, path, e.mB, htxB, upd("1", loaded.UpdatedAt)), http.StatusNotFound, shared.CodeNotFound)
}

func TestHarvestEditedByOther(t *testing.T) {
	e := setup(t)
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	*e.clock = time.Date(2027, 2, 28, 3, 0, 0, 0, time.UTC)
	area := "20"
	in := api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &rice.Plan.Id, HarvestedOn: d("2027-02-27"), AreaHa: &area,
		Quantity: "5", Machines: []api.MachineUseInput{}}
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, in), http.StatusCreated, &ov)
	loaded := ov.Items[0]
	path := "/v1/harvests/" + loaded.Id.String()

	// Thiếu mốc khi sửa, xóa: chặn.
	if got := e.invalid(write(http.MethodPut, path, e.sA, htxA, in))["baseUpdatedAt"]; got == "" {
		t.Errorf("sửa đợt thu thiếu baseUpdatedAt không bị chặn")
	}

	// Ví dụ BRD: máy chủ sửa 5 → 5,5; máy cán bộ sửa offline 5 → 6 gửi sau: giữ 5,5.
	*e.clock = e.clock.Add(time.Hour)
	srv := in
	srv.Quantity, srv.BaseUpdatedAt = "5.5", &loaded.UpdatedAt
	e.ok(write(http.MethodPut, path, e.mA, htxA, srv), http.StatusOK, &ov)
	server := ov.Items[0]
	off := in
	off.Quantity, off.BaseUpdatedAt = "6", &loaded.UpdatedAt
	got := e.editedByOther(write(http.MethodPut, path, e.sA, htxA, off))
	if got.Entity != api.EditedByOtherEntityHarvestBatch || got.Deleted || !got.UpdatedAt.Equal(server.UpdatedAt) {
		t.Errorf("chi tiết xung đột đợt thu: %+v", got)
	}
	e.editedByOther(write(http.MethodPost, path+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}))
	// HTX khác không dò được đợt thu qua lỗi xung đột.
	e.fail(write(http.MethodPut, path, e.mB, htxB, off), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, path+"/delete", e.mB, htxB, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}), http.StatusNotFound, shared.CodeNotFound)
	e.ok(get("/v1/harvests/plans/"+rice.Plan.Id.String(), e.sA, htxA), http.StatusOK, &ov)
	if ov.TotalQuantity != "5.5" || len(ov.Items) != 1 {
		t.Errorf("bản máy chủ bị ghi đè: %+v", ov)
	}

	// Quản lý xóa đợt; bản sửa offline của cán bộ tới sau: báo đã bị xóa, không hồi sinh.
	*e.clock = e.clock.Add(time.Hour)
	e.ok(write(http.MethodPost, path+"/delete", e.mA, htxA, api.ReasonInput{BaseUpdatedAt: &server.UpdatedAt}), http.StatusOK, nil)
	off.BaseUpdatedAt = &server.UpdatedAt
	if got := e.editedByOther(write(http.MethodPut, path, e.sA, htxA, off)); !got.Deleted {
		t.Errorf("sửa đợt đã bị xóa: %+v", got)
	}
}

// Cán bộ sửa rồi xóa đợt thu lúc mất mạng, các thao tác xếp hàng gửi lần lượt với mốc cũ: chính họ sửa nên không tính
// là xung đột; xóa gửi lại lần nữa (mất kết quả lần đầu) vẫn thành công. Tạo mới không cần mốc sửa.
func TestHarvestSameActorQueued(t *testing.T) {
	e := setup(t)
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	*e.clock = time.Date(2027, 2, 28, 3, 0, 0, 0, time.UTC)
	area := "20"
	stale := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	in := api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &rice.Plan.Id, HarvestedOn: d("2027-02-27"), AreaHa: &area,
		Quantity: "5", Machines: []api.MachineUseInput{}, BaseUpdatedAt: &stale}
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, in), http.StatusCreated, &ov)
	loaded := ov.Items[0]
	path := "/v1/harvests/" + loaded.Id.String()

	*e.clock = e.clock.Add(time.Hour)
	first := in
	first.Quantity, first.BaseUpdatedAt = "6", &loaded.UpdatedAt
	e.ok(write(http.MethodPut, path, e.sA, htxA, first), http.StatusOK, nil)
	*e.clock = e.clock.Add(time.Hour)
	second := in
	second.Quantity, second.BaseUpdatedAt = "7", &loaded.UpdatedAt
	e.ok(write(http.MethodPut, path, e.sA, htxA, second), http.StatusOK, &ov)
	if ov.TotalQuantity != "7" {
		t.Errorf("sửa liên tiếp cùng người: tổng %s, muốn 7", ov.TotalQuantity)
	}

	*e.clock = e.clock.Add(time.Hour)
	del := api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}
	e.ok(write(http.MethodPost, path+"/delete", e.sA, htxA, del), http.StatusOK, nil)
	e.ok(write(http.MethodPost, path+"/delete", e.sA, htxA, del), http.StatusOK, &ov)
	if len(ov.Items) != 0 {
		t.Errorf("xóa gửi lại: còn %d đợt", len(ov.Items))
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE entity_id = $1 AND action = 'harvest.delete'`, loaded.Id.String()); n != 1 {
		t.Errorf("audit xóa đợt thu: %d, muốn 1", n)
	}
	// Đợt đã xóa mà người khác gửi xóa với mốc cũ: vẫn báo đã bị xóa.
	if got := e.editedByOther(write(http.MethodPost, path+"/delete", e.mA, htxA, del)); !got.Deleted {
		t.Errorf("người khác xóa đợt đã xóa: %+v", got)
	}
}

// Lỗi đã sửa: cán bộ sửa lúc mất mạng (mốc cũ), Quản lý HTX sửa trên máy chủ, rồi chính cán bộ sửa tiếp ở máy khác
// (lần sửa gần nhất là của cán bộ). Bản xếp hàng mốc cũ tới sau vẫn phải báo Quản lý đã sửa, không ghi đè.
func TestDiaryStepOtherEditBeforeOwnLaterEdit(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	e.ok(e.confirm("2026-12-01", work(e.steps(plan.Plan.Id)[0].Id, "60")), http.StatusOK, nil)
	loaded := e.steps(plan.Plan.Id)[0]
	path := "/v1/diary/steps/" + loaded.Id.String()
	upd := func(area string, at time.Time) api.UpdateDiaryStep {
		return api.UpdateDiaryStep{BaseUpdatedAt: at, DoneOn: d("2026-12-01"), AreaHa: area, Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}}
	}

	*e.clock = now.Add(time.Hour)
	var server api.DiaryStep
	e.ok(write(http.MethodPut, path, e.mA, htxA, upd("55", loaded.UpdatedAt)), http.StatusOK, &server)
	*e.clock = now.Add(2 * time.Hour)
	e.ok(write(http.MethodPut, path, e.sA, htxA, upd("57", server.UpdatedAt)), http.StatusOK, nil) // máy khác, đã tải lại

	*e.clock = now.Add(3 * time.Hour)
	got := e.editedByOther(write(http.MethodPut, path, e.sA, htxA, upd("50", loaded.UpdatedAt)))
	if got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(server.UpdatedAt) || got.Deleted {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	e.editedByOther(write(http.MethodPost, path+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}))
	if st := e.steps(plan.Plan.Id)[0]; st.AreaHa == nil || *st.AreaHa != "57" || st.Status != api.DiaryStepStatusConfirmed {
		t.Errorf("bản máy chủ bị ghi đè: %+v", st)
	}
}

func TestHarvestOtherEditBeforeOwnLaterEdit(t *testing.T) {
	e := setup(t)
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	*e.clock = time.Date(2027, 2, 28, 3, 0, 0, 0, time.UTC)
	area := "20"
	in := api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &rice.Plan.Id, HarvestedOn: d("2027-02-27"), AreaHa: &area,
		Quantity: "5", Machines: []api.MachineUseInput{}}
	var ov api.HarvestOverview
	e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, in), http.StatusCreated, &ov)
	loaded := ov.Items[0]
	path := "/v1/harvests/" + loaded.Id.String()
	with := func(qty string, at time.Time) api.HarvestInput {
		x := in
		x.Quantity, x.BaseUpdatedAt = qty, &at
		return x
	}

	*e.clock = e.clock.Add(time.Hour)
	e.ok(write(http.MethodPut, path, e.mA, htxA, with("5.5", loaded.UpdatedAt)), http.StatusOK, &ov)
	server := ov.Items[0]
	*e.clock = e.clock.Add(time.Hour)
	e.ok(write(http.MethodPut, path, e.sA, htxA, with("5.8", server.UpdatedAt)), http.StatusOK, &ov)
	mine := ov.Items[0]

	*e.clock = e.clock.Add(time.Hour)
	got := e.editedByOther(write(http.MethodPut, path, e.sA, htxA, with("6", loaded.UpdatedAt)))
	if got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(server.UpdatedAt) || got.Deleted {
		t.Errorf("chi tiết xung đột đợt thu: %+v", got)
	}
	e.editedByOther(write(http.MethodPost, path+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}))
	e.ok(get("/v1/harvests/plans/"+rice.Plan.Id.String(), e.sA, htxA), http.StatusOK, &ov)
	if ov.TotalQuantity != "5.8" || len(ov.Items) != 1 {
		t.Errorf("bản máy chủ bị ghi đè: %+v", ov)
	}

	// Cán bộ đã xóa đợt (bản mới nhất); lệnh xóa mốc cũ xếp hàng tới sau: kết quả đã có, coi là xong.
	*e.clock = e.clock.Add(time.Hour)
	e.ok(write(http.MethodPost, path+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &mine.UpdatedAt}), http.StatusOK, nil)
	e.ok(write(http.MethodPost, path+"/delete", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: &loaded.UpdatedAt}), http.StatusOK, &ov)
	if len(ov.Items) != 0 {
		t.Errorf("xóa gửi lại: còn %d đợt", len(ov.Items))
	}
}

// Bước đã được người khác xác nhận: giữ bản máy chủ, báo ai xác nhận, lúc nào; các bước gửi kèm cũng không được ghi.
func TestDiaryStepConfirmedByOther(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	steps := e.steps(plan.Plan.Id)
	first := write(http.MethodPost, "/v1/diary/confirmations", e.mA, htxA,
		api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}})
	e.ok(first, http.StatusOK, nil)

	*e.clock = now.Add(time.Hour)
	got := e.editedByOther(e.confirm("2026-12-02", work(steps[1].Id, "50"), work(steps[0].Id, "50")))
	if got.Entity != api.EditedByOtherEntityDiaryStep || got.EntityId != steps[0].Id || got.StepNo == nil || *got.StepNo != steps[0].Position ||
		got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(now) || got.Deleted {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	e.ok(first, http.StatusOK, nil) // cùng Idempotency-Key: kết quả cũ
	after := e.steps(plan.Plan.Id)
	if after[0].AreaHa == nil || *after[0].AreaHa != "60" || after[1].Status != api.DiaryStepStatusPending {
		t.Errorf("bản máy chủ bị đổi: %+v, %+v", after[0], after[1])
	}
	// HTX khác không dò được bước qua lỗi xung đột.
	e.fail(write(http.MethodPost, "/v1/diary/confirmations", e.mB, htxB,
		api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}}), http.StatusNotFound, shared.CodeNotFound)
}

// Lỗi đã sửa: xác nhận lại bước người khác đã xác nhận trên kế hoạch đã đóng trả EDITED_BY_OTHER trước khi kiểm kế
// hoạch đã đóng (trong transaction thì kiểm đóng trước), nên app mở màn xem lại xung đột cho một kế hoạch không sửa
// được nữa. Nay báo PLAN_CLOSED như mọi lần ghi vào kế hoạch đã đóng.
func TestConfirmOnClosedPlanReportsClosedFirst(t *testing.T) {
	e := setup(t)
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	steps := e.steps(plan.Plan.Id)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.mA, htxA,
		api.ConfirmSteps{DoneOn: d("2026-12-01"), Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}}), http.StatusOK, nil)
	if _, err := e.pool.Exec(context.Background(), `UPDATE plan SET status = 'closed', closed_at = $2, closed_by = $3 WHERE id = $1`,
		plan.Plan.Id, now, managerA); err != nil {
		t.Fatal(err)
	}
	*e.clock = now.Add(time.Hour)
	e.fail(e.confirm("2026-12-02", work(steps[0].Id, "50")), http.StatusConflict, shared.CodePlanClosed)
}
