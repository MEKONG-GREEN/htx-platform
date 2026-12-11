package admindata

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/vnfmt"
)

// ExportFormat là định dạng tệp xuất.
type ExportFormat string

// Định dạng tệp xuất.
const (
	FormatXLSX ExportFormat = "xlsx"
	FormatCSV  ExportFormat = "csv"
)

// idCols là cột định danh đứng đầu tệp CSV (G8-04: cột trên màn + mã định danh).
var idCols = []string{"id", "htx_id", "htx_registration_no", "season_id"}

// statusLabels dịch khóa trạng thái cho tệp Excel (người đọc); CSV giữ khóa cho kho dữ liệu.
var statusLabels = map[string]string{
	"in_progress": "Đang làm", "starting": "Mới bắt đầu", "late": "Chậm lịch", "closed": "Đã chốt",
	"ok": "Đúng quy trình", "deviation": "Làm khác quy trình", "missing_photo": "Thiếu ảnh bắt buộc", "adjusted": "Đã điều chỉnh sau chốt",
	"pending": "Chờ ký", "signed": "Đã ký", "completed": "Hoàn thành", "cancelled": "Đã hủy", "active": "Hiệu lực",
	"module_off": "Module QR tắt", "none": "Chưa tạo", "low": "Sắp hết", "out": "Đã dùng hết",
	"paid": "Đã thu", "unpaid": "Chưa thu", "new": "Mới giao", "received": "Đã nhận", "submitted": "Chờ duyệt", "approved": "Xong",
	"ton": "tấn", "kg": "kg", "fruit": "trái", "bunch": "bó",
	"plan": "Cấp cho kế hoạch", "sale": "Bán cho Thành viên HTX", "other": "Khác",
	"fertilizer": "Phân bón", "pesticide": "Thuốc BVTV", "seed": "Giống", "fuel": "Nhiên liệu", "collection": "Vật tư thu gom",
	"feed": "Thức ăn", "vet_medicine": "Vắc-xin/Thuốc",
	"purchase": "Mua", "supplied": "Mekong Green cấp", "support": "Hỗ trợ",
	"material": "Vật tư", "plow": "Cày, xới", "pump": "Bơm nước", "harvest": "Thu hoạch", "custom": "Khác",
}

// Export xuất Excel theo bộ lọc và tab (FN-31 luồng phụ) hoặc CSV toàn bộ tab của mục theo mùa vụ; ghi nhật ký truy cập.
func (s *service) Export(ctx context.Context, actor uuid.UUID, key api.AdminDataSectionKey, format ExportFormat, f Filter) ([]byte, string, error) {
	sec, err := sectionOf(key)
	if err != nil {
		return nil, "", err
	}
	tab, err := sec.tabOf(f.Tab)
	if err != nil {
		return nil, "", err
	}
	if format == FormatCSV {
		f = Filter{Tab: f.Tab, SeasonID: f.SeasonID}
	}
	q, err := s.prepare(ctx, sec, f)
	if err != nil {
		return nil, "", err
	}
	v := sec.views[tab.view]
	rows, err := s.rows(ctx, v, q)
	if err != nil {
		return nil, "", err
	}
	var file []byte
	name := fmt.Sprintf("du-lieu-%s-%s", key, tab.view)
	if format == FormatCSV {
		file, err = toCSV(v.cols, rows, q.seasonID())
		name += ".csv"
	} else {
		var picked []row
		for _, r := range rows {
			if r.has(tab.tag) {
				picked = append(picked, r)
			}
		}
		file, err = toXLSX(v.cols, picked)
		name += ".xlsx"
	}
	if err != nil {
		return nil, "", err
	}
	if err := auditlog.Access(ctx, s.pool, actor, f.HtxID, auditlog.ActionExport, "admin_data."+string(key), tab.key, s.now()); err != nil {
		return nil, "", err
	}
	return file, name, nil
}

func toCSV(cols []col, rows []row, season *uuid.UUID) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\uFEFF")
	w := csv.NewWriter(&buf)
	head := append([]string{}, idCols...)
	for _, c := range cols {
		head = append(head, c.key)
	}
	if err := w.Write(head); err != nil {
		return nil, fmt.Errorf("admindata: xuất CSV: %w", err)
	}
	sid := ""
	if season != nil {
		sid = season.String()
	}
	for _, r := range rows {
		rec := []string{r.id.String(), r.htxID.String(), r.htxReg, sid}
		for _, c := range cols {
			rec = append(rec, csvSafe(r.cells[c.key]))
		}
		if err := w.Write(rec); err != nil {
			return nil, fmt.Errorf("admindata: xuất CSV: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("admindata: xuất CSV: %w", err)
	}
	return buf.Bytes(), nil
}

func toXLSX(cols []col, rows []row) ([]byte, error) {
	const sheet = "Sheet1"
	x := excelize.NewFile()
	defer func() { _ = x.Close() }()
	head := make([]any, 0, len(cols))
	for _, c := range cols {
		head = append(head, c.label)
	}
	all := [][]any{head}
	for _, r := range rows {
		line := make([]any, 0, len(cols))
		for _, c := range cols {
			v := r.cells[c.key]
			switch {
			case c.kind == kMoney:
				line = append(line, vnfmt.MoneyCell(v))
				continue
			case c.kind == kStatus:
				if l, ok := statusLabels[v]; ok {
					v = l
				}
			}
			line = append(line, v)
		}
		all = append(all, line)
	}
	for i, line := range all {
		cell, err := excelize.CoordinatesToCellName(1, i+1)
		if err != nil {
			return nil, fmt.Errorf("admindata: xuất Excel: %w", err)
		}
		if err := x.SetSheetRow(sheet, cell, &line); err != nil {
			return nil, fmt.Errorf("admindata: xuất Excel: %w", err)
		}
	}
	buf, err := x.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("admindata: xuất Excel: %w", err)
	}
	return buf.Bytes(), nil
}
