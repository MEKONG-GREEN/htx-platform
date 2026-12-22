package admindata

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auditlog"
)

// photoTTL là hạn link xem ảnh.
const photoTTL = 15 * time.Minute

// DiaryGroups là "Nhóm theo HTX" của WebDLNhatKyHTX (FN-31 B3).
func (s *service) DiaryGroups(ctx context.Context, f Filter) (api.AdminDiaryGroups, error) {
	q, err := s.prepare(ctx, sections[api.AdminDataSectionKeyDiary], f)
	if err != nil {
		return api.AdminDiaryGroups{}, err
	}
	out := api.AdminDiaryGroups{Season: q.season, Items: []api.AdminDiaryGroup{}}
	rows, err := s.pool.Query(ctx, `
SELECT h.id, h.name,
       count(*) FILTER (WHERE d.status = 'confirmed' AND ($4::date IS NULL OR d.done_on >= $4) AND ($5::date IS NULL OR d.done_on <= $5)),
       count(DISTINCT d.plan_id),
       count(*) FILTER (WHERE d.due_on <= $6 AND d.status = 'confirmed'),
       count(*) FILTER (WHERE d.due_on <= $6),
       count(*) FILTER (WHERE d.status = 'confirmed' AND (d.due_until IS NULL OR d.done_on <= d.due_until)),
       count(*) FILTER (WHERE d.status = 'confirmed'),
       count(*) FILTER (WHERE d.status = 'confirmed' AND ($4::date IS NULL OR d.done_on >= $4) AND ($5::date IS NULL OR d.done_on <= $5)
                          AND (d.deviation OR (d.photo_required AND NOT EXISTS (
                               SELECT 1 FROM diary_photo f WHERE f.htx_id = d.htx_id AND f.step_id = d.id))))
FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id JOIN htx h ON h.id = d.htx_id
WHERE ($1::uuid IS NULL OR d.htx_id = $1) AND ($2::uuid IS NULL OR p.season_id = $2) AND ($3::uuid IS NULL OR d.plan_id = $3)
  AND ($7::uuid IS NULL OR p.crop_id = $7) AND ($8::uuid IS NULL OR p.livestock_id = $8)
GROUP BY h.id, h.name ORDER BY h.name`, q.HtxID, q.seasonID(), q.PlanID, q.From, q.To, q.today, q.CropID, q.LivestockID)
	if err != nil {
		return out, fmt.Errorf("admindata: nhóm nhật ký: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			g                api.AdminDiaryGroup
			onTime, allConfd int
		)
		if err := rows.Scan(&g.HtxId, &g.HtxName, &g.Records, &g.Plans, &g.Confirmed, &g.Due, &onTime, &allConfd, &g.NeedReview); err != nil {
			return out, fmt.Errorf("admindata: nhóm nhật ký: %w", err)
		}
		g.OnTimePct = pct(onTime, allConfd)
		out.Items = append(out.Items, g)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("admindata: nhóm nhật ký: %w", err)
	}
	return out, nil
}

// DiaryStep là WebDLNhatKyCT (FN-31 B4); ghi nhật ký truy cập (BR-03).
func (s *service) DiaryStep(ctx context.Context, actor, id uuid.UUID) (api.AdminDiaryStep, error) {
	var (
		st          api.AdminDiaryStep
		due         time.Time
		done        *time.Time
		guide, note *string
		area        *string
	)
	err := s.pool.QueryRow(ctx, `
SELECT d.id, d.htx_id, h.name, d.plan_id, p.crop_name || ' · ' || p.variety_name, d.position, d.stage_name, d.name, d.guide,
       d.due_on, d.done_on, d.area_ha::text, d.deviation, d.note, d.photo_required, d.adjusted_after_close, u.full_name, d.confirmed_at
FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id JOIN htx h ON h.id = d.htx_id
LEFT JOIN "user" u ON u.id = d.confirmed_by
WHERE d.id = $1`, id).Scan(&st.Id, &st.HtxId, &st.HtxName, &st.PlanId, &st.PlanLabel, &st.Position, &st.StageName, &st.Name, &guide,
		&due, &done, &area, &st.Deviation, &note, &st.PhotoRequired, &st.AdjustedAfterClose, &st.ConfirmedByName, &st.ConfirmedAt)
	if isNoRows(err) {
		return st, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return st, fmt.Errorf("admindata: đọc bước nhật ký: %w", err)
	}
	st.Guide, st.Note, st.DueOn = guide, note, apiDate(due)
	if done != nil {
		d := apiDate(*done)
		st.DoneOn = &d
	}
	if area != nil {
		a := fmtQty(rat(*area))
		st.AreaHa = &a
	}
	if st.Materials, err = s.stepMaterials(ctx, st.HtxId, id); err != nil {
		return st, err
	}
	if st.Machines, err = s.stepMachines(ctx, st.HtxId, id); err != nil {
		return st, err
	}
	if st.Photos, err = s.stepPhotos(ctx, st.HtxId, id); err != nil {
		return st, err
	}
	if st.Reviews, err = s.reviews(ctx, st.HtxId, id); err != nil {
		return st, err
	}
	if err := auditlog.Access(ctx, s.pool, actor, &st.HtxId, auditlog.ActionView, "diary_step", id.String(), s.now()); err != nil {
		return st, err
	}
	return st, nil
}

func (s *service) stepMaterials(ctx context.Context, htxID, stepID uuid.UUID) ([]api.AdminStepMaterial, error) {
	rows, err := s.pool.Query(ctx, `
SELECT material_name, qty::text, unit FROM diary_material WHERE htx_id = $1 AND step_id = $2 ORDER BY material_name`, htxID, stepID)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc vật tư bước: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.AdminStepMaterial, error) {
		var m api.AdminStepMaterial
		err := r.Scan(&m.Name, &m.Qty, &m.Unit)
		m.Qty = fmtQty(rat(m.Qty))
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc vật tư bước: %w", err)
	}
	if out == nil {
		out = []api.AdminStepMaterial{}
	}
	return out, nil
}

func (s *service) stepMachines(ctx context.Context, htxID, stepID uuid.UUID) ([]api.AdminStepMachine, error) {
	rows, err := s.pool.Query(ctx, `
SELECT machine_type_name, source, workload::text, work_unit, machine_count
FROM machine_usage WHERE htx_id = $1 AND diary_step_id = $2 ORDER BY machine_type_name`, htxID, stepID)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc máy móc bước: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.AdminStepMachine, error) {
		var m api.AdminStepMachine
		err := r.Scan(&m.Name, &m.Source, &m.Workload, &m.Unit, &m.Count)
		m.Workload = fmtQty(rat(m.Workload))
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc máy móc bước: %w", err)
	}
	if out == nil {
		out = []api.AdminStepMachine{}
	}
	return out, nil
}

func (s *service) stepPhotos(ctx context.Context, htxID, stepID uuid.UUID) ([]api.AdminStepPhoto, error) {
	rows, err := s.pool.Query(ctx, `
SELECT id, COALESCE(taken_at, created_at), object_key, uploaded_at IS NOT NULL
FROM diary_photo WHERE htx_id = $1 AND step_id = $2 ORDER BY COALESCE(taken_at, created_at), id`, htxID, stepID)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc ảnh bước: %w", err)
	}
	type photo struct {
		api.AdminStepPhoto
		key      string
		uploaded bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (photo, error) {
		var p photo
		err := r.Scan(&p.Id, &p.TakenAt, &p.key, &p.uploaded)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc ảnh bước: %w", err)
	}
	out := make([]api.AdminStepPhoto, 0, len(list))
	for _, p := range list {
		// Ảnh mới khai báo, tệp chưa lên kho: không ký link xem (kho trả NoSuchKey), web hiện "Chờ tải lên".
		if p.uploaded && s.files != nil {
			u, err := s.files.PresignGet(ctx, p.key, photoTTL)
			if err != nil {
				return nil, fmt.Errorf("admindata: link ảnh: %w", err)
			}
			p.Url = &u
		}
		out = append(out, p.AdminStepPhoto)
	}
	return out, nil
}
