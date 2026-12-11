package httpserver_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
)

func limitedRouter(t *testing.T, trusted []string) *gin.Engine {
	t.Helper()
	r := httpserver.NewRouter(httpserver.Options{
		Logger:         slog.New(slog.NewJSONHandler(io.Discard, nil)),
		TrustedProxies: trusted,
		RateLimits: []httpserver.RateLimit{
			{RoutePrefix: "/v1/auth/login", Limit: 2, Window: time.Minute},
			{RoutePrefix: "/v1/public/", Limit: 3, Window: time.Minute},
		},
	})
	ok := func(c *gin.Context) { c.Status(http.StatusNoContent) }
	r.POST("/v1/auth/login", ok)
	r.GET("/v1/public/trace/:code", ok)
	r.GET("/v1/other", ok)
	r.GET("/v1/slow", func(c *gin.Context) { _ = c.Error(apperr.New(shared.CodeRateLimited)) })
	return r
}

func request(method, path, remote string) *http.Request {
	req := httptest.NewRequest(method, path, nil)
	req.RemoteAddr = remote
	return req
}

func TestRateLimitPerIPReturns429WithRetryAfter(t *testing.T) {
	r := limitedRouter(t, nil)
	for i := range 2 {
		if w := do(r, request(http.MethodPost, "/v1/auth/login", "203.0.113.1:1000")); w.Code != http.StatusNoContent {
			t.Fatalf("lần %d: %d", i+1, w.Code)
		}
	}
	w := do(r, request(http.MethodPost, "/v1/auth/login", "203.0.113.1:1001"))
	if w.Code != http.StatusTooManyRequests || decode(t, w).Code != shared.CodeRateLimited {
		t.Fatalf("lần 3: %d %s", w.Code, w.Body.String())
	}
	if s, err := strconv.Atoi(w.Header().Get("Retry-After")); err != nil || s < 1 || s > 60 {
		t.Errorf("Retry-After = %q", w.Header().Get("Retry-After"))
	}
	// IP khác không bị ảnh hưởng; route không có giới hạn không bị chặn.
	if w := do(r, request(http.MethodPost, "/v1/auth/login", "203.0.113.2:1000")); w.Code != http.StatusNoContent {
		t.Errorf("IP khác: %d", w.Code)
	}
	for range 5 {
		if w := do(r, request(http.MethodGet, "/v1/other", "203.0.113.1:1000")); w.Code != http.StatusNoContent {
			t.Fatalf("route không giới hạn: %d", w.Code)
		}
	}
}

func TestRateLimitRulesAreSeparate(t *testing.T) {
	r := limitedRouter(t, nil)
	do(r, request(http.MethodPost, "/v1/auth/login", "203.0.113.1:1"))
	do(r, request(http.MethodPost, "/v1/auth/login", "203.0.113.1:1"))
	// Hết lượt đăng nhập nhưng trang công khai vẫn còn lượt riêng, tính theo mẫu route (mọi mã chung một giới hạn).
	for i, code := range []string{"a", "b", "c"} {
		if w := do(r, request(http.MethodGet, "/v1/public/trace/"+code, "203.0.113.1:1")); w.Code != http.StatusNoContent {
			t.Fatalf("trace lần %d: %d", i+1, w.Code)
		}
	}
	if w := do(r, request(http.MethodGet, "/v1/public/trace/d", "203.0.113.1:1")); w.Code != http.StatusTooManyRequests {
		t.Fatalf("trace lần 4: %d", w.Code)
	}
}

func TestRateLimitIgnoresForwardedForFromUntrustedClient(t *testing.T) {
	r := limitedRouter(t, nil)
	for i := range 3 {
		req := request(http.MethodPost, "/v1/auth/login", "203.0.113.1:1")
		req.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
		w := do(r, req)
		if i < 2 && w.Code != http.StatusNoContent || i == 2 && w.Code != http.StatusTooManyRequests {
			t.Fatalf("lần %d: %d (client tự ghi X-Forwarded-For không được né giới hạn)", i+1, w.Code)
		}
	}
}

func TestRateLimitUsesForwardedForFromTrustedProxy(t *testing.T) {
	r := limitedRouter(t, []string{"10.0.0.0/8"})
	for i := range 4 {
		req := request(http.MethodPost, "/v1/auth/login", "10.0.0.5:1")
		req.Header.Set("X-Forwarded-For", "198.51.100."+strconv.Itoa(i))
		if w := do(r, req); w.Code != http.StatusNoContent {
			t.Fatalf("client %d sau proxy tin cậy: %d (phải tính theo IP thật)", i, w.Code)
		}
	}
}

func TestRateLimitedErrorFromHandlerGetsRetryAfter(t *testing.T) {
	r := limitedRouter(t, nil)
	w := do(r, request(http.MethodGet, "/v1/slow", "203.0.113.1:1"))
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" {
		t.Errorf("RATE_LIMITED từ handler: %d, Retry-After %q", w.Code, w.Header().Get("Retry-After"))
	}
}

func TestNewRouterPanicsOnInvalidTrustedProxy(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("proxy sai không panic")
		}
	}()
	httpserver.NewRouter(httpserver.Options{
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)), TrustedProxies: []string{"khong-phai-ip"},
	})
}

func TestDefaultRateLimitsCoverUnauthenticatedEndpoints(t *testing.T) {
	covered := map[string]bool{}
	for _, l := range httpserver.DefaultRateLimits() {
		if l.Limit < 1 || l.Window <= 0 {
			t.Errorf("giới hạn sai: %+v", l)
		}
		covered[l.RoutePrefix] = true
	}
	for _, p := range []string{
		"/v1/auth/login", "/v1/auth/refresh", "/v1/auth/password/forgot", "/v1/auth/password/verify-otp",
		"/v1/auth/password/reset", "/v1/public/",
	} {
		if !covered[p] {
			t.Errorf("thiếu giới hạn cho %s", p)
		}
	}
}
