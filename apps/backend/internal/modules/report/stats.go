package report

import (
	"context"
	"fmt"
	"math/big"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// SeasonStats là ThongKeVu (FN-30 B9): giống, phân ghi trong nhật ký (đơn vị kg), sản lượng các đợt thu, rơm thu gom;
// theo Cán bộ HTX phụ trách (BR-05).
func (s *service) SeasonStats(ctx context.Context, htxID uuid.UUID, f Filter) (api.SeasonStatsReport, error) {
	sc, err := s.load(ctx, htxID, Filter{SeasonID: f.SeasonID})
	if err != nil {
		return api.SeasonStatsReport{}, err
	}
	out := api.SeasonStatsReport{Season: sc.Season, Harvest: []api.UnitQuantity{}, Seeds: []api.SeedUse{}, ByStaff: []api.SeasonStatsStaff{}}
	ids := sc.planIDs()
	seed, fert, err := s.kgMaterials(ctx, htxID, ids)
	if err != nil {
		return out, err
	}
	hv, err := s.harvests(ctx, htxID, ids)
	if err != nil {
		return out, err
	}
	var kinds struct{ seed, fert int }
	if len(ids) > 0 {
		rows, err := s.pool.Query(ctx, `
SELECT m.material_group, dm.material_name, dm.unit, sum(dm.qty)::text
FROM diary_material dm
JOIN diary_step ds ON ds.id = dm.step_id AND ds.htx_id = dm.htx_id
JOIN material m ON m.id = dm.material_id
WHERE dm.htx_id = $1 AND ds.plan_id = ANY($2) AND ds.status = 'confirmed' AND m.material_group IN ('seed', 'fertilizer')
GROUP BY m.material_group, dm.material_name, dm.unit ORDER BY sum(dm.qty) DESC, dm.material_name`, htxID, ids)
		if err != nil {
			return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
		}
		for rows.Next() {
			var g, name, unit, q string
			if err := rows.Scan(&g, &name, &unit, &q); err != nil {
				rows.Close()
				return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
			}
			if g == "seed" {
				kinds.seed++
				out.Seeds = append(out.Seeds, api.SeedUse{Name: name, Unit: unit, Quantity: fmtQty(rat(q))})
			} else {
				kinds.fert++
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
		}
	}
	out.SeedKinds, out.FertilizerKinds = kinds.seed, kinds.fert

	harvested, err := s.harvestedArea(ctx, htxID, ids)
	if err != nil {
		return out, err
	}
	type acc struct {
		seed, fert *big.Rat
		harvest    map[api.YieldUnit]*big.Rat
		straw      *big.Rat
		harvested  bool
	}
	by := map[uuid.UUID]*acc{}
	get := func(k uuid.UUID) *acc {
		a := by[k]
		if a == nil {
			a = &acc{seed: zero(), fert: zero(), harvest: map[api.YieldUnit]*big.Rat{}, straw: zero()}
			by[k] = a
		}
		return a
	}
	tSeed, tFert, plan, hArea := zero(), zero(), zero(), zero()
	tHarvest := map[api.YieldUnit]*big.Rat{}
	for _, p := range sc.Plans {
		plan = add(plan, p.Area)
		hArea = add(hArea, orZero(harvested[p.ID]))
		tSeed, tFert = add(tSeed, orZero(seed[p.ID])), add(tFert, orZero(fert[p.ID]))
		q, ok := hv[p.ID]
		if ok {
			tHarvest[p.Unit] = add(orZero(tHarvest[p.Unit]), q)
		}
		for _, pt := range sc.portions(p.ID) {
			a := get(staffKey(pt.Staff))
			a.seed, a.fert = add(a.seed, mul(orZero(seed[p.ID]), pt.Frac)), add(a.fert, mul(orZero(fert[p.ID]), pt.Frac))
			if ok {
				a.harvest[p.Unit] = add(orZero(a.harvest[p.Unit]), mul(q, pt.Frac))
				a.harvested = true
			}
		}
	}
	d, err := s.strawData(ctx, htxID, sc, nil)
	if err != nil {
		return out, err
	}
	var exp, rec int
	for _, t := range d.Tickets {
		exp, rec = exp+t.Expected, rec+t.Received
		sc.Names[t.Staff] = t.Name
		a := get(t.Staff)
		a.straw = add(a.straw, d.ton(t.Received))
	}
	out.SeedKg, out.FertilizerKg, out.PlanHa, out.HarvestedHa = fmtQty(tSeed), fmtQty(tFert), fmtQty(plan), fmtQty(hArea)
	out.StrawTon, out.StrawExpectedTon = fmtQty(d.ton(rec)), fmtQty(d.ton(exp))
	harvestList := func(m map[api.YieldUnit]*big.Rat) []api.UnitQuantity {
		l := []api.UnitQuantity{}
		for _, u := range unitOrder {
			if q := m[u]; q != nil {
				l = append(l, api.UnitQuantity{Unit: u, Quantity: fmtQty(q)})
			}
		}
		return l
	}
	out.Harvest = harvestList(tHarvest)
	keys := make([]uuid.UUID, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	for _, k := range sc.staffOrder(keys) {
		a := by[k]
		out.ByStaff = append(out.ByStaff, api.SeasonStatsStaff{Staff: sc.ref(k), SeedKg: fmtQty(a.seed), FertilizerKg: fmtQty(a.fert),
			Harvest: harvestList(a.harvest), StrawTon: fmtQty(a.straw), Harvested: a.harvested})
	}
	return out, nil
}

// harvestedArea là diện tích đã gặt của mỗi kế hoạch = tổng diện tích các đợt thu, không vượt diện tích kế hoạch.
func (s *service) harvestedArea(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*big.Rat, error) {
	out := map[uuid.UUID]*big.Rat{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT h.plan_id, LEAST(COALESCE(sum(h.area_ha), 0), min(p.area_ha))::text
FROM harvest_batch h JOIN plan p ON p.id = h.plan_id AND p.htx_id = h.htx_id
WHERE h.htx_id = $1 AND h.plan_id = ANY($2) AND h.deleted_at IS NULL GROUP BY h.plan_id`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("report: đọc diện tích đã gặt: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			a  string
		)
		if err := rows.Scan(&id, &a); err != nil {
			return nil, fmt.Errorf("report: đọc diện tích đã gặt: %w", err)
		}
		out[id] = rat(a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc diện tích đã gặt: %w", err)
	}
	return out, nil
}
