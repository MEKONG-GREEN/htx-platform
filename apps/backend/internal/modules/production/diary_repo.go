package production

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL nhật ký (FN-15) và máy móc sử dụng dùng chung với đợt thu (FN-16).

const stepSelect = `
SELECT d.id, d.plan_id, d.position, d.stage_name, d.name, d.guide, d.due_on, d.due_until, d.photo_required, d.machine_type_id,
       d.machine_type_name, d.suggested_materials, d.is_harvest, d.status, d.done_on, d.area_ha::text, d.deviation, d.note,
       d.confirmed_at, u.full_name, d.adjusted_after_close,
       (SELECT count(*) FROM diary_photo ph WHERE ph.step_id = d.id), d.updated_at
FROM diary_step d LEFT JOIN "user" u ON u.id = d.confirmed_by`

func scanStep(row pgx.Row) (api.DiaryStep, error) {
	var (
		st          api.DiaryStep
		due         time.Time
		until       *time.Time
		done        *time.Time
		area        *string
		sugg        []byte
		status      string
		confirmedBy *string
	)
	err := row.Scan(&st.Id, &st.PlanId, &st.Position, &st.StageName, &st.Name, &st.Guide, &due, &until, &st.PhotoRequired,
		&st.MachineTypeId, &st.MachineTypeName, &sugg, &st.IsHarvest, &status, &done, &area, &st.Deviation, &st.Note,
		&st.ConfirmedAt, &confirmedBy, &st.AdjustedAfterClose, &st.PhotoCount, &st.UpdatedAt)
	if err != nil {
		return st, err
	}
	st.DueOn, st.DueUntil, st.DoneOn = date(due), optDate(until), optDate(done)
	st.Status, st.ConfirmedByName = api.DiaryStepStatus(status), confirmedBy
	if area != nil {
		a := fmtQty(rat(*area))
		st.AreaHa = &a
	}
	st.SuggestedMaterials = []api.SuggestedMaterial{}
	if err := json.Unmarshal(sugg, &st.SuggestedMaterials); err != nil {
		return st, fmt.Errorf("vật tư gợi ý: %w", err)
	}
	st.Materials, st.Machines = []api.MaterialUse{}, []api.MachineUse{}
	return st, nil
}

// steps đọc bước nhật ký của HTX theo điều kiện where (tham số từ $2), kèm vật tư và máy đã ghi.
func (r *repository) steps(ctx context.Context, q querier, htxID uuid.UUID, where string, args ...any) ([]api.DiaryStep, error) {
	rows, err := q.Query(ctx, stepSelect+`
WHERE d.htx_id = $1`+where+`
ORDER BY d.plan_id, d.position`, append([]any{htxID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("production: đọc bước nhật ký: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.DiaryStep, error) { return scanStep(row) })
	if err != nil {
		return nil, fmt.Errorf("production: đọc bước nhật ký: %w", err)
	}
	if out == nil {
		out = []api.DiaryStep{}
	}
	ids := make([]uuid.UUID, len(out))
	idx := make(map[uuid.UUID]int, len(out))
	for i, st := range out {
		ids[i], idx[st.Id] = st.Id, i
	}
	if len(ids) == 0 {
		return out, nil
	}
	mrows, err := q.Query(ctx, `
SELECT step_id, material_id, material_name, unit, qty::text FROM diary_material
WHERE htx_id = $1 AND step_id = ANY($2) ORDER BY material_name`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("production: đọc vật tư sử dụng: %w", err)
	}
	defer mrows.Close()
	for mrows.Next() {
		var (
			step       uuid.UUID
			m          api.MaterialUse
			name, unit string
			qty        string
		)
		if err := mrows.Scan(&step, &m.MaterialId, &name, &unit, &qty); err != nil {
			return nil, fmt.Errorf("production: đọc vật tư sử dụng: %w", err)
		}
		m.MaterialName, m.Unit, m.Qty = &name, &unit, fmtQty(rat(qty))
		out[idx[step]].Materials = append(out[idx[step]].Materials, m)
	}
	if err := mrows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc vật tư sử dụng: %w", err)
	}
	machines, err := r.machines(ctx, q, htxID, "diary_step_id", ids)
	if err != nil {
		return nil, err
	}
	for id, m := range machines {
		out[idx[id]].Machines = m
	}
	return out, nil
}

// step đọc một bước; forUpdate khóa dòng.
func (r *repository) step(ctx context.Context, q querier, htxID, id uuid.UUID, forUpdate bool) (api.DiaryStep, error) {
	if forUpdate {
		var x uuid.UUID
		err := q.QueryRow(ctx, `SELECT id FROM diary_step WHERE htx_id = $1 AND id = $2 FOR UPDATE`, htxID, id).Scan(&x)
		if errors.Is(err, pgx.ErrNoRows) {
			return api.DiaryStep{}, notFound()
		}
		if err != nil {
			return api.DiaryStep{}, fmt.Errorf("production: khóa bước nhật ký: %w", err)
		}
	}
	l, err := r.steps(ctx, q, htxID, ` AND d.id = $2`, id)
	if err != nil {
		return api.DiaryStep{}, err
	}
	if len(l) == 0 {
		return api.DiaryStep{}, notFound()
	}
	return l[0], nil
}

// nextStep là bước chưa xác nhận đầu tiên của kế hoạch (NhatKyXong "Việc tiếp theo").
func (r *repository) nextStep(ctx context.Context, q querier, htxID, planID uuid.UUID) (*api.DiaryStep, error) {
	l, err := r.steps(ctx, q, htxID, ` AND d.plan_id = $2 AND d.status = 'pending' AND d.position = (
  SELECT min(position) FROM diary_step x WHERE x.plan_id = $2 AND x.status = 'pending')`, planID)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// machines đọc máy móc sử dụng theo cột cha (diary_step_id hoặc harvest_batch_id).
func (r *repository) machines(ctx context.Context, q querier, htxID uuid.UUID, parent string, ids []uuid.UUID) (map[uuid.UUID][]api.MachineUse, error) {
	if parent != "diary_step_id" && parent != "harvest_batch_id" {
		return nil, fmt.Errorf("production: cột cha máy móc không hợp lệ: %s", parent)
	}
	rows, err := q.Query(ctx, `
SELECT `+parent+`, machine_type_id, machine_type_name, work_unit, machine_count, source, workload::text FROM machine_usage
WHERE htx_id = $1 AND `+parent+` = ANY($2) ORDER BY id`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("production: đọc máy móc sử dụng: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]api.MachineUse{}
	for rows.Next() {
		var (
			id             uuid.UUID
			m              api.MachineUse
			unit, src, wld string
		)
		if err := rows.Scan(&id, &m.MachineTypeId, &m.MachineTypeName, &unit, &m.MachineCount, &src, &wld); err != nil {
			return nil, fmt.Errorf("production: đọc máy móc sử dụng: %w", err)
		}
		m.WorkUnit, m.Source, m.Workload = api.WorkUnit(unit), api.MachineSource(src), fmtQty(rat(wld))
		out[id] = append(out[id], m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc máy móc sử dụng: %w", err)
	}
	return out, nil
}

// replaceMachines ghi lại máy móc sử dụng của một bước hoặc đợt thu.
func (r *repository) replaceMachines(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, parent string, id uuid.UUID, ms []api.MachineUse) error {
	if parent != "diary_step_id" && parent != "harvest_batch_id" {
		return fmt.Errorf("production: cột cha máy móc không hợp lệ: %s", parent)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM machine_usage WHERE htx_id = $1 AND `+parent+` = $2`, htxID, id); err != nil {
		return fmt.Errorf("production: xóa máy móc sử dụng: %w", err)
	}
	for _, m := range ms {
		if _, err := tx.Exec(ctx, `
INSERT INTO machine_usage (id, htx_id, `+parent+`, machine_type_id, machine_type_name, work_unit, machine_count, source, workload)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::numeric)`, uuid.Must(uuid.NewV7()), htxID, id, m.MachineTypeId, m.MachineTypeName,
			m.WorkUnit, m.MachineCount, m.Source, m.Workload); err != nil {
			return fmt.Errorf("production: lưu máy móc sử dụng: %w", err)
		}
	}
	return nil
}

func (r *repository) replaceMaterials(ctx context.Context, tx pgx.Tx, htxID, stepID uuid.UUID, ms []api.MaterialUse) error {
	if _, err := tx.Exec(ctx, `DELETE FROM diary_material WHERE htx_id = $1 AND step_id = $2`, htxID, stepID); err != nil {
		return fmt.Errorf("production: xóa vật tư sử dụng: %w", err)
	}
	for _, m := range ms {
		if _, err := tx.Exec(ctx, `
INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty) VALUES ($1, $2, $3, $4, $5, $6::numeric)`,
			stepID, htxID, m.MaterialId, deref(m.MaterialName), deref(m.Unit), m.Qty); err != nil {
			return fmt.Errorf("production: lưu vật tư sử dụng: %w", err)
		}
	}
	return nil
}

// work là nội dung đã kiểm của một lần xác nhận hoặc sửa bước.
type work struct {
	doneOn    time.Time
	area      *string // nil với kế hoạch vật nuôi
	deviation bool
	note      *string
	materials []api.MaterialUse
	machines  []api.MachineUse
}

func (r *repository) saveWork(ctx context.Context, tx pgx.Tx, htxID, actor, stepID uuid.UUID, w work, confirm, adjusted bool, now time.Time) error {
	q := `UPDATE diary_step SET done_on = $3, area_ha = $4::numeric, deviation = $5, note = $6, updated_by = $7, updated_at = $8,
  adjusted_after_close = adjusted_after_close OR $9`
	if confirm {
		q += `, status = 'confirmed', confirmed_by = $7, confirmed_at = $8`
	}
	if _, err := tx.Exec(ctx, q+` WHERE htx_id = $1 AND id = $2`, htxID, stepID, w.doneOn, w.area, w.deviation, w.note, actor, now, adjusted); err != nil {
		return fmt.Errorf("production: lưu bước nhật ký: %w", err)
	}
	if err := r.replaceMaterials(ctx, tx, htxID, stepID, w.materials); err != nil {
		return err
	}
	return r.replaceMachines(ctx, tx, htxID, "diary_step_id", stepID, w.machines)
}

// unconfirmStep đưa bước về danh sách cần làm; xóa vật tư, máy đã ghi (ảnh giữ lại).
func (r *repository) unconfirmStep(ctx context.Context, tx pgx.Tx, htxID, actor, stepID uuid.UUID, adjusted bool, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE diary_step SET status = 'pending', done_on = NULL, area_ha = NULL, deviation = false, note = NULL, confirmed_by = NULL,
  confirmed_at = NULL, updated_by = $3, updated_at = $4, adjusted_after_close = adjusted_after_close OR $5
WHERE htx_id = $1 AND id = $2`, htxID, stepID, actor, now, adjusted); err != nil {
		return fmt.Errorf("production: bỏ xác nhận bước: %w", err)
	}
	if err := r.replaceMaterials(ctx, tx, htxID, stepID, nil); err != nil {
		return err
	}
	return r.replaceMachines(ctx, tx, htxID, "diary_step_id", stepID, nil)
}

// --- ảnh ---

const photoSelect = `SELECT id, step_id, object_key, taken_at, lat::text, lng::text, uploaded_at FROM diary_photo`

type photoRow struct {
	api.DiaryPhoto
	key string
}

func scanPhoto(row pgx.Row) (photoRow, error) {
	var (
		p        photoRow
		uploaded *time.Time
	)
	err := row.Scan(&p.Id, &p.StepId, &p.key, &p.TakenAt, &p.Lat, &p.Lng, &uploaded)
	p.Uploaded = uploaded != nil
	return p, err
}

func (r *repository) photos(ctx context.Context, q querier, htxID, stepID uuid.UUID) ([]photoRow, error) {
	rows, err := q.Query(ctx, photoSelect+` WHERE htx_id = $1 AND step_id = $2 ORDER BY created_at, id`, htxID, stepID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc ảnh: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (photoRow, error) { return scanPhoto(row) })
	if err != nil {
		return nil, fmt.Errorf("production: đọc ảnh: %w", err)
	}
	return out, nil
}

func (r *repository) photo(ctx context.Context, q querier, htxID, id uuid.UUID) (photoRow, error) {
	p, err := scanPhoto(q.QueryRow(ctx, photoSelect+` WHERE htx_id = $1 AND id = $2`, htxID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, notFound()
	}
	if err != nil {
		return p, fmt.Errorf("production: đọc ảnh: %w", err)
	}
	return p, nil
}

func (r *repository) insertPhoto(ctx context.Context, tx pgx.Tx, htxID, actor, stepID uuid.UUID, in api.PhotoInput, key string, now time.Time) error {
	if _, err := tx.Exec(ctx, `
INSERT INTO diary_photo (id, htx_id, step_id, object_key, taken_at, lat, lng, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6::numeric, $7::numeric, $8, $9)`, in.Id, htxID, stepID, key, in.TakenAt, in.Lat, in.Lng, actor, now); err != nil {
		if idTaken(err, "diary_photo_pkey") {
			return apperr.New(shared.CodeConflict).Wrap(err)
		}
		return fmt.Errorf("production: lưu ảnh: %w", err)
	}
	return nil
}

func (r *repository) markUploaded(ctx context.Context, htxID, id uuid.UUID, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `UPDATE diary_photo SET uploaded_at = COALESCE(uploaded_at, $3) WHERE htx_id = $1 AND id = $2`, htxID, id, now); err != nil {
		return fmt.Errorf("production: đánh dấu ảnh đã lên kho: %w", err)
	}
	return nil
}

// photoExists cho biết id ảnh đã có trong HTX: khai báo ảnh gửi lại từ outbox không tạo bản trùng.
// Id đã có ở HTX khác thì insertPhoto trả CONFLICT từ khóa chính.
func (r *repository) photoExists(ctx context.Context, q querier, htxID, id uuid.UUID) (bool, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM diary_photo WHERE htx_id = $1 AND id = $2)`, htxID, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("production: đọc ảnh: %w", err)
	}
	return exists, nil
}
