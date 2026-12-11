package report

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// sown là bước nhật ký đầu tiên đã xác nhận của kế hoạch (G8-01): ngày làm và diện tích.
type sown struct {
	On   time.Time
	Area *big.Rat
}

// firstSteps đọc bước đầu tiên của mỗi kế hoạch; chỉ trả kế hoạch có bước đầu đã xác nhận.
func (s *service) firstSteps(ctx context.Context, htxID uuid.UUID, sc scope) (map[uuid.UUID]sown, error) {
	out := map[uuid.UUID]sown{}
	ids := sc.planIDs()
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT ON (plan_id) plan_id, status, done_on, area_ha::text
FROM diary_step WHERE htx_id = $1 AND plan_id = ANY($2)
ORDER BY plan_id, position`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("report: đọc bước xuống giống: %w", err)
	}
	defer rows.Close()
	area := map[uuid.UUID]*big.Rat{}
	for _, p := range sc.Plans {
		area[p.ID] = p.Area
	}
	for rows.Next() {
		var (
			id     uuid.UUID
			status string
			on     *time.Time
			a      *string
		)
		if err := rows.Scan(&id, &status, &on, &a); err != nil {
			return nil, fmt.Errorf("report: đọc bước xuống giống: %w", err)
		}
		if status != "confirmed" || on == nil {
			continue
		}
		v := area[id]
		if a != nil {
			v = rat(*a)
		}
		out[id] = sown{On: day(*on), Area: v}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc bước xuống giống: %w", err)
	}
	return out, nil
}

// Sowing là DDXuongGiong (FN-30 B2). Chỉ kế hoạch cây trồng: kế hoạch vật nuôi không xuống giống, không có diện tích.
func (s *service) Sowing(ctx context.Context, htxID uuid.UUID, f Filter) (api.SowingReport, error) {
	sc, err := s.load(ctx, htxID, f)
	if err != nil {
		return api.SowingReport{}, err
	}
	sc.onlyCrops()
	done, err := s.firstSteps(ctx, htxID, sc)
	if err != nil {
		return api.SowingReport{}, err
	}
	return sowingReport(sc, done), nil
}

func sowingReport(sc scope, done map[uuid.UUID]sown) api.SowingReport {
	out := api.SowingReport{Season: sc.Season, AsOf: date(sc.Today), Points: []api.SowingPoint{}, ByStaff: []api.SowingStaff{}}
	plan, total, yesterday := zero(), zero(), zero()
	type acc struct{ plan, sown *big.Rat }
	by := map[uuid.UUID]*acc{}
	var first, last time.Time
	widen := func(d time.Time) {
		if first.IsZero() || d.Before(first) {
			first = d
		}
		if d.After(last) {
			last = d
		}
	}
	for _, p := range sc.Plans {
		plan = add(plan, p.Area)
		widen(p.Starts)
		d, ok := done[p.ID]
		if ok {
			widen(d.On)
			if !d.On.After(sc.Today) {
				total = add(total, d.Area)
			}
			if d.On.Before(sc.Today) {
				yesterday = add(yesterday, d.Area)
			}
		}
		for _, pt := range sc.portions(p.ID) {
			k := staffKey(pt.Staff)
			a := by[k]
			if a == nil {
				a = &acc{plan: zero(), sown: zero()}
				by[k] = a
			}
			a.plan = add(a.plan, mul(p.Area, pt.Frac))
			if ok && !d.On.After(sc.Today) {
				a.sown = add(a.sown, mul(d.Area, pt.Frac))
			}
		}
	}
	out.PlanHa, out.SownHa, out.SownYesterdayHa = fmtQty(plan), fmtQty(total), fmtQty(yesterday)
	if !first.IsZero() {
		for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
			pl, ac := zero(), zero()
			for _, p := range sc.Plans {
				if !p.Starts.After(d) {
					pl = add(pl, p.Area)
				}
				if x, ok := done[p.ID]; ok && !x.On.After(d) {
					ac = add(ac, x.Area)
				}
			}
			pt := api.SowingPoint{Date: date(d), PlanHa: fmtQty(pl)}
			if !d.After(sc.Today) {
				v := fmtQty(ac)
				pt.ActualHa = &v
			}
			out.Points = append(out.Points, pt)
		}
	}
	keys := make([]uuid.UUID, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	for _, k := range sc.staffOrder(keys) {
		out.ByStaff = append(out.ByStaff, api.SowingStaff{Staff: sc.ref(k), PlanHa: fmtQty(by[k].plan), SownHa: fmtQty(by[k].sown)})
	}
	return out
}
