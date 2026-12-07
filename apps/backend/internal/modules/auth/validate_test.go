package auth

import "testing"

func TestParseLogin(t *testing.T) {
	tests := []struct {
		in    string
		want  loginID
		valid bool
	}{
		{"0939 117 871", loginID{phone: "0939117871"}, true},
		{"+84 939.117-871", loginID{phone: "0939117871"}, true},
		{"  Can.Bo@Example.VN ", loginID{email: "can.bo@example.vn"}, true},
		{"123", loginID{phone: "123"}, false},
		{"a@", loginID{}, false},
		{"Tên <a@b.vn>", loginID{}, false},
	}
	for _, tt := range tests {
		got, ok := parseLogin(tt.in)
		if ok != tt.valid || (ok && got != tt.want) {
			t.Errorf("parseLogin(%q) = %+v %v", tt.in, got, ok)
		}
	}
}

func TestCheckNewPassword(t *testing.T) {
	for pw, valid := range map[string]bool{
		"abc12345": true, "MậtKhẩu9": true, "abcdefgh": false, "12345678": false, "ab12": false,
	} {
		if got := len(checkNewPassword("newPassword", pw)) == 0; got != valid {
			t.Errorf("%q: hợp lệ = %v, muốn %v", pw, got, valid)
		}
	}
}
