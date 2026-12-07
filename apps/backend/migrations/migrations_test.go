package migrations_test

import (
	"io/fs"
	"regexp"
	"strings"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/migrations"
)

var nameRe = regexp.MustCompile(`^(\d{14})_[a-z0-9_]+\.(up|down)\.sql$`)

// Tên tệp đúng dạng của `migrate create -tz UTC`, mỗi phiên bản có đủ cặp up/down, và down để trống (forward-only).
func TestMigrationFiles(t *testing.T) {
	entries, err := fs.ReadDir(migrations.FS, ".")
	if err != nil {
		t.Fatal(err)
	}
	ups := map[string]string{}
	downs := map[string]string{}
	for _, e := range entries {
		m := nameRe.FindStringSubmatch(e.Name())
		if m == nil {
			t.Errorf("%s: tên sai dạng <YYYYMMDDHHMMSS>_<ten>.(up|down).sql", e.Name())
			continue
		}
		version, dir := m[1], m[2]
		target := ups
		if dir == "down" {
			target = downs
		}
		if prev, ok := target[version]; ok {
			t.Errorf("phiên bản %s trùng: %s và %s", version, prev, e.Name())
		}
		target[version] = e.Name()

		body, err := fs.ReadFile(migrations.FS, e.Name())
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case dir == "down" && strings.TrimSpace(string(body)) != "":
			t.Errorf("%s: migration chỉ tiến, tệp down phải để trống", e.Name())
		case dir == "up" && strings.TrimSpace(string(body)) == "":
			t.Errorf("%s: tệp up rỗng", e.Name())
		}
	}
	if len(ups) == 0 {
		t.Fatal("không có migration nào")
	}
	for v, name := range ups {
		if _, ok := downs[v]; !ok {
			t.Errorf("%s: thiếu tệp .down.sql (để trống) cùng phiên bản", name)
		}
	}
	for v, name := range downs {
		if _, ok := ups[v]; !ok {
			t.Errorf("%s: thiếu tệp .up.sql cùng phiên bản", name)
		}
	}
}
