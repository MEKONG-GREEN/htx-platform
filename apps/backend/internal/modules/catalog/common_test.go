package catalog

import (
	"testing"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

func d(y int, m time.Month, day int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(y, m, day, 0, 0, 0, 0, time.UTC)}
}

func TestCheckNoOverlap(t *testing.T) {
	defaults, err := (&service{}).SeasonDefaults(2026)
	if err != nil {
		t.Fatal(err)
	}
	if _, msg, ok := checkNoOverlap(defaults.Seasons); !ok {
		t.Fatalf("khung mặc định bị báo chồng: %s", msg)
	}
	// Mùa Cả năm 01/11 – 31/10 năm sau (Q-28), không tính chồng (FN-01).
	for _, s := range defaults.Seasons {
		if s.Kind == api.SeasonKindWholeYear && (s.StartsOn != d(2026, 11, 1) || s.EndsOn != d(2027, 10, 31)) {
			t.Errorf("Cả năm: %+v", s)
		}
	}
	// Hè Thu bắt đầu đúng ngày Đông Xuân kết thúc là chồng (ngày tính cả hai đầu).
	seasons := []api.SeasonDates{
		{Kind: api.SeasonKindWinterSpring, StartsOn: d(2026, 11, 15), EndsOn: d(2027, 3, 15)},
		{Kind: api.SeasonKindSummerAutumn, StartsOn: d(2027, 3, 15), EndsOn: d(2027, 7, 31)},
	}
	idx, msg, ok := checkNoOverlap(seasons)
	if ok || idx != 1 || msg != "Hè Thu bắt đầu trước khi Đông Xuân kết thúc" {
		t.Errorf("chồng ngày: %d %q %v", idx, msg, ok)
	}
	seasons[1].StartsOn = d(2027, 3, 16)
	if _, _, ok := checkNoOverlap(seasons); !ok {
		t.Error("liền kề bị báo chồng")
	}
}

func TestParseNumbers(t *testing.T) {
	for in, ok := range map[string]bool{"0": true, "12500": true, "999999999999999": true, "12.5": false, "-1": false, "1e3": false, "": false} {
		if _, got := parseMoney(&in); got != ok {
			t.Errorf("parseMoney(%q) = %v", in, got)
		}
	}
	for in, ok := range map[string]bool{"4.5": true, "15": true, "0.125": true, "0.1234": false, "1,5": false, "-2": false} {
		if _, got := parseQuantity(&in); got != ok {
			t.Errorf("parseQuantity(%q) = %v", in, got)
		}
	}
	for in, want := range map[string]string{"15": "15,0", "15.50": "15,5", "15.0": "15,0", "0.125": "0,125"} {
		if got := kgNumber(in); got != want {
			t.Errorf("kgNumber(%q) = %q, muốn %q", in, got, want)
		}
	}
	if got := likePattern(ptrStr(" 50%_a ")); got != `%50\%\_a%` {
		t.Errorf("likePattern = %q", got)
	}
}

func ptrStr(s string) *string { return &s }
