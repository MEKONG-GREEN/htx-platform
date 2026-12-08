package report

import (
	"context"
	"fmt"
	"math/big"
	"slices"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// harvests đọc tổng sản lượng các đợt thu chưa xóa của mỗi kế hoạch (FN-16).
func (s *service) harvests(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*big.Rat, error) {
	out := map[uuid.UUID]*big.Rat{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT plan_id, sum(quantity)::text FROM harvest_batch
WHERE htx_id = $1 AND plan_id = ANY($2) AND deleted_at IS NULL GROUP BY plan_id`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("report: đọc sản lượng: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			q  string
		)
		if err := rows.Scan(&id, &q); err != nil {
			return nil, fmt.Errorf("report: đọc sản lượng: %w", err)
		}
		out[id] = rat(q)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc sản lượng: %w", err)
	}
	return out, nil
}

// kgMaterials đọc vật tư giống, phân (đơn vị kg) ghi trong nhật ký của mỗi kế hoạch (FN-15 BR-03).
func (s *service) kgMaterials(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (seed, fert map[uuid.UUID]*big.Rat, err error) {
	seed, fert = map[uuid.UUID]*big.Rat{}, map[uuid.UUID]*big.Rat{}
	if len(ids) == 0 {
		return seed, fert, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT ds.plan_id, m.material_group, sum(dm.qty)::text
FROM diary_material dm
JOIN diary_step ds ON ds.id = dm.step_id AND ds.htx_id = dm.htx_id
JOIN material m ON m.id = dm.material_id
WHERE dm.htx_id = $1 AND ds.plan_id = ANY($2) AND ds.status = 'confirmed' AND lower(dm.unit) = 'kg'
  AND m.material_group IN ('seed', 'fertilizer')
GROUP BY ds.plan_id, m.material_group`, htxID, ids)
	if err != nil {
		return nil, nil, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id    uuid.UUID
			group string
			q     string
		)
		if err := rows.Scan(&id, &group, &q); err != nil {
			return nil, nil, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
		}
		if group == "seed" {
			seed[id] = rat(q)
		} else {
			fert[id] = rat(q)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
	}
	return seed, fert, nil
}

func orZero(r *big.Rat) *big.Rat {
	if r == nil {
		return zero()
	}
	return r
}

var unitOrder = []api.YieldUnit{api.YieldUnitTon, api.YieldUnitKg, api.YieldUnitFruit, api.YieldUnitBunch}

// Yield là DDNangSuat (FN-30 B4): năng suất = sản lượng / diện tích kế hoạch theo đơn vị của giống (BR-04), chỉ kế
// hoạch đã có đợt thu; không so mức quy ước (G8-02).
func (s *service) Yield(ctx context.Context, htxID uuid.UUID, f Filter) (api.YieldReport, error) {
	sc, err := s.load(ctx, htxID, f)
	if err != nil {
		return api.YieldReport{}, err
	}
	out := api.YieldReport{Season: sc.Season, Items: []api.YieldRow{}, Totals: []api.YieldRow{}, History: []api.YieldHistory{},
		Materials: []api.MaterialPerHa{}}
	hv, err := s.harvests(ctx, htxID, sc.planIDs())
	if err != nil {
		return out, err
	}
	type acc struct{ qty, area *big.Rat }
	type key struct {
		staff uuid.UUID
		unit  api.YieldUnit
	}
	rows, totals := map[key]*acc{}, map[api.YieldUnit]*acc{}
	for _, p := range sc.Plans {
		q, ok := hv[p.ID]
		if !ok {
			continue
		}
		t := totals[p.Unit]
		if t == nil {
			t = &acc{qty: zero(), area: zero()}
			totals[p.Unit] = t
		}
		for _, pt := range sc.portions(p.ID) {
			k := key{staffKey(pt.Staff), p.Unit}
			a := rows[k]
			if a == nil {
				a = &acc{qty: zero(), area: zero()}
				rows[k] = a
			}
			a.qty, a.area = add(a.qty, mul(q, pt.Frac)), add(a.area, mul(p.Area, pt.Frac))
			t.qty, t.area = add(t.qty, mul(q, pt.Frac)), add(t.area, mul(p.Area, pt.Frac))
		}
	}
	row := func(u api.YieldUnit, a *acc) api.YieldRow {
		return api.YieldRow{Unit: u, Quantity: fmtQty(a.qty), AreaHa: fmtQty(a.area), PerHa: fmtQty(div(a.qty, a.area))}
	}
	staffKeys := map[uuid.UUID]bool{}
	for k := range rows {
		staffKeys[k.staff] = true
	}
	keys := make([]uuid.UUID, 0, len(staffKeys))
	for k := range staffKeys {
		keys = append(keys, k)
	}
	for _, k := range sc.staffOrder(keys) {
		for _, u := range unitOrder {
			if a := rows[key{k, u}]; a != nil {
				r := row(u, a)
				ref := sc.ref(k)
				r.Staff = &ref
				out.Items = append(out.Items, r)
			}
		}
	}
	for _, u := range unitOrder {
		if a := totals[u]; a != nil {
			out.Totals = append(out.Totals, row(u, a))
		}
	}

	seed, fert, err := s.kgMaterials(ctx, htxID, sc.planIDs())
	if err != nil {
		return out, err
	}
	type mat struct{ seed, fert, area *big.Rat }
	ms, all := map[uuid.UUID]*mat{}, &mat{seed: zero(), fert: zero(), area: zero()}
	for _, p := range sc.Plans {
		for _, pt := range sc.portions(p.ID) {
			k := staffKey(pt.Staff)
			m := ms[k]
			if m == nil {
				m = &mat{seed: zero(), fert: zero(), area: zero()}
				ms[k] = m
			}
			sd, fe, ar := mul(orZero(seed[p.ID]), pt.Frac), mul(orZero(fert[p.ID]), pt.Frac), mul(p.Area, pt.Frac)
			m.seed, m.fert, m.area = add(m.seed, sd), add(m.fert, fe), add(m.area, ar)
			all.seed, all.fert, all.area = add(all.seed, sd), add(all.fert, fe), add(all.area, ar)
		}
	}
	mkeys := make([]uuid.UUID, 0, len(ms))
	for k := range ms {
		mkeys = append(mkeys, k)
	}
	for _, k := range sc.staffOrder(mkeys) {
		m := ms[k]
		out.Materials = append(out.Materials, api.MaterialPerHa{Staff: sc.ref(k), SeedKgPerHa: fmtQty(div(m.seed, m.area)),
			FertilizerKgPerHa: fmtQty(div(m.fert, m.area))})
	}
	if len(sc.Plans) > 0 {
		out.Materials = append(out.Materials, api.MaterialPerHa{Staff: api.ReportStaffRef{}, SeedKgPerHa: fmtQty(div(all.seed, all.area)),
			FertilizerKgPerHa: fmtQty(div(all.fert, all.area))})
	}

	out.History, err = s.yieldHistory(ctx, htxID, sc.Season, f.VarietyID)
	return out, err
}

// yieldHistory là năng suất của 5 vụ gần nhất có sản lượng, tới vụ đang xem, cũ trước.
func (s *service) yieldHistory(ctx context.Context, htxID uuid.UUID, cur api.SeasonWindow, variety *uuid.UUID) ([]api.YieldHistory, error) {
	list, err := s.seasons.ReportSeasons(ctx, htxID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT p.season_id, p.yield_unit, sum(h.q)::text, sum(p.area_ha)::text
FROM plan p JOIN (SELECT plan_id, sum(quantity) q FROM harvest_batch WHERE htx_id = $1 AND deleted_at IS NULL GROUP BY plan_id) h
  ON h.plan_id = p.id
WHERE p.htx_id = $1 AND ($2::uuid IS NULL OR p.variety_id = $2)
GROUP BY p.season_id, p.yield_unit`, htxID, variety)
	if err != nil {
		return nil, fmt.Errorf("report: đọc năng suất các vụ: %w", err)
	}
	defer rows.Close()
	type val struct {
		unit api.YieldUnit
		per  string
	}
	by := map[uuid.UUID][]val{}
	for rows.Next() {
		var (
			id      uuid.UUID
			u       api.YieldUnit
			q, area string
		)
		if err := rows.Scan(&id, &u, &q, &area); err != nil {
			return nil, fmt.Errorf("report: đọc năng suất các vụ: %w", err)
		}
		by[id] = append(by[id], val{u, fmtQty(div(rat(q), rat(area)))})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc năng suất các vụ: %w", err)
	}
	var groups [][]api.YieldHistory
	for _, w := range list.Items { // mới trước
		if w.StartsOn.After(cur.StartsOn.Time) {
			continue
		}
		vals := by[w.SeasonId]
		if len(vals) == 0 {
			continue
		}
		slices.SortFunc(vals, func(a, b val) int { return slices.Index(unitOrder, a.unit) - slices.Index(unitOrder, b.unit) })
		g := make([]api.YieldHistory, 0, len(vals))
		for _, v := range vals {
			g = append(g, api.YieldHistory{SeasonId: w.SeasonId, Kind: w.Kind, Year: w.Year, Unit: v.unit, PerHa: v.per})
		}
		if groups = append(groups, g); len(groups) == 5 {
			break
		}
	}
	out := []api.YieldHistory{}
	for i := len(groups) - 1; i >= 0; i-- {
		out = append(out, groups[i]...)
	}
	return out, nil
}
