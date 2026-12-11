//go:build integration

// Test e2e vật nuôi ở bán hàng, QR, báo cáo (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần E): hợp đồng chỉ có sản
// phẩm chính, thu gom rơm không có kế hoạch vật nuôi, trang QR hiện vật nuôi, giống, số con, ngày xuất chuồng; năng
// suất tính khối lượng mỗi con, lọc theo giống vật nuôi; xuống giống, vật tư trên 1 ha, sản lượng sổ sách chỉ cây trồng;
// thống kê vụ tách xuất chuồng; cơ giới hóa gom theo vật nuôi; HTX khác không thấy.
package report_test

import (
	"math/big"
	"net/http"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// livestockPlan dựng bò Lai Sind (tấn), quy trình 2 bước, kế hoạch Đông Xuân: Thử 30 con, Mẫu 10 con; một đợt xuất
// chuồng 20 con, 8 tấn ngày 02/12 có dùng máy Chăn nuôi.
func (e *env) livestockPlan() (api.LivestockBreed, api.PlanDetail) {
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

	batch, feeder := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO harvest_batch (id, htx_id, plan_id, harvested_on, quantity, unit, head_count, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, $3, '2026-12-02', 8, 'ton', 20, $4, now(), $4, now())`, batch, htxA, plan.Plan.Id, managerA)
	e.exec(`INSERT INTO machine_type (id, name, farming_stage, domain, all_crops, work_unit, created_by, updated_by) VALUES
	        ($1, 'Máy trộn thức ăn', 'care_spraying', 'livestock', false, 'machine_hour', $2, $2)`, feeder, adminID)
	e.exec(`INSERT INTO machine_usage (id, htx_id, harvest_batch_id, machine_type_id, machine_type_name, work_unit, machine_count,
	        source, workload) VALUES ($1, $2, $3, $4, 'Máy trộn thức ăn', 'machine_hour', 1, 'own', 2)`,
		uuid.Must(uuid.NewV7()), htxA, batch, feeder)
	return sind, plan
}

func TestLivestockReports(t *testing.T) {
	e := setup(t)
	e.harvest("60")
	sind, cows := e.livestockPlan()

	// Năng suất: lúa theo ha như cũ; bò 8 tấn / 20 con xuất chuồng, chia theo số con của thành viên (Thử 30/40).
	var yr api.YieldReport
	e.report("/v1/reports/yield", &yr)
	if len(yr.Totals) != 2 || yr.Totals[0].Kind != api.PlanKindCrop || val(yr.Totals[0].AreaHa) != "10" ||
		yr.Totals[1].Kind != api.PlanKindLivestock || val(yr.Totals[1].Name) != "Bò" || yr.Totals[1].Quantity != "8" ||
		val(yr.Totals[1].HeadOut) != "20" || val(yr.Totals[1].PerHead) != "0.4" || yr.Totals[1].AreaHa != nil || yr.Totals[1].PerHa != nil {
		t.Fatalf("năng suất cả HTX: %+v", yr.Totals)
	}
	if len(yr.Items) != 4 || yr.Items[1].Kind != api.PlanKindLivestock || *yr.Items[1].Staff.StaffId != e.worker.Id ||
		yr.Items[1].Quantity != "6" || val(yr.Items[1].HeadOut) != "15" || val(yr.Items[1].PerHead) != "0.4" {
		t.Fatalf("năng suất theo thành viên: %+v", yr.Items)
	}
	if len(yr.Materials) != 3 || len(yr.History) != 1 {
		t.Fatalf("vật tư trên 1 ha, các vụ chỉ cây trồng: %+v %+v", yr.Materials, yr.History)
	}
	// Lọc theo giống vật nuôi.
	e.report("/v1/reports/yield?varietyId="+sind.Id.String(), &yr)
	if len(yr.Totals) != 1 || yr.Totals[0].Kind != api.PlanKindLivestock || len(yr.Items) != 2 || len(yr.Materials) != 0 || len(yr.History) != 0 {
		t.Fatalf("năng suất giống Lai Sind: %+v", yr)
	}

	// Xuống giống chỉ cây trồng.
	var sw api.SowingReport
	e.report("/v1/reports/sowing", &sw)
	if sw.PlanHa != "10" || len(sw.ByStaff) != 2 {
		t.Fatalf("xuống giống: %+v", sw)
	}

	// Thống kê vụ: sản lượng lúa riêng, xuất chuồng riêng kèm số con.
	var ss api.SeasonStatsReport
	e.report("/v1/reports/season-stats", &ss)
	if len(ss.Harvest) != 1 || ss.Harvest[0].Quantity != "60" || len(ss.Livestock) != 1 || ss.Livestock[0].Name != "Bò" ||
		ss.Livestock[0].Quantity != "8" || ss.Livestock[0].HeadCount != "40" || ss.Livestock[0].HeadOut != "20" {
		t.Fatalf("thống kê vụ: %+v %+v", ss.Harvest, ss.Livestock)
	}
	if len(ss.ByStaff) != 2 || len(ss.ByStaff[0].Livestock) != 1 || ss.ByStaff[0].Livestock[0].HeadCount != "30" ||
		ss.ByStaff[0].Harvest[0].Quantity != "36" {
		t.Fatalf("thống kê theo thành viên: %+v", ss.ByStaff)
	}

	// Cơ giới hóa: máy Chăn nuôi được đếm, gom theo vật nuôi, khâu Xuất chuồng.
	var mc api.MechanizationReport
	e.report("/v1/reports/mechanization", &mc)
	if mc.Uses != 1 || len(mc.ByCrop) != 1 || mc.ByCrop[0].Name != "Bò" || len(mc.ByStage) != 1 || mc.ByStage[0].Name != "Xuất chuồng" {
		t.Fatalf("cơ giới hóa: %+v", mc)
	}

	// Vật tư tiêu thụ: kế hoạch vật nuôi ghi số con.
	var cr api.ConsumptionReport
	e.report("/v1/reports/consumption", &cr)
	found := false
	for _, p := range cr.ByPlan {
		if p.PlanId == cows.Plan.Id {
			found = p.Kind == api.PlanKindLivestock && p.HeadCount != nil && *p.HeadCount == 40
		}
	}
	if !found {
		t.Fatalf("tiêu thụ theo kế hoạch: %+v", cr.ByPlan)
	}

	// Sổ sách: sản lượng chỉ cây trồng.
	var lr api.LedgerReport
	e.report("/v1/reports/ledger", &lr)
	if len(lr.Production) != 1 || lr.Production[0].Quantity != "60" || lr.MainKg == nil || *lr.MainKg != "60000" {
		t.Fatalf("sổ sách: %+v", lr)
	}

	// Hợp đồng: kế hoạch vật nuôi chỉ có sản phẩm chính, tên vật nuôi và giống, đơn vị tấn; lúa vẫn có rơm.
	var opts api.ContractProductOptionList
	e.ok(get("/v1/sales/product-options", e.mA, htxA), http.StatusOK, &opts)
	var cowOpts, riceStraw int
	for _, o := range opts.Items {
		switch {
		case o.PlanId == cows.Plan.Id:
			cowOpts++
			if o.Product != api.ContractProductMain || o.ProductName != "Bò Lai Sind" || o.Unit != "tấn" || o.Total != "8" {
				t.Errorf("sản phẩm bò: %+v", o)
			}
		case o.Product == api.ContractProductStraw:
			riceStraw++
		}
	}
	if cowOpts != 1 || riceStraw != 1 {
		t.Fatalf("sản phẩm hợp đồng: %+v", opts.Items)
	}
	// Thu gom rơm không có kế hoạch vật nuôi.
	var co api.CollectionOptions
	e.ok(get("/v1/sales/collection-options", e.mA, htxA), http.StatusOK, &co)
	if len(co.Members) != 2 {
		t.Fatalf("thu gom rơm: %+v", co.Members)
	}
	for _, m := range co.Members {
		if m.PlanId == cows.Plan.Id {
			t.Fatalf("thu gom rơm có kế hoạch vật nuôi: %+v", m)
		}
	}

	// QR: tem và trang công khai hiện vật nuôi, giống, số con, ngày xuất chuồng.
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, api.ContractInput{Id: uuid.Must(uuid.NewV7()), BuyerName: "Công ty Thử Thịt",
		BuyerEmail: buyerEmail, PlanId: cows.Plan.Id, Product: api.ContractProductMain, Qty: "5", Price: "90000",
		DeliverFrom: d("2027-03-01"), DeliverTo: d("2027-03-15")}), http.StatusCreated, &c)
	e.exec(`UPDATE sales_contract SET status = 'signed', seller_signed_at = now(), buyer_signed_at = now(), effective_on = '2026-12-01' WHERE id = $1`, c.Id)
	var label api.QrLabel
	e.ok(write(http.MethodPost, "/v1/qr/contracts/"+c.Id.String(), e.sA, htxA, nil), http.StatusCreated, &label)
	if label.Kind != api.PlanKindLivestock || label.HeadCount == nil || *label.HeadCount != 40 || label.PlanName != "Bò Lai Sind" ||
		label.HarvestFrom == nil || label.HarvestFrom.Format("2006-01-02") != "2026-12-02" {
		t.Fatalf("tem QR: %+v", label)
	}
	var tr api.PublicTrace
	e.ok(req{method: http.MethodGet, path: "/v1/public/trace/" + label.Code}, http.StatusOK, &tr)
	if tr.Kind != api.PlanKindLivestock || tr.HeadCount == nil || *tr.HeadCount != 40 || tr.PlanName != "Bò Lai Sind" ||
		tr.ProductName != "Bò Lai Sind" || tr.HarvestTo == nil || tr.HarvestTo.Format("2006-01-02") != "2026-12-02" {
		t.Fatalf("trang truy xuất: %+v", tr)
	}

	// HTX khác không thấy kế hoạch, hợp đồng, mã QR của HTX A.
	e.ok(get("/v1/reports/yield?varietyId="+sind.Id.String(), e.mB, htxB), http.StatusOK, &yr)
	if len(yr.Items) != 0 || len(yr.Totals) != 0 {
		t.Fatalf("HTX B thấy năng suất của HTX A: %+v", yr)
	}
	e.ok(get("/v1/reports/season-stats", e.mB, htxB), http.StatusOK, &ss)
	if len(ss.Livestock) != 0 {
		t.Fatalf("HTX B thấy xuất chuồng của HTX A: %+v", ss.Livestock)
	}
	e.ok(get("/v1/sales/product-options", e.mB, htxB), http.StatusOK, &opts)
	if len(opts.Items) != 0 {
		t.Fatalf("HTX B thấy sản phẩm của HTX A: %+v", opts.Items)
	}
	e.fail(get("/v1/qr/contracts/"+c.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	if n := e.count(`SELECT count(*) FROM plan WHERE htx_id = $1 AND kind = 'livestock'`, htxB); n != 0 {
		t.Fatalf("HTX B có kế hoạch vật nuôi: %d", n)
	}
}

// M3: lãi/ha chỉ tính doanh thu, chi của cây trồng chia cho diện tích cây trồng. Hợp đồng bán bò lớn và phiếu nhập
// Thức ăn vào Thu, Chi, Lãi tổng của vụ nhưng không đổi lãi/ha.
func TestLedgerProfitPerHaCropOnly(t *testing.T) {
	e := setup(t)
	e.data()
	e.contract("10")
	var base api.LedgerReport
	e.report("/v1/reports/ledger", &base)

	_, cows := e.livestockPlan()
	var c api.Contract
	e.ok(write(http.MethodPost, "/v1/sales/contracts", e.mA, htxA, api.ContractInput{Id: uuid.Must(uuid.NewV7()), BuyerName: "Công ty Thử Thịt",
		BuyerEmail: buyerEmail, PlanId: cows.Plan.Id, Product: api.ContractProductMain, Qty: "5", Price: "200000000",
		DeliverFrom: d("2027-03-01"), DeliverTo: d("2027-03-15")}), http.StatusCreated, &c)
	feed, receipt := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, created_by, updated_by) VALUES ($1, 'Cám bò thử', 'feed', 'kg', $2, $2)`,
		feed, adminID)
	e.exec(`INSERT INTO stock_receipt (id, htx_id, code, received_on, source, total, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, 'PN-BO', $3, 'purchase', 3000000, $4, now(), $4, now())`, receipt, htxA, base.Season.StartsOn.Time, managerA)
	e.exec(`INSERT INTO stock_receipt_line (id, receipt_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
	        VALUES ($1, $2, $3, 1, $4, 'Cám bò thử', 'kg', 300, 10000, 3000000)`, uuid.Must(uuid.NewV7()), receipt, htxA, feed)

	var lg api.LedgerReport
	e.report("/v1/reports/ledger", &lg)
	cow, _ := strconv.ParseInt(c.Amount, 10, 64)
	sales, _ := strconv.ParseInt(base.SalesRevenue, 10, 64)
	material, _ := strconv.ParseInt(base.MaterialCost, 10, 64)
	profit, _ := strconv.ParseInt(base.Profit, 10, 64)
	if lg.SalesRevenue != strconv.FormatInt(sales+cow, 10) || lg.MaterialCost != strconv.FormatInt(material+3000000, 10) ||
		lg.Profit != strconv.FormatInt(profit+cow-3000000, 10) {
		t.Fatalf("tổng của vụ phải gồm vật nuôi: trước %+v, sau %+v", base, lg)
	}
	if lg.AreaHa != base.AreaHa || lg.ProfitPerHa != base.ProfitPerHa || base.ProfitPerHa == "0" {
		t.Fatalf("lãi/ha bị vật nuôi làm đổi: trước %s, sau %s (diện tích %s)", base.ProfitPerHa, lg.ProfitPerHa, lg.AreaHa)
	}
	if n := len(lg.History); n == 0 || lg.History[n-1].ProfitPerHa != base.ProfitPerHa {
		t.Fatalf("lãi/ha qua các vụ: %+v", lg.History)
	}
}

// Rà soát M3: phiếu dịch vụ dùng máy Chăn nuôi tính trọn cho vật nuôi (vào Chi dịch vụ của vụ, không đổi lãi/ha); phiếu
// dịch vụ máy Trồng trọt tính cho cây trồng và làm giảm lãi/ha.
func TestLedgerProfitPerHaServiceTickets(t *testing.T) {
	e := setup(t)
	e.data()
	e.contract("10")
	var base api.LedgerReport
	e.report("/v1/reports/ledger", &base)

	feeder, plow := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO machine_type (id, name, farming_stage, domain, all_crops, work_unit, created_by, updated_by) VALUES
	        ($1, 'Máy trộn thức ăn thử', 'care_spraying', 'livestock', false, 'machine_hour', $3, $3),
	        ($2, 'Máy cày thử', 'land_prep', 'crop', true, 'ha', $3, $3)`, feeder, plow, adminID)
	ticket := func(code, kind string, custom *string, machine uuid.UUID, name string, amount int64) {
		e.exec(`INSERT INTO service_ticket (id, htx_id, code, kind, custom_name, staff_id, recipient_name, work_on, work_days,
		          machine_type_id, machine_type_name, machine_source, unit_price, amount, payment, created_by, created_at, updated_by, updated_at)
		        VALUES ($1, $2, $3, $4, $5, $6, 'Nguyễn Văn Thử', $7, 1, $8, $9, 'rented', $10, $10, 'paid', $11, now(), $11, now())`,
			uuid.Must(uuid.NewV7()), htxA, code, kind, custom, e.worker.Id, base.Season.StartsOn.Time, machine, name, amount, managerA)
	}

	ticket("DV-BO", "custom", ptr("Trộn thức ăn"), feeder, "Máy trộn thức ăn thử", 500000)
	var lg api.LedgerReport
	e.report("/v1/reports/ledger", &lg)
	service, _ := strconv.ParseInt(base.ServiceCost, 10, 64)
	if lg.ServiceCost != strconv.FormatInt(service+500000, 10) {
		t.Fatalf("Chi dịch vụ của vụ phải gồm phiếu máy Chăn nuôi: trước %s, sau %s", base.ServiceCost, lg.ServiceCost)
	}
	if lg.ProfitPerHa != base.ProfitPerHa {
		t.Fatalf("phiếu máy Chăn nuôi làm đổi lãi/ha: trước %s, sau %s", base.ProfitPerHa, lg.ProfitPerHa)
	}

	ticket("DV-CAY", "plow", nil, plow, "Máy cày thử", 1000000)
	e.report("/v1/reports/ledger", &lg)
	if lg.ServiceCost != strconv.FormatInt(service+1500000, 10) {
		t.Fatalf("Chi dịch vụ sau phiếu máy cày: %s", lg.ServiceCost)
	}
	// base chỉ có cây trồng nên Lãi của base là lãi cây trồng; lãi/ha mới = (lãi cũ − 1.000.000) / diện tích, làm tròn.
	profit, _ := strconv.ParseInt(base.Profit, 10, 64)
	area, ok := new(big.Rat).SetString(base.AreaHa)
	if !ok || area.Sign() == 0 {
		t.Fatalf("diện tích cây trồng: %q", base.AreaHa)
	}
	want := new(big.Rat).Quo(big.NewRat(profit-1000000, 1), area)
	f, _ := want.Float64()
	if got, _ := strconv.ParseInt(lg.ProfitPerHa, 10, 64); lg.ProfitPerHa == base.ProfitPerHa || float64(got)-f > 0.5 || f-float64(got) > 0.5 {
		t.Fatalf("phiếu máy cày phải làm giảm lãi/ha: trước %s, sau %s, muốn ≈ %.2f", base.ProfitPerHa, lg.ProfitPerHa, f)
	}
}
