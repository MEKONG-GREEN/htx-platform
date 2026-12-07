//go:build integration

package db_test

import (
	"context"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

func TestMigrateFreshDatabaseIsIdempotent(t *testing.T) {
	url := pgtest.NewDatabase(t)
	v1, err := db.Migrate(url)
	if err != nil {
		t.Fatal(err)
	}
	if v1 == 0 {
		t.Fatal("phiên bản sau migration phải > 0")
	}
	v2, err := db.Migrate(url)
	if err != nil || v2 != v1 {
		t.Fatalf("chạy lại: %d, %v; muốn %d, nil", v2, err, v1)
	}

	pool, err := db.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	var n int
	if err := pool.QueryRow(context.Background(),
		`SELECT count(*) FROM information_schema.tables WHERE table_schema = 'public' AND table_name = ANY($1)`,
		[]string{"htx", "user", "membership", "staff_profile", "audit_log", "idempotency_record"}).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 6 {
		t.Errorf("thiếu bảng: thấy %d/6", n)
	}
}

func TestConnectFailsClosed(t *testing.T) {
	if _, err := db.Connect(context.Background(), "postgresql://htx:sai@127.0.0.1:1/htx?connect_timeout=1"); err == nil {
		t.Fatal("DB không tới được phải trả lỗi")
	}
}
