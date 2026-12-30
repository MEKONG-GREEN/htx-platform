package report

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/vnfmt"
)

var seasonNames = map[api.SeasonKind]string{
	api.SeasonKindWinterSpring: "Đông Xuân",
	api.SeasonKindSummerAutumn: "Hè Thu",
	api.SeasonKindAutumnWinter: "Thu Đông",
	api.SeasonKindWholeYear:    "Cả năm",
}

var unitNames = map[api.YieldUnit]string{api.YieldUnitTon: "tấn", api.YieldUnitKg: "kg", api.YieldUnitFruit: "trái", api.YieldUnitBunch: "bó"}

var workUnitNames = map[api.WorkUnit]string{api.WorkUnitHa: "ha", api.WorkUnitMachineHour: "giờ máy", api.WorkUnitTon: "tấn"}

func seasonLabel(kind api.SeasonKind, year int) string {
	return seasonNames[kind] + " " + strconv.Itoa(year)
}

func staffName(r api.ReportStaffRef) string {
	if r.Name == nil {
		return "Chưa có người phụ trách"
	}
	return *r.Name
}

func optStaffName(r *api.ReportStaffRef) string {
	if r == nil {
		return "Cả HTX"
	}
	return staffName(*r)
}

// Export là "Xuất tất cả ra Excel" (FN-30): mỗi báo cáo một sheet, cùng số liệu với màn, theo vụ đang xem.
func (s *service) Export(ctx context.Context, htxID uuid.UUID, f Filter) ([]byte, string, error) {
	sw, err := s.Sowing(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	f.SeasonID = &sw.Season.SeasonId
	dr, err := s.Diary(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	yr, err := s.Yield(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	st, err := s.Straw(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	sa, err := s.Sales(ctx, htxID, nil, f.SeasonID)
	if err != nil {
		return nil, "", err
	}
	lg, err := s.Ledger(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	ss, err := s.SeasonStats(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	mc, err := s.Mechanization(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	cs, err := s.Consumption(ctx, htxID, f)
	if err != nil {
		return nil, "", err
	}
	label := seasonLabel(sw.Season.Kind, sw.Season.Year)
	sheets := []struct {
		name string
		rows [][]any
	}{
		{"Xuống giống", sowingRows(sw, label)},
		{"Ghi nhật ký", diaryRows(dr, label)},
		{"Năng suất, vật tư", yieldRows(yr, label)},
		{"Thu gom rơm", strawRows(st, label)},
		{"Bán hàng", salesRows(sa, label)},
		{"Sổ sách vụ", ledgerRows(lg, label)},
		{"Thống kê vụ", statsRows(ss, label)},
		{"Cơ giới hóa", mechRows(mc, label)},
		{"Vật tư tiêu thụ", consumptionRows(cs, label)},
	}
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	for i, sh := range sheets {
		if i == 0 {
			if err := x.SetSheetName("Sheet1", sh.name); err != nil {
				return nil, "", fmt.Errorf("report: xuất Excel: %w", err)
			}
		} else if _, err := x.NewSheet(sh.name); err != nil {
			return nil, "", fmt.Errorf("report: xuất Excel: %w", err)
		}
		for r, row := range sh.rows {
			cell, err := excelize.CoordinatesToCellName(1, r+1)
			if err != nil {
				return nil, "", fmt.Errorf("report: xuất Excel: %w", err)
			}
			if err := x.SetSheetRow(sh.name, cell, &row); err != nil {
				return nil, "", fmt.Errorf("report: xuất Excel: %w", err)
			}
		}
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		return nil, "", fmt.Errorf("report: xuất Excel: %w", err)
	}
	return buf.Bytes(), fmt.Sprintf("bao-cao-%s-%d.xlsx", sw.Season.Kind, sw.Season.Year), nil
}

func sowingRows(r api.SowingReport, label string) [][]any {
	rows := [][]any{{"Tiến độ xuống giống · " + label}, {"Diện tích kế hoạch (ha)", r.PlanHa}, {"Đã xuống giống (ha)", r.SownHa},
		{"Đến hôm qua (ha)", r.SownYesterdayHa}, {}, {"Thành viên HTX phụ trách", "Kế hoạch (ha)", "Đã xuống giống (ha)"}}
	for _, b := range r.ByStaff {
		rows = append(rows, []any{staffName(b.Staff), b.PlanHa, b.SownHa})
	}
	return rows
}

func diaryRows(r api.DiaryReport, label string) [][]any {
	rows := [][]any{{"Ghi nhật ký · " + label}, {"Bước đến hạn", r.Due}, {"Đúng hạn", r.OnTime}, {"Xong trễ", r.Late},
		{"Chưa ghi", r.Missing}, {}, {"Kế hoạch", "Đã xác nhận", "Đến hạn"}}
	for _, p := range r.ByPlan {
		rows = append(rows, []any{p.CropName + " " + p.VarietyName, p.Confirmed, p.Due})
	}
	rows = append(rows, []any{}, []any{"Thành viên HTX phụ trách", "Đúng hạn", "Xong trễ", "Chưa ghi"})
	for _, b := range r.ByStaff {
		rows = append(rows, []any{staffName(b.Staff), b.OnTime, b.Late, b.Missing})
	}
	return rows
}

func yieldRows(r api.YieldReport, label string) [][]any {
	rows := [][]any{{"Năng suất · " + label}, {"Thành viên HTX phụ trách", "Sản lượng", "Đơn vị", "Diện tích (ha)", "Năng suất (đơn vị/ha)",
		"Vật nuôi", "Số con xuất chuồng", "Mỗi con (đơn vị/con)"}}
	for _, it := range r.Items {
		rows = append(rows, yieldCells(optStaffName(it.Staff), it))
	}
	for _, it := range r.Totals {
		rows = append(rows, yieldCells("Cả HTX", it))
	}
	rows = append(rows, []any{}, []any{"Năng suất qua các vụ", "Đơn vị", "Năng suất (đơn vị/ha)"})
	for _, h := range r.History {
		rows = append(rows, []any{seasonLabel(h.Kind, h.Year), unitNames[h.Unit], h.PerHa})
	}
	rows = append(rows, []any{}, []any{"Vật tư trên 1 ha", "Giống (kg/ha)", "Phân (kg/ha)"})
	for _, m := range r.Materials {
		name := "Cả HTX"
		if m.Staff.StaffId != nil {
			name = staffName(m.Staff)
		}
		rows = append(rows, []any{name, m.SeedKgPerHa, m.FertilizerKgPerHa})
	}
	return append(rows, unconvertedRows(r.Unconverted)...)
}

// yieldCells là một dòng năng suất: cây trồng ghi diện tích, năng suất/ha; vật nuôi ghi tên, số con, khối lượng mỗi con.
func yieldCells(who string, it api.YieldRow) []any {
	return []any{who, it.Quantity, unitNames[it.Unit], deref(it.AreaHa), deref(it.PerHa), deref(it.Name), deref(it.HeadOut),
		deref(it.PerHead)}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func strawRows(r api.StrawReport, label string) [][]any {
	rows := [][]any{{"Thu gom rơm · " + label}, {"Thực tế (tấn)", r.ActualTon}, {"Dự kiến (tấn)", r.ExpectedTon},
		{"Cuộn thực tế", r.ReceivedRolls}, {"Cuộn dự kiến", r.ExpectedRolls}, {"Lô đạt", r.BatchesPassed},
		{"Lô không đạt", r.BatchesFailed}, {"Cuộn mẫu đạt", r.SamplesPassed}, {"Cuộn mẫu", r.Samples}, {},
		{"Thành viên HTX", "Dự kiến (tấn)", "Thực tế (tấn)"}}
	for _, b := range r.ByStaff {
		rows = append(rows, []any{staffName(b.Staff), b.ExpectedTon, b.ActualTon})
	}
	return rows
}

func salesRows(r api.SalesReport, label string) [][]any {
	rows := [][]any{{"Bán hàng, doanh thu · " + label}, {"Doanh thu (đồng)", vnfmt.MoneyCell(r.Revenue)}, {"Đã thu (đồng)", vnfmt.MoneyCell(r.Collected)},
		{"Khách còn nợ (đồng)", vnfmt.MoneyCell(r.Debt)}, {}, {"Sản phẩm", "Doanh thu (đồng)"}}
	for _, p := range r.ByProduct {
		rows = append(rows, []any{p.Name, vnfmt.MoneyCell(p.Amount)})
	}
	rows = append(rows, []any{}, []any{"Tháng", "Doanh thu (đồng)"})
	for _, m := range r.ByMonth {
		rows = append(rows, []any{"Tháng " + strconv.Itoa(m.Month), vnfmt.MoneyCell(m.Amount)})
	}
	rows = append(rows, []any{}, []any{"Khách hàng", "Số hợp đồng", "Doanh thu (đồng)", "Còn nợ (đồng)"})
	for _, c := range r.Customers {
		rows = append(rows, []any{c.Name, c.Contracts, vnfmt.MoneyCell(c.Amount), vnfmt.MoneyCell(c.Debt)})
	}
	return rows
}

func ledgerRows(r api.LedgerReport, label string) [][]any {
	rows := [][]any{{"Sổ sách vụ · " + label}, {"Thu: bán hàng (đồng)", vnfmt.MoneyCell(r.SalesRevenue)}, {"Chi: vật tư theo phiếu nhập (đồng)", vnfmt.MoneyCell(r.MaterialCost)},
		{"Chi: dịch vụ máy, ngày công (đồng)", vnfmt.MoneyCell(r.ServiceCost)}, {"Lãi cả vụ (đồng)", vnfmt.MoneyCell(r.Profit)}, {"Diện tích (ha)", r.AreaHa},
		{"Lãi mỗi ha (đồng)", vnfmt.MoneyCell(r.ProfitPerHa)}, {}, {"Vụ", "Lãi mỗi ha (đồng)"}}
	for _, h := range r.History {
		rows = append(rows, []any{seasonLabel(h.Kind, h.Year), vnfmt.MoneyCell(h.ProfitPerHa)})
	}
	return rows
}

func harvestText(l []api.UnitQuantity) string {
	s := ""
	for i, h := range l {
		if i > 0 {
			s += ", "
		}
		s += h.Quantity + " " + unitNames[h.Unit]
	}
	return s
}

// livestockText: "Bò 12 tấn, 30/40 con".
func livestockText(l []api.LivestockOutput) string {
	s := ""
	for i, x := range l {
		if i > 0 {
			s += ", "
		}
		s += x.Name + " " + x.Quantity + " " + unitNames[x.Unit] + ", " + x.HeadOut + "/" + x.HeadCount + " con"
	}
	return s
}

// unconvertedRows ghi rõ giống, phân chưa cộng được vào số kg; không có thì không thêm dòng nào.
func unconvertedRows(names []string) [][]any {
	if len(names) == 0 {
		return nil
	}
	return [][]any{{}, {"Chưa tính vào số kg (chưa khai số kg mỗi đơn vị, hoặc nhật ký ghi đơn vị khác danh mục)", strings.Join(names, ", ")}}
}

func statsRows(r api.SeasonStatsReport, label string) [][]any {
	rows := [][]any{{"Thống kê vụ · " + label}, {"Giống đã dùng (kg)", r.SeedKg}, {"Phân đã dùng (kg)", r.FertilizerKg},
		{"Sản lượng", harvestText(r.Harvest)}, {"Đã gặt (ha)", r.HarvestedHa}, {"Diện tích kế hoạch (ha)", r.PlanHa},
		{"Rơm thu được (tấn)", r.StrawTon}, {"Rơm dự kiến (tấn)", r.StrawExpectedTon}, {"Xuất chuồng", livestockText(r.Livestock)}, {},
		{"Thành viên HTX phụ trách", "Giống (kg)", "Phân (kg)", "Sản lượng", "Rơm (tấn)", "Xuất chuồng"}}
	for _, b := range r.ByStaff {
		rows = append(rows, []any{staffName(b.Staff), b.SeedKg, b.FertilizerKg, harvestText(b.Harvest), b.StrawTon, livestockText(b.Livestock)})
	}
	return append(rows, unconvertedRows(r.Unconverted)...)
}

func mechRows(r api.MechanizationReport, label string) [][]any {
	rows := [][]any{{"Cơ giới hóa · " + label}, {"Lượt dùng máy", r.Uses}, {"Máy của HTX", r.Own}, {"Thuê ngoài", r.Rented},
		{"Của thành viên", r.Staff}, {}, {"Loại máy", "Lượt", "Của HTX", "Thuê ngoài", "Của thành viên", "Khối lượng"}}
	for _, m := range r.ByMachine {
		w := ""
		for i, x := range m.Workloads {
			if i > 0 {
				w += ", "
			}
			w += x.Quantity + " " + workUnitNames[x.Unit]
		}
		rows = append(rows, []any{m.Name, m.Uses, m.Own, m.Rented, m.Staff, w})
	}
	rows = append(rows, []any{}, []any{"Cây, vật nuôi", "Lượt"})
	for _, c := range r.ByCrop {
		rows = append(rows, []any{c.Name, c.Count})
	}
	rows = append(rows, []any{}, []any{"Khâu canh tác", "Lượt"})
	for _, c := range r.ByStage {
		rows = append(rows, []any{c.Name, c.Count})
	}
	return rows
}

func consumptionRows(r api.ConsumptionReport, label string) [][]any {
	dev := ""
	if r.DeviationPct != nil {
		dev = strconv.Itoa(*r.DeviationPct) + "%"
	}
	rows := [][]any{{"Vật tư tiêu thụ · " + label}, {"Giá trị đã dùng (đồng)", vnfmt.MoneyCell(r.Value)}, {"So với định mức", dev},
		{"Số kế hoạch", r.PlanCount}, {}, {"Vật tư", "Đơn vị", "Đã xuất", "Định mức đến hạn", "Định mức cả vụ", "Giá trị (đồng)"}}
	for _, m := range r.Items {
		v := any("Chưa có giá")
		if m.Value != nil {
			v = vnfmt.MoneyCell(*m.Value)
		}
		rows = append(rows, []any{m.MaterialName, m.Unit, m.Issued, m.NormDue, m.Norm, v})
	}
	rows = append(rows, []any{}, []any{"Tháng", "Giá trị (đồng)"})
	for _, m := range r.ByMonth {
		rows = append(rows, []any{m.Month, vnfmt.MoneyCell(m.Value)})
	}
	rows = append(rows, []any{}, []any{"Kế hoạch", "Diện tích (ha)", "Số con", "Bước đã xuất", "Giá trị (đồng)"})
	for _, p := range r.ByPlan {
		area, heads := any(p.AreaHa), any("")
		if p.HeadCount != nil {
			area, heads = "", *p.HeadCount
		}
		rows = append(rows, []any{p.CropName + " " + p.VarietyName, area, heads, p.Steps, vnfmt.MoneyCell(p.Value)})
	}
	return rows
}
