package linking

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

type repository struct {
	pool *pgxpool.Pool
}

func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("linking: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("linking: commit: %w", err)
	}
	return nil
}

// lockPair khóa cặp "viewer xem owner" trong transaction để kiểm trùng (G7-19) không bị chen ngang.
func lockPair(ctx context.Context, tx pgx.Tx, viewer, owner uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('htx_link'), hashtext($1::text || $2::text))`, viewer, owner); err != nil {
		return fmt.Errorf("linking: khóa cặp HTX: %w", err)
	}
	return nil
}

// expirePair đổi liên kết đã quá ngày cuối sang 'expired' (FN-27 AC-02) trước khi kiểm trùng; lúc đọc thì tính bằng eff.
func expirePair(ctx context.Context, tx pgx.Tx, viewer, owner uuid.UUID, today, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE htx_link SET status = 'expired', updated_at = $4
WHERE viewer_htx_id = $1 AND owner_htx_id = $2 AND parent_id IS NULL AND status = 'active' AND ends_on < $3`,
		viewer, owner, today, now); err != nil {
		return fmt.Errorf("linking: đổi liên kết hết hạn: %w", err)
	}
	return nil
}

// row là một dòng htx_link kèm tên HTX, người gửi và yêu cầu xin thêm đang chờ.
type row struct {
	id                        uuid.UUID
	viewer, owner             api.HtxRef
	parentID                  *uuid.UUID
	requested, types          []string
	months                    int
	reason                    *string
	status                    string // trạng thái lưu
	eff                       string // trạng thái tính theo hôm nay
	byAdmin                   bool
	requestedAt               time.Time
	requestedBy               *string
	ownerDecidedAt            *time.Time
	adminDecidedAt            *time.Time
	rejectReason              *string
	rejectedByAdmin           bool
	startsOn, endsOn          *time.Time
	revokedAt                 *time.Time
	extraID                   *uuid.UUID
	extraTypes                []string
	extraStatus               *string
	granted                   bool
	viewerActive, ownerActive bool
	viewerModule, ownerModule bool
}

// cols đọc dòng liên kết; $1 là hôm nay (giờ VN), $2 là người xem (uuid.Nil với Admin) để tính granted
// (tạm giữ theo BRD FN-07 B4, không còn chặn xem: D09-11).
const cols = `
SELECT l.id, l.viewer_htx_id, vh.name, vp.name, l.owner_htx_id, oh.name, op.name, l.parent_id, l.requested_types, l.data_types,
       l.months, l.reason, l.status, l.eff, l.by_admin, l.requested_at, ru.full_name, l.owner_decided_at, l.admin_decided_at,
       l.reject_reason, l.rejected_by_admin, l.starts_on, l.ends_on, l.revoked_at, x.id, x.data_types, x.status,
       EXISTS (SELECT 1 FROM htx_link_user g WHERE g.user_id = $2 AND g.viewer_htx_id = l.viewer_htx_id AND g.owner_htx_id = l.owner_htx_id),
       vh.status = 'active', oh.status = 'active',
       EXISTS (SELECT 1 FROM htx_module m WHERE m.htx_id = l.viewer_htx_id AND m.module = 'linking' AND m.enabled),
       EXISTS (SELECT 1 FROM htx_module m WHERE m.htx_id = l.owner_htx_id AND m.module = 'linking' AND m.enabled)
FROM (SELECT k.*, CASE WHEN k.status = 'active' AND k.parent_id IS NULL AND k.ends_on < $1 THEN 'expired' ELSE k.status END AS eff
      FROM htx_link k) l
JOIN htx vh ON vh.id = l.viewer_htx_id
LEFT JOIN adm_unit vp ON vp.code = vh.province_code
JOIN htx oh ON oh.id = l.owner_htx_id
LEFT JOIN adm_unit op ON op.code = oh.province_code
LEFT JOIN "user" ru ON ru.id = l.requested_by
LEFT JOIN LATERAL (SELECT e.id, e.data_types, e.status FROM htx_link e
                   WHERE e.parent_id = l.id AND e.status IN ('pending_owner', 'pending_admin') LIMIT 1) x ON true`

func scan(rows pgx.CollectableRow) (row, error) {
	var r row
	err := rows.Scan(&r.id, &r.viewer.Id, &r.viewer.Name, &r.viewer.ProvinceName, &r.owner.Id, &r.owner.Name, &r.owner.ProvinceName,
		&r.parentID, &r.requested, &r.types, &r.months, &r.reason, &r.status, &r.eff, &r.byAdmin, &r.requestedAt, &r.requestedBy,
		&r.ownerDecidedAt, &r.adminDecidedAt, &r.rejectReason, &r.rejectedByAdmin, &r.startsOn, &r.endsOn, &r.revokedAt,
		&r.extraID, &r.extraTypes, &r.extraStatus, &r.granted, &r.viewerActive, &r.ownerActive, &r.viewerModule, &r.ownerModule)
	return r, err
}

func list(ctx context.Context, q querier, today time.Time, user uuid.UUID, where string, args ...any) ([]row, error) {
	all := append([]any{today, user}, args...)
	rows, err := q.Query(ctx, cols+" "+where, all...)
	if err != nil {
		return nil, fmt.Errorf("linking: đọc liên kết: %w", err)
	}
	out, err := pgx.CollectRows(rows, scan)
	if err != nil {
		return nil, fmt.Errorf("linking: đọc liên kết: %w", err)
	}
	return out, nil
}

// load đọc một liên kết; htxID khác uuid.Nil thì chỉ trả liên kết HTX đó là một bên (không thấy là NOT_FOUND).
// forUpdate khóa dòng (chỉ trong transaction).
func load(ctx context.Context, q querier, htxID uuid.UUID, today time.Time, user, id uuid.UUID, forUpdate bool) (row, error) {
	if forUpdate {
		if _, err := q.Exec(ctx, `SELECT 1 FROM htx_link WHERE id = $1 FOR UPDATE`, id); err != nil {
			return row{}, fmt.Errorf("linking: khóa liên kết: %w", err)
		}
	}
	rs, err := list(ctx, q, today, user, `WHERE l.id = $3 AND ($4 = '00000000-0000-0000-0000-000000000000'::uuid
	  OR l.viewer_htx_id = $4 OR l.owner_htx_id = $4)`, id, htxID)
	if err != nil {
		return row{}, err
	}
	if len(rs) == 0 {
		return row{}, apperr.New(shared.CodeNotFound)
	}
	return rs[0], nil
}

// htxRef đọc HTX kèm trạng thái và module Liên kết HTX đã bật chưa; nil khi không có.
func htxRef(ctx context.Context, q querier, id uuid.UUID) (*api.HtxRef, bool, error) {
	var (
		h      api.HtxRef
		usable bool
	)
	err := q.QueryRow(ctx, `
SELECT h.id, h.name, p.name, h.status = 'active'
       AND EXISTS (SELECT 1 FROM htx_module m WHERE m.htx_id = h.id AND m.module = 'linking' AND m.enabled)
FROM htx h LEFT JOIN adm_unit p ON p.code = h.province_code WHERE h.id = $1`, id).Scan(&h.Id, &h.Name, &h.ProvinceName, &usable)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("linking: đọc HTX: %w", err)
	}
	return &h, usable, nil
}

func audit(ctx context.Context, q querier, htxID, actor uuid.UUID, action string, id uuid.UUID, reason *string, after any, now time.Time) error {
	a, err := json.Marshal(after)
	if err != nil {
		return fmt.Errorf("linking: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, reason, after, created_at)
VALUES ($1, $2, $3, 'htx_link', $4, $5, $6, $7)`, htxID, actor, action, id.String(), reason, a, now); err != nil {
		return fmt.Errorf("linking: ghi audit: %w", err)
	}
	return nil
}

// isUnique báo lỗi trùng khóa (id đã có, hoặc cặp đã có liên kết mở).
func isUnique(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}
