// Lệnh seed tạo tài khoản quản trị đầu tiên và (tùy chọn) dữ liệu mẫu, rồi thoát. Chạy sau migrate, trước api.
// Chạy lại nhiều lần an toàn: chỉ thêm cái chưa có, không ghi đè mật khẩu hay dữ liệu đã sửa.
//
//	BOOTSTRAP_ADMIN_PHONE, BOOTSTRAP_ADMIN_PASSWORD (≥ 10 ký tự), BOOTSTRAP_ADMIN_NAME, BOOTSTRAP_ADMIN_EMAIL: admin
//	đầu tiên; thiếu SĐT thì bỏ qua.
//	Luôn nạp danh mục đơn vị hành chính 2025 kèm theo (internal/admunit), chỉ thêm hoặc cập nhật.
//	SEED_DEMO=true: thêm 2 HTX, 4 tài khoản, 4 hồ sơ Cán bộ HTX mẫu; SEED_PASSWORD là mật khẩu chung của tài khoản mẫu
//	(máy dev mặc định Htx@2026, production bắt buộc đặt).
package main

import (
	"context"
	"errors"
	"fmt"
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
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/seed"
)

// devSeedPassword là mật khẩu tài khoản mẫu trên máy dev, giữ như bản NestJS.
const devSeedPassword = "Htx@2026"

func main() {
	if err := run(); err != nil {
		slog.Error("seed lỗi", "err", err)
		os.Exit(1)
	}
}

func run() error {
	envFile, err := config.LoadDotEnv()
	if err != nil {
		return fmt.Errorf("đọc .env: %w", err)
	}
	cfg, err := config.LoadBase(os.Getenv)
	if err != nil {
		return fmt.Errorf("cấu hình: %w", err)
	}
	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.Env)
	slog.SetDefault(logger)
	if envFile != "" {
		logger.Info("đã nạp biến môi trường", "file", envFile)
	}

	adminPhone := strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_PHONE"))
	adminPassword := os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")
	demo := strings.EqualFold(strings.TrimSpace(os.Getenv("SEED_DEMO")), "true")
	demoPassword := os.Getenv("SEED_PASSWORD")
	if demo && demoPassword == "" {
		if cfg.Env == config.EnvProduction {
			return errors.New("SEED_PASSWORD: bắt buộc khi SEED_DEMO=true và APP_ENV=production")
		}
		demoPassword = devSeedPassword
	}
	if adminPhone != "" && adminPassword == "" {
		return errors.New("BOOTSTRAP_ADMIN_PASSWORD: bắt buộc khi đặt BOOTSTRAP_ADMIN_PHONE")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if adminPhone == "" {
		logger.Info("bỏ qua tạo admin: chưa đặt BOOTSTRAP_ADMIN_PHONE")
	} else {
		created, err := seed.Admin(ctx, pool, seed.AdminInput{
			Phone:    adminPhone,
			Password: adminPassword,
			FullName: strings.TrimSpace(os.Getenv("BOOTSTRAP_ADMIN_NAME")),
			Email:    os.Getenv("BOOTSTRAP_ADMIN_EMAIL"),
		})
		if err != nil {
			return err
		}
		if created {
			logger.Info("đã tạo tài khoản admin")
		} else {
			logger.Info("tài khoản admin đã có, không thay đổi")
		}
	}

	units, err := admunit.Parse(strings.NewReader(admunit.Default))
	if err != nil {
		return err
	}
	adm, err := admunit.Import(ctx, pool, units, time.Now())
	if err != nil {
		return err
	}
	logger.Info("đã nạp ĐVHC", "tinh", adm.Provinces, "xa", adm.Communes, "them_moi", adm.Inserted, "cap_nhat", adm.Updated)

	if !demo {
		logger.Info("bỏ qua dữ liệu mẫu: SEED_DEMO khác true")
		return nil
	}
	sum, err := seed.Demo(ctx, pool, demoPassword)
	if err != nil {
		return err
	}
	logger.Info("đã thêm dữ liệu mẫu (bản ghi đã có được giữ nguyên)",
		"htx", sum.Htx, "tai_khoan", sum.Users, "membership", sum.Memberships, "ho_so_can_bo", sum.StaffProfiles,
		"vat_nuoi", sum.Livestock, "giong_vat_nuoi", sum.LivestockBreeds, "loai_may", sum.MachineTypes)
	return nil
}
