package httpserver

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// RequestIDHeader là header mang mã request, trả lại cho client và ghi vào log.
const RequestIDHeader = "X-Request-Id"

const requestIDKey = "request_id"

var requestIDRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// requestID nhận mã request hợp lệ từ client (hoặc reverse proxy), không có thì sinh UUIDv7.
func requestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.GetHeader(RequestIDHeader)
		if !requestIDRe.MatchString(id) {
			id = uuid.Must(uuid.NewV7()).String()
		}
		c.Set(requestIDKey, id)
		c.Header(RequestIDHeader, id)
		c.Next()
	}
}

// RequestID trả mã request của context.
func RequestID(c *gin.Context) string {
	return c.GetString(requestIDKey)
}

// accessLog ghi một dòng mỗi request. Ghi mẫu route (/v1/staff/:id) thay cho đường dẫn thật và bỏ query,
// để không lọt mã, SĐT hay token vào log.
func accessLog(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		route := c.FullPath()
		if route == "" {
			route = "(không có route)"
		}
		status := c.Writer.Status()
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}
		logger.LogAttrs(c.Request.Context(), level, "http",
			slog.String("request_id", RequestID(c)),
			slog.String("method", c.Request.Method),
			slog.String("route", route),
			slog.Int("status", status),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	}
}

// recovery bắt panic: ghi log kèm stack, trả INTERNAL_ERROR không lộ chi tiết.
func recovery(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if v := recover(); v != nil {
				if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(v)
				}
				logger.ErrorContext(c.Request.Context(), "panic",
					slog.String("request_id", RequestID(c)),
					slog.String("panic", fmt.Sprint(v)),
					slog.String("stack", string(debug.Stack())),
				)
				status, body, _ := apperr.Response(apperr.New(shared.CodeInternalError))
				c.AbortWithStatusJSON(status, body)
			}
		}()
		c.Next()
	}
}

// writeErrors viết lỗi handler đẩy vào c.Error thành { code, message, details }; lỗi hệ thống ghi log.
func writeErrors(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 || c.Writer.Written() {
			return
		}
		err := c.Errors.Last().Err
		status, body, internal := apperr.Response(err)
		if body.Code == shared.CodeRateLimited && c.Writer.Header().Get(retryAfterHeader) == "" {
			c.Header(retryAfterHeader, retryAfterSeconds(defaultRetryAfter))
		}
		if internal {
			logger.ErrorContext(c.Request.Context(), "lỗi hệ thống",
				slog.String("request_id", RequestID(c)),
				slog.String("route", c.FullPath()),
				slog.Any("err", err),
			)
		}
		c.AbortWithStatusJSON(status, body)
	}
}

// Header client được gửi khi gọi API từ trình duyệt.
var corsAllowHeaders = strings.Join([]string{"Authorization", "Content-Type", "Idempotency-Key", "X-Htx-Id", RequestIDHeader}, ", ")

// cors chỉ cho các origin khai báo trong API_CORS_ORIGINS; không cho cookie đi kèm (API dùng Bearer token).
// Preflight trả 204 ngay; origin lạ không nhận header CORS nên trình duyệt chặn.
func cors(origins []string) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		allowed := origin != "" && slices.Contains(origins, origin)
		if origin != "" {
			c.Writer.Header().Add("Vary", "Origin")
		}
		if allowed {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Expose-Headers", RequestIDHeader)
		}
		if c.Request.Method == http.MethodOptions && c.GetHeader("Access-Control-Request-Method") != "" {
			if allowed {
				c.Header("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE")
				c.Header("Access-Control-Allow-Headers", corsAllowHeaders)
				c.Header("Access-Control-Max-Age", "600")
			}
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// bodyLimit giới hạn body; đọc quá giới hạn thì bước decode JSON báo lỗi.
func bodyLimit(n int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, n)
		}
		c.Next()
	}
}
