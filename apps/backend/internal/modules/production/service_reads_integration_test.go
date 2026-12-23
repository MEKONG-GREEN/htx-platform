//go:build integration

// Test phần nghiệp vụ module khác đọc qua production.Service (kho vật tư G5, Thành viên HTX, hợp đồng và QR G6, báo
// cáo G8) và kho ảnh chưa cấu hình hoặc lỗi. Mỗi hàm lọc theo HTX: HTX khác không thấy dữ liệu.
package production_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// codeOf trả mã lỗi nghiệp vụ của err (rỗng khi không phải lỗi nghiệp vụ).
func codeOf(err error) shared.ErrorCode {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// mangoInput là kế hoạch xoài mùa Cả năm của thành viên M3 (10 ha).
func (e *env) mangoInput() api.PlanInput {
	return api.PlanInput{Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.whole.Id, VarietyId: &e.xoai.Id, ProcessId: e.qtXoai.Id,
		Members: []api.PlanMemberInput{{StaffId: m3, AreaHa: ptr("10")}}, StartsOn: d("2026-11-01"), EndsOn: d("2027-10-31"), ExpectedYield: "80000"}
}

// service dựng lại module với kho ảnh store (nil là chưa cấu hình kho).
func (e *env) service(store production.Storage) production.Service {
	nowFn := func() time.Time { return *e.clock }
	return production.New(production.Deps{Pool: e.pool, Catalog: catalog.New(e.pool, nowFn).Service(), Htx: htx.New(e.pool, nowFn).Service(),
		Storage: store, Now: nowFn, Stocktakes: inventory.StocktakeChecker(e.pool)}).Service()
}

// Kho vật tư (G5): kế hoạch kèm định mức vật tư, vật tư đã ghi trong nhật ký; Thành viên HTX: kế hoạch đã tham gia.
func TestMaterialAndMemberPlans(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	mango := e.createPlan(e.mangoInput())
	steps := e.steps(rice.Plan.Id)
	step4 := work(steps[3].Id, "60")
	step4.Materials = []api.MaterialUse{{MaterialId: e.urea.Id, Qty: "2999.50"}}
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-08"),
		Items: []api.DiaryWorkInput{work(steps[0].Id, "60"), step4}}), http.StatusOK, nil)
	e.stocktake("2026-12-06", "saved")
	e.ok(write(http.MethodPost, "/v1/plans/"+mango.Plan.Id.String()+"/close", e.mA, htxA, api.ReasonInput{}), http.StatusOK, nil)

	// Định mức = lượng/ha × diện tích kế hoạch (50 × 60).
	open, err := e.svc.MaterialPlans(ctx, htxA, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(open) != 1 || open[0].Id != rice.Plan.Id || len(open[0].Steps) != 18 || open[0].AreaHa != "60" {
		t.Fatalf("kế hoạch chưa chốt: %+v", open)
	}
	if m := open[0].Steps[3].Materials; len(m) != 1 || m[0].MaterialName != "Phân Urê" || m[0].QtyPerHa != "50" || m[0].Norm != "3000" || m[0].Unit != "kg" {
		t.Errorf("định mức vật tư bước 4: %+v", m)
	}
	all, err := e.svc.MaterialPlans(ctx, htxA, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Errorf("kể cả kế hoạch đã chốt: %d", len(all))
	}
	one, err := e.svc.MaterialPlan(ctx, htxA, mango.Plan.Id)
	if err != nil || one.Status != api.PlanStatusClosed || len(one.Steps) != 3 {
		t.Errorf("một kế hoạch đã chốt: %+v %v", one, err)
	}
	for _, c := range []struct {
		name string
		htx  uuid.UUID
		plan uuid.UUID
	}{
		{"không có", htxA, uuid.Must(uuid.NewV7())},
		{"HTX khác", htxB, rice.Plan.Id},
	} {
		if _, err := e.svc.MaterialPlan(ctx, c.htx, c.plan); codeOf(err) != shared.CodeNotFound {
			t.Errorf("MaterialPlan %s: %v", c.name, err)
		}
	}
	if l, err := e.svc.MaterialPlans(ctx, htxB, true); err != nil || len(l) != 0 {
		t.Errorf("HTX B thấy kế hoạch HTX A: %+v %v", l, err)
	}

	// Vật tư ghi ở bước đã xác nhận; bỏ xác nhận thì không còn tính.
	mats, err := e.svc.DiaryMaterials(ctx, htxA, rice.Plan.Id)
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := mats[e.urea.Id]; len(mats) != 1 || !ok || m.Name != "Phân Urê" || m.Unit != "kg" || m.Qty != "2999.5" {
		t.Errorf("vật tư nhật ký: %+v", mats)
	}
	if other, err := e.svc.DiaryMaterials(ctx, htxB, rice.Plan.Id); err != nil || len(other) != 0 {
		t.Errorf("HTX B thấy vật tư nhật ký HTX A: %+v %v", other, err)
	}
	e.ok(write(http.MethodPost, "/v1/diary/steps/"+steps[3].Id.String()+"/unconfirm", e.sA, htxA, api.ReasonInput{BaseUpdatedAt: base()}), http.StatusOK, nil)
	if mats, err = e.svc.DiaryMaterials(ctx, htxA, rice.Plan.Id); err != nil || len(mats) != 0 {
		t.Errorf("bước bỏ xác nhận vẫn tính vật tư: %+v %v", mats, err)
	}

	// Kế hoạch của thành viên, thành viên theo kế hoạch.
	for _, c := range []struct {
		name  string
		htx   uuid.UUID
		staff uuid.UUID
		want  []uuid.UUID
	}{
		{"M1", htxA, m1, []uuid.UUID{rice.Plan.Id}},
		{"M3", htxA, m3, []uuid.UUID{mango.Plan.Id}},
		{"M2 chưa tham gia", htxA, m2, nil},
		{"M1 nhìn từ HTX B", htxB, m1, nil},
	} {
		got, err := e.svc.PlansOfMember(ctx, c.htx, c.staff)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(c.want) {
			t.Errorf("%s: %+v", c.name, got)
			continue
		}
		for i, id := range c.want {
			if got[i].Id != id {
				t.Errorf("%s: %+v", c.name, got)
			}
		}
	}
	if got, _ := e.svc.PlansOfMember(ctx, htxA, m3); len(got) == 1 && (got[0].Status != api.PlanStatusClosed || got[0].SeasonKind != api.SeasonKindWholeYear || got[0].CropName != "Xoài") {
		t.Errorf("kế hoạch đã chốt của M3: %+v", got)
	}
	members, err := e.svc.PlanMembers(ctx, htxA, []uuid.UUID{rice.Plan.Id, mango.Plan.Id})
	if err != nil {
		t.Fatal(err)
	}
	if r := members[rice.Plan.Id]; len(members) != 2 || len(r) != 1 || r[0].StaffId != m1 || r[0].AreaHa != "60" || members[mango.Plan.Id][0].StaffId != m3 {
		t.Errorf("thành viên theo kế hoạch: %+v", members)
	}
	if other, err := e.svc.PlanMembers(ctx, htxB, []uuid.UUID{rice.Plan.Id}); err != nil || len(other[rice.Plan.Id]) != 0 {
		t.Errorf("HTX B thấy thành viên kế hoạch HTX A: %+v %v", other, err)
	}
}

// Hợp đồng bán, thu gom (G6): kế hoạch kèm tổng các đợt thu; trang truy xuất QR: nhật ký đã xác nhận, ảnh đã lên kho.
func TestSalesAndTrace(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	rice := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	mango := e.createPlan(e.mangoInput())
	harvest := func(on, qty string) {
		t.Helper()
		e.ok(write(http.MethodPost, "/v1/harvests", e.sA, htxA, api.HarvestInput{Id: ptr(uuid.Must(uuid.NewV7())), PlanId: &mango.Plan.Id,
			HarvestedOn: d(on), Quantity: qty, Machines: []api.MachineUseInput{}}), http.StatusCreated, nil)
	}
	harvest("2026-12-03", "1200")
	harvest("2026-12-05", "300.25")

	plans, err := e.svc.SalesPlans(ctx, htxA)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatalf("kế hoạch để bán: %+v", plans)
	}
	sp, err := e.svc.SalesPlan(ctx, htxA, mango.Plan.Id)
	if err != nil {
		t.Fatal(err)
	}
	if sp.Kind != api.PlanKindCrop || sp.CropGroup != api.CropGroupFruit || sp.VarietyID != e.xoai.Id || sp.YieldUnit != api.YieldUnitKg ||
		sp.AreaHa != "10" || sp.Expected != "80000" || sp.Harvested == nil || *sp.Harvested != "1500.25" || sp.ProcessCode != "QT-XOAI" ||
		sp.FirstHarvest == nil || sp.FirstHarvest.Format(time.DateOnly) != "2026-12-03" ||
		sp.LastHarvest == nil || sp.LastHarvest.Format(time.DateOnly) != "2026-12-05" {
		t.Errorf("kế hoạch xoài để bán: %+v", sp)
	}
	sr, err := e.svc.SalesPlan(ctx, htxA, rice.Plan.Id)
	if err != nil || sr.Harvested != nil || sr.FirstHarvest != nil || sr.YieldUnit != api.YieldUnitTon {
		t.Errorf("kế hoạch lúa chưa thu: %+v %v", sr, err)
	}
	if _, err := e.svc.SalesPlan(ctx, htxB, mango.Plan.Id); codeOf(err) != shared.CodeNotFound {
		t.Errorf("HTX B đọc kế hoạch để bán của HTX A: %v", err)
	}
	if l, err := e.svc.SalesPlans(ctx, htxB); err != nil || len(l) != 0 {
		t.Errorf("HTX B thấy kế hoạch để bán của HTX A: %+v %v", l, err)
	}

	// Nhật ký truy xuất: chỉ bước đã xác nhận, theo ngày làm; vật tư kèm số lượng; chỉ ảnh đã lên kho.
	steps := e.steps(rice.Plan.Id)
	up := uuid.Must(uuid.NewV7())
	pending := uuid.Must(uuid.NewV7())
	for _, id := range []uuid.UUID{up, pending} {
		e.ok(write(http.MethodPost, "/v1/diary/steps/"+steps[2].Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: id}), http.StatusCreated, nil)
	}
	key := "htx/" + htxA.String() + "/diary/" + steps[2].Id.String() + "/" + up.String() + ".jpg"
	e.store.put(key)
	e.ok(req{method: http.MethodPost, path: "/v1/diary/photos/" + up.String() + "/uploaded", token: e.sA, htx: &htxA}, http.StatusOK, nil)
	s4 := work(steps[3].Id, "60")
	s4.Materials = []api.MaterialUse{{MaterialId: e.urea.Id, Qty: "120.50"}}
	s4.Note = ptr("Bón thúc")
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-12-02"),
		Items: []api.DiaryWorkInput{work(steps[2].Id, "60"), s4}}), http.StatusOK, nil)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.sA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-21"),
		Items: []api.DiaryWorkInput{work(steps[0].Id, "60")}}), http.StatusOK, nil)

	trace, err := e.svc.TraceDiary(ctx, htxA, rice.Plan.Id)
	if err != nil {
		t.Fatal(err)
	}
	if len(trace) != 3 || trace[0].ID != steps[0].Id || trace[1].ID != steps[2].Id || trace[2].ID != steps[3].Id {
		t.Fatalf("nhật ký truy xuất theo ngày làm: %+v", trace)
	}
	if len(trace[1].PhotoKeys) != 1 || trace[1].PhotoKeys[0] != key || len(trace[0].PhotoKeys) != 0 {
		t.Errorf("ảnh truy xuất chỉ gồm ảnh đã lên kho: %+v", trace[1])
	}
	if len(trace[2].Materials) != 1 || trace[2].Materials[0] != "Phân Urê 120.5 kg" || trace[2].Note == nil || *trace[2].Note != "Bón thúc" ||
		trace[2].DoneOn.Format(time.DateOnly) != "2026-12-02" {
		t.Errorf("vật tư, ghi chú truy xuất: %+v", trace[2])
	}
	if other, err := e.svc.TraceDiary(ctx, htxB, rice.Plan.Id); err != nil || len(other) != 0 {
		t.Errorf("HTX B đọc nhật ký truy xuất của HTX A: %+v %v", other, err)
	}
}

// Khung vụ cho báo cáo (G8): khung chuẩn Admin khi HTX chưa chọn, khung HTX khi đã lưu Bước 1; vụ đang chạy.
func TestSeasonWindow(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	w, err := e.svc.SeasonWindow(ctx, htxA, e.winter.Id)
	if err != nil {
		t.Fatal(err)
	}
	if w.SeasonId != e.winter.Id || w.Kind != api.SeasonKindWinterSpring || w.Year != 2026 ||
		w.StartsOn.String() != e.winter.StartsOn.String() || w.EndsOn.String() != e.winter.EndsOn.String() {
		t.Errorf("khung chuẩn: %+v", w)
	}
	e.ok(write(http.MethodPut, "/v1/plans/seasons/"+e.winter.Id.String(), e.mA, htxA,
		api.HtxSeasonInput{StartsOn: d("2026-11-20"), EndsOn: d("2027-03-15")}), http.StatusOK, nil)
	if w, err = e.svc.SeasonWindow(ctx, htxA, e.winter.Id); err != nil || w.StartsOn.String() != "2026-11-20" || w.EndsOn.String() != "2027-03-15" {
		t.Errorf("khung HTX A: %+v %v", w, err)
	}
	// HTX B chưa chọn khung: vẫn là khung chuẩn.
	if w, err = e.svc.SeasonWindow(ctx, htxB, e.winter.Id); err != nil || w.StartsOn.String() != e.winter.StartsOn.String() {
		t.Errorf("khung HTX B: %+v %v", w, err)
	}
	if _, err := e.svc.SeasonWindow(ctx, htxA, uuid.Must(uuid.NewV7())); codeOf(err) != shared.CodeNotFound {
		t.Errorf("vụ không có: %v", err)
	}
	cur, err := e.svc.CurrentSeason(ctx, htxA)
	if err != nil || cur == nil || cur.SeasonId != e.winter.Id || cur.StartsOn.String() != "2026-11-20" {
		t.Errorf("vụ đang chạy theo khung HTX: %+v %v", cur, err)
	}
	// Trước mọi mùa vụ: không có vụ đang chạy.
	*e.clock = time.Date(2020, 1, 1, 3, 0, 0, 0, time.UTC)
	if cur, err = e.svc.CurrentSeason(ctx, htxA); err != nil || cur != nil {
		t.Errorf("không có vụ đang chạy: %+v %v", cur, err)
	}
}

// failStore là kho ảnh lỗi mạng.
type failStore struct{}

func (failStore) PresignPut(context.Context, string, time.Duration) (string, error) {
	return "", io.ErrUnexpectedEOF
}
func (failStore) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "", io.ErrUnexpectedEOF
}
func (failStore) Exists(context.Context, string) (bool, error) { return false, io.ErrUnexpectedEOF }

// Kho ảnh chưa cấu hình hoặc lỗi: khai báo ảnh vẫn được (xác nhận offline không bị chặn), lấy link, đánh dấu đã lên
// kho trả PHOTO_STORAGE_UNAVAILABLE; ảnh đã lên kho mà kho lỗi thì không trả link xem.
func TestPhotoStorageUnavailable(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	plan := e.createPlan(e.riceInput(api.PlanMemberInput{StaffId: m1, AreaHa: ptr("60")}))
	step := e.steps(plan.Plan.Id)[2]
	a := production.Actor{ID: staffA}

	none := e.service(nil)
	id := uuid.Must(uuid.NewV7())
	ph, err := none.AddPhoto(ctx, htxA, a, step.Id, api.PhotoInput{Id: id, Lat: ptr("10.035"), Lng: ptr("105.78")})
	if err != nil || ph.Uploaded || ph.Url != nil {
		t.Fatalf("khai báo ảnh khi chưa có kho: %+v %v", ph, err)
	}
	if _, err := none.PhotoUploadURL(ctx, htxA, id); codeOf(err) != shared.CodePhotoStorageUnavailable {
		t.Errorf("link tải lên khi chưa có kho: %v", err)
	}
	if _, err := none.PhotoUploaded(ctx, htxA, id); codeOf(err) != shared.CodePhotoStorageUnavailable {
		t.Errorf("đã lên kho khi chưa có kho: %v", err)
	}
	if _, err := none.PhotoUploadURL(ctx, htxA, uuid.Must(uuid.NewV7())); codeOf(err) != shared.CodeNotFound {
		t.Errorf("ảnh không có: %v", err)
	}
	if _, err := none.PhotoUploaded(ctx, htxB, id); codeOf(err) != shared.CodeNotFound {
		t.Errorf("ảnh của HTX khác: %v", err)
	}

	broken := e.service(failStore{})
	if _, err := broken.PhotoUploadURL(ctx, htxA, id); codeOf(err) != shared.CodePhotoStorageUnavailable {
		t.Errorf("kho lỗi khi ký link: %v", err)
	}
	if _, err := broken.PhotoUploaded(ctx, htxA, id); codeOf(err) != shared.CodePhotoStorageUnavailable {
		t.Errorf("kho lỗi khi kiểm tệp: %v", err)
	}

	// Đã lên kho: gọi lại không kiểm kho nữa; kho lỗi thì đọc bước báo lỗi, không trả link hỏng.
	e.store.put("htx/" + htxA.String() + "/diary/" + step.Id.String() + "/" + id.String() + ".jpg")
	if ph, err = e.svc.PhotoUploaded(ctx, htxA, id); err != nil || !ph.Uploaded || ph.Lat == nil || *ph.Lat != "10.035" {
		t.Fatalf("đánh dấu đã lên kho: %+v %v", ph, err)
	}
	if ph, err = e.svc.PhotoUploaded(ctx, htxA, id); err != nil || !ph.Uploaded || ph.Url == nil {
		t.Errorf("gọi lại đã lên kho: %+v %v", ph, err)
	}
	if ph, err = none.PhotoUploaded(ctx, htxA, id); codeOf(err) != shared.CodePhotoStorageUnavailable {
		t.Errorf("ảnh đã lên kho khi chưa có kho: %+v %v", ph, err)
	}
	if _, err := broken.Step(ctx, htxA, step.Id); err == nil || codeOf(err) != "" {
		t.Errorf("kho lỗi khi ký link xem phải là lỗi hệ thống: %v", err)
	}
	detail, err := none.Step(ctx, htxA, step.Id)
	if err != nil || len(detail.Photos) != 1 || detail.Photos[0].Url != nil || !detail.Photos[0].Uploaded {
		t.Errorf("chi tiết bước khi chưa có kho: %+v %v", detail, err)
	}
}
