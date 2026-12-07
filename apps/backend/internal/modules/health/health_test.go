package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

type fakeStore struct{ err error }

func (f fakeStore) ping(context.Context) error { return f.err }

func TestCheck(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tests := []struct {
		name string
		err  error
		want api.HealthStatus
	}{
		{"DB sống", nil, api.HealthStatus{Status: api.HealthStatusStatusOk, Db: true}},
		{"mất DB", errors.New("connection refused"), api.HealthStatus{Status: api.HealthStatusStatusDegraded, Db: false}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			NewHandler(NewService(fakeStore{err: tt.err})).Register(r)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/health", nil))
			if w.Code != http.StatusOK {
				t.Fatalf("status = %d", w.Code)
			}
			var got api.HealthStatus
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("= %+v, muốn %+v", got, tt.want)
			}
		})
	}
}
