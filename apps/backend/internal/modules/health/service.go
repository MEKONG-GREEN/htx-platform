package health

import (
	"context"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// pingTimeout giới hạn thời gian chờ DB, để /health trả lời nhanh cả khi DB treo.
const pingTimeout = 2 * time.Second

// Service là nghiệp vụ của module.
type Service interface {
	Check(ctx context.Context) api.HealthStatus
}

// store là phần dữ liệu service cần; repository cài đặt, test dùng bản giả.
type store interface {
	ping(ctx context.Context) error
}

type service struct {
	store store
}

// NewService tạo service.
func NewService(s store) Service {
	return &service{store: s}
}

func (s *service) Check(ctx context.Context) api.HealthStatus {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := s.store.ping(ctx); err != nil {
		return api.HealthStatus{Status: api.HealthStatusStatusDegraded, Db: false}
	}
	return api.HealthStatus{Status: api.HealthStatusStatusOk, Db: true}
}
