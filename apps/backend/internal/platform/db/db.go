// Package db mở pool kết nối PostgreSQL và chạy migration.
package db

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // driver pgx5://
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/migrations"
)

// connectTimeout giới hạn lần thử kết nối đầu tiên lúc khởi động.
const connectTimeout = 10 * time.Second

// Connect mở pool và thử kết nối ngay; DB không tới được thì trả lỗi để tiến trình dừng (fail-closed).
// Lỗi không chứa URL vì URL có mật khẩu.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("db: API_DATABASE_URL không hợp lệ")
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: tạo pool: %w", err)
	}
	pingCtx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("db: không kết nối được %s/%s: %w", cfg.ConnConfig.Host, cfg.ConnConfig.Database, err)
	}
	return pool, nil
}

// Migrate áp các migration chưa chạy (chỉ tiến) và trả phiên bản sau cùng.
func Migrate(databaseURL string) (uint, error) {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return 0, fmt.Errorf("migrate: đọc tệp nhúng: %w", err)
	}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return 0, errors.New("migrate: API_DATABASE_URL không hợp lệ")
	}
	u.Scheme = "pgx5"
	m, err := migrate.NewWithSourceInstance("iofs", src, u.String())
	if err != nil {
		return 0, fmt.Errorf("migrate: kết nối %s: %w", u.Host, err)
	}
	defer func() { _, _ = m.Close() }()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return 0, fmt.Errorf("migrate: %w", err)
	}
	version, dirty, err := m.Version()
	if err != nil {
		return 0, fmt.Errorf("migrate: đọc phiên bản: %w", err)
	}
	if dirty {
		return version, fmt.Errorf("migrate: phiên bản %d đang dở (dirty), cần xử lý tay", version)
	}
	return version, nil
}
