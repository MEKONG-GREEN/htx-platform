package textfold

import "testing"

func TestFold(t *testing.T) {
	for in, want := range map[string]string{
		"Giống Lúa Đài Thơm 8":       "giong lua dai thom 8",
		"PHÂN BÓN, ƯƠM, NGHĨA, THỦY": "phan bon, uom, nghia, thuy",
		"Gio\u0302\u0301ng":          "giong",
		"DV-2026_0001":               "dv-2026_0001",
		"":                           "",
	} {
		if got := Fold(in); got != want {
			t.Errorf("Fold(%q) = %q, muốn %q", in, got, want)
		}
	}
}
