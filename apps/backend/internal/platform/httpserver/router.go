// Package httpserver dựng router gin với middleware chung: mã request, log truy cập, bắt panic, CORS,
// giới hạn kích thước body và viết lỗi dạng { code, message, details }.
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// maxBodyBytes giới hạn body JSON. Ảnh, tệp tải thẳng lên S3 bằng link ký sẵn, không đi qua API.
const maxBodyBytes = 1 << 20

// Options cấu hình router.
type Options struct {
	Logger      *slog.Logger
	CORSOrigins []string
	// TrustedProxies là IP/CIDR của reverse proxy được tin X-Forwarded-For (API_TRUSTED_PROXIES); rỗng là không tin
	// ai, IP client là địa chỉ kết nối.
	TrustedProxies []string
	// RateLimits là giới hạn theo IP; rỗng là không giới hạn (test). cmd/api truyền DefaultRateLimits().
	RateLimits []RateLimit
}

// NewRouter trả router có middleware chung; module tự đăng ký route của mình lên đó.
// Gọi gin.SetMode trước (ở main) để tắt log debug của gin.
func NewRouter(opts Options) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = false
	r.ContextWithFallback = true
	// Chỉ tin X-Forwarded-For từ proxy khai báo; không khai thì không tin ai (client tự ghi header để né giới hạn).
	// Cấu hình đã kiểm lúc khởi động (config.LoadAPI), sai ở đây là lỗi lập trình.
	if err := r.SetTrustedProxies(opts.TrustedProxies); err != nil {
		panic(fmt.Sprintf("httpserver: TrustedProxies không hợp lệ: %v", err))
	}

	r.Use(
		requestID(),
		accessLog(opts.Logger),
		recovery(opts.Logger),
		cors(opts.CORSOrigins),
		bodyLimit(maxBodyBytes),
		writeErrors(opts.Logger),
		rateLimitByIP(opts.RateLimits),
	)
	r.NoRoute(func(c *gin.Context) {
		_ = c.Error(apperr.New(shared.CodeNotFound))
	})
	return r
}

// NewServer bọc router trong http.Server có timeout, chống client giữ kết nối treo.
func NewServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
}
