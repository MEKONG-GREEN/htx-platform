// Package httpserver dựng router gin với middleware chung: mã request, log truy cập, bắt panic, CORS,
// giới hạn kích thước body và viết lỗi dạng { code, message, details }.
package httpserver

import (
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
}

// NewRouter trả router có middleware chung; module tự đăng ký route của mình lên đó.
// Gọi gin.SetMode trước (ở main) để tắt log debug của gin.
func NewRouter(opts Options) *gin.Engine {
	r := gin.New()
	r.HandleMethodNotAllowed = false
	r.ContextWithFallback = true
	// Không tin X-Forwarded-For từ client; reverse proxy phía trước tự ghi log IP.
	_ = r.SetTrustedProxies(nil)

	r.Use(
		requestID(),
		accessLog(opts.Logger),
		recovery(opts.Logger),
		cors(opts.CORSOrigins),
		bodyLimit(maxBodyBytes),
		writeErrors(opts.Logger),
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
