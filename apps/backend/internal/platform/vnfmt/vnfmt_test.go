package vnfmt

import "testing"

func TestInt(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{
		{0, "0"}, {7, "7"}, {999, "999"}, {1000, "1.000"}, {7500, "7.500"}, {1800000, "1.800.000"},
		{-5000, "-5.000"}, {-123, "-123"}, {-123456, "-123.456"},
		{9223372036854775807, "9.223.372.036.854.775.807"}, {-9223372036854775808, "-9.223.372.036.854.775.808"},
	}
	for _, c := range cases {
		if got := Int(c.in); got != c.want {
			t.Errorf("Int(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestVND(t *testing.T) {
	cases := []struct {
		in   int64
		want string
	}{{12400000, "12.400.000 đ"}, {0, "0 đ"}, {-5000, "-5.000 đ"}}
	for _, c := range cases {
		if got := VND(c.in); got != c.want {
			t.Errorf("VND(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestMoneyCell(t *testing.T) {
	cases := []struct {
		in   string
		want any
	}{{"12400000", int64(12400000)}, {"-5000", int64(-5000)}, {"0", int64(0)}, {"", ""}, {"1.5", "1.5"}}
	for _, c := range cases {
		if got := MoneyCell(c.in); got != c.want {
			t.Errorf("MoneyCell(%q) = %#v, want %#v", c.in, got, c.want)
		}
	}
}
