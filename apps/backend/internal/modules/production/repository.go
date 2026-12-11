package production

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

// SQL của module. Mọi hàm nhận htxID ngay sau ctx (hoặc sau querier) và lọc theo nó.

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
		return fmt.Errorf("production: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("production: commit: %w", err)
	}
	return nil
}

// lockHtx khóa kế hoạch của một HTX trong transaction: hai người lưu cùng lúc không cùng qua bước kiểm đất còn
// trống (FN-14 AC-01).
func lockHtx(ctx context.Context, tx pgx.Tx, htxID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('production.plan'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("production: khóa kế hoạch HTX: %w", err)
	}
	return nil
}

// audit ghi audit_log trong transaction (thay đổi kế hoạch, nhật ký, sản lượng; FN-15 BR-05: người, thời điểm,
// giá trị cũ – mới).
func audit(ctx context.Context, q querier, htxID, actor uuid.UUID, action, entity string, id uuid.UUID, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("production: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("production: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, htxID, actor, action, entity, id.String(), b, a, now); err != nil {
		return fmt.Errorf("production: ghi audit_log: %w", err)
	}
	return nil
}

// adjustment ghi phiếu điều chỉnh sau chốt vụ (FN-14 BR-06, BR-07) và gắn cờ "Đã điều chỉnh sau chốt" cho kế hoạch.
func adjustment(ctx context.Context, q querier, htxID, actor, planID uuid.UUID, entity string, id uuid.UUID, before, after any, reason string, now time.Time) error {
	b, err := json.Marshal(before)
	if err != nil {
		return fmt.Errorf("production: phiếu điều chỉnh json: %w", err)
	}
	var a []byte
	if after != nil {
		if a, err = json.Marshal(after); err != nil {
			return fmt.Errorf("production: phiếu điều chỉnh json: %w", err)
		}
	}
	if _, err := q.Exec(ctx, `
INSERT INTO plan_adjustment (id, htx_id, plan_id, entity, entity_id, before, after, reason, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, uuid.Must(uuid.NewV7()), htxID, planID, entity, id, b, a, reason, actor, now); err != nil {
		return fmt.Errorf("production: ghi phiếu điều chỉnh: %w", err)
	}
	if _, err := q.Exec(ctx, `UPDATE plan SET adjusted_after_close = true WHERE htx_id = $1 AND id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: gắn cờ điều chỉnh: %w", err)
	}
	return nil
}

func notFound() error { return apperr.New(shared.CodeNotFound) }

// --- kế hoạch ---

// planRow là kế hoạch kèm số bước (tiến độ nhật ký).
type planRow struct {
	api.PlanSummary
	occupiedFrom, occupiedTo time.Time
	closedAt                 *time.Time
	skippedSteps             *int
	harvestFinishedAt        *time.Time
	harvestFinishedManual    bool
	batchCount               int
}

const planSelect = `
SELECT p.id, p.season_id, p.season_kind, p.season_year, p.crop_id, p.crop_name, p.crop_group, p.variety_id, p.variety_name,
       p.area_ha::text, p.starts_on, p.ends_on, p.process_id, p.process_code,
       p.process_version, p.expected_yield::text, p.yield_unit, p.harvest_mode, p.status,
       p.adjusted_after_close, p.occupied_from, p.occupied_to, p.closed_at, p.skipped_steps, p.harvest_finished_at,
       p.harvest_finished_manual, p.kind, p.livestock_id, p.livestock_breed_id, p.head_count,
       (SELECT count(*) FROM diary_step d WHERE d.plan_id = p.id),
       (SELECT count(*) FROM diary_step d WHERE d.plan_id = p.id AND d.status = 'confirmed'),
       (SELECT count(*) FROM diary_step d WHERE d.plan_id = p.id AND d.status = 'pending' AND d.due_on <= $2),
       (SELECT count(*) FROM harvest_batch h WHERE h.plan_id = p.id AND h.deleted_at IS NULL)
FROM plan p`

func scanPlan(row pgx.Row) (planRow, error) {
	var (
		p                planRow
		starts, ends     time.Time
		kind, unit, mode string
		status, planKind string
		area, expected   string
	)
	err := row.Scan(&p.Id, &p.SeasonId, &kind, &p.SeasonYear, &p.CropId, &p.CropName, &p.CropGroup, &p.VarietyId, &p.VarietyName,
		&area, &starts, &ends, &p.ProcessId, &p.ProcessCode,
		&p.ProcessVersion, &expected, &unit, &mode, &status,
		&p.AdjustedAfterClose, &p.occupiedFrom, &p.occupiedTo, &p.closedAt, &p.skippedSteps, &p.harvestFinishedAt, &p.harvestFinishedManual,
		&planKind, &p.LivestockId, &p.LivestockBreedId, &p.HeadCount,
		&p.StepCount, &p.DoneCount, &p.DueCount, &p.batchCount)
	if err != nil {
		return p, err
	}
	p.SeasonKind, p.YieldUnit, p.HarvestMode, p.Status = api.SeasonKind(kind), api.YieldUnit(unit), api.HarvestMode(mode), api.PlanStatus(status)
	p.Kind = api.PlanKind(planKind)
	p.AreaHa, p.ExpectedYield = fmtQty(rat(area)), fmtQty(rat(expected))
	p.StartsOn, p.EndsOn = date(starts), date(ends)
	return p, nil
}

// plans đọc kế hoạch của HTX theo điều kiện where (tham số từ $3); today tính bước đến hạn.
func (r *repository) plans(ctx context.Context, q querier, htxID uuid.UUID, today time.Time, where string, args ...any) ([]planRow, error) {
	rows, err := q.Query(ctx, planSelect+`
WHERE p.htx_id = $1`+where+`
ORDER BY p.starts_on, p.crop_name, p.variety_name, p.id`, append([]any{htxID, today}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (planRow, error) { return scanPlan(row) })
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	return out, nil
}

// plan đọc một kế hoạch; không có (hoặc thuộc HTX khác) trả NOT_FOUND. forUpdate khóa dòng trong transaction.
func (r *repository) plan(ctx context.Context, q querier, htxID, id uuid.UUID, today time.Time, forUpdate bool) (planRow, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE OF p"
	}
	p, err := scanPlan(q.QueryRow(ctx, planSelect+` WHERE p.htx_id = $1 AND p.id = $3`+lock, htxID, today, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, notFound()
	}
	if err != nil {
		return p, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	return p, nil
}

// usedArea cộng diện tích các kế hoạch của HTX chiếm đất chồng khoảng [from, to], trừ kế hoạch exclude.
func (r *repository) usedArea(ctx context.Context, q querier, htxID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (string, error) {
	var s string
	err := q.QueryRow(ctx, `
SELECT COALESCE(sum(area_ha), 0)::text FROM plan
WHERE htx_id = $1 AND occupied_from <= $3 AND occupied_to >= $2
  AND ($4::uuid IS NULL OR id <> $4)`, htxID, from, to, exclude).Scan(&s)
	if err != nil {
		return "", fmt.Errorf("production: cộng diện tích đã xếp: %w", err)
	}
	return s, nil
}

// activeMembers trả Thành viên HTX đang tham gia để chọn ở kế hoạch (bảng staff_profile của module staff, chỉ đọc).
func (r *repository) activeMembers(ctx context.Context, q querier, htxID uuid.UUID) ([]api.PlanMemberOption, error) {
	rows, err := q.Query(ctx, `
SELECT id, code, full_name, hamlet, livestock_area_ha::text FROM staff_profile
WHERE htx_id = $1 AND status = 'active' ORDER BY full_name, code`, htxID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc thành viên HTX: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.PlanMemberOption, error) {
		var (
			m     api.PlanMemberOption
			barns *string
		)
		err := row.Scan(&m.Id, &m.Code, &m.FullName, &m.Hamlet, &barns)
		if barns != nil {
			x := fmtQty(rat(*barns))
			m.LivestockAreaHa = &x
		}
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("production: đọc thành viên HTX: %w", err)
	}
	return out, nil
}

// planMembers trả thành viên tham gia của các kế hoạch, sắp theo tên.
func (r *repository) planMembers(ctx context.Context, q querier, htxID uuid.UUID, planIDs []uuid.UUID) (map[uuid.UUID][]api.PlanMember, error) {
	out := map[uuid.UUID][]api.PlanMember{}
	if len(planIDs) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `
SELECT m.plan_id, m.staff_id, s.code, s.full_name, m.area_ha::text, m.head_count
FROM plan_member m JOIN staff_profile s ON s.id = m.staff_id AND s.htx_id = m.htx_id
WHERE m.htx_id = $1 AND m.plan_id = ANY($2)
ORDER BY s.full_name, s.code`, htxID, planIDs)
	if err != nil {
		return nil, fmt.Errorf("production: đọc thành viên của kế hoạch: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			planID uuid.UUID
			m      api.PlanMember
			a      string
		)
		if err := rows.Scan(&planID, &m.StaffId, &m.Code, &m.FullName, &a, &m.HeadCount); err != nil {
			return nil, fmt.Errorf("production: đọc thành viên của kế hoạch: %w", err)
		}
		m.AreaHa = fmtQty(rat(a))
		out[planID] = append(out[planID], m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc thành viên của kế hoạch: %w", err)
	}
	return out, nil
}

// htxSeasons trả khung vụ HTX đã chọn (Bước 1) theo mùa vụ.
func (r *repository) htxSeasons(ctx context.Context, q querier, htxID uuid.UUID) (map[uuid.UUID][2]time.Time, error) {
	rows, err := q.Query(ctx, `SELECT season_id, starts_on, ends_on FROM htx_season WHERE htx_id = $1`, htxID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc khung vụ: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][2]time.Time{}
	for rows.Next() {
		var (
			id   uuid.UUID
			a, b time.Time
		)
		if err := rows.Scan(&id, &a, &b); err != nil {
			return nil, fmt.Errorf("production: đọc khung vụ: %w", err)
		}
		out[id] = [2]time.Time{a, b}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc khung vụ: %w", err)
	}
	return out, nil
}

func (r *repository) saveHtxSeason(ctx context.Context, q querier, htxID, actor, seasonID uuid.UUID, from, to, now time.Time) error {
	if _, err := q.Exec(ctx, `
INSERT INTO htx_season (htx_id, season_id, starts_on, ends_on, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $5, $6)
ON CONFLICT (htx_id, season_id) DO UPDATE SET starts_on = $3, ends_on = $4, updated_by = $5, updated_at = $6`,
		htxID, seasonID, from, to, actor, now); err != nil {
		return fmt.Errorf("production: lưu khung vụ: %w", err)
	}
	return nil
}

// hasDiary cho biết kế hoạch đã có bước nhật ký xác nhận hoặc đợt thu (FN-14 AC-03).
func hasDiary(p planRow) bool { return p.DoneCount > 0 || p.batchCount > 0 }

// isCode cho biết err là lỗi nghiệp vụ mang mã code.
func isCode(err error, code shared.ErrorCode) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == code
}

// idTaken báo INSERT trùng khóa chính constraint (id đã có ở HTX khác, vì bước kiểm trước đó chỉ xem HTX mình).
func idTaken(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}
