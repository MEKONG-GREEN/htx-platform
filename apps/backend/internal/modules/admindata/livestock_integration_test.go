//go:build integration

// Test e2e vật nuôi ở dữ liệu Admin (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần E): lọc theo vật nuôi ở Kế hoạch,
// Nhật ký, Sản lượng, Thành viên HTX và tệp xuất; kế hoạch vật nuôi hiện số con thay diện tích; bảng điều khiển đếm
// kế hoạch vật nuôi, không đưa vào tiến độ xuống giống; lọc theo HTX khác không thấy.
package admindata_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// livestock dựng bò Lai Sind, quy trình 1 bước, kế hoạch Đông Xuân 25 con của thành viên Thử, bước đầu đã xác nhận,
// một đợt xuất chuồng 12 con.
func (e *env) livestock() (api.Livestock, api.PlanDetail) {
	e.t.Helper()
	admin := func(method, path string, body, out any) {
		e.t.Helper()
		e.ok(req{method: method, path: path, token: e.adminTok, body: body}, 0, out)
	}
	var cow api.Livestock
	var sind api.LivestockBreed
	admin(http.MethodPost, "/v1/admin/catalog/livestock", api.LivestockInput{Name: "Bò"}, &cow)
	admin(http.MethodPost, "/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{LivestockId: cow.Id, Name: "Lai Sind",
		YieldUnit: api.YieldUnitTon}, &sind)
	day := 0
	var p api.ProcessDetail
	admin(http.MethodPost, "/v1/admin/catalog/processes", api.CreateProcess{Name: "qt-bo", Code: ptr("qt-bo"), LivestockId: &cow.Id,
		Stages: &[]string{"Nuôi"}}, &p)
	path := "/v1/admin/catalog/processes/" + p.Id.String()
	admin(http.MethodPut, path+"/content", api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{Name: "Nuôi",
		Steps: []api.ProcessStep{{Name: "Nhập chuồng", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, DayTo: &day,
			Guide: "Làm theo hướng dẫn thú y", Materials: []api.ProcessStepMaterial{}}}}}}, nil)
	admin(http.MethodPost, path+"/publish", nil, &p)
	kind := api.PlanKindLivestock
	var plan api.PlanDetail
	e.ok(write(http.MethodPost, "/v1/plans", e.mA, htxA, api.PlanInput{
		Id: ptr(uuid.Must(uuid.NewV7())), SeasonId: e.winter.Id, Kind: &kind, LivestockBreedId: &sind.Id, ProcessId: p.Id,
		Members:  []api.PlanMemberInput{{StaffId: e.worker.Id, HeadCount: ptr(25)}},
		StartsOn: d("2026-11-20"), EndsOn: d("2027-03-10"), ExpectedYield: "10",
	}), http.StatusCreated, &plan)
	e.exec(`UPDATE diary_step SET status = 'confirmed', done_on = '2026-11-20', confirmed_at = now() WHERE plan_id = $1`, plan.Plan.Id)
	e.exec(`INSERT INTO harvest_batch (id, htx_id, plan_id, harvested_on, quantity, unit, head_count, created_by, created_at, updated_by, updated_at)
	        VALUES ($1, $2, $3, '2026-12-02', 5, 'ton', 12, $4, now(), $4, now())`, uuid.Must(uuid.NewV7()), htxA, plan.Plan.Id, managerA)
	return cow, plan
}

func TestLivestockAdminData(t *testing.T) {
	e := setup(t)
	e.harvest("60")
	cow, plan := e.livestock()
	lf := "livestockId=" + cow.Id.String()

	var tb api.AdminDataTable
	e.admin("/v1/admin/data/plans?"+lf, &tb)
	if tb.Total != 1 || tb.Rows[0].Id != plan.Plan.Id || tb.Rows[0].Cells["crop"] != "Bò" || tb.Rows[0].Cells["variety"] != "Lai Sind" ||
		tb.Rows[0].Cells["head_count"] != "25" || tb.Rows[0].Cells["area_ha"] != "" {
		t.Fatalf("kế hoạch vật nuôi: %+v", tb.Rows)
	}
	// Không lọc: có cả kế hoạch lúa (diện tích, không số con).
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/plans", &tb)
	if tb.Total != 2 {
		t.Fatalf("mọi kế hoạch: %+v", tb.Rows)
	}
	for _, r := range tb.Rows {
		if r.Id == e.plan.Plan.Id && (r.Cells["area_ha"] != "10" || r.Cells["head_count"] != "") {
			t.Fatalf("kế hoạch lúa: %+v", r.Cells)
		}
	}
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/diary?"+lf, &tb)
	if tb.Total != 1 || tb.Rows[0].Cells["plan"] != "Bò · Lai Sind" {
		t.Fatalf("nhật ký vật nuôi: %+v", tb.Rows)
	}
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/diary?tab=harvest&"+lf, &tb)
	if tb.Total != 1 || tb.Rows[0].Cells["head_count"] != "12" || tb.Rows[0].Cells["area_ha"] != "" || tb.Rows[0].Cells["quantity"] != "5" {
		t.Fatalf("xuất chuồng: %+v", tb.Rows)
	}
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/diary?tab=harvest&cropId="+uuid.NewString(), &tb)
	if tb.Total != 0 {
		t.Fatalf("lọc cây khác: %+v", tb.Rows)
	}
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/staff?"+lf, &tb)
	if tb.Total != 1 || tb.Rows[0].Id != e.worker.Id || !strings.Contains(tb.Rows[0].Cells["crops"], "Bò") {
		t.Fatalf("thành viên nuôi bò: %+v", tb.Rows)
	}
	var groups api.AdminDiaryGroups
	e.admin("/v1/admin/data/diary/groups?"+lf, &groups)
	if len(groups.Items) != 1 || groups.Items[0].Plans != 1 {
		t.Fatalf("nhóm nhật ký vật nuôi: %+v", groups.Items)
	}
	// Lọc HTX khác: không có kế hoạch vật nuôi của HTX A.
	tb = api.AdminDataTable{}
	e.admin("/v1/admin/data/plans?htxId="+htxB.String()+"&"+lf, &tb)
	if tb.Total != 0 {
		t.Fatalf("HTX B thấy kế hoạch của HTX A: %+v", tb.Rows)
	}
	// Tệp xuất theo cùng bộ lọc có cột Số con.
	r := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/plans/export?format=csv&" + lf, token: e.adminTok}, http.StatusOK, nil)
	if !strings.Contains(string(r.body), "head_count") || !strings.Contains(string(r.body), "Bò") {
		t.Fatalf("tệp xuất: %s", r.body)
	}

	// Bảng điều khiển: đếm kế hoạch vật nuôi, tiến độ xuống giống chỉ cây trồng.
	var db api.AdminDashboard
	e.admin("/v1/admin/dashboard", &db)
	if db.LivestockPlans != 1 || db.LivestockHeads != 25 || db.PlanAreaHa != "10" || len(db.Sowing) != 1 || db.Sowing[0].PlanHa != "10" {
		t.Fatalf("bảng điều khiển: %+v", db)
	}
	var ov api.HtxOverview
	e.admin("/v1/admin/htx/"+htxA.String()+"/overview", &ov)
	if ov.Plans != 2 || ov.LivestockHeads != 25 || ov.PlanAreaHa != "10" || len(ov.Varieties) != 2 {
		t.Fatalf("tổng quan HTX: %+v", ov)
	}
}
