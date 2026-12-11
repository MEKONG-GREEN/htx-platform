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

// Tạo tài khoản, hộ xã viên chỉ nhận SĐT di động thật đầu số; số toàn 0 hay đầu số lạ bị từ chối.
func TestValidMobile(t *testing.T) {
	for _, p := range []string{"0939117871", "0321234567", "0521234567", "0701234567", "0861234567", "0991234567"} {
		if !ValidMobile(p) {
			t.Errorf("%s phải hợp lệ", p)
		}
	}
	for _, p := range []string{"0000000000", "0123456789", "0211234567", "0411234567", "0611234567", "0311234567", "0801234567", "093911787", "09391178710"} {
		if ValidMobile(p) {
			t.Errorf("%s phải bị từ chối", p)
		}
	}
	if !ValidPhone("0000000000") {
		t.Error("đăng nhập vẫn nhận mọi SĐT 10 số bắt đầu bằng 0")
	}
}

func TestNormalizeEmailRejectsBadDomain(t *testing.T) {
	for _, e := range []string{"a@b", "a@b.c", "a@.vn", "a@b..vn", "a@-b.vn", "@b.vn", "a b@c.vn", "a@b@c.vn", "abc", "0", "a@b.1"} {
		if got, ok := NormalizeEmail(e); ok {
			t.Errorf("NormalizeEmail(%q) = %q, phải bị từ chối", e, got)
		}
	}
	for _, e := range []string{"an.nguyen@htx-tanphu.vn", "x+1@mail.co", "a_b@sub.domain.com"} {
		if _, ok := NormalizeEmail(e); !ok {
			t.Errorf("NormalizeEmail(%q) phải hợp lệ", e)
		}
	}
}
