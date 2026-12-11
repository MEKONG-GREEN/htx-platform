//go:build integration

// Test bổ sung FN-31: tab Phiếu xuất và Tiêu thụ theo kế hoạch của mục Kho, vật tư và máy móc ở chi tiết bước nhật ký,
// lỗi bộ lọc và đường dẫn, xuất CSV/Excel các tab còn lại.
package admindata_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// stockUse dựng phiếu xuất cho kế hoạch (2 dòng: Urê 30 kg, DAP 5 kg), phiếu xuất bán (đã hủy), vật tư dùng theo
// nhật ký (Urê 12 kg ở bước đầu) và một lượt máy cày ở bước đầu. Trả id bước đầu.
func (e *env) stockUse() uuid.UUID {
	e.t.Helper()
	urea, dap := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO material (id, name, material_group, unit, created_by, updated_by) VALUES
	        ($1, 'Urê thử', 'fertilizer', 'kg', $3, $3), ($2, 'DAP thử', 'fertilizer', 'kg', $3, $3)`, urea, dap, adminID)
	planIssue, saleIssue := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, plan_id, plan_name, staff_id, staff_name, created_by, created_at)
	        VALUES ($1, $2, 'PX-1', '2026-12-02', 'plan', $3, 'Lúa OM18 thửa 1', $4, $5, $6, now())`,
		planIssue, htxA, e.plan.Plan.Id, e.worker.Id, e.worker.FullName, managerA)
	e.exec(`INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, staff_id, staff_name, payment, total, cancelled_at,
	        cancelled_by, cancel_reason, created_by, created_at)
	        VALUES ($1, $2, 'PX-2', '2026-12-03', 'sale', $3, $4, 'paid', 150000, now(), $5, 'Ghi nhầm', $5, now())`,
		saleIssue, htxA, e.worker.Id, e.worker.FullName, managerA)
	line := func(issue, mat uuid.UUID, pos int, name, qty string, price, amount *int64) {
		e.exec(`INSERT INTO stock_issue_line (id, issue_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
		        VALUES ($1, $2, $3, $4, $5, $6, 'kg', $7::numeric, $8, $9)`,
			uuid.Must(uuid.NewV7()), issue, htxA, pos, mat, name, qty, price, amount)
	}
	line(planIssue, urea, 1, "Urê thử", "30", ptr(int64(10000)), ptr(int64(300000)))
	line(planIssue, dap, 2, "DAP thử", "5", nil, nil)
	line(saleIssue, urea, 1, "Urê thử", "10", ptr(int64(15000)), ptr(int64(150000)))

	step := e.firstStep(e.plan.Plan.Id)
	e.exec(`UPDATE diary_step SET status = 'confirmed', done_on = '2026-11-21', area_ha = 10, confirmed_at = now(), confirmed_by = $2 WHERE id = $1`,
		step, managerA)
	e.exec(`INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty) VALUES ($1, $2, $3, 'Urê thử', 'kg', 12.500)`,
		step, htxA, urea)
	mt := uuid.Must(uuid.NewV7())
	e.exec(`INSERT INTO machine_type (id, name, farming_stage, all_crops, work_unit, created_by, updated_by)
	        VALUES ($1, 'Máy cày thử', 'land_prep', true, 'ha', $2, $2)`, mt, adminID)
	e.exec(`INSERT INTO machine_usage (id, htx_id, diary_step_id, machine_type_id, machine_type_name, work_unit, machine_count, source, workload)
	        VALUES ($1, $2, $3, $4, 'Máy cày thử', 'ha', 2, 'rented', 10.000)`, uuid.Must(uuid.NewV7()), htxA, step, mt)
	return step
}

func TestInventoryIssuesAndConsumption(t *testing.T) {
	e := setup(t)
	e.stockUse()

	var issues api.AdminDataTable
	e.admin("/v1/admin/data/inventory?tab=issues", &issues)
	if issues.Total != 2 || len(issues.Rows) != 2 {
		t.Fatalf("phiếu xuất: %+v", issues)
	}
	// Mới nhất trước: phiếu bán đã hủy, rồi phiếu cho kế hoạch (tổng tính từ dòng khi phiếu không ghi tổng).
	sale, plan := issues.Rows[0].Cells, issues.Rows[1].Cells
	if sale["code"] != "PX-2" || sale["status"] != "cancelled" || sale["purpose"] != "sale" || sale["total"] != "150000" ||
		sale["target"] != e.worker.FullName {
		t.Errorf("phiếu bán: %v", sale)
	}
	if plan["code"] != "PX-1" || plan["status"] != "active" || plan["target"] != "Lúa OM18 thửa 1" || plan["total"] != "300000" ||
		plan["issued_on"] != "2026-12-02" || plan["htx_name"] != "HTX Thử An" {
		t.Errorf("phiếu kế hoạch: %v", plan)
	}
	// Tab đếm khớp với số dòng (AC-02).
	if n := tabCount(t, issues, "issues"); n != 2 {
		t.Errorf("tab phiếu xuất đếm %d", n)
	}

	var cons api.AdminDataTable
	e.admin("/v1/admin/data/inventory?tab=consumption", &cons)
	if cons.Total != 2 {
		t.Fatalf("tiêu thụ: %+v", cons)
	}
	got := map[string]map[string]string{}
	for _, r := range cons.Rows {
		got[r.Cells["material"]] = r.Cells
	}
	// Phiếu bán đã hủy không tính; vật tư dùng theo nhật ký 12.5 kg.
	if u := got["Urê thử"]; u["issued"] != "30" || u["used"] != "12.5" || u["unit"] != "kg" {
		t.Errorf("Urê: %v", u)
	}
	if dp := got["DAP thử"]; dp["issued"] != "5" || dp["used"] != "0" {
		t.Errorf("DAP: %v", dp)
	}
	// Lọc theo nhóm vật tư và HTX.
	for _, tc := range []struct {
		filter string
		want   int
	}{
		{"group=fertilizer", 2},
		{"group=pesticide", 0},
		{"htxId=" + htxB.String(), 0},
		{"seasonId=" + e.winter.Id.String(), 2},
	} {
		var tb api.AdminDataTable
		e.admin("/v1/admin/data/inventory?tab=consumption&"+tc.filter, &tb)
		if tb.Total != tc.want {
			t.Errorf("tiêu thụ %s: %d, muốn %d", tc.filter, tb.Total, tc.want)
		}
	}
	var other api.AdminDataTable
	e.admin("/v1/admin/data/inventory?tab=issues&htxId="+htxB.String(), &other)
	if other.Total != 0 {
		t.Errorf("phiếu xuất HTX khác: %+v", other)
	}

	// Xuất: CSV tab phiếu xuất, Excel tab tiêu thụ.
	r := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/inventory/export?format=csv&tab=issues", token: e.adminTok}, http.StatusOK, nil)
	csvBody := strings.TrimPrefix(string(r.body), "\uFEFF")
	lines := strings.Split(strings.TrimSpace(csvBody), "\n")
	if lines[0] != "id,htx_id,htx_registration_no,season_id,htx_name,code,issued_on,purpose,target,total,status" || len(lines) != 3 {
		t.Fatalf("CSV phiếu xuất: %v", lines)
	}
	x := e.ok(req{method: http.MethodGet, path: "/v1/admin/data/inventory/export?format=xlsx&tab=consumption", token: e.adminTok}, http.StatusOK, nil)
	if !bytes.HasPrefix(x.body, []byte("PK")) {
		t.Fatal("tệp Excel không hợp lệ")
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.export' AND entity = 'admin_data.inventory'`); n != 2 {
		t.Errorf("nhật ký xuất kho: %d", n)
	}
}

func TestDiaryStepMaterialsAndMachines(t *testing.T) {
	e := setup(t)
	step := e.stockUse()
	var st api.AdminDiaryStep
	e.admin("/v1/admin/data/diary/"+step.String(), &st)
	if len(st.Materials) != 1 || st.Materials[0].Name != "Urê thử" || st.Materials[0].Qty != "12.5" || st.Materials[0].Unit != "kg" {
		t.Errorf("vật tư bước: %+v", st.Materials)
	}
	if len(st.Machines) != 1 || st.Machines[0].Name != "Máy cày thử" || st.Machines[0].Count != 2 || st.Machines[0].Workload != "10" ||
		st.Machines[0].Source != "rented" || st.Machines[0].Unit != "ha" {
		t.Errorf("máy móc bước: %+v", st.Machines)
	}
	if st.AreaHa == nil || *st.AreaHa != "10" || st.DoneOn == nil || st.DoneOn.Format("2006-01-02") != "2026-11-21" {
		t.Errorf("diện tích, ngày làm: %v %v", st.AreaHa, st.DoneOn)
	}
	// Bước chưa có vật tư, máy móc trả mảng rỗng, không null.
	var other uuid.UUID
	if err := e.pool.QueryRow(t.Context(), `SELECT id FROM diary_step WHERE plan_id = $1 AND id <> $2 LIMIT 1`, e.plan.Plan.Id, step).Scan(&other); err != nil {
		t.Fatal(err)
	}
	var empty api.AdminDiaryStep
	r := e.admin("/v1/admin/data/diary/"+other.String(), &empty)
	if empty.DoneOn != nil || empty.AreaHa != nil || !strings.Contains(string(r.body), `"materials":[]`) || !strings.Contains(string(r.body), `"machines":[]`) {
		t.Errorf("bước chưa làm: %s", r.body)
	}
}

func TestFilterAndPathErrors(t *testing.T) {
	e := setup(t)
	missing := uuid.Must(uuid.NewV7()).String()
	for _, tc := range []struct {
		name, path string
		status     int
		code       shared.ErrorCode
		field      string
	}{
		{"bước nhật ký không có", "/v1/admin/data/diary/" + missing, http.StatusNotFound, shared.CodeNotFound, ""},
		{"id bước sai dạng", "/v1/admin/data/diary/khong-phai-id", http.StatusNotFound, shared.CodeNotFound, ""},
		{"mùa vụ không có", "/v1/admin/data/plans?seasonId=" + missing, http.StatusBadRequest, shared.CodeValidationFailed, "seasonId"},
		{"đến ngày trước từ ngày", "/v1/admin/data/diary?from=2026-12-10&to=2026-12-01", http.StatusBadRequest, shared.CodeValidationFailed, "to"},
		{"htxId sai dạng", "/v1/admin/data/plans?htxId=abc", http.StatusBadRequest, shared.CodeValidationFailed, "htxId"},
		{"ngày sai dạng", "/v1/admin/data/diary?from=10/12/2026", http.StatusBadRequest, shared.CodeValidationFailed, "from"},
		{"tab HTX sai id", "/v1/admin/data/staff?tab=htx:abc", http.StatusBadRequest, shared.CodeValidationFailed, "tab"},
		{"nhóm nhật ký sai bộ lọc", "/v1/admin/data/diary/groups?htxId=abc", http.StatusBadRequest, shared.CodeValidationFailed, "htxId"},
		{"mức đầy đủ mùa sai dạng", "/v1/admin/completeness?seasonId=abc", http.StatusBadRequest, shared.CodeValidationFailed, "seasonId"},
		{"góp ý trạng thái sai", "/v1/admin/process-feedback?status=rac", http.StatusBadRequest, shared.CodeValidationFailed, "status"},
		{"tổng quan id sai dạng", "/v1/admin/htx/abc/overview", http.StatusNotFound, shared.CodeNotFound, ""},
		{"xuất mục không có", "/v1/admin/data/thu-gom/export?format=csv", http.StatusNotFound, shared.CodeNotFound, ""},
		{"xuất thiếu định dạng", "/v1/admin/data/plans/export", http.StatusBadRequest, shared.CodeValidationFailed, "format"},
		{"xuất tab không có", "/v1/admin/data/plans/export?format=csv&tab=khac", http.StatusBadRequest, shared.CodeValidationFailed, "tab"},
		{"xuất mùa không có", "/v1/admin/data/plans/export?format=xlsx&seasonId=" + missing, http.StatusBadRequest, shared.CodeValidationFailed, "seasonId"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := e.fail(req{method: http.MethodGet, path: tc.path, token: e.adminTok}, tc.status, tc.code)
			if tc.field != "" && got[tc.field] == "" {
				t.Errorf("thiếu lỗi %s: %v", tc.field, got)
			}
		})
	}
	e.fail(req{method: http.MethodPost, path: "/v1/admin/process-feedback/" + missing + "/seen", token: e.adminTok},
		http.StatusNotFound, shared.CodeNotFound)
	e.fail(req{method: http.MethodPost, path: "/v1/admin/process-feedback/abc/seen", token: e.adminTok},
		http.StatusNotFound, shared.CodeNotFound)
	// Lỗi kiểm tra không ghi nhật ký xuất.
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.export'`); n != 0 {
		t.Errorf("xuất lỗi vẫn ghi nhật ký: %d", n)
	}
}

// Xuất mọi mục theo cả hai định dạng: tệp hợp lệ, CSV có đúng tiêu đề cột định danh. Mục Nhật ký không có ở đây:
// đường dẫn /v1/admin/data/diary/export trùng route /v1/admin/data/diary/:id nên trả NOT_FOUND (xem báo cáo).
func TestExportAllSections(t *testing.T) {
	e := setup(t)
	e.fixtures()
	sections := []string{"plans", "contracts", "inventory", "services", "tasks", "staff"}
	for _, s := range sections {
		t.Run(s, func(t *testing.T) {
			r := e.send(req{method: http.MethodGet, path: "/v1/admin/data/" + s + "/export?format=csv", token: e.adminTok})
			if r.code != http.StatusOK || !strings.HasPrefix(strings.TrimPrefix(string(r.body), "\uFEFF"), "id,htx_id,htx_registration_no,season_id,htx_name,") {
				t.Errorf("CSV %s: %d %.120s", s, r.code, r.body)
			}
			x := e.send(req{method: http.MethodGet, path: "/v1/admin/data/" + s + "/export?format=xlsx&htxId=" + htxA.String(), token: e.adminTok})
			if x.code != http.StatusOK || !bytes.HasPrefix(x.body, []byte("PK")) {
				t.Errorf("Excel %s: %d", s, x.code)
			}
		})
	}
	// Xuất có lọc HTX ghi htx_id vào nhật ký truy cập.
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'access.export' AND htx_id = $1`, htxA); n != len(sections) {
		t.Errorf("nhật ký xuất theo HTX: %d", n)
	}
}

func TestDiaryHarvestTabAndFilters(t *testing.T) {
	e := setup(t)
	e.fixtures()
	var tb api.AdminDataTable
	e.admin("/v1/admin/data/diary?tab=harvest&planId="+e.plan.Plan.Id.String(), &tb)
	if tb.Total != 1 || tb.Rows[0].Cells["quantity"] == "" {
		t.Fatalf("đợt thu theo kế hoạch: %+v", tb)
	}
	e.admin("/v1/admin/data/diary?tab=harvest&to=2026-11-30", &tb)
	if tb.Total != 0 {
		t.Errorf("đợt thu trước 30/11: %+v", tb)
	}
	e.admin("/v1/admin/data/diary/groups?htxId="+htxB.String(), nil)
	var groups api.AdminDiaryGroups
	e.admin("/v1/admin/data/diary/groups?seasonId="+e.winter.Id.String(), &groups)
	if len(groups.Items) != 1 || groups.Items[0].HtxId != htxA {
		t.Errorf("nhóm theo mùa: %+v", groups)
	}
}
