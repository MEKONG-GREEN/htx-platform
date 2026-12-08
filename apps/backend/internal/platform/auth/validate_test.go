package auth

import "testing"

func TestRandomPasswordMeetsRules(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		pw, err := RandomPassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(pw) != 10 || len(CheckNewPassword("p", pw)) > 0 {
			t.Fatalf("%q không đạt quy tắc mật khẩu", pw)
		}
		seen[pw] = true
	}
	if len(seen) < 200 {
		t.Error("mật khẩu ngẫu nhiên bị trùng")
	}
}

func TestPhoneAndEmail(t *testing.T) {
	if p := NormalizePhone("+84 939.117-871"); p != "0939117871" || !ValidPhone(p) {
		t.Errorf("NormalizePhone = %q", p)
	}
	if ValidPhone("093911787") {
		t.Error("9 số vẫn hợp lệ")
	}
	if e, ok := NormalizeEmail(" A@B.vn "); !ok || e != "a@b.vn" {
		t.Errorf("NormalizeEmail = %q %v", e, ok)
	}
}
