//go:build integration

package admunit_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/admunit"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

func TestImportIsIdempotentAndUpdates(t *testing.T) {
	url := pgtest.NewDatabase(t)
	if _, err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

	units, err := admunit.Parse(strings.NewReader(admunit.Default))
	if err != nil {
		t.Fatal(err)
	}
	first, err := admunit.Import(ctx, pool, units, now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Inserted != 3355 || first.Updated != 0 {
		t.Errorf("lần đầu: %+v", first)
	}
	again, err := admunit.Import(ctx, pool, units, now)
	if err != nil || again.Inserted != 0 || again.Updated != 0 {
		t.Errorf("chạy lại: %+v %v", again, err)
	}

	// Tệp mới đổi tên một xã và cho xã đó hết hiệu lực: cập nhật, không xóa.
	for i := range units {
		if units[i].Code == "00004" {
			exp := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
			units[i].Name, units[i].ExpiredOn = "Phường Ba Đình mới", &exp
		}
	}
	changed, err := admunit.Import(ctx, pool, units, now)
	if err != nil || changed.Updated != 1 || changed.Inserted != 0 {
		t.Errorf("cập nhật: %+v %v", changed, err)
	}
	var provinces, communes int
	if err := pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE level = 'province'), count(*) FILTER (WHERE level = 'commune') FROM adm_unit`).
		Scan(&provinces, &communes); err != nil || provinces != 34 || communes != 3321 {
		t.Errorf("tỉnh %d, xã %d, %v", provinces, communes, err)
	}
}
