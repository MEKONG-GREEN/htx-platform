package service

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/vnfmt"
)

// MachineReport là BaoCaoMay (FN-20 B3): phiếu có loại máy, chưa hủy (BR-04), làm trong năm; tiền theo đơn giá lưu
// trên phiếu (BR-05). Mỗi loại máy đang dùng một dòng, kể cả 0 lần (thiết kế: "Phun thuốc bằng drone 0 lần").
func (s *service) MachineReport(ctx context.Context, htxID uuid.UUID, year *int) (api.MachineReport, error) {
	y := vnToday(s.now()).Year()
	if year != nil {
		y = *year
	}
	out := api.MachineReport{Year: y, Years: []int{}, Amount: "0", Items: []api.MachineReportItem{}}
	rows, err := s.repo.pool.Query(ctx, `
SELECT DISTINCT extract(year FROM work_on)::int FROM service_ticket
WHERE htx_id = $1 AND machine_type_id IS NOT NULL AND cancelled_at IS NULL`, htxID)
	if err != nil {
		return out, fmt.Errorf("service: đọc năm báo cáo: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return out, fmt.Errorf("service: đọc năm báo cáo: %w", err)
		}
		out.Years = append(out.Years, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("service: đọc năm báo cáo: %w", err)
	}
	for _, v := range []int{y, vnToday(s.now()).Year()} {
		if !slices.Contains(out.Years, v) {
			out.Years = append(out.Years, v)
		}
	}
	slices.Sort(out.Years)

	types, err := s.cat.MachineTypes(ctx)
	if err != nil {
		return out, err
	}
	byID := map[uuid.UUID]int{}
	for _, t := range types {
		byID[t.Id] = len(out.Items)
		out.Items = append(out.Items, api.MachineReportItem{MachineTypeId: t.Id, Name: t.Name, WorkDays: "0", Amount: "0"})
	}
	rows, err = s.repo.pool.Query(ctx, `
SELECT machine_type_id, min(machine_type_name), count(*), count(*) FILTER (WHERE machine_source = 'own'),
       count(*) FILTER (WHERE machine_source = 'rented'), COALESCE(sum(work_days), 0)::text, COALESCE(sum(amount), 0)
FROM service_ticket
WHERE htx_id = $1 AND machine_type_id IS NOT NULL AND cancelled_at IS NULL AND work_on >= $2 AND work_on < $3
GROUP BY machine_type_id`, htxID, time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(y+1, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		return out, fmt.Errorf("service: đọc báo cáo máy: %w", err)
	}
	defer rows.Close()
	var total int64
	for rows.Next() {
		var (
			it   api.MachineReportItem
			days string
			amt  int64
		)
		if err := rows.Scan(&it.MachineTypeId, &it.Name, &it.Count, &it.OwnCount, &it.RentedCount, &days, &amt); err != nil {
			return out, fmt.Errorf("service: đọc báo cáo máy: %w", err)
		}
		d := rat(days)
		it.WorkDays, it.Amount = fmtQty(d), money(amt)
		if d.Sign() > 0 {
			avg := money(amountDiv(amt, days))
			it.AvgUnitPrice = &avg
		}
		out.Count += it.Count
		out.RentedCount += it.RentedCount
		total += amt
		if i, ok := byID[it.MachineTypeId]; ok {
			it.Name = out.Items[i].Name
			out.Items[i] = it
		} else {
			out.Items = append(out.Items, it)
		}
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("service: đọc báo cáo máy: %w", err)
	}
	out.Amount = money(total)
	slices.SortStableFunc(out.Items, func(a, b api.MachineReportItem) int { return b.Count - a.Count })
	return out, nil
}

// amountDiv là đơn giá bình quân mỗi ngày công = tiền ÷ ngày công, làm tròn đồng.
func amountDiv(amt int64, days string) int64 {
	d := rat(days)
	if d.Sign() == 0 {
		return 0
	}
	// Ngày công ≥ 0,1 nên bình quân ≤ 10 × tổng tiền; nếu vẫn vượt trần thì trả trần thay vì số tràn.
	avg, ok := amount(new(big.Rat).Inv(d), amt)
	if !ok {
		return maxAmount
	}
	return avg
}

// MachineReportXLSX là "Xuất Excel" của BaoCaoMay.
func (s *service) MachineReportXLSX(ctx context.Context, htxID uuid.UUID, year *int) ([]byte, int, error) {
	r, err := s.MachineReport(ctx, htxID, year)
	if err != nil {
		return nil, 0, err
	}
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Báo cáo máy móc"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		return nil, 0, fmt.Errorf("service: xuất Excel: %w", err)
	}
	rows := [][]any{
		{"Báo cáo máy móc năm " + strconv.Itoa(r.Year)},
		{"Số lần làm dịch vụ", r.Count},
		{"Lần thuê máy ngoài", r.RentedCount},
		{"Tiền thu được (đồng)", vnfmt.MoneyCell(r.Amount)},
		{},
		{"Loại máy", "Số lần", "Máy nội bộ", "Thuê ngoài", "Ngày công", "Đơn giá bình quân (đồng/ngày công)", "Thành tiền (đồng)"},
	}
	for _, it := range r.Items {
		var avg any = ""
		if it.AvgUnitPrice != nil {
			avg = vnfmt.MoneyCell(*it.AvgUnitPrice)
		}
		rows = append(rows, []any{it.Name, it.Count, it.OwnCount, it.RentedCount, it.WorkDays, avg, vnfmt.MoneyCell(it.Amount)})
	}
	for i, row := range rows {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return nil, 0, fmt.Errorf("service: xuất Excel: %w", err)
		}
		if err := f.SetSheetRow(sheet, cell, &row); err != nil {
			return nil, 0, fmt.Errorf("service: xuất Excel: %w", err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, 0, fmt.Errorf("service: xuất Excel: %w", err)
	}
	return buf.Bytes(), r.Year, nil
}
