// Lệnh migrate áp các migration chưa chạy (chỉ tiến) rồi thoát. Deploy chạy lệnh này trước khi bật api mới.
package main

import (
	"log/slog"
	"os"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/logging"
)

func main() {
	// Máy dev: nạp .env ở gốc repo (biến có sẵn được ưu tiên). Container không có .env thì bỏ qua.
	envFile, err := config.LoadDotEnv()
	if err != nil {
		slog.Error("đọc .env", "err", err)
		os.Exit(1)
	}
	cfg, err := config.LoadBase(os.Getenv)
	if err != nil {
		slog.Error("cấu hình", "err", err)
		os.Exit(1)
	}
	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.Env)
	if envFile != "" {
		logger.Info("đã nạp biến môi trường", "file", envFile)
	}
	version, err := db.Migrate(cfg.DatabaseURL)
	if err != nil {
		logger.Error("migration lỗi", "err", err)
		os.Exit(1)
	}
	logger.Info("migration xong", "version", version)
}
