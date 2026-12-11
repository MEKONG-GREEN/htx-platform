package sales

import (
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

func TestMoneyIntRejectsMalformed(t *testing.T) {
	for _, s := range []string{"", "abc", "-5", "1.5", "1234567890123456"} {
		if _, err := moneyInt(s); err == nil {
			t.Errorf("moneyInt(%q) phải báo lỗi", s)
		}
	}
	if n, err := moneyInt("12400000"); err != nil || n != 12400000 {
		t.Fatalf("moneyInt hợp lệ: %d, %v", n, err)
	}
}

// Giá sai định dạng không được coi là 0 khi tính biến động giá.
func TestPriceTrendPropagatesMalformedPrice(t *testing.T) {
	if _, err := priceTrend(api.ByproductPrice{Price: "x"}, api.ByproductPrice{Price: "100"}); err == nil {
		t.Fatal("giá hiện tại sai phải báo lỗi")
	}
	if _, err := priceTrend(api.ByproductPrice{Price: "100"}, api.ByproductPrice{Price: ""}); err == nil {
		t.Fatal("giá lần trước sai phải báo lỗi")
	}
	if tr, err := priceTrend(api.ByproductPrice{Price: "200"}, api.ByproductPrice{Price: "100"}); err != nil || tr != api.PriceTrendUp {
		t.Fatalf("muốn tăng, nhận %v, %v", tr, err)
	}
}
