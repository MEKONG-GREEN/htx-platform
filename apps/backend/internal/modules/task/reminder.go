package task

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
)

// remindFromHour: nhắc trước hạn gửi từ 07:00 giờ Việt Nam của ngày trước hạn (G7-10).
const remindFromHour = 7

// Reminders: nhắc trước hạn 1 ngày (FN-25 B3) cho người nhận; báo quá hạn một lần cho người nhận và người giao (G7-10).
// Mỗi việc được đánh dấu bằng UPDATE … RETURNING trước khi gửi, nên nhiều bản API chạy cùng lúc không gửi trùng.
func (s *service) Reminders(ctx context.Context) error {
	now := s.now()
	today := vnToday(now)
	rows, err := s.repo.pool.Query(ctx, `SELECT DISTINCT htx_id FROM task WHERE status = ANY($1) AND due_on <= $2
  AND (overdue_notified_at IS NULL OR due_reminded_at IS NULL)`, openStatuses, today.AddDate(0, 0, 1))
	if err != nil {
		return fmt.Errorf("task: đọc HTX cần nhắc việc: %w", err)
	}
	var htxIDs []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return fmt.Errorf("task: đọc HTX cần nhắc việc: %w", err)
		}
		htxIDs = append(htxIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("task: đọc HTX cần nhắc việc: %w", err)
	}
	for _, htxID := range htxIDs {
		if err := s.remindHtx(ctx, htxID, now, today); err != nil {
			s.logger.ErrorContext(ctx, "nhắc việc thất bại", "htx_id", htxID, "err", err)
		}
	}
	return nil
}

type marked struct {
	id, createdBy   uuid.UUID
	title           string
	staffID, teamID *uuid.UUID
	dueOn           time.Time
}

func (s *service) mark(ctx context.Context, htxID uuid.UUID, sql string, args ...any) ([]marked, error) {
	rows, err := s.repo.pool.Query(ctx, sql, append([]any{htxID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("task: đánh dấu nhắc việc: %w", err)
	}
	defer rows.Close()
	var out []marked
	for rows.Next() {
		var m marked
		if err := rows.Scan(&m.id, &m.title, &m.staffID, &m.teamID, &m.dueOn, &m.createdBy); err != nil {
			return nil, fmt.Errorf("task: đánh dấu nhắc việc: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("task: đánh dấu nhắc việc: %w", err)
	}
	return out, nil
}

func (s *service) remindHtx(ctx context.Context, htxID uuid.UUID, now, today time.Time) error {
	var due []marked
	if now.In(vn).Hour() >= remindFromHour {
		var err error
		due, err = s.mark(ctx, htxID, `
UPDATE task SET due_reminded_at = $2 WHERE htx_id = $1 AND status = ANY($3) AND due_on = $4 AND due_reminded_at IS NULL
RETURNING id, title, staff_id, team_id, due_on, created_by`, now, openStatuses, today.AddDate(0, 0, 1))
		if err != nil {
			return err
		}
	}
	late, err := s.mark(ctx, htxID, `
UPDATE task SET overdue_notified_at = $2 WHERE htx_id = $1 AND status = ANY($3) AND due_on < $4 AND overdue_notified_at IS NULL
RETURNING id, title, staff_id, team_id, due_on, created_by`, now, openStatuses, today)
	if err != nil {
		return err
	}
	if len(due) == 0 && len(late) == 0 {
		return nil
	}
	p, err := s.people(ctx, htxID)
	if err != nil {
		return err
	}
	for _, m := range due {
		t := row{staffID: m.staffID, teamID: m.teamID}
		s.notifyUsers(ctx, htxID, p.recipients(t), uuid.Nil, notification.Draft{Type: api.NotificationTypeTaskDue,
			Title: "Việc đến hạn ngày mai: " + m.title, Body: "Hạn " + m.dueOn.Format("02/01/2006"), Link: link(m.id)})
	}
	for _, m := range late {
		t := row{staffID: m.staffID, teamID: m.teamID}
		s.notifyUsers(ctx, htxID, append(p.recipients(t), m.createdBy), uuid.Nil, notification.Draft{Type: api.NotificationTypeTaskOverdue,
			Title: "Việc quá hạn: " + m.title, Body: "Hạn " + m.dueOn.Format("02/01/2006") + " chưa xong", Link: link(m.id)})
	}
	return nil
}

// RunReminders chạy Reminders ngay rồi mỗi every cho tới khi ctx hủy (gọi trong goroutine ở cmd/api).
func RunReminders(ctx context.Context, svc Service, every time.Duration, onErr func(error)) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		if err := svc.Reminders(ctx); err != nil && ctx.Err() == nil {
			onErr(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
