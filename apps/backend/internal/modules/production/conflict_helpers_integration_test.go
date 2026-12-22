//go:build integration

package production_test

import (
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// noConflict là mốc baseUpdatedAt sau mọi lần sửa trong test: dùng cho test không nói về xung đột chỉnh sửa.
var noConflict = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)

func base() *time.Time {
	t := noConflict
	return &t
}

// edited là đầu vào sửa đợt thu kèm baseUpdatedAt không xung đột.
func edited(in api.HarvestInput) api.HarvestInput {
	in.BaseUpdatedAt = base()
	return in
}
