package admindata

import (
	"math/big"
	"testing"
	"time"
)

func TestNumberHelpers(t *testing.T) {
	if got := ymd(nil); got != "" {
		t.Errorf("ymd(nil) = %q", got)
	}
	d := time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)
	if got := ymd(&d); got != "2026-12-08" {
		t.Errorf("ymd = %q", got)
	}
	s := "x"
	if str(nil) != "" || str(&s) != "x" {
		t.Error("str sai")
	}
	for _, tc := range []struct{ a, b, want int }{{1, 4, 25}, {2, 3, 66}, {5, 0, 0}, {5, -1, 0}} {
		if got := pct(tc.a, tc.b); got != tc.want {
			t.Errorf("pct(%d, %d) = %d, muốn %d", tc.a, tc.b, got, tc.want)
		}
	}
	for _, tc := range []struct{ in, want string }{{"12.500", "12.5"}, {"khong-phai-so", "0"}, {"-0.0001", "0"}, {"3", "3"}} {
		if got := fmtQty(rat(tc.in)); got != tc.want {
			t.Errorf("fmtQty(rat(%q)) = %q, muốn %q", tc.in, got, tc.want)
		}
	}
	for _, tc := range []struct {
		a, b string
		want int
	}{{"10", "15", 66}, {"1", "0", 0}, {"15", "15", 100}} {
		if got := ratPct(rat(tc.a), rat(tc.b)); got != tc.want {
			t.Errorf("ratPct(%s, %s) = %d, muốn %d", tc.a, tc.b, got, tc.want)
		}
	}
	if ratPct(big.NewRat(1, 1), big.NewRat(-1, 1)) != 0 {
		t.Error("ratPct mẫu âm phải 0")
	}
}

func TestLivestockAmount(t *testing.T) {
	area, heads := "10.500", int64(25)
	for _, tc := range []struct {
		name       string
		area       *string
		heads      *int64
		wArea, wHd string
	}{
		{"vật nuôi", &area, &heads, "", "25"},
		{"cây trồng", &area, nil, "10.5", ""},
		{"không ghi diện tích", nil, nil, "", ""},
	} {
		a, h := livestockAmount(tc.area, tc.heads)
		if a != tc.wArea || h != tc.wHd {
			t.Errorf("%s: (%q, %q), muốn (%q, %q)", tc.name, a, h, tc.wArea, tc.wHd)
		}
	}
}

func TestWithHtxInitialisesCells(t *testing.T) {
	var r row
	withHtx(&r, "HTX Thử")
	if r.cells["htx_name"] != "HTX Thử" {
		t.Errorf("cells = %v", r.cells)
	}
	if !r.has("") || r.has("late") {
		t.Error("row.has sai")
	}
}

func TestNewDefaults(t *testing.T) {
	h := New(Deps{})
	s, ok := h.svc.(*service)
	if !ok || s.now == nil || s.logger == nil || s.dispatch == nil {
		t.Fatalf("New phải đặt mặc định: %+v", h.svc)
	}
	done := make(chan struct{})
	s.dispatch(func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("dispatch mặc định không chạy hàm")
	}
}
