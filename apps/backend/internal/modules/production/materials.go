package production

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Dữ liệu kế hoạch cho module khác (G5): kho vật tư cần bước quy trình và định mức vật tư (FN-19 B3, FN-17 BR-04),
// Thành viên HTX cần kế hoạch đã tham gia (FN-13 luồng phụ).

// StocktakeChecker trả có lần kiểm kê đã lưu trong khoảng [from, to] (FN-17 BR-05). Module kho vật tư thỏa.
type StocktakeChecker interface {
	HasSavedStocktake(ctx context.Context, htxID uuid.UUID, from, to time.Time) (bool, error)
}

// DiaryMaterial là tổng một vật tư ghi trong nhật ký của kế hoạch (FN-15 B4b).
type DiaryMaterial struct {
	Name, Unit, Qty string
}

// MaterialPlans trả kế hoạch của HTX kèm bước và định mức vật tư; includeClosed = false bỏ kế hoạch đã chốt.
func (s *service) MaterialPlans(ctx context.Context, htxID uuid.UUID, includeClosed bool) ([]api.PlanOption, error) {
	return s.repo.materialPlans(ctx, htxID, nil, includeClosed)
}

// MaterialPlan trả một kế hoạch kèm bước và định mức vật tư.
func (s *service) MaterialPlan(ctx context.Context, htxID, planID uuid.UUID) (api.PlanOption, error) {
	out, err := s.repo.materialPlans(ctx, htxID, &planID, true)
	if err != nil {
		return api.PlanOption{}, err
	}
	if len(out) == 0 {
		return api.PlanOption{}, notFound()
	}
	return out[0], nil
}

// DiaryMaterials trả tổng vật tư ghi ở các bước nhật ký đã xác nhận của kế hoạch, theo vật tư.
func (s *service) DiaryMaterials(ctx context.Context, htxID, planID uuid.UUID) (map[uuid.UUID]DiaryMaterial, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT dm.material_id, min(dm.material_name), min(dm.unit), sum(dm.qty)::text
FROM diary_material dm JOIN diary_step ds ON ds.id = dm.step_id
WHERE dm.htx_id = $1 AND ds.htx_id = $1 AND ds.plan_id = $2 AND ds.status = 'confirmed'
GROUP BY dm.material_id`, htxID, planID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc vật tư nhật ký: %w", err)
	}
	out := map[uuid.UUID]DiaryMaterial{}
	for rows.Next() {
		var (
			id uuid.UUID
			m  DiaryMaterial
		)
		if err := rows.Scan(&id, &m.Name, &m.Unit, &m.Qty); err != nil {
			return nil, fmt.Errorf("production: đọc vật tư nhật ký: %w", err)
		}
		m.Qty = fmtQty(rat(m.Qty))
		out[id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc vật tư nhật ký: %w", err)
	}
	return out, nil
}

// PlansOfMember trả kế hoạch Thành viên HTX tham gia, mới nhất trước.
func (s *service) PlansOfMember(ctx context.Context, htxID, staffID uuid.UUID) ([]api.StaffPlan, error) {
	out := []api.StaffPlan{}
	rows, err := s.repo.pool.Query(ctx, `
SELECT p.id, p.crop_name, p.variety_name, p.season_kind, p.season_year, p.status
FROM plan p
WHERE p.htx_id = $1 AND EXISTS (SELECT 1 FROM plan_member m WHERE m.plan_id = p.id AND m.htx_id = $1 AND m.staff_id = $2)
ORDER BY p.season_year DESC, p.starts_on DESC, p.crop_name`, htxID, staffID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch của thành viên: %w", err)
	}
	for rows.Next() {
		var (
			p            api.StaffPlan
			kind, status string
		)
		if err := rows.Scan(&p.Id, &p.CropName, &p.VarietyName, &kind, &p.SeasonYear, &status); err != nil {
			return nil, fmt.Errorf("production: đọc kế hoạch của thành viên: %w", err)
		}
		p.SeasonKind, p.Status = api.SeasonKind(kind), api.PlanStatus(status)
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch của thành viên: %w", err)
	}
	return out, nil
}

func (r *repository) materialPlans(ctx context.Context, htxID uuid.UUID, planID *uuid.UUID, includeClosed bool) ([]api.PlanOption, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, kind, head_count, crop_name, variety_name, season_kind, season_year, area_ha::text, status FROM plan
WHERE htx_id = $1 AND ($2::uuid IS NULL OR id = $2) AND ($3 OR status <> 'closed')
ORDER BY season_year DESC, starts_on DESC, crop_name, variety_name`, htxID, planID, includeClosed)
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	plans := []api.PlanOption{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var (
			p            api.PlanOption
			kind, status string
		)
		if err := rows.Scan(&p.Id, &p.Kind, &p.HeadCount, &p.CropName, &p.VarietyName, &kind, &p.SeasonYear, &p.AreaHa, &status); err != nil {
			return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
		}
		p.SeasonKind, p.Status, p.AreaHa, p.Steps = api.SeasonKind(kind), api.PlanStatus(status), fmtQty(rat(p.AreaHa)), []api.PlanStepOption{}
		index[p.Id] = len(plans)
		plans = append(plans, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	if len(plans) == 0 {
		return plans, nil
	}
	ids := make([]uuid.UUID, len(plans))
	for i, p := range plans {
		ids[i] = p.Id
	}
	steps, err := r.pool.Query(ctx, `
SELECT id, plan_id, position, name, due_on, suggested_materials FROM diary_step
WHERE htx_id = $1 AND plan_id = ANY($2) ORDER BY plan_id, position`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("production: đọc bước: %w", err)
	}
	defer steps.Close()
	for steps.Next() {
		var (
			st     api.PlanStepOption
			plan   uuid.UUID
			due    time.Time
			matsJS []byte
		)
		if err := steps.Scan(&st.Id, &plan, &st.Position, &st.Name, &due, &matsJS); err != nil {
			return nil, fmt.Errorf("production: đọc bước: %w", err)
		}
		var mats []api.SuggestedMaterial
		if err := json.Unmarshal(matsJS, &mats); err != nil {
			return nil, fmt.Errorf("production: vật tư gợi ý: %w", err)
		}
		p := &plans[index[plan]]
		area := rat(p.AreaHa)
		st.DueOn = date(due)
		st.Materials = make([]api.PlanStepMaterial, 0, len(mats))
		for _, m := range mats {
			// Định mức = lượng/ha × diện tích kế hoạch (FN-04 BR-02). Kế hoạch vật nuôi không có diện tích nên định mức là 0:
			// màn không gợi ý số lượng theo ha cho kế hoạch vật nuôi.
			norm := new(big.Rat).Mul(rat(m.QtyPerHa), area)
			st.Materials = append(st.Materials, api.PlanStepMaterial{
				MaterialId: m.MaterialId, MaterialName: m.MaterialName, Unit: m.Unit, QtyPerHa: fmtQty(rat(m.QtyPerHa)), Norm: fmtQty(norm),
			})
		}
		p.Steps = append(p.Steps, st)
	}
	if err := steps.Err(); err != nil {
		return nil, fmt.Errorf("production: đọc bước: %w", err)
	}
	return plans, nil
}

// requireStocktake chặn chốt vụ khi vụ chưa có lần kiểm kê kho đã lưu từ ngày bắt đầu khung vụ (HTX chọn ở Bước 1,
// chưa chọn thì khung chuẩn Admin) đến hôm nay (FN-17 BR-05, G5-16).
func (s *service) requireStocktake(ctx context.Context, q querier, htxID, seasonID uuid.UUID, today time.Time) error {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return err
	}
	frames, err := s.repo.htxSeasons(ctx, q, htxID)
	if err != nil {
		return err
	}
	from, _ := frame(se, frames)
	ok, err := s.stocktakes.HasSavedStocktake(ctx, htxID, from, today)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.New(shared.CodeStocktakeRequired)
	}
	return nil
}

// PlanMembers trả thành viên tham gia của các kế hoạch.
func (s *service) PlanMembers(ctx context.Context, htxID uuid.UUID, planIDs []uuid.UUID) (map[uuid.UUID][]api.PlanMember, error) {
	return s.repo.planMembers(ctx, s.repo.pool, htxID, planIDs)
}
