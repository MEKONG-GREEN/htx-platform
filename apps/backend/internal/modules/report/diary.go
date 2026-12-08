package report

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// overdueDays: bước quá 7 ngày chưa xác nhận (thiết kế DDNhatKy "quá 7 ngày chưa ghi", G8-05).
const overdueDays = 7

type stepRow struct {
	Plan      uuid.UUID
	Due       time.Time
	Confirmed bool
	Done      time.Time
}

func (s *service) steps(ctx context.Context, htxID uuid.UUID, sc scope) ([]stepRow, error) {
	ids := sc.planIDs()
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT plan_id, due_on, status = 'confirmed', done_on FROM diary_step
WHERE htx_id = $1 AND plan_id = ANY($2) AND due_on <= $3 ORDER BY due_on, position`, htxID, ids, sc.Today)
	if err != nil {
		return nil, fmt.Errorf("report: đọc bước nhật ký: %w", err)
	}
	defer rows.Close()
	var out []stepRow
	for rows.Next() {
		var (
			r    stepRow
			done *time.Time
		)
		if err := rows.Scan(&r.Plan, &r.Due, &r.Confirmed, &done); err != nil {
			return nil, fmt.Errorf("report: đọc bước nhật ký: %w", err)
		}
		r.Due = day(r.Due)
		if done != nil {
			r.Done = day(*done)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc bước nhật ký: %w", err)
	}
	return out, nil
}

// Diary là DDNhatKy (FN-30 B3): bước đến hạn (hạn ≤ hôm nay); Đúng hạn = xác nhận với ngày làm ≤ hạn, Xong trễ = ngày
// làm sau hạn, Chưa ghi = chưa xác nhận. Một bước tính cho mọi cán bộ phụ trách thửa của kế hoạch.
func (s *service) Diary(ctx context.Context, htxID uuid.UUID, f Filter) (api.DiaryReport, error) {
	sc, err := s.load(ctx, htxID, f)
	if err != nil {
		return api.DiaryReport{}, err
	}
	st, err := s.steps(ctx, htxID, sc)
	if err != nil {
		return api.DiaryReport{}, err
	}
	return diaryReport(sc, st), nil
}

func diaryReport(sc scope, st []stepRow) api.DiaryReport {
	out := api.DiaryReport{Season: sc.Season, AsOf: date(sc.Today), Weeks: []api.DiaryWeek{}, ByPlan: []api.DiaryPlanRow{},
		ByStaff: []api.DiaryStaffRow{}, Overdue: []api.DiaryOverdue{}}
	byPlan := map[uuid.UUID]*api.DiaryPlanRow{}
	for _, p := range sc.Plans {
		byPlan[p.ID] = &api.DiaryPlanRow{PlanId: p.ID, CropName: p.CropName, VarietyName: p.Variety}
	}
	staff := map[uuid.UUID]*api.DiaryStaffRow{}
	over := map[uuid.UUID]*api.DiaryOverdue{}
	weekStart := sc.Today.AddDate(0, 0, -7*8+1)
	for i := range 8 {
		out.Weeks = append(out.Weeks, api.DiaryWeek{WeekStart: date(weekStart.AddDate(0, 0, 7*i))})
	}
	for _, r := range st {
		onTime := r.Confirmed && !r.Done.After(r.Due)
		late := r.Confirmed && r.Done.After(r.Due)
		out.Due++
		switch {
		case onTime:
			out.OnTime++
		case late:
			out.Late++
		default:
			out.Missing++
		}
		if b := byPlan[r.Plan]; b != nil {
			b.Due++
			if r.Confirmed {
				b.Confirmed++
			}
		}
		if !r.Due.Before(weekStart) {
			w := &out.Weeks[int(r.Due.Sub(weekStart).Hours()/24)/7]
			w.Due++
			if onTime {
				w.OnTime++
			}
		}
		lateDays := int(sc.Today.Sub(r.Due).Hours() / 24)
		for _, pt := range sc.portions(r.Plan) {
			k := staffKey(pt.Staff)
			a := staff[k]
			if a == nil {
				a = &api.DiaryStaffRow{Staff: sc.ref(k)}
				staff[k] = a
			}
			switch {
			case onTime:
				a.OnTime++
			case late:
				a.Late++
			default:
				a.Missing++
			}
			if !r.Confirmed && lateDays > overdueDays {
				o := over[k]
				if o == nil {
					o = &api.DiaryOverdue{Staff: sc.ref(k)}
					over[k] = o
				}
				o.Steps++
				o.MaxDays = max(o.MaxDays, lateDays)
			}
		}
	}
	for _, p := range sc.Plans {
		out.ByPlan = append(out.ByPlan, *byPlan[p.ID])
	}
	keys := make([]uuid.UUID, 0, len(staff))
	for k := range staff {
		keys = append(keys, k)
	}
	for _, k := range sc.staffOrder(keys) {
		out.ByStaff = append(out.ByStaff, *staff[k])
		if o := over[k]; o != nil {
			out.Overdue = append(out.Overdue, *o)
		}
	}
	return out
}
