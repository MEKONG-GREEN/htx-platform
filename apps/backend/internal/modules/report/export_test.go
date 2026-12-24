package report

import (
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Tệp Excel cũng phải nêu vật tư chưa cộng được vào số kg, không chỉ màn hình.
func TestExportUnconverted(t *testing.T) {
	names := []string{"Kali (Bao 20kg)", "NPK (Bao 20kg)"}
	sheets := map[string][][]any{
		"thống kê vụ": statsRows(api.SeasonStatsReport{Unconverted: names}, "Hè Thu 2026"),
		"năng suất":   yieldRows(api.YieldReport{Unconverted: names}, "Hè Thu 2026"),
	}
	for name, rows := range sheets {
		last := rows[len(rows)-1]
		if len(last) != 2 || last[1] != "Kali (Bao 20kg), NPK (Bao 20kg)" {
			t.Errorf("%s: dòng cuối %v", name, last)
		}
	}
	if rows := unconvertedRows(nil); len(rows) != 0 {
		t.Errorf("tính đủ mà vẫn thêm dòng: %v", rows)
	}
}
