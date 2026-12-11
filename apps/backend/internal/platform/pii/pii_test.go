package pii

import "testing"

func TestMaskPhone(t *testing.T) {
	cases := map[string]string{
		"0901234567":   "090****567",
		"079123456789": "079******789",
		"123456":       "******",
		"":             "",
	}
	for in, want := range cases {
		if got := MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%q) = %q, muốn %q", in, got, want)
		}
	}
	if got := MaskCitizenID("079123456789"); got != "079******789" {
		t.Errorf("MaskCitizenID = %q", got)
	}
}
