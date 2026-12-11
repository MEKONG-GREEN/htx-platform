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
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/account"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/admindata"
	authmodule "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/health"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/home"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/linking"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/qr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/report"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/sales"
	servicemod "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/service"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/staff"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/task"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/weather"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/logging"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/storage"
)

// shutdownTimeout là thời gian chờ request đang chạy xong khi nhận SIGTERM.
const shutdownTimeout = 15 * time.Second

// reminderEvery là chu kỳ job nhắc việc trước hạn và báo quá hạn (G7-10).
const reminderEvery = 15 * time.Minute

// idempotencyPurgeEvery là chu kỳ dọn bản ghi Idempotency-Key quá hạn giữ.
const idempotencyPurgeEvery = time.Hour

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

	// Giới hạn request theo IP cho đăng nhập, quên mật khẩu, trang công khai (H6); IP lấy qua proxy tin cậy.
	router := httpserver.NewRouter(httpserver.Options{
		Logger: logger, CORSOrigins: cfg.CORSOrigins,
		TrustedProxies: cfg.TrustedProxies, RateLimits: httpserver.DefaultRateLimits(),
	})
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
		AccountRateLimit: true,
	})
	if err != nil {
		return err
	}
	authHandler.Register(router)
	// Danh mục dùng chung: ghi chỉ cho Admin nền tảng, đọc cho mọi tài khoản đã đăng nhập (ADR 0010).
	idemStore := idempotency.NewStore(pool)
	guard, idem := access.NewGuard(pool), idemStore.Require()
	// Dọn mã chống gửi trùng quá hạn mỗi giờ; giữ ít nhất bằng hạn refresh token để máy offline gửi lại vẫn được trả lại.
	go idemStore.RunPurge(ctx, idempotencyPurgeEvery, max(idempotency.Retention, cfg.Auth.RefreshTTL), logger)
	requireUser, requireAdmin := auth.RequireUser(tokens), guard.RequirePlatformAdmin()
	authHandler.RegisterMe(router, idem)
	catalogHandler := catalog.New(pool, nil)
	catalogHandler.Register(router, requireUser, requireAdmin)
	// HTX, module và tài khoản: Admin nền tảng (ADR 0011). Hồ sơ HTX tự khai: thành viên HTX (FN-12).
	htxHandler := htx.New(pool, nil)
	htxHandler.Register(router, requireUser, requireAdmin)
	memberView, memberEdit := guard.RequireMember(shared.LevelView), guard.RequireMember(shared.LevelEdit)
	htxHandler.RegisterProfile(router, requireUser, htx.HtxGuards{
		View: memberView, Edit: memberEdit, AcceptTerms: guard.RequireManagerBeforeTerms(), Idempotency: idem,
	})
	// Nền tảng trên app (FN-28, FN-29): trang chủ, thông báo, thời tiết.
	notifications := notification.New(pool, nil)
	notifications.Register(router, requireUser, memberView, idem)
	home.New(authHandler.Service(), htxHandler.Service(), notifications.Service()).Register(router, requireUser, memberView)
	var weatherProvider weather.Provider
	switch cfg.WeatherProvider {
	case config.WeatherOpenMeteo:
		weatherProvider = weather.NewOpenMeteo()
		logger.Warn("WEATHER_PROVIDER=openmeteo: Open-Meteo gói miễn phí, chỉ để thử nghiệm")
	case config.WeatherMock:
		weatherProvider = weather.MockProvider{}
		logger.Warn("WEATHER_PROVIDER=mock: thời tiết là số liệu giả")
	default:
		logger.Warn("chưa cấu hình WEATHER_PROVIDER: thời tiết chỉ trả bản đã lưu hoặc WEATHER_UNAVAILABLE")
	}
	weather.New(pool, htxHandler.Service(), weatherProvider, logger, nil).Register(router, requireUser, memberView)
	// Module nghiệp vụ đăng ký route sau auth.RequireUser(tokens) và access.NewGuard(pool).Require(module, mức).
	// Sản xuất (FN-14..16): kế hoạch, nhật ký, sản lượng; ảnh nhật ký lên kho S3/MinIO.
	var (
		photos production.Storage
		// files: kho ảnh kèm ghi, đọc trực tiếp cho ảnh chữ ký hợp đồng (G6-24). Để nil interface khi chưa cấu hình.
		files sales.Storage
	)
	if cfg.Storage.Enabled() {
		s3, err := storage.New(cfg.Storage)
		if err != nil {
			return err
		}
		photos, files = s3, s3
	} else {
		logger.Warn("chưa cấu hình S3_ENDPOINT: ảnh nhật ký chỉ khai báo, tải lên trả PHOTO_STORAGE_UNAVAILABLE")
	}
	productionHandler := production.New(production.Deps{Pool: pool, Catalog: catalogHandler.Service(), Htx: htxHandler.Service(),
		Storage: photos, Stocktakes: inventory.StocktakeChecker(pool)})
	productionHandler.Register(router, requireUser, production.Guards{
		PlanView: guard.Require(shared.ModulePlan, shared.LevelView), PlanEdit: guard.Require(shared.ModulePlan, shared.LevelEdit),
		DiaryView: guard.Require(shared.ModuleDiary, shared.LevelView), DiaryEdit: guard.Require(shared.ModuleDiary, shared.LevelEdit),
		Idempotency: idem,
	})
	// Cán bộ HTX (FN-13) và kho vật tư (FN-17..19); ảnh hóa đơn dùng chung kho ảnh.
	staffHandler := staff.New(staff.Deps{Pool: pool, Htx: htxHandler.Service(), Plans: productionHandler.Service()})
	staffHandler.Register(router, requireUser, staff.Guards{
		View: guard.Require(shared.ModuleStaff, shared.LevelView), Edit: guard.Require(shared.ModuleStaff, shared.LevelEdit), Idempotency: idem,
	})
	// Công nợ cán bộ gồm cả dịch vụ thuê máy (FN-20 BR-03); module dịch vụ lại gọi kho khi bán vật tư (G6-05) nên nối qua
	// lớp trung gian.
	debts := &serviceDebts{}
	inventoryHandler := inventory.New(inventory.Deps{Pool: pool, Catalog: catalogHandler.Service(), Htx: htxHandler.Service(),
		Staff: staffHandler.Service(), Plans: productionHandler.Service(), Storage: photos, Services: debts})
	inventoryHandler.Register(router, requireUser, inventory.Guards{
		View: guard.Require(shared.ModuleInventory, shared.LevelView), Edit: guard.Require(shared.ModuleInventory, shared.LevelEdit),
		Idempotency: idem,
	})
	// Dịch vụ và báo cáo máy (FN-20).
	serviceHandler := servicemod.New(servicemod.Deps{Pool: pool, Catalog: servicemod.FromCatalog(catalogHandler.Service()),
		Staff: staffHandler.Service(), Stock: inventoryHandler.Service(), Seasons: productionHandler.Service()})
	debts.target = serviceHandler.Service()
	serviceHandler.Register(router, requireUser, servicemod.Guards{
		View: guard.Require(shared.ModuleService, shared.LevelView), Edit: guard.Require(shared.ModuleService, shared.LevelEdit),
		Idempotency: idem,
	})
	// Kinh doanh (FN-21, 23, 24) và Xác thực QR (FN-22). Module QR cần hợp đồng, hợp đồng cần biết đã có QR: dựng QR
	// trước rồi nối hợp đồng vào sau. Trang bên mua ký và trang truy xuất không cần đăng nhập.
	qrHandler := qr.New(qr.Deps{Pool: pool, Plans: productionHandler.Service(), Htx: htxHandler.Service(), Storage: photos,
		WebURL: cfg.PublicWebURL})
	salesHandler := sales.New(sales.Deps{Pool: pool, Plans: productionHandler.Service(), Catalog: catalogHandler.Service(),
		Htx: htxHandler.Service(), Notify: notifications.Service(), Mailer: mailer, Storage: files,
		Qr: qrHandler.Service(), Logger: logger, Secret: cfg.Auth.JWTSecret, WebURL: cfg.PublicWebURL})
	qrHandler.SetContracts(salesHandler.Service())
	salesHandler.Register(router, requireUser, sales.Guards{
		View: guard.Require(shared.ModuleSales, shared.LevelView), Edit: guard.Require(shared.ModuleSales, shared.LevelEdit),
		Idempotency: idem,
	})
	salesHandler.RegisterPublic(router)
	qrHandler.Register(router, requireUser, qr.Guards{
		View: guard.Require(shared.ModuleQr, shared.LevelView), Edit: guard.Require(shared.ModuleQr, shared.LevelEdit), Idempotency: idem,
	})
	qrHandler.RegisterPublic(router)
	// Báo cáo HTX (FN-30): chỉ đọc; "Gửi nhắc lại" tạo thông báo cho Cán bộ HTX.
	report.New(report.Deps{Pool: pool, Seasons: productionHandler.Service(), Straw: salesHandler.Service()}).
		Register(router, requireUser, report.Guards{View: guard.Require(shared.ModuleReport, shared.LevelView)})
	// Công việc (FN-25): người nhận việc không cần quyền module (RequireModuleMember); job nhắc hạn, quá hạn (G7-10).
	taskHandler := task.New(task.Deps{Pool: pool, Plans: productionHandler.Service(),
		Notify: notifications.Service(), Storage: photos, Logger: logger})
	taskHandler.Register(router, requireUser, task.Guards{
		View: guard.Require(shared.ModuleTask, shared.LevelView), Edit: guard.Require(shared.ModuleTask, shared.LevelEdit),
		MemberView: guard.RequireModuleMember(shared.ModuleTask, shared.LevelView),
		MemberEdit: guard.RequireModuleMember(shared.ModuleTask, shared.LevelEdit), Idempotency: idem,
	})
	go task.RunReminders(ctx, taskHandler.Service(), reminderEvery, func(err error) {
		logger.Error("job nhắc việc thất bại", "err", err)
	})
	// Liên kết HTX (FN-26, FN-27); tài khoản Admin dùng quyền "Được xem dữ liệu của HTX" (FN-07 B4) của module này.
	linkingHandler := linking.New(linking.Deps{Pool: pool, Managers: htxHandler.Service(), Plans: productionHandler.Service(),
		Materials: inventoryHandler.Service(), Sales: salesHandler.Service(), Lots: qrHandler.Service(),
		Notify: notifications.Service(), Logger: logger, WebURL: cfg.PublicWebURL})
	linkingHandler.Register(router, requireUser, linking.Guards{
		View: guard.Require(shared.ModuleLinking, shared.LevelView), Edit: guard.Require(shared.ModuleLinking, shared.LevelEdit),
		Idempotency: idem, Admin: requireAdmin,
	})
	account.New(account.Deps{Pool: pool, Htx: htxHandler.Service(), Links: linkingHandler.Service(), Mailer: mailer, Logger: logger}).
		Register(router, requireUser, requireAdmin)
	// Dữ liệu theo module mọi HTX (FN-31), bảng điều khiển (FN-32), góp ý quy trình: chỉ Admin nền tảng.
	admindata.New(admindata.Deps{Pool: pool, Seasons: productionHandler.Service(), Notify: notifications.Service(), Mailer: mailer,
		Files: photos, Logger: logger}).Register(router, requireUser, requireAdmin)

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

// serviceDebts nối inventory.ServiceDebts tới module dịch vụ dựng sau.
type serviceDebts struct {
	target interface {
		StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error)
	}
}

func (d *serviceDebts) StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error) {
	return d.target.StaffDebts(ctx, htxID, staffID)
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
