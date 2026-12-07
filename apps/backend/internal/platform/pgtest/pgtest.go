//go:build integration

// Package pgtest tạo database PostgreSQL riêng cho mỗi test, xóa khi test xong.
//
// Cần TEST_DATABASE_URL trỏ tới Postgres có quyền CREATE DATABASE (CI: service postgis/postgis:17-3.5).
// Thiếu biến thì test báo lỗi, không SKIP âm thầm.
package pgtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// NewDatabase tạo database rỗng tên ngẫu nhiên và trả URL của nó; t.Cleanup xóa database.
func NewDatabase(t *testing.T) string {
	t.Helper()
	adminURL := os.Getenv("TEST_DATABASE_URL")
	if adminURL == "" {
		t.Fatal("thiếu TEST_DATABASE_URL (ví dụ postgresql://htx:htx@localhost:5432/htx_test): test DB không được bỏ qua")
	}
	u, err := url.Parse(adminURL)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL không hợp lệ")
	}

	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		t.Fatal(err)
	}
	name := "htx_t_" + hex.EncodeToString(buf)
	ident := pgx.Identifier{name}.Sanitize()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("kết nối TEST_DATABASE_URL: %v", err)
	}
	defer func() { _ = conn.Close(ctx) }()
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		t.Fatalf("tạo database test: %v", err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		conn, err := pgx.Connect(ctx, adminURL)
		if err != nil {
			t.Errorf("xóa database test %s: %v", name, err)
			return
		}
		defer func() { _ = conn.Close(ctx) }()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("xóa database test %s: %v", name, err)
		}
	})

	u.Path = "/" + name
	return u.String()
}
