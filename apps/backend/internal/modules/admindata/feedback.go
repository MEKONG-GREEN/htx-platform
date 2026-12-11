package admindata

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

const feedbackCols = `
SELECT f.id, f.content, u.full_name, f.htx_id, h.name, f.process_id, pr.code, f.process_version, f.created_at, f.status
FROM process_feedback f JOIN htx h ON h.id = f.htx_id JOIN "user" u ON u.id = f.created_by JOIN process pr ON pr.id = f.process_id`

func scanFeedback(r pgx.CollectableRow) (api.Feedback, error) {
	var f api.Feedback
	err := r.Scan(&f.Id, &f.Content, &f.SenderName, &f.HtxId, &f.HtxName, &f.ProcessId, &f.ProcessCode, &f.ProcessVersion,
		&f.CreatedAt, &f.Status)
	return f, err
}

// Feedback là tab "Góp ý" ở Quy trình canh tác (G8-13), mới nhất trước.
func (s *service) Feedback(ctx context.Context, status *api.FeedbackStatus, page, pageSize int) (api.FeedbackList, error) {
	out := api.FeedbackList{Items: []api.Feedback{}}
	var st *string
	if status != nil {
		v := string(*status)
		st = &v
	}
	if err := s.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE $1::text IS NULL OR status = $1), count(*) FILTER (WHERE status = 'new') FROM process_feedback`, st).
		Scan(&out.Total, &out.NewCount); err != nil {
		return out, fmt.Errorf("admindata: đếm góp ý: %w", err)
	}
	rows, err := s.pool.Query(ctx, feedbackCols+`
WHERE $1::text IS NULL OR f.status = $1 ORDER BY f.created_at DESC, f.id DESC LIMIT $2 OFFSET $3`, st, pageSize, (page-1)*pageSize)
	if err != nil {
		return out, fmt.Errorf("admindata: đọc góp ý: %w", err)
	}
	items, err := pgx.CollectRows(rows, scanFeedback)
	if err != nil {
		return out, fmt.Errorf("admindata: đọc góp ý: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}

// FeedbackSeen chuyển góp ý Mới → Đã xem khi Admin mở (G8-13); đã xem thì giữ nguyên.
func (s *service) FeedbackSeen(ctx context.Context, id uuid.UUID) (api.Feedback, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE process_feedback SET status = 'seen' WHERE id = $1 AND status = 'new'`, id); err != nil {
		return api.Feedback{}, fmt.Errorf("admindata: đánh dấu đã xem: %w", err)
	}
	rows, err := s.pool.Query(ctx, feedbackCols+` WHERE f.id = $1`, id)
	if err != nil {
		return api.Feedback{}, fmt.Errorf("admindata: đọc góp ý: %w", err)
	}
	f, err := pgx.CollectExactlyOneRow(rows, scanFeedback)
	if isNoRows(err) {
		return f, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return f, fmt.Errorf("admindata: đọc góp ý: %w", err)
	}
	return f, nil
}
