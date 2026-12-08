package report

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
)

// sowingLink là màn trên app mở khi bấm thông báo nhắc xuống giống.
const sowingLink = "NKNam"

// SowingRemind là "Gửi nhắc lại" (FN-30 B2, G8-09): thông báo trong app cho Cán bộ HTX phụ trách thửa chưa xuống
// giống đủ, đã có tài khoản; mỗi người tối đa 1 lần mỗi ngày (giờ Việt Nam) nên bấm lại không gửi trùng.
func (s *service) SowingRemind(ctx context.Context, htxID uuid.UUID, in api.SowingRemindInput) (api.SowingRemindResult, error) {
	out := api.SowingRemindResult{}
	sc, err := s.load(ctx, htxID, Filter{SeasonID: &in.SeasonId})
	if err != nil {
		return out, err
	}
	done, err := s.firstSteps(ctx, htxID, sc)
	if err != nil {
		return out, err
	}
	r := sowingReport(sc, done)
	var pending []uuid.UUID
	for _, b := range r.ByStaff {
		if b.Staff.StaffId != nil && rat(b.SownHa).Cmp(rat(b.PlanHa)) < 0 {
			pending = append(pending, *b.Staff.StaffId)
		}
	}
	if len(pending) == 0 {
		return out, nil
	}
	users, err := s.staff.UserIDs(ctx, htxID, pending)
	if err != nil {
		return out, err
	}
	since := sc.Today.Add(-7 * time.Hour) // 0 giờ hôm nay giờ Việt Nam, tính theo UTC.
	for _, staffID := range pending {
		u, ok := users[staffID]
		if !ok {
			continue
		}
		var sent bool
		if err := s.pool.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM notification WHERE htx_id = $1 AND user_id = $2 AND type = 'crop_calendar' AND link = $3 AND created_at >= $4)`,
			htxID, u, sowingLink, since).Scan(&sent); err != nil {
			return out, fmt.Errorf("report: kiểm nhắc xuống giống: %w", err)
		}
		if sent {
			continue
		}
		if _, err := s.notify.Create(ctx, htxID, notification.Draft{UserID: u, Type: api.NotificationTypeCropCalendar,
			Title: "Nhắc xuống giống", Body: "Thửa bạn phụ trách chưa ghi bước xuống giống. Vào Nhật ký để xác nhận.",
			Link: sowingLink}); err != nil {
			return out, err
		}
		out.Sent++
	}
	return out, nil
}
