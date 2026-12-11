package production

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL ghi kế hoạch (FN-14). Mọi hàm chạy trong transaction của service.

// headCountOf trả số con của kế hoạch vật nuôi, nil với kế hoạch cây trồng.
func headCountOf(v planValues) *int {
	if v.kind != api.PlanKindLivestock {
		return nil
	}
	n := v.heads
	return &n
}

func (r *repository) insertPlan(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v planValues, snap map[string]string, now time.Time) error {
	s, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("production: bản chụp diện tích: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO plan (id, htx_id, season_id, season_kind, season_year, crop_id, crop_name, crop_group, variety_id, variety_name,
  yield_unit, harvest_mode, process_id, process_version, process_code, area_ha, starts_on,
  ends_on, occupied_from, occupied_to, expected_yield, land_snapshot, copied_from_id, created_by, created_at,
  updated_by, updated_at, kind, livestock_id, livestock_breed_id, head_count)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::numeric, $17, $18, $19, $20,
  $21::numeric, $22, $23, $24, $25, $24, $25, $26, $27, $28, $29)`,
		id, htxID, v.season.Id, v.season.Kind, v.season.Year, v.cropID, v.cropName, v.cropGroup, v.varietyID, v.varietyName,
		v.yieldUnit, v.harvestMode, v.process.Id, v.process.Version, v.process.Code, fmtQty(v.area),
		v.starts, v.ends, v.occFrom, v.occTo, fmtQty(v.expected), s, v.copiedFrom, actor, now,
		v.kind, v.livestockID, v.breedID, headCountOf(v)); err != nil {
		if idTaken(err, "plan_pkey") {
			return apperr.New(shared.CodeConflict).Wrap(err)
		}
		return fmt.Errorf("production: lưu kế hoạch: %w", err)
	}
	return nil
}

// planExists cho biết id kế hoạch đã có trong HTX.
func (r *repository) planExists(ctx context.Context, q querier, htxID, id uuid.UUID) (bool, error) {
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM plan WHERE htx_id = $1 AND id = $2)`, htxID, id).Scan(&exists); err != nil {
		return false, fmt.Errorf("production: kiểm id kế hoạch: %w", err)
	}
	return exists, nil
}

func (r *repository) updatePlan(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v planValues, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE plan SET crop_id = $3, crop_name = $4, crop_group = $5, variety_id = $6, variety_name = $7, yield_unit = $8,
  harvest_mode = $9, process_id = $10, process_version = $11, process_code = $12,
  area_ha = $13::numeric, starts_on = $14, ends_on = $15, occupied_from = $16, occupied_to = $17,
  expected_yield = $18::numeric, updated_by = $19, updated_at = $20, kind = $21, livestock_id = $22,
  livestock_breed_id = $23, head_count = $24
WHERE htx_id = $1 AND id = $2`,
		htxID, id, v.cropID, v.cropName, v.cropGroup, v.varietyID, v.varietyName, v.yieldUnit, v.harvestMode, v.process.Id,
		v.process.Version, v.process.Code, fmtQty(v.area), v.starts, v.ends, v.occFrom, v.occTo,
		fmtQty(v.expected), actor, now, v.kind, v.livestockID, v.breedID, headCountOf(v)); err != nil {
		return fmt.Errorf("production: sửa kế hoạch: %w", err)
	}
	return nil
}

func (r *repository) replaceMembers(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID, members []api.PlanMemberInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM plan_member WHERE htx_id = $1 AND plan_id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: xóa thành viên của kế hoạch: %w", err)
	}
	if len(members) == 0 {
		return nil
	}
	staff := make([]uuid.UUID, len(members))
	areas := make([]string, len(members))
	heads := make([]*int, len(members))
	for i, m := range members {
		staff[i], heads[i] = m.StaffId, m.HeadCount
		areas[i] = "0" // thành viên của kế hoạch vật nuôi nhập số con, diện tích 0
		if m.AreaHa != nil {
			areas[i] = *m.AreaHa
		}
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO plan_member (plan_id, staff_id, htx_id, area_ha, head_count)
SELECT $2, u.staff_id, $1, u.area::numeric, u.heads
FROM unnest($3::uuid[], $4::text[], $5::int[]) AS u(staff_id, area, heads)`,
		htxID, planID, staff, areas, heads); err != nil {
		return fmt.Errorf("production: lưu thành viên của kế hoạch: %w", err)
	}
	return nil
}

// harvestPosition trả số thứ tự của bước Thu hoạch: bước cuối có loại việc Thu hoạch; quy trình không có bước nào loại
// Thu hoạch thì là bước cuối (G4-16).
func harvestPosition(p api.ProcessDetail) int {
	pos, last := 0, 0
	for _, st := range p.Stages {
		for _, step := range st.Steps {
			pos++
			if step.Kind == api.ProcessStepKindHarvest {
				last = pos
			}
		}
	}
	if last == 0 {
		return pos
	}
	return last
}

// generateSteps sinh N bước nhật ký theo bản quy trình (BR-05), chụp lại cách tính ngày của bước; ngày dự kiến tính ở
// recomputeDueDates.
func (r *repository) generateSteps(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID, p api.ProcessDetail, starts, now time.Time) error {
	harvest := harvestPosition(p)
	pos := 0
	for _, st := range p.Stages {
		for _, step := range st.Steps {
			pos++
			mats := make([]api.SuggestedMaterial, 0, len(step.Materials))
			for _, m := range step.Materials {
				sm := api.SuggestedMaterial{MaterialId: m.MaterialId, QtyPerHa: m.QtyPerHa}
				if m.MaterialName != nil {
					sm.MaterialName = *m.MaterialName
				}
				if m.Unit != nil {
					sm.Unit = *m.Unit
				}
				mats = append(mats, sm)
			}
			js, err := json.Marshal(mats)
			if err != nil {
				return fmt.Errorf("production: vật tư gợi ý: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO diary_step (id, htx_id, plan_id, position, stage_name, name, guide, day_ref, day_offset, day_to, due_on,
  photo_required, machine_type_id, machine_type_name, suggested_materials, is_harvest, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`,
				uuid.Must(uuid.NewV7()), htxID, planID, pos, st.Name, step.Name, step.Guide, step.DayRef, step.DayOffset,
				step.DayTo, starts, step.PhotoRequired, step.MachineTypeId, step.MachineTypeName, js, pos == harvest,
				now); err != nil {
				return fmt.Errorf("production: sinh bước nhật ký: %w", err)
			}
		}
	}
	return r.recomputeDueDates(ctx, tx, htxID, planID)
}

func (r *repository) deleteSteps(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM diary_step WHERE htx_id = $1 AND plan_id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: xóa bước nhật ký: %w", err)
	}
	return nil
}

// recomputeDueDates tính ngày làm được (due_on) và hạn cuối (due_until) của các bước nhật ký theo cách tính ngày đã
// chụp từ quy trình: start, stage tính từ ngày bắt đầu kế hoạch (mốc gốc); expected_harvest từ ngày kết thúc kế hoạch
// (ngày thu hoạch dự kiến); actual_harvest từ ngày làm bước Thu hoạch, chưa thu thì tạm theo ngày dự kiến và không báo
// trễ; none làm được từ ngày bắt đầu, không báo trễ. Gọi khi sinh bước, đổi thời gian kế hoạch, xong hoặc mở lại thu
// hoạch (AC-03: kế hoạch đã có nhật ký chỉ sửa thời gian).
func (r *repository) recomputeDueDates(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
WITH base AS (
  SELECT d.id, d.day_offset, d.day_to,
         CASE d.day_ref WHEN 'expected_harvest' THEN p.ends_on
                        WHEN 'actual_harvest' THEN COALESCE(h.done_on, p.ends_on)
                        ELSE p.starts_on END AS anchor,
         d.day_ref = 'none' OR (d.day_ref = 'actual_harvest' AND h.done_on IS NULL) AS open
  FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id
  LEFT JOIN diary_step h ON h.htx_id = d.htx_id AND h.plan_id = d.plan_id AND h.is_harvest
  WHERE d.htx_id = $1 AND d.plan_id = $2
)
UPDATE diary_step d SET due_on = b.anchor + b.day_offset,
  due_until = CASE WHEN b.open OR b.day_to IS NULL THEN NULL ELSE b.anchor + b.day_to END
FROM base b WHERE d.id = b.id AND d.htx_id = $1`, htxID, planID); err != nil {
		return fmt.Errorf("production: tính lại ngày dự kiến: %w", err)
	}
	return nil
}

func (r *repository) deletePlan(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID) error {
	// Đợt thu đã xóa mềm (ghi nhầm) không giữ kế hoạch lại.
	if _, err := tx.Exec(ctx, `DELETE FROM harvest_batch WHERE htx_id = $1 AND plan_id = $2 AND deleted_at IS NOT NULL`, htxID, id); err != nil {
		return fmt.Errorf("production: bỏ kế hoạch: %w", err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM plan WHERE htx_id = $1 AND id = $2`, htxID, id); err != nil {
		return fmt.Errorf("production: bỏ kế hoạch: %w", err)
	}
	return nil
}

func (r *repository) closePlan(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, skipped int, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE plan SET status = 'closed', closed_at = $3, closed_by = $4, skipped_steps = $5, updated_by = $4, updated_at = $3
WHERE htx_id = $1 AND id = $2`, htxID, id, now, actor, skipped); err != nil {
		return fmt.Errorf("production: chốt vụ: %w", err)
	}
	return nil
}

// syncStatus đặt trạng thái Nháp / Đang thực hiện theo số bước đã xác nhận (BR-06); kế hoạch đã chốt giữ nguyên.
func (r *repository) syncStatus(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `
UPDATE plan p SET status = CASE WHEN EXISTS (SELECT 1 FROM diary_step d WHERE d.plan_id = p.id AND d.status = 'confirmed')
  THEN 'in_progress' ELSE 'draft' END
WHERE p.htx_id = $1 AND p.id = $2 AND p.status <> 'closed'`, htxID, planID); err != nil {
		return fmt.Errorf("production: cập nhật trạng thái kế hoạch: %w", err)
	}
	return nil
}

func (r *repository) insertFeedback(ctx context.Context, htxID, actor, id, processID uuid.UUID, version int, content string, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `
INSERT INTO process_feedback (id, htx_id, process_id, process_version, content, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (id) DO NOTHING`, id, htxID, processID, version, content, actor, now); err != nil {
		return fmt.Errorf("production: lưu góp ý quy trình: %w", err)
	}
	return nil
}

// updateOccupancy cập nhật khoảng chiếm đất của kế hoạch mùa "Cả năm" khi HTX đổi khung vụ (BR-02).
func (r *repository) updateOccupancy(ctx context.Context, tx pgx.Tx, htxID, seasonID uuid.UUID, from, to time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE plan SET occupied_from = $3, occupied_to = $4
WHERE htx_id = $1 AND season_id = $2 AND season_kind = 'whole_year' AND status <> 'closed'`, htxID, seasonID, from, to); err != nil {
		return fmt.Errorf("production: cập nhật khoảng chiếm đất: %w", err)
	}
	return nil
}
