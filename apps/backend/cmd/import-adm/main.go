// Lệnh import-adm nạp danh mục đơn vị hành chính (tỉnh, xã) rồi thoát. Không có tham số thì nạp tệp 2025 kèm
// theo bản phát hành; -file nạp tệp CSV mới cùng mẫu cột (xuất từ Excel bằng "CSV UTF-8"). Chạy lại an toàn: thêm
// mã mới, cập nhật mã đã có, không xóa mã nào.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/admunit"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/logging"
)

func main() {
	if err := run(); err != nil {
		slog.Error("nạp ĐVHC lỗi", "err", err)
		os.Exit(1)
	}
}

func run() error {
	file := flag.String("file", "", "tệp CSV (UTF-8) cùng mẫu cột Danh-muc-DVHC; bỏ trống là tệp 2025 kèm theo")
	flag.Parse()

	if _, err := config.LoadDotEnv(); err != nil {
		return fmt.Errorf("đọc .env: %w", err)
	}
	cfg, err := config.LoadBase(os.Getenv)
	if err != nil {
		return fmt.Errorf("cấu hình: %w", err)
	}
	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.Env)
	slog.SetDefault(logger)

	var src io.Reader = strings.NewReader(admunit.Default)
	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			return fmt.Errorf("mở tệp: %w", err)
		}
		defer func() { _ = f.Close() }()
		src = f
	}
	units, err := admunit.Parse(src)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	sum, err := admunit.Import(ctx, pool, units, time.Now())
	if err != nil {
		return err
	}
	logger.Info("đã nạp ĐVHC", "tinh", sum.Provinces, "xa", sum.Communes, "them_moi", sum.Inserted, "cap_nhat", sum.Updated)
	return nil
}
