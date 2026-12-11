package account

import (
	"testing"

	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

// hashPasswords băm song song nhưng giữ đúng thứ tự mật khẩu.
func TestHashPasswordsKeepsOrder(t *testing.T) {
	passwords := []string{"matkhau1A", "matkhau2B", "matkhau3C", "matkhau4D", "matkhau5E", "matkhau6F"}
	hashes, err := hashPasswords(passwords)
	if err != nil {
		t.Fatal(err)
	}
	if len(hashes) != len(passwords) {
		t.Fatalf("%d hash cho %d mật khẩu", len(hashes), len(passwords))
	}
	for i, pw := range passwords {
		ok, err := platformauth.VerifyPassword(hashes[i], pw)
		if err != nil || !ok {
			t.Errorf("hash %d không khớp mật khẩu %d: %v", i, i, err)
		}
	}
	if out, err := hashPasswords(nil); err != nil || len(out) != 0 {
		t.Errorf("không có mật khẩu: %v, %v", out, err)
	}
}
