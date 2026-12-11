//go:build integration

// Test e2e bổ sung FN-21, FN-22 (BRD v1.8): kế hoạch vật nuôi (chỉ sản phẩm chính, không rơm, tem và trang truy xuất có
// số con), ảnh nhật ký trên trang truy xuất, mã QR hết hiệu lực khi hợp đồng bị hủy; cách ly dữ liệu giữa các HTX.
package sales_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.pool.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

// markSigned đặt hợp đồng Đã ký (dữ liệu nền; luồng ký có test riêng).
func (e *env) markSigned(id uuid.UUID) {
	e.t.Helper()
	e.exec(`UPDATE sales_contract SET status = 'signed', seller_signed_at = now(), buyer_signed_at = now(), effective_on = '2026-12-01'
	        WHERE id = $1`, id)
}

// livestockPlan dựng bò Lai Sind (tấn), kế hoạch Đông Xuân: Thử 30 con, Mẫu 10 con; một đợt xuất chuồng 20 con, 8 tấn
// ngày 02/12.
func (e *env) livestockPlan() api.PlanDetail {
	e.t.Helper()
	admin := func(method, path string, body, out any) {
		e.t.Helper()
		e.ok(req{method: method, path: path, token: e.admin, body: body}, 0, out)
	}
	var cow api.Livestock
	var sind api.LivestockBreed
	admin(http.MethodPost, "/v1/admin/catalog/livestock", api.LivestockInput{Name: "Bò"}, &cow)
	admin(http.MethodPost, "/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{LivestockId: cow.Id, Name: "Lai Sind",
		YieldUnit: api.YieldUnitTon}, &sind)
	step := func(name string, kind api.ProcessStepKind, day int) api.ProcessStep {
		return api.ProcessStep{Name: name, Kind: kind, DayRef: api.ProcessDayRefStart, DayOffset: day, DayTo: &day,
			Guide: "Làm theo hướng dẫn thú y", Materials: []api.ProcessStepMaterial{}}
	}
	var p api.ProcessDetail
	admin(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{Name: "qt-bo", Code: ptr("qt-bo"), LivestockId: &cow.Id,
		Stages: &[]string{"Nuôi", "Xuất chuồng"}}, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	admin(http.MethodPut, path+"/content", api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{
		{Name: "Nuôi", Steps: []api.ProcessStep{step("Nhập chuồng", api.ProcessStepKindOther, 0)}},
		{Name: "Xuất chuồng", Steps: []api.ProcessStep{step("Xuất chuồng", api.ProcessStepKindHarvest, 10)}},
	}}, nil)
	admin(http.MethodPost, path+"/publish", nil, &p)

	kind := api.PlanKindLivestock
	var plan api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, Kind: &kind, LivestockBreedId: &sind.Id, ProcessId: p.Id,
		Members:  []api.PlanMemberInput{{StaffId: e.worker.Id, HeadCount: ptr(30)}, {StaffId: e.partner.Id, HeadCount: ptr(10)}},
		StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "15",
	}), http.StatusCreated, &plan)
	e.exec(`INSERT INTO harvest_batch (id, htx_id, plan_id, harvested_on, quantity, unit, head_count, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, $3, '2026-12-02', 8, 'ton', 20, $4, now(), $4, now())`, uuid.Must(uuid.NewV7()), htxA, plan.Plan.Id, managerA)
	return plan
}

// Kế hoạch vật nuôi: chỉ bán sản phẩm chính theo sản lượng xuất chuồng, không có rơm; tem QR và trang truy xuất ghi loại
// kế hoạch, số con.
func TestLivestockContractQr(t *testing.T) {
	e := setup(t)
	cows := e.livestockPlan()
	e.harvest("55")

	var opts api.ContractProductOptionList
	e.ok(get("/v1/sales/product-options", e.sA, htxA), http.StatusOK, &opts)
	var cowOpts []api.ContractProductOption
	for _, o := range opts.Items {
		if o.PlanId == cows.Plan.Id {
			cowOpts = append(cowOpts, o)
		}
	}
	if len(cowOpts) != 1 || cowOpts[0].Product != api.ContractProductMain || cowOpts[0].ProductName != "Bò Lai Sind" ||
		cowOpts[0].Unit != "tấn" || cowOpts[0].PriceUnit != "đ/kg" || cowOpts[0].Total != "8" ||
		cowOpts[0].Basis != api.ContractProductOptionBasisActual {
		t.Fatalf("sản phẩm bò: %+v", cowOpts)
	}
	// Không lập được hợp đồng rơm cho kế hoạch vật nuôi.
	strawIn := e.contractInput("10", api.ContractProductStraw)
	strawIn.PlanId = cows.Plan.Id
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, strawIn))["planId"]; got != "Chọn sản phẩm từ kế hoạch" {
		t.Errorf("rơm của kế hoạch vật nuôi: %q", got)
	}
	// Thu gom rơm chỉ có thành viên của kế hoạch lúa.
	var co api.CollectionOptions
	e.ok(get("/v1/sales/collection-options", e.sA, htxA), http.StatusOK, &co)
	for _, m := range co.Members {
		if m.PlanId == cows.Plan.Id {
			t.Fatalf("thu gom rơm có kế hoạch vật nuôi: %+v", m)
		}
	}
	if len(co.Members) != 2 {
		t.Errorf("thành viên có rơm: %+v", co.Members)
	}
	errs := e.invalid(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, api.CollectionInput{Id: uuid.Must(uuid.NewV7()),
		PlanId: cows.Plan.Id, StaffId: e.worker.Id, ExpectedRolls: 10, AppointmentOn: d("2026-12-10"), Vehicle: api.CollectionVehicleHtx}))
	if errs["staffId"] != "Chọn thành viên có rơm của kế hoạch" {
		t.Errorf("phiếu thu gom của kế hoạch vật nuôi: %v", errs)
	}

	// Vượt sản lượng xuất chuồng 8 tấn bị chặn.
	in := e.contractInput("9", api.ContractProductMain)
	in.PlanId, in.BuyerName, in.Price = cows.Plan.Id, "Công ty Thử Thịt", "90000"
	if got := e.invalid(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, in))["qty"]; got != "Kế hoạch chỉ còn 8 tấn chưa có hợp đồng" {
		t.Errorf("vượt xuất chuồng: %q", got)
	}
	in.Qty = "5"
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.sA, htxA, in), http.StatusCreated, &c)
	if c.ProductName != "Bò Lai Sind" || c.Unit != "tấn" || c.Amount != "450000000" || c.PlanName != "Bò Lai Sind" {
		t.Fatalf("hợp đồng bò: %+v", c)
	}
	e.markSigned(c.Id)

	var label api.QrLabel
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
	if label.Kind != api.PlanKindLivestock || label.HeadCount == nil || *label.HeadCount != 40 || label.PlanName != "Bò Lai Sind" ||
		label.HarvestFrom == nil || label.HarvestFrom.Format("2006-01-02") != "2026-12-02" || label.Address == nil {
		t.Fatalf("tem QR bò: %+v", label)
	}
	var tr api.PublicTrace
	e.ok(public(http.MethodGet, "/v1/public/trace/"+label.Code, nil), http.StatusOK, &tr)
	if tr.Kind != api.PlanKindLivestock || tr.HeadCount == nil || *tr.HeadCount != 40 || tr.ProductName != "Bò Lai Sind" ||
		tr.HarvestTo == nil || tr.HarvestTo.Format("2006-01-02") != "2026-12-02" || len(tr.Steps) != 0 {
		t.Fatalf("trang truy xuất bò: %+v", tr)
	}
	// Kế hoạch lúa vẫn là cây trồng, không có số con.
	rice := e.createContract(e.sA, "10")
	e.markSigned(rice.Id)
	var riceLabel api.QrLabel
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+rice.Id.String(), e.sA, htxA, nil), http.StatusCreated, &riceLabel)
	if riceLabel.Kind != api.PlanKindCrop || riceLabel.HeadCount != nil || riceLabel.AreaHa != "10" {
		t.Errorf("tem QR lúa: %+v", riceLabel)
	}

	// DSLoQR: mã đang hiệu lực, tìm theo tên đơn vị mua.
	var list api.QrContractList
	e.ok(get("/v1/qr/contracts?q=Thịt", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].ContractId != c.Id || list.Items[0].QrCode == nil || list.Items[0].QrCreatedAt == nil ||
		!list.Items[0].Signed {
		t.Fatalf("DSLoQR tìm: %+v", list.Items)
	}
	// Cách ly: HTX B không thấy sản phẩm, hợp đồng, tem của HTX A.
	e.ok(get("/v1/sales/product-options", e.mB, htxB), http.StatusOK, &opts)
	e.ok(get("/v1/qr/contracts?q=Thịt", e.mB, htxB), http.StatusOK, &list)
	if len(opts.Items) != 0 || len(list.Items) != 0 {
		t.Errorf("HTX B thấy dữ liệu HTX A: %+v %+v", opts.Items, list.Items)
	}
	e.fail(get("/v1/qr/contracts/"+c.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
}

// Trang truy xuất: ảnh nhật ký đã lên kho hiện bằng link có hạn (BR-04); kho lỗi trả 503; hợp đồng đã hủy thì mã hết
// hiệu lực (QR_EXPIRED) và không tạo lại được.
func TestQrTraceRules(t *testing.T) {
	e := setup(t)
	c := e.createContract(e.sA, "20")
	e.sellerSign(c.Id)
	e.buyerSign(e.lastLink(), e.otp(e.lastLink()))
	// Hợp đồng đã ký nhưng chưa tạo mã: tem chưa có.
	e.fail(get("/v1/qr/contracts/"+c.Id.String(), e.sA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/qr/contracts/"+uuid.Must(uuid.NewV7()).String(), e.sA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)

	var steps api.DiaryStepList
	e.ok(get("/v1/diary/plans/"+e.plan.Plan.Id.String()+"/steps", e.mA, htxA), http.StatusOK, &steps)
	e.ok(write(http.MethodPost, "/v1/diary/confirmations", e.mA, htxA, api.ConfirmSteps{DoneOn: d("2026-11-20"), Items: []api.DiaryWorkInput{
		{StepId: steps.Steps[0].Id, AreaHa: "10", Materials: []api.MaterialUse{}, Machines: []api.MachineUseInput{}},
	}}), http.StatusOK, nil)
	// Một ảnh đã lên kho, một ảnh chưa lên kho (không hiện).
	for i, uploaded := range []bool{true, false} {
		key := "nk/anh-" + string(rune('a'+i)) + ".jpg"
		e.exec(`INSERT INTO diary_photo (id, htx_id, step_id, object_key, uploaded_at, created_by, created_at)
		        SELECT $1, $2, id, $3, CASE WHEN $4 THEN now() END, $5, now() FROM diary_step
		        WHERE htx_id = $2 AND plan_id = $6 AND status = 'confirmed'`, uuid.Must(uuid.NewV7()), htxA, key, uploaded, managerA, e.plan.Plan.Id)
	}
	var label api.QrLabel
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
	var tr api.PublicTrace
	e.ok(public(http.MethodGet, "/v1/public/trace/"+label.Code, nil), http.StatusOK, &tr)
	if len(tr.Steps) != 1 || len(tr.Steps[0].Photos) != 1 || tr.Steps[0].Photos[0] != "https://kho.test/get/nk/anh-a.jpg" ||
		tr.Steps[0].Materials == nil || tr.RegistrationNo == nil || *tr.RegistrationNo != "DK-A" {
		t.Fatalf("trang truy xuất có ảnh: %+v", tr)
	}
	// Kho không ký được link xem ảnh: 503, không trả trang thiếu ảnh âm thầm.
	e.store.setGetDown(true)
	e.fail(public(http.MethodGet, "/v1/public/trace/"+label.Code, nil), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
	e.store.setGetDown(false)
	// Mã quá dài: không tra.
	e.fail(public(http.MethodGet, "/v1/public/trace/"+strings.Repeat("A", 65), nil), http.StatusNotFound, shared.CodeNotFound)
	before := label.ScanCount

	// Hủy hợp đồng (bên mua đồng ý): mã cũ hết hiệu lực, không đếm lượt quét, không tạo lại QR.
	e.ok(write(http.MethodPost, "/v1/sales/contracts/"+c.Id.String()+"/cancel", e.sA, htxA, api.CancelInput{Reason: "Mất mùa"}), http.StatusOK, nil)
	link := e.lastLink()
	*e.clock = e.clock.Add(61 * time.Second) // OTP gửi lại sau 60 giây
	e.ok(public(http.MethodPost, "/v1/public/contract-links/"+link+"/confirm-cancel", api.BuyerOtpInput{Otp: e.otp(link)}), http.StatusOK, nil)
	e.ok(get("/v1/qr/contracts/"+c.Id.String(), e.sA, htxA), http.StatusOK, &label)
	scans := label.ScanCount
	e.fail(public(http.MethodGet, "/v1/public/trace/"+label.Code, nil), http.StatusGone, shared.CodeQrExpired)
	e.ok(get("/v1/qr/contracts/"+c.Id.String(), e.sA, htxA), http.StatusOK, &label)
	if label.ScanCount != scans || scans <= before {
		t.Errorf("lượt quét: trước hủy %d, sau hủy %d → %d", before, scans, label.ScanCount)
	}
	e.fail(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusConflict, shared.CodeContractNotSigned)
	var list api.QrContractList
	e.ok(get("/v1/qr/contracts", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Errorf("DSLoQR còn hợp đồng đã hủy: %+v", list.Items)
	}
}
