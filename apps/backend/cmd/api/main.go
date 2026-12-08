// Lệnh api chạy HTTP API. Cấu hình qua biến môi trường (internal/platform/config); migration chạy riêng bằng
// cmd/migrate trước khi bật api.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/account"
	authmodule "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/health"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/logging"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// shutdownTimeout là thời gian chờ request đang chạy xong khi nhận SIGTERM.
const shutdownTimeout = 15 * time.Second

func main() {
	// `api healthcheck`: lệnh kiểm sống cho Docker HEALTHCHECK (image distroless không có curl, shell).
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		slog.Error("api dừng", "err", err)
		os.Exit(1)
	}
}

func run() error {
	// Máy dev: nạp .env ở gốc repo (biến có sẵn được ưu tiên). Container không có .env thì bỏ qua.
	envFile, err := config.LoadDotEnv()
	if err != nil {
		return fmt.Errorf("đọc .env: %w", err)
	}
	cfg, err := config.LoadAPI(os.Getenv)
	if err != nil {
		return fmt.Errorf("cấu hình: %w", err)
	}
	logger := logging.New(os.Stdout, cfg.LogLevel, cfg.Env)
	slog.SetDefault(logger)
	if envFile != "" {
		logger.Info("đã nạp biến môi trường", "file", envFile)
	}
	if cfg.Env != config.EnvDevelopment {
		gin.SetMode(gin.ReleaseMode)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	router := httpserver.NewRouter(httpserver.Options{Logger: logger, CORSOrigins: cfg.CORSOrigins})
	health.New(pool).Register(router)

	tokens, err := auth.NewTokens(cfg.Auth.JWTSecret, cfg.Auth.AccessTTL, cfg.Auth.RefreshTTL)
	if err != nil {
		return err
	}
	mailer, err := mail.NewSMTP(cfg.Mail)
	if err != nil {
		return err
	}
	if !mailer.Enabled() {
		logger.Warn("chưa cấu hình SMTP_HOST: tắt gửi email, quên mật khẩu trả EMAIL_UNAVAILABLE")
	}
	authHandler, err := authmodule.New(authmodule.Deps{
		Pool: pool, Tokens: tokens, Mailer: mailer, Logger: logger, Secret: cfg.Auth.JWTSecret,
	})
	if err != nil {
		return err
	}
	authHandler.Register(router)
	// Danh mục dùng chung: ghi chỉ cho Admin nền tảng, đọc cho mọi tài khoản đã đăng nhập (ADR 0010).
	requireUser, requireAdmin := auth.RequireUser(tokens), access.NewGuard(pool).RequirePlatformAdmin()
	catalog.New(pool, nil).Register(router, requireUser, requireAdmin)
	// HTX, module và tài khoản: chỉ Admin nền tảng (ADR 0011).
	htxHandler := htx.New(pool, nil)
	htxHandler.Register(router, requireUser, requireAdmin)
	account.New(account.Deps{Pool: pool, Htx: htxHandler.Service(), Mailer: mailer, Logger: logger}).
		Register(router, requireUser, requireAdmin)
	// Module nghiệp vụ đăng ký route sau auth.RequireUser(tokens) và access.NewGuard(pool).Require(module, mức).

	srv := httpserver.NewServer(fmt.Sprintf(":%d", cfg.Port), router)
	errc := make(chan error, 1)
	go func() {
		logger.Info("api sẵn sàng", "port", cfg.Port, "env", cfg.Env)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	logger.Info("đang dừng api")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// healthcheck gọi /health của chính tiến trình api trong container; trả 0 khi status là ok (DB sống).
// URL cố định, cổng API_PORT chỉ dùng để quay số tới 127.0.0.1: lệnh không gọi được máy khác.
func healthcheck() int {
	port := "4000"
	if v := os.Getenv("API_PORT"); v != "" {
		if n, err := strconv.ParseUint(v, 10, 16); err != nil || n == 0 {
			return 1
		}
		port = v
	}
	var dialer net.Dialer
	client := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, net.JoinHostPort("127.0.0.1", port))
		},
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://api/health", nil)
	if err != nil {
		return 1
	}
	res, err := client.Do(req)
	if err != nil {
		return 1
	}
	defer func() { _ = res.Body.Close() }()
	var body api.HealthStatus
	if res.StatusCode != http.StatusOK || json.NewDecoder(res.Body).Decode(&body) != nil || body.Status != api.HealthStatusStatusOk {
		return 1
	}
	return 0
}
