package notification

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// repository là SQL của thông báo; mọi hàm nhận htxID ngay sau ctx và lọc theo HTX và người nhận.
type repository struct {
	pool *pgxpool.Pool
}

func (r *repository) list(ctx context.Context, htxID, userID uuid.UUID, unreadOnly bool, limit int) ([]api.Notification, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, type, title, body, link, created_at, read_at FROM notification
WHERE htx_id = $1 AND user_id = $2 AND (NOT $3 OR read_at IS NULL)
ORDER BY created_at DESC, id DESC LIMIT $4`, htxID, userID, unreadOnly, limit)
	if err != nil {
		return nil, fmt.Errorf("notification: đọc thông báo: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Notification, error) {
		var (
			n api.Notification
			t string
		)
		err := row.Scan(&n.Id, &t, &n.Title, &n.Body, &n.Link, &n.CreatedAt, &n.ReadAt)
		n.Type = api.NotificationType(t)
		return n, err
	})
	if err != nil {
		return nil, fmt.Errorf("notification: đọc thông báo: %w", err)
	}
	if out == nil {
		out = []api.Notification{}
	}
	return out, nil
}

func (r *repository) unread(ctx context.Context, htxID, userID uuid.UUID) (int, error) {
	var n int
	if err := r.pool.QueryRow(ctx, `
SELECT count(*) FROM notification WHERE htx_id = $1 AND user_id = $2 AND read_at IS NULL`, htxID, userID).Scan(&n); err != nil {
		return 0, fmt.Errorf("notification: đếm chưa đọc: %w", err)
	}
	return n, nil
}

// markRead đánh dấu đã đọc; id không phải của người dùng ở HTX này thì bỏ qua (không lộ thông báo người khác).
func (r *repository) markRead(ctx context.Context, htxID, userID uuid.UUID, all bool, ids []uuid.UUID, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `
UPDATE notification SET read_at = $5
WHERE htx_id = $1 AND user_id = $2 AND read_at IS NULL AND ($3 OR id = ANY($4))`, htxID, userID, all, ids, now); err != nil {
		return fmt.Errorf("notification: đánh dấu đã đọc: %w", err)
	}
	return nil
}

func (r *repository) create(ctx context.Context, htxID, userID uuid.UUID, n api.Notification) error {
	if _, err := r.pool.Exec(ctx, `
INSERT INTO notification (id, htx_id, user_id, type, title, body, link, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, n.Id, htxID, userID, string(n.Type), n.Title, n.Body, n.Link, n.CreatedAt); err != nil {
		return fmt.Errorf("notification: tạo thông báo: %w", err)
	}
	return nil
}
