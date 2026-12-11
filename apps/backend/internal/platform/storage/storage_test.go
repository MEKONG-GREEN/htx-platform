package storage

import "testing"

// Ảnh nhận được khi báo đã tải: JPEG, không rỗng, không quá MaxPhotoBytes.
func TestValidPhoto(t *testing.T) {
	cases := []struct {
		size int64
		typ  string
		want bool
	}{
		{1 << 20, "image/jpeg", true},
		{MaxPhotoBytes, "image/jpeg", true},
		{MaxPhotoBytes + 1, "image/jpeg", false},
		{0, "image/jpeg", false},
		{1 << 20, "text/html", false},
		{1 << 20, "application/octet-stream", false},
		{1 << 20, "", false},
	}
	for _, c := range cases {
		if got := validPhoto(c.size, c.typ); got != c.want {
			t.Errorf("validPhoto(%d, %q) = %v, muốn %v", c.size, c.typ, got, c.want)
		}
	}
}
