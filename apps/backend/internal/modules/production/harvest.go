package production

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FN-16 Sản lượng thu hoạch.

// reachedHarvest: kế hoạch đã tới bước Thu hoạch (ngày dự kiến của bước Thu hoạch ≤ hôm nay, FN-15 BR-01) hoặc đã có
// đợt thu (G4-17).
const reachedHarvest = ` AND (EXISTS (SELECT 1 FROM diary_step h WHERE h.plan_id = p.id AND h.is_harvest AND h.due_on <= $2)
  OR EXISTS (SELECT 1 FROM harvest_batch b WHERE b.plan_id = p.id AND b.deleted_at IS NULL))`

func (s *service) HarvestPlans(ctx context.Context, htxID uuid.UUID) (api.PlanSummaryList, error) {
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, vnToday(s.now()), reachedHarvest)
	if err != nil {
		return api.PlanSummaryList{}, err
	}
	out := api.PlanSummaryList{Items: make([]api.PlanSummary, 0, len(plans))}
	for _, p := range plans {
		out.Items = append(out.Items, p.PlanSummary)
	}
	return out, nil
}

func (s *service) Harvest(ctx context.Context, htxID, planID uuid.UUID) (api.HarvestOverview, error) {
	return s.overview(ctx, s.repo.pool, htxID, planID)
}

func (s *service) overview(ctx context.Context, q querier, htxID, planID uuid.UUID) (api.HarvestOverview, error) {
	p, err := s.repo.plan(ctx, q, htxID, planID, vnToday(s.now()), false)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	items, err := s.repo.batches(ctx, q, htxID, ` AND b.plan_id = $2`, planID)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	total, area, heads := new(big.Rat), new(big.Rat), 0
	for _, b := range items {
		total.Add(total, rat(b.Quantity))
		if b.AreaHa != nil {
			area.Add(area, rat(*b.AreaHa))
		}
		if b.HeadCount != nil {
			heads += *b.HeadCount
		}
	}
	out := api.HarvestOverview{Plan: p.PlanSummary, Items: items, TotalQuantity: fmtQty(total), HarvestedHa: fmtQty(area),
		Finished: p.harvestFinishedAt != nil}
	if p.Kind == api.PlanKindLivestock {
		out.HeadCount, out.HeadOut = p.HeadCount, &heads
	}
	return out, nil
}

// harvestValues là HarvestInput đã kiểm.
type harvestValues struct {
	on       time.Time
	area     *string
	heads    *int // số con xuất chuồng (kế hoạch vật nuôi)
	quantity string
	moisture *string
	note     *string
	machines []api.MachineUse
}

// checkHarvest kiểm đợt thu (FN-16 B2, luồng ngoại lệ, BR-05). other là tổng các đợt khác của kế hoạch.
func (s *service) checkHarvest(ctx context.Context, p planRow, in api.HarvestInput, other harvestTotals) (harvestValues, error) {
	var fe httpx.FieldErrors
	v := harvestValues{on: day(in.HarvestedOn.Time), note: httpx.OptionalText(in.Note)}
	if v.on.After(vnToday(s.now())) {
		fe.Add("harvestedOn", "Ngày thu hoạch không được sau hôm nay")
	}
	if q, ok := parsePositive(in.Quantity); ok {
		v.quantity = fmtQty(q)
	} else {
		fe.Add("quantity", "Sản lượng phải là số lớn hơn 0")
	}
	if p.Kind == api.PlanKindLivestock {
		v.heads = checkHeadsOut(&fe, p, in, other.heads)
	} else {
		if in.HeadCount != nil {
			fe.Add("headCount", "Chỉ ghi số con khi xuất chuồng")
		}
		checkCropHarvest(&fe, &v, p, in, other.area)
	}
	ms, err := s.checkMachines(ctx, &fe, "", p, in.Machines)
	if err != nil {
		return v, err
	}
	v.machines = ms
	return v, fe.Err()
}

// checkCropHarvest kiểm diện tích, độ ẩm của đợt thu cây trồng.
func checkCropHarvest(fe *httpx.FieldErrors, v *harvestValues, p planRow, in api.HarvestInput, otherArea *big.Rat) {
	single := p.HarvestMode == api.HarvestModeSingle
	switch a, ok := parsePositive(deref(in.AreaHa)); {
	case in.AreaHa == nil || deref(in.AreaHa) == "":
		if single {
			fe.Add("areaHa", "Nhập diện tích thu trong đợt")
		}
	case !ok:
		fe.Add("areaHa", "Nhập diện tích lớn hơn 0")
	default:
		left := new(big.Rat).Sub(rat(p.AreaHa), otherArea)
		if single && a.Cmp(left) > 0 {
			if left.Sign() < 0 {
				left = new(big.Rat)
			}
			fe.Add("areaHa", fmt.Sprintf("Tổng diện tích thu vượt diện tích kế hoạch (còn %s ha chưa thu)", viNum(fmtQty(left))))
		}
		x := fmtQty(a)
		v.area = &x
	}
	if m := deref(in.MoisturePct); m != "" {
		r, ok := new(big.Rat).SetString(m)
		switch {
		case p.CropGroup != string(api.CropGroupRice):
			fe.Add("moisturePct", "Độ ẩm chỉ ghi với lúa")
		case !pctRe.MatchString(m) || !ok || r.Cmp(big.NewRat(100, 1)) > 0:
			fe.Add("moisturePct", "Độ ẩm từ 0 đến 100%")
		default:
			x := fmtQty(r)
			v.moisture = &x
		}
	}
}

// harvestTotals là tổng diện tích và số con của các đợt còn hiệu lực.
type harvestTotals struct {
	area  *big.Rat
	heads int
}

// harvestTotals cộng diện tích, số con các đợt còn hiệu lực của kế hoạch, trừ đợt exclude.
func (r *repository) harvestTotals(ctx context.Context, q querier, htxID, planID uuid.UUID, exclude *uuid.UUID) (harvestTotals, error) {
	var (
		s string
		t harvestTotals
	)
	err := q.QueryRow(ctx, `
SELECT COALESCE(sum(area_ha), 0)::text, COALESCE(sum(head_count), 0) FROM harvest_batch
WHERE htx_id = $1 AND plan_id = $2 AND deleted_at IS NULL AND ($3::uuid IS NULL OR id <> $3)`, htxID, planID, exclude).Scan(&s, &t.heads)
	if err != nil {
		return t, fmt.Errorf("production: cộng diện tích, số con đã thu: %w", err)
	}
	t.area = rat(s)
	return t, nil
}

func (s *service) CreateHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, in api.HarvestInput) (api.HarvestOverview, error) {
	var fe httpx.FieldErrors
	if in.Id == nil || *in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id đợt thu")
	}
	if in.PlanId == nil || *in.PlanId == uuid.Nil {
		fe.Add("planId", "Chọn kế hoạch")
	}
	if err := fe.Err(); err != nil {
		return api.HarvestOverview{}, err
	}
	planID, id := *in.PlanId, *in.Id
	today, now := vnToday(s.now()), s.now()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		p, err := s.repo.plan(ctx, tx, htxID, planID, today, true)
		if err != nil {
			return err
		}
		if _, err := s.repo.batch(ctx, tx, htxID, id, false); err == nil {
			return nil // gửi lại từ outbox (AC-05 FN-15): đã lưu
		} else if !isCode(err, shared.CodeNotFound) {
			return err
		}
		if p.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		h, err := s.repo.harvestStep(ctx, tx, htxID, planID)
		if err != nil {
			return err
		}
		if h.due.After(today) {
			return httpx.InvalidField("planId", fmt.Sprintf("Kế hoạch chưa tới bước Thu hoạch (dự kiến %s)", h.due.Format("02/01/2006")))
		}
		if p.harvestFinishedAt != nil {
			return httpx.InvalidField("planId", "Kế hoạch đã kết thúc thu hoạch")
		}
		other, err := s.repo.harvestTotals(ctx, tx, htxID, planID, nil)
		if err != nil {
			return err
		}
		v, err := s.checkHarvest(ctx, p, in, other)
		if err != nil {
			return err
		}
		if err := s.repo.insertBatch(ctx, tx, htxID, actor.ID, id, p, v, now); err != nil {
			return err
		}
		if err := s.repo.replaceMachines(ctx, tx, htxID, "harvest_batch_id", id, v.machines); err != nil {
			return err
		}
		if err := s.syncHarvest(ctx, tx, htxID, actor.ID, p, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "harvest.create", "harvest_batch", id, nil, in, now)
	})
	if err != nil {
		return api.HarvestOverview{}, err
	}
	b, err := s.repo.batch(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	return s.overview(ctx, s.repo.pool, htxID, b.PlanId)
}

// syncHarvest: cây thu một lần thu đủ diện tích (vật nuôi xuất chuồng đủ số con) thì bước Thu hoạch tự hoàn thành;
// sửa, xóa đợt làm thiếu thì bước mở lại (FN-16 BR-02, AC-02).
func (s *service) syncHarvest(ctx context.Context, tx pgx.Tx, htxID, actor uuid.UUID, p planRow, now time.Time) error {
	livestock := p.Kind == api.PlanKindLivestock
	if !livestock && p.HarvestMode != api.HarvestModeSingle {
		return nil
	}
	t, err := s.repo.harvestTotals(ctx, tx, htxID, p.Id, nil)
	if err != nil {
		return err
	}
	full := t.area.Cmp(rat(p.AreaHa)) >= 0
	if livestock {
		full = p.HeadCount != nil && t.heads >= *p.HeadCount
	}
	switch {
	case full && p.harvestFinishedAt == nil:
		return s.repo.finishHarvest(ctx, tx, htxID, actor, p.Id, false, now)
	case !full && p.harvestFinishedAt != nil && !p.harvestFinishedManual:
		return s.repo.reopenHarvest(ctx, tx, htxID, actor, p.Id, now)
	}
	return nil
}

// editableBatch đọc đợt thu và kế hoạch; kế hoạch đã chốt thì Quản lý HTX phải nhập lý do (BR-06, BR-07).
func (s *service) editableBatch(ctx context.Context, q querier, htxID, id uuid.UUID, actor Actor, reason *string, lock bool) (api.HarvestBatch, planRow, string, error) {
	b, err := s.repo.batch(ctx, q, htxID, id, lock)
	if err != nil {
		return b, planRow{}, "", err
	}
	p, err := s.repo.plan(ctx, q, htxID, b.PlanId, vnToday(s.now()), lock)
	if err != nil {
		return b, p, "", err
	}
	r, err := closedFor(p, actor, reason)
	return b, p, r, err
}

func (s *service) UpdateHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.HarvestInput) (api.HarvestOverview, error) {
	base, err := requireBase(in.BaseUpdatedAt)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	planID, err := s.repo.batchPlan(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.lockPlan(ctx, tx, htxID, planID); err != nil {
			return err
		}
		if _, err := s.lockBatch(ctx, tx, htxID, id, actor, base); err != nil {
			return err
		}
		now := s.now()
		before, p, reason, err := s.editableBatch(ctx, tx, htxID, id, actor, in.Reason, true)
		if err != nil {
			return err
		}
		other, err := s.repo.harvestTotals(ctx, tx, htxID, p.Id, &id)
		if err != nil {
			return err
		}
		v, err := s.checkHarvest(ctx, p, in, other)
		if err != nil {
			return err
		}
		if err := s.repo.updateBatch(ctx, tx, htxID, actor.ID, id, v, reason != "", now); err != nil {
			return err
		}
		if err := s.repo.replaceMachines(ctx, tx, htxID, "harvest_batch_id", id, v.machines); err != nil {
			return err
		}
		after, err := s.repo.batch(ctx, tx, htxID, id, false)
		if err != nil {
			return err
		}
		if reason != "" {
			if err := adjustment(ctx, tx, htxID, actor.ID, p.Id, "harvest_batch", id, before, after, reason, now); err != nil {
				return err
			}
		} else if err := s.syncHarvest(ctx, tx, htxID, actor.ID, p, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "harvest.update", "harvest_batch", id, before, after, now)
	})
	if err != nil {
		return api.HarvestOverview{}, err
	}
	return s.overview(ctx, s.repo.pool, htxID, planID)
}

// DeleteHarvest là "Xóa đợt này" (chỉ khi ghi nhầm): xóa mềm, giữ lịch sử.
func (s *service) DeleteHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReasonInput) (api.HarvestOverview, error) {
	base, err := requireBase(in.BaseUpdatedAt)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	planID, err := s.repo.batchPlan(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.HarvestOverview{}, err
	}
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.lockPlan(ctx, tx, htxID, planID); err != nil {
			return err
		}
		st, err := s.lockBatch(ctx, tx, htxID, id, actor, base)
		if err != nil || st.deleted {
			// Đã xóa (lockBatch chỉ cho qua khi chính người gửi xóa): gửi lại lần nữa thì coi là xong.
			return err
		}
		now := s.now()
		before, p, reason, err := s.editableBatch(ctx, tx, htxID, id, actor, in.Reason, true)
		if err != nil {
			return err
		}
		if err := s.repo.deleteBatch(ctx, tx, htxID, actor.ID, id, reason != "", now); err != nil {
			return err
		}
		if reason != "" {
			if err := adjustment(ctx, tx, htxID, actor.ID, p.Id, "harvest_batch", id, before, nil, reason, now); err != nil {
				return err
			}
		} else if err := s.syncHarvest(ctx, tx, htxID, actor.ID, p, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "harvest.delete", "harvest_batch", id, before, nil, now)
	})
	if err != nil {
		return api.HarvestOverview{}, err
	}
	return s.overview(ctx, s.repo.pool, htxID, planID)
}

// FinishHarvest là "Kết thúc thu hoạch" (FN-16 B4, BR-02, AC-03; G4-10). Cây thu một lần mất mùa một phần cũng đóng
// được bằng nút này (G4-16, Diệu chốt 08/12); sau đó sửa, xóa đợt thu không tự mở lại bước Thu hoạch.
func (s *service) FinishHarvest(ctx context.Context, htxID uuid.UUID, actor Actor, planID uuid.UUID) (api.HarvestOverview, error) {
	today, now := vnToday(s.now()), s.now()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		p, err := s.repo.plan(ctx, tx, htxID, planID, today, true)
		if err != nil {
			return err
		}
		switch {
		case p.Status == api.PlanStatusClosed:
			return apperr.New(shared.CodePlanClosed)
		case p.harvestFinishedAt != nil:
			return nil
		case p.batchCount == 0:
			return httpx.InvalidField("planId", "Chưa có đợt thu nào")
		}
		if err := s.repo.finishHarvest(ctx, tx, htxID, actor.ID, planID, true, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "harvest.finish", "plan", planID, nil, nil, now)
	})
	if err != nil {
		return api.HarvestOverview{}, err
	}
	return s.overview(ctx, s.repo.pool, htxID, planID)
}

// --- repository ---

const batchSelect = `
SELECT b.id, b.plan_id, b.harvested_on, b.area_ha::text, b.quantity::text, b.unit, b.moisture_pct::text, b.note,
       b.adjusted_after_close, b.created_at, u.full_name, b.head_count, b.updated_at
FROM harvest_batch b JOIN "user" u ON u.id = b.created_by`

func (r *repository) batches(ctx context.Context, q querier, htxID uuid.UUID, where string, args ...any) ([]api.HarvestBatch, error) {
	rows, err := q.Query(ctx, batchSelect+`
WHERE b.htx_id = $1 AND b.deleted_at IS NULL`+where+`
ORDER BY b.harvested_on DESC, b.created_at DESC`, append([]any{htxID}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("production: đọc đợt thu: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.HarvestBatch, error) {
		var (
			b              api.HarvestBatch
			on             time.Time
			area, moisture *string
			unit           string
		)
		err := row.Scan(&b.Id, &b.PlanId, &on, &area, &b.Quantity, &unit, &moisture, &b.Note, &b.AdjustedAfterClose,
			&b.CreatedAt, &b.CreatedByName, &b.HeadCount, &b.UpdatedAt)
		b.HarvestedOn, b.Unit, b.Quantity = date(on), api.YieldUnit(unit), fmtQty(rat(b.Quantity))
		if area != nil {
			a := fmtQty(rat(*area))
			b.AreaHa = &a
		}
		if moisture != nil {
			m := fmtQty(rat(*moisture))
			b.MoisturePct = &m
		}
		b.Machines = []api.MachineUse{}
		return b, err
	})
	if err != nil {
		return nil, fmt.Errorf("production: đọc đợt thu: %w", err)
	}
	if out == nil {
		out = []api.HarvestBatch{}
	}
	ids := make([]uuid.UUID, len(out))
	for i, b := range out {
		ids[i] = b.Id
	}
	if len(ids) == 0 {
		return out, nil
	}
	ms, err := r.machines(ctx, q, htxID, "harvest_batch_id", ids)
	if err != nil {
		return nil, err
	}
	for i := range out {
		if m, ok := ms[out[i].Id]; ok {
			out[i].Machines = m
		}
	}
	return out, nil
}

func (r *repository) batch(ctx context.Context, q querier, htxID, id uuid.UUID, lock bool) (api.HarvestBatch, error) {
	if lock {
		var x uuid.UUID
		err := q.QueryRow(ctx, `SELECT id FROM harvest_batch WHERE htx_id = $1 AND id = $2 AND deleted_at IS NULL FOR UPDATE`, htxID, id).Scan(&x)
		if errors.Is(err, pgx.ErrNoRows) {
			return api.HarvestBatch{}, notFound()
		}
		if err != nil {
			return api.HarvestBatch{}, fmt.Errorf("production: khóa đợt thu: %w", err)
		}
	}
	l, err := r.batches(ctx, q, htxID, ` AND b.id = $2`, id)
	if err != nil {
		return api.HarvestBatch{}, err
	}
	if len(l) == 0 {
		return api.HarvestBatch{}, notFound()
	}
	return l[0], nil
}

type harvestStepRow struct {
	id  uuid.UUID
	due time.Time
}

func (r *repository) harvestStep(ctx context.Context, q querier, htxID, planID uuid.UUID) (harvestStepRow, error) {
	var h harvestStepRow
	err := q.QueryRow(ctx, `SELECT id, due_on FROM diary_step WHERE htx_id = $1 AND plan_id = $2 AND is_harvest`, htxID, planID).Scan(&h.id, &h.due)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, notFound()
	}
	if err != nil {
		return h, fmt.Errorf("production: đọc bước Thu hoạch: %w", err)
	}
	return h, nil
}

func (r *repository) insertBatch(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, p planRow, v harvestValues, now time.Time) error {
	if _, err := tx.Exec(ctx, `
INSERT INTO harvest_batch (id, htx_id, plan_id, harvested_on, area_ha, quantity, unit, moisture_pct, note, created_by,
  created_at, updated_by, updated_at, head_count)
VALUES ($1, $2, $3, $4, $5::numeric, $6::numeric, $7, $8::numeric, $9, $10, $11, $10, $11, $12)`,
		id, htxID, p.Id, v.on, v.area, v.quantity, p.YieldUnit, v.moisture, v.note, actor, now, v.heads); err != nil {
		return fmt.Errorf("production: lưu đợt thu: %w", err)
	}
	return nil
}

func (r *repository) updateBatch(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v harvestValues, adjusted bool, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE harvest_batch SET harvested_on = $3, area_ha = $4::numeric, quantity = $5::numeric, moisture_pct = $6::numeric,
  note = $7, updated_by = $8, updated_at = $9, adjusted_after_close = adjusted_after_close OR $10, head_count = $11
WHERE htx_id = $1 AND id = $2`, htxID, id, v.on, v.area, v.quantity, v.moisture, v.note, actor, now, adjusted, v.heads); err != nil {
		return fmt.Errorf("production: sửa đợt thu: %w", err)
	}
	return nil
}

func (r *repository) deleteBatch(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, adjusted bool, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE harvest_batch SET deleted_at = $3, deleted_by = $4, updated_by = $4, updated_at = $3,
  adjusted_after_close = adjusted_after_close OR $5
WHERE htx_id = $1 AND id = $2`, htxID, id, now, actor, adjusted); err != nil {
		return fmt.Errorf("production: xóa đợt thu: %w", err)
	}
	return nil
}

// finishHarvest xác nhận bước Thu hoạch: ngày làm là ngày thu cuối, diện tích là tổng diện tích đã thu (nếu có).
func (r *repository) finishHarvest(ctx context.Context, tx pgx.Tx, htxID, actor, planID uuid.UUID, manual bool, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE diary_step d SET status = 'confirmed', confirmed_by = $3, confirmed_at = $4, updated_by = $3, updated_at = $4,
  done_on = (SELECT max(harvested_on) FROM harvest_batch b WHERE b.plan_id = d.plan_id AND b.deleted_at IS NULL),
  area_ha = (SELECT NULLIF(COALESCE(sum(area_ha), 0), 0) FROM harvest_batch b WHERE b.plan_id = d.plan_id AND b.deleted_at IS NULL)
WHERE d.htx_id = $1 AND d.plan_id = $2 AND d.is_harvest`, htxID, planID, actor, now); err != nil {
		return fmt.Errorf("production: hoàn thành bước Thu hoạch: %w", err)
	}
	if err := r.recomputeDueDates(ctx, tx, htxID, planID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE plan SET harvest_finished_at = $3, harvest_finished_manual = $4 WHERE htx_id = $1 AND id = $2`,
		htxID, planID, now, manual); err != nil {
		return fmt.Errorf("production: kết thúc thu hoạch: %w", err)
	}
	return r.syncStatus(ctx, tx, htxID, planID)
}

func (r *repository) reopenHarvest(ctx context.Context, tx pgx.Tx, htxID, actor, planID uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE diary_step SET status = 'pending', done_on = NULL, area_ha = NULL, confirmed_by = NULL, confirmed_at = NULL,
  updated_by = $3, updated_at = $4
WHERE htx_id = $1 AND plan_id = $2 AND is_harvest`, htxID, planID, actor, now); err != nil {
		return fmt.Errorf("production: mở lại bước Thu hoạch: %w", err)
	}
	if err := r.recomputeDueDates(ctx, tx, htxID, planID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE plan SET harvest_finished_at = NULL, harvest_finished_manual = false WHERE htx_id = $1 AND id = $2`, htxID, planID); err != nil {
		return fmt.Errorf("production: mở lại thu hoạch: %w", err)
	}
	return r.syncStatus(ctx, tx, htxID, planID)
}
