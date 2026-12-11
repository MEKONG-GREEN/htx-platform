package task

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL dùng chung của module. Mọi hàm nhận htxID ngay sau ctx (hoặc sau querier) và lọc theo nó.

type repository struct {
	pool *pgxpool.Pool
}

// querier là *pgxpool.Pool hoặc pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("task: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("task: commit: %w", err)
	}
	return nil
}

// row là một việc đọc từ bảng task.
type row struct {
	id, createdBy                uuid.UUID
	title, recipient             string
	requirement                  *string
	assigneeID                   uuid.UUID
	dueOn                        time.Time
	priority, resultKind, status string
	planID, stepID               *uuid.UUID
	stepLabel                    *string
	resultValue, resultNote      *string
	submittedBy                  *uuid.UUID
	submittedAt                  *time.Time
	reworkReason                 *string
	createdAt                    time.Time
}

const cols = `id, title, requirement, assignee_id, recipient_name, due_on, priority, result_kind, plan_id, step_id, step_label,
  status, result_value, result_note, submitted_by, submitted_at, rework_reason, created_by, created_at`

func scan(r pgx.Row) (row, error) {
	var t row
	err := r.Scan(&t.id, &t.title, &t.requirement, &t.assigneeID, &t.recipient, &t.dueOn, &t.priority, &t.resultKind, &t.planID,
		&t.stepID, &t.stepLabel, &t.status, &t.resultValue, &t.resultNote, &t.submittedBy, &t.submittedAt, &t.reworkReason, &t.createdBy,
		&t.createdAt)
	return t, err
}

func load(ctx context.Context, q querier, htxID, id uuid.UUID, lock bool) (row, error) {
	sql := `SELECT ` + cols + ` FROM task WHERE htx_id = $1 AND id = $2`
	if lock {
		sql += ` FOR UPDATE`
	}
	t, err := scan(q.QueryRow(ctx, sql, htxID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return t, fmt.Errorf("task: đọc việc: %w", err)
	}
	return t, nil
}

func list(ctx context.Context, q querier, htxID uuid.UUID, where string, args ...any) ([]row, error) {
	rows, err := q.Query(ctx, `SELECT `+cols+` FROM task WHERE htx_id = $1 `+where, append([]any{htxID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("task: đọc danh sách việc: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) { return scan(r) })
	if err != nil {
		return nil, fmt.Errorf("task: đọc danh sách việc: %w", err)
	}
	return out, nil
}

func addEvent(ctx context.Context, q querier, htxID, taskID uuid.UUID, kind api.TaskEventKind, note *string, by uuid.UUID, at time.Time) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("task: tạo id: %w", err)
	}
	if _, err := q.Exec(ctx, `INSERT INTO task_event (id, htx_id, task_id, kind, note, by_user, at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		id, htxID, taskID, string(kind), note, by, at); err != nil {
		return fmt.Errorf("task: ghi dòng thời gian: %w", err)
	}
	return nil
}

func events(ctx context.Context, q querier, htxID, taskID uuid.UUID) ([]api.TaskEvent, error) {
	rows, err := q.Query(ctx, `
SELECT e.kind, e.at, u.full_name, e.note FROM task_event e JOIN "user" u ON u.id = e.by_user
WHERE e.htx_id = $1 AND e.task_id = $2 ORDER BY e.at, e.id`, htxID, taskID)
	if err != nil {
		return nil, fmt.Errorf("task: đọc dòng thời gian: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.TaskEvent, error) {
		var (
			e    api.TaskEvent
			kind string
		)
		err := r.Scan(&kind, &e.At, &e.ByName, &e.Note)
		e.Kind = api.TaskEventKind(kind)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("task: đọc dòng thời gian: %w", err)
	}
	return out, nil
}

type photoRow struct {
	id       uuid.UUID
	key      string
	uploaded bool
}

func photos(ctx context.Context, q querier, htxID, taskID uuid.UUID) ([]photoRow, error) {
	rows, err := q.Query(ctx, `SELECT id, object_key, uploaded_at IS NOT NULL FROM task_photo WHERE htx_id = $1 AND task_id = $2 ORDER BY created_at, id`,
		htxID, taskID)
	if err != nil {
		return nil, fmt.Errorf("task: đọc ảnh: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (photoRow, error) {
		var p photoRow
		err := r.Scan(&p.id, &p.key, &p.uploaded)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("task: đọc ảnh: %w", err)
	}
	return out, nil
}

// staffAccounts trả tài khoản Cán bộ HTX đang hoạt động của HTX (người nhận việc, G7-01 đổi 09/12), theo tên.
func staffAccounts(ctx context.Context, q querier, htxID uuid.UUID) (map[uuid.UUID]string, []uuid.UUID, error) {
	rows, err := q.Query(ctx, `
SELECT u.id, u.full_name FROM membership m JOIN "user" u ON u.id = m.user_id
WHERE m.htx_id = $1 AND m.role = 'staff' AND m.status = 'active' AND u.status = 'active' ORDER BY u.full_name, u.id`, htxID)
	if err != nil {
		return nil, nil, fmt.Errorf("task: đọc tài khoản Cán bộ HTX: %w", err)
	}
	defer rows.Close()
	names, order := map[uuid.UUID]string{}, []uuid.UUID{}
	for rows.Next() {
		var (
			id   uuid.UUID
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, nil, fmt.Errorf("task: đọc tài khoản Cán bộ HTX: %w", err)
		}
		names[id] = name
		order = append(order, id)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("task: đọc tài khoản Cán bộ HTX: %w", err)
	}
	return names, order, nil
}

// userNames trả họ tên tài khoản (người giao, người gửi kết quả).
func userNames(ctx context.Context, q querier, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT id, full_name FROM "user" WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("task: đọc tên người dùng: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   uuid.UUID
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("task: đọc tên người dùng: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("task: đọc tên người dùng: %w", err)
	}
	return out, nil
}

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

var vn = time.FixedZone("ICT", 7*3600)

// vnToday là ngày hôm nay theo giờ Việt Nam.
func vnToday(now time.Time) time.Time { return day(now.In(vn)) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

// idTaken báo INSERT trùng khóa chính constraint (id đã có ở HTX khác, vì bước kiểm trước đó chỉ xem HTX mình).
func idTaken(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}
