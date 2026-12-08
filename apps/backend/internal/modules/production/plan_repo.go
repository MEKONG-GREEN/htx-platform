package production

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// SQL ghi kế hoạch (FN-14). Mọi hàm chạy trong transaction của service.

func (r *repository) insertPlan(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v planValues, snap snapshot, now time.Time) error {
	s, err := json.Marshal(snap)
	if err != nil {
		return fmt.Errorf("production: bản chụp diện tích: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO plan (id, htx_id, season_id, season_kind, season_year, crop_id, crop_name, crop_group, variety_id, variety_name,
  yield_unit, harvest_mode, process_id, process_version, process_code, land_type_id, land_type_name, area_ha, starts_on,
  ends_on, occupied_from, occupied_to, expected_yield, intercrop, land_snapshot, copied_from_id, created_by, created_at,
  updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18::numeric, $19, $20, $21, $22,
  $23::numeric, $24, $25, $26, $27, $28, $27, $28)`,
		id, htxID, v.season.Id, v.season.Kind, v.season.Year, v.cropID, v.cropName, v.cropGroup, v.varietyID, v.varietyName,
		v.yieldUnit, v.harvestMode, v.process.Id, v.process.Version, v.process.Code, v.landType, v.landTypeName, fmtQty(v.area),
		v.starts, v.ends, v.occFrom, v.occTo, fmtQty(v.expected), v.intercrop, s, v.copiedFrom, actor, now); err != nil {
		return fmt.Errorf("production: lưu kế hoạch: %w", err)
	}
	return nil
}

func (r *repository) updatePlan(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v planValues, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE plan SET crop_id = $3, crop_name = $4, crop_group = $5, variety_id = $6, variety_name = $7, yield_unit = $8,
  harvest_mode = $9, process_id = $10, process_version = $11, process_code = $12, land_type_id = $13, land_type_name = $14,
  area_ha = $15::numeric, starts_on = $16, ends_on = $17, occupied_from = $18, occupied_to = $19,
  expected_yield = $20::numeric, intercrop = $21, updated_by = $22, updated_at = $23
WHERE htx_id = $1 AND id = $2`,
		htxID, id, v.cropID, v.cropName, v.cropGroup, v.varietyID, v.varietyName, v.yieldUnit, v.harvestMode, v.process.Id,
		v.process.Version, v.process.Code, v.landType, v.landTypeName, fmtQty(v.area), v.starts, v.ends, v.occFrom, v.occTo,
		fmtQty(v.expected), v.intercrop, actor, now); err != nil {
		return fmt.Errorf("production: sửa kế hoạch: %w", err)
	}
	return nil
}

func (r *repository) replaceParcels(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID, parcels []api.PlanParcelInput) error {
	if _, err := tx.Exec(ctx, `DELETE FROM plan_parcel WHERE htx_id = $1 AND plan_id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: xóa thửa của kế hoạch: %w", err)
	}
	for _, p := range parcels {
		if _, err := tx.Exec(ctx, `INSERT INTO plan_parcel (plan_id, parcel_id, htx_id, area_ha) VALUES ($1, $2, $3, $4::numeric)`,
			planID, p.ParcelId, htxID, p.AreaHa); err != nil {
			return fmt.Errorf("production: lưu thửa của kế hoạch: %w", err)
		}
	}
	return nil
}

// generateSteps sinh N bước nhật ký theo bản quy trình (BR-05): ngày dự kiến = ngày bắt đầu + ngày thứ; bước cuối là
// bước Thu hoạch (G4-16).
func (r *repository) generateSteps(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID, p api.ProcessDetail, starts, now time.Time) error {
	total := stepCount(p)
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
INSERT INTO diary_step (id, htx_id, plan_id, position, stage_name, name, guide, day_offset, due_on, photo_required,
  machine_type_id, machine_type_name, suggested_materials, is_harvest, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
				uuid.Must(uuid.NewV7()), htxID, planID, pos, st.Name, step.Name, step.Guide, step.DayOffset,
				starts.AddDate(0, 0, step.DayOffset), step.PhotoRequired, step.MachineTypeId, step.MachineTypeName, js,
				pos == total, now); err != nil {
				return fmt.Errorf("production: sinh bước nhật ký: %w", err)
			}
		}
	}
	return nil
}

func (r *repository) deleteSteps(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `DELETE FROM diary_step WHERE htx_id = $1 AND plan_id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: xóa bước nhật ký: %w", err)
	}
	return nil
}

// shiftDueDates tính lại ngày dự kiến khi đổi ngày bắt đầu (AC-03: kế hoạch đã có nhật ký chỉ sửa thời gian).
func (r *repository) shiftDueDates(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID, starts time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE diary_step SET due_on = $3::date + day_offset WHERE htx_id = $1 AND plan_id = $2`,
		htxID, planID, starts); err != nil {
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
