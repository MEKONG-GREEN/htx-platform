//go:build integration

package health_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/health"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// /health qua router thật, trên Postgres thật; đóng pool thì chuyển sang degraded.
func TestHealthOnRealDatabase(t *testing.T) {
	gin.SetMode(gin.TestMode)
	url := pgtest.NewDatabase(t)
	pool, err := db.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	health.New(pool).Register(r)

	get := func() api.HealthStatus {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
		if w.Code != http.StatusOK {
			t.Fatalf("status = %d", w.Code)
		}
		var s api.HealthStatus
		if err := json.Unmarshal(w.Body.Bytes(), &s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	if s := get(); s.Status != api.HealthStatusStatusOk || !s.Db {
		t.Errorf("DB sống: %+v", s)
	}
	pool.Close()
	if s := get(); s.Status != api.HealthStatusStatusDegraded || s.Db {
		t.Errorf("pool đã đóng: %+v", s)
	}
}
