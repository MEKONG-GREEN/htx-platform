package weather

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Ngày trước năm 2000 bị từ chối trước khi đọc vị trí HTX hay gọi nguồn thời tiết (cùng khoảng với Month).
func TestDayRejectsDateBefore2000(t *testing.T) {
	s := &service{now: func() time.Time { return time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC) }}
	for _, d := range []time.Time{
		time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC),
		time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		_, err := s.Day(context.Background(), uuid.New(), d)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != shared.CodeValidationFailed {
			t.Fatalf("%s: muốn VALIDATION_FAILED, nhận %v", d.Format(time.DateOnly), err)
		}
	}
}
