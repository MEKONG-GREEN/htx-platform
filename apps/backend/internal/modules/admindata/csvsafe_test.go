package admindata

import "testing"

func TestCSVSafe(t *testing.T) {
	cases := map[string]string{
		"":                  "",
		"Urê":               "Urê",
		"=HYPERLINK(\"x\")": "'=HYPERLINK(\"x\")",
		"+1+cmd":            "'+1+cmd",
		"-2+3":              "'-2+3",
		"@SUM(A1)":          "'@SUM(A1)",
		"\t=1":              "'\t=1",
		"\r=1":              "'\r=1",
		"-12.5":             "-12.5",
		"+7":                "+7",
		"a=b":               "a=b",
		"-":                 "-",
		"+":                 "+",
		"+Inf":              "'+Inf",
		"-0x1p-2":           "'-0x1p-2",
		"+84 90 123 4567":   "'+84 90 123 4567",
		" =1":               " =1",
		"-.5":               "-.5",
		"-1.2.3":            "'-1.2.3",
		"--":                "'--",
	}
	for in, want := range cases {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, muốn %q", in, got, want)
		}
	}
}
