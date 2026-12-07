package httpserver_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
)

func TestMain(m *testing.M) {
	gin.SetMode(gin.TestMode)
	os.Exit(m.Run())
}

const allowedOrigin = "https://demo.example.vn"

func newRouter(t *testing.T, logs *bytes.Buffer) *gin.Engine {
	t.Helper()
	r := httpserver.NewRouter(httpserver.Options{
		Logger:      slog.New(slog.NewJSONHandler(logs, nil)),
		CORSOrigins: []string{allowedOrigin},
	})
	r.GET("/ok", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) })
	r.GET("/conflict", func(c *gin.Context) { _ = c.Error(apperr.New(shared.CodeConflict)) })
	r.GET("/boom", func(c *gin.Context) { _ = c.Error(errors.New("chi tiết nội bộ kín")) })
	r.GET("/panic", func(*gin.Context) { panic("nổ") })
	r.POST("/echo", func(c *gin.Context) {
		if _, err := io.ReadAll(c.Request.Body); err != nil {
			_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
			return
		}
		c.Status(http.StatusNoContent)
	})
	return r
}

func do(r http.Handler, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) apperr.Body {
	t.Helper()
	var b apperr.Body
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatalf("body không phải JSON lỗi: %q", w.Body.String())
	}
	return b
}

func TestErrorsUseCommonShape(t *testing.T) {
	tests := []struct {
		path       string
		wantStatus int
		wantCode   shared.ErrorCode
	}{
		{"/khong-co", http.StatusNotFound, shared.CodeNotFound},
		{"/conflict", http.StatusConflict, shared.CodeConflict},
		{"/boom", http.StatusInternalServerError, shared.CodeInternalError},
		{"/panic", http.StatusInternalServerError, shared.CodeInternalError},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			var logs bytes.Buffer
			w := do(newRouter(t, &logs), httptest.NewRequest(http.MethodGet, tt.path, nil))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, muốn %d", w.Code, tt.wantStatus)
			}
			b := decode(t, w)
			if b.Code != tt.wantCode || b.Message != tt.wantCode.Message() {
				t.Errorf("body = %+v", b)
			}
			if strings.Contains(w.Body.String(), "nội bộ kín") || strings.Contains(w.Body.String(), "nổ") {
				t.Errorf("lộ chi tiết lỗi cho client: %s", w.Body.String())
			}
		})
	}
}

func TestInternalErrorsAreLoggedWithRequestID(t *testing.T) {
	var logs bytes.Buffer
	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	req.Header.Set(httpserver.RequestIDHeader, "req-123")
	w := do(newRouter(t, &logs), req)
	if got := w.Header().Get(httpserver.RequestIDHeader); got != "req-123" {
		t.Errorf("X-Request-Id = %q", got)
	}
	if !strings.Contains(logs.String(), `"request_id":"req-123"`) || !strings.Contains(logs.String(), "lỗi hệ thống") {
		t.Errorf("log thiếu lỗi hệ thống kèm request_id: %s", logs.String())
	}
}

func TestRequestIDGeneratedWhenMissingOrInvalid(t *testing.T) {
	var logs bytes.Buffer
	r := newRouter(t, &logs)
	for _, in := range []string{"", "có dấu cách và chữ Việt", strings.Repeat("a", 65)} {
		req := httptest.NewRequest(http.MethodGet, "/ok", nil)
		req.Header.Set(httpserver.RequestIDHeader, in)
		got := do(r, req).Header().Get(httpserver.RequestIDHeader)
		if got == "" || got == in || len(got) != 36 {
			t.Errorf("với %q: X-Request-Id = %q, muốn UUID mới", in, got)
		}
	}
}

func TestAccessLogUsesRouteNotRawPath(t *testing.T) {
	var logs bytes.Buffer
	do(newRouter(t, &logs), httptest.NewRequest(http.MethodGet, "/ok?phone=0912345678", nil))
	if strings.Contains(logs.String(), "0912345678") {
		t.Errorf("log lộ query: %s", logs.String())
	}
	if !strings.Contains(logs.String(), `"route":"/ok"`) {
		t.Errorf("log thiếu route: %s", logs.String())
	}
}

func TestCORS(t *testing.T) {
	var logs bytes.Buffer
	r := newRouter(t, &logs)

	preflight := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodOptions, "/v1/households", nil)
		req.Header.Set("Origin", origin)
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		return do(r, req)
	}

	w := preflight(allowedOrigin)
	if w.Code != http.StatusNoContent || w.Header().Get("Access-Control-Allow-Origin") != allowedOrigin {
		t.Errorf("origin được phép: %d %v", w.Code, w.Header())
	}
	if !strings.Contains(w.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Errorf("thiếu Idempotency-Key trong Allow-Headers: %v", w.Header())
	}

	w = preflight("https://evil.example.com")
	if w.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Errorf("origin lạ không được nhận header CORS: %v", w.Header())
	}

	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.Header.Set("Origin", allowedOrigin)
	w = do(r, req)
	if w.Code != http.StatusOK || w.Header().Get("Access-Control-Allow-Origin") != allowedOrigin {
		t.Errorf("GET có Origin: %d %v", w.Code, w.Header())
	}
}

func TestBodyLimit(t *testing.T) {
	var logs bytes.Buffer
	r := newRouter(t, &logs)
	w := do(r, httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(strings.Repeat("x", 1<<20+1))))
	if w.Code != http.StatusBadRequest || decode(t, w).Code != shared.CodeValidationFailed {
		t.Errorf("body quá lớn: %d %s", w.Code, w.Body.String())
	}
	w = do(r, httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader("{}")))
	if w.Code != http.StatusNoContent {
		t.Errorf("body nhỏ: %d", w.Code)
	}
}
