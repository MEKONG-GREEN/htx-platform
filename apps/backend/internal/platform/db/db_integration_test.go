//go:build integration

package db_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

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
		[]string{"htx", "user", "membership", "household", "audit_log", "idempotency_record"}).Scan(&n); err != nil {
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

// fingerprintSQL mô tả schema public thành các dòng so sánh được: kiểu enum, cột, ràng buộc, chỉ mục.
// Bỏ bảng sổ migration của từng công cụ (schema_migrations của golang-migrate, _prisma_migrations của Prisma).
const fingerprintSQL = `
SELECT 'type ' || t.typname || ' ' || string_agg(e.enumlabel, ',' ORDER BY e.enumsortorder)
  FROM pg_type t JOIN pg_enum e ON e.enumtypid = t.oid JOIN pg_namespace n ON n.oid = t.typnamespace
 WHERE n.nspname = 'public' GROUP BY t.typname
UNION ALL
SELECT 'col ' || c.relname || '.' || a.attname || ' ' || format_type(a.atttypid, a.atttypmod)
       || ' nn=' || a.attnotnull || ' def=' || coalesce(pg_get_expr(d.adbin, d.adrelid), '')
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
  JOIN pg_attribute a ON a.attrelid = c.oid
  LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
 WHERE n.nspname = 'public' AND c.relkind = 'r' AND a.attnum > 0 AND NOT a.attisdropped
   AND c.relname NOT IN ('schema_migrations', '_prisma_migrations')
UNION ALL
SELECT 'con ' || c.relname || ' ' || k.conname || ' ' || pg_get_constraintdef(k.oid)
  FROM pg_constraint k JOIN pg_class c ON c.oid = k.conrelid JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = 'public' AND c.relname NOT IN ('schema_migrations', '_prisma_migrations')
UNION ALL
SELECT 'idx ' || indexdef FROM pg_indexes
 WHERE schemaname = 'public' AND tablename NOT IN ('schema_migrations', '_prisma_migrations')
ORDER BY 1`

func fingerprint(t *testing.T, url string) []string {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close(ctx) }()
	rows, err := conn.Query(ctx, fingerprintSQL)
	if err != nil {
		t.Fatal(err)
	}
	lines, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return lines
}

// Migration đầu của Go là bản chụp schema bản NestJS: áp migration Prisma lên một DB, migration Go lên DB khác,
// hai schema phải giống hệt. Test này bỏ khi xóa packages/db (bước 6 của ADR 0007).
func TestSnapshotMatchesPrismaSchema(t *testing.T) {
	prismaFiles, err := filepath.Glob("../../../../../packages/db/prisma/migrations/*/migration.sql")
	if err != nil || len(prismaFiles) == 0 {
		t.Fatalf("không thấy migration Prisma: %v", err)
	}
	slices.Sort(prismaFiles)

	prismaURL := pgtest.NewDatabase(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, prismaURL)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range prismaFiles {
		sql, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("áp %s: %v", f, err)
		}
	}
	_ = conn.Close(ctx)

	goURL := pgtest.NewDatabase(t)
	if _, err := db.Migrate(goURL); err != nil {
		t.Fatal(err)
	}

	want, got := fingerprint(t, prismaURL), fingerprint(t, goURL)
	for _, l := range want {
		if !slices.Contains(got, l) {
			t.Errorf("Go thiếu: %s", l)
		}
	}
	for _, l := range got {
		if !slices.Contains(want, l) {
			t.Errorf("Go thừa: %s", l)
		}
	}
	if len(want) == 0 {
		t.Fatal("schema Prisma rỗng")
	}
}
