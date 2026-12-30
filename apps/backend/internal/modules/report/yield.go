package report

import (
	"context"
	"fmt"
	"maps"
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

// kgUse là giống, phân (kg) ghi trong nhật ký của mỗi kế hoạch. Unconverted là "tên (đơn vị)" của vật tư chưa đổi được ra
// kg nên không nằm trong hai tổng.
type kgUse struct {
	Seed, Fert  map[uuid.UUID]*big.Rat
	Unconverted []string
}

// kgMaterials đọc giống, phân ghi trong nhật ký của mỗi kế hoạch, đổi ra kg (FN-15 BR-03). Đơn vị kg tính nguyên; đơn vị
// khác nhân số kg mỗi đơn vị áp dụng lúc bước được xác nhận, nên đổi số ở danh mục không tính lại vụ đã ghi. Lúc đó chưa
// khai thì lấy số khai đầu tiên sau đó. Chỉ dùng số khai cho đúng đơn vị đã ghi (Bao 20kg không nhân số của Bao 25kg);
// khác chữ hoa, dấu cách (Bao 20 kg) vẫn là một đơn vị. Đơn vị chưa từng khai thì coi là chưa đổi được.
func (s *service) kgMaterials(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (kgUse, error) {
	out := kgUse{Seed: map[uuid.UUID]*big.Rat{}, Fert: map[uuid.UUID]*big.Rat{}, Unconverted: []string{}}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT u.plan_id, u.material_group, u.material_name, u.unit, sum(u.qty * u.kg)::text
FROM (
  SELECT ds.plan_id, m.material_group, dm.material_name, dm.unit, dm.qty,
         CASE WHEN lower(btrim(dm.unit)) = 'kg' THEN 1
              ELSE coalesce(
                (SELECT h.kg_per_unit FROM material_kg_history h
                 WHERE h.material_id = dm.material_id AND h.effective_from <= ds.confirmed_at
                   AND replace(lower(h.unit), ' ', '') = replace(lower(dm.unit), ' ', '')
                 ORDER BY h.effective_from DESC, h.id DESC LIMIT 1),
                (SELECT h.kg_per_unit FROM material_kg_history h
                 WHERE h.material_id = dm.material_id AND h.effective_from > ds.confirmed_at AND h.kg_per_unit IS NOT NULL
                   AND replace(lower(h.unit), ' ', '') = replace(lower(dm.unit), ' ', '')
                 ORDER BY h.effective_from, h.id LIMIT 1)) END AS kg
  FROM diary_material dm
  JOIN diary_step ds ON ds.id = dm.step_id AND ds.htx_id = dm.htx_id
  JOIN material m ON m.id = dm.material_id
  WHERE dm.htx_id = $1 AND ds.plan_id = ANY($2) AND ds.status = 'confirmed' AND m.material_group IN ('seed', 'fertilizer')
) u
GROUP BY u.plan_id, u.material_group, u.material_name, u.unit, u.kg
ORDER BY u.material_name, u.unit`, htxID, ids)
	if err != nil {
		return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id                uuid.UUID
			group, name, unit string
			kg                *string
		)
		if err := rows.Scan(&id, &group, &name, &unit, &kg); err != nil {
			return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
		}
		if kg == nil {
			if label := name + " (" + unit + ")"; !slices.Contains(out.Unconverted, label) {
				out.Unconverted = append(out.Unconverted, label)
			}
			continue
		}
		sum := out.Fert
		if group == "seed" {
			sum = out.Seed
		}
		sum[id] = add(orZero(sum[id]), rat(*kg))
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("report: đọc vật tư nhật ký: %w", err)
	}
	return out, nil
}

func orZero(r *big.Rat) *big.Rat {
	if r == nil {
		return zero()
	}
	return r
}

var unitOrder = []api.YieldUnit{api.YieldUnitTon, api.YieldUnitKg, api.YieldUnitFruit, api.YieldUnitBunch}

// headsOut đọc tổng số con xuất chuồng các đợt chưa xóa của mỗi kế hoạch vật nuôi.
func (s *service) headsOut(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*big.Rat, error) {
	out := map[uuid.UUID]*big.Rat{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT plan_id, sum(head_count) FROM harvest_batch
WHERE htx_id = $1 AND plan_id = ANY($2) AND deleted_at IS NULL AND head_count IS NOT NULL GROUP BY plan_id`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("report: đọc số con xuất chuồng: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			n  int64
		)
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("report: đọc số con xuất chuồng: %w", err)
		}
		out[id] = big.NewRat(n, 1)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc số con xuất chuồng: %w", err)
	}
	return out, nil
}

// yieldKey là khóa gom năng suất: cây trồng theo đơn vị; vật nuôi theo tên vật nuôi và đơn vị.
type yieldKey struct {
	staff uuid.UUID
	kind  api.PlanKind
	name  string
	unit  api.YieldUnit
}

// yieldAcc cộng sản lượng với diện tích (cây trồng) hoặc số con xuất chuồng (vật nuôi).
type yieldAcc struct{ qty, base *big.Rat }

func (a *yieldAcc) row(k yieldKey) api.YieldRow {
	r := api.YieldRow{Kind: k.kind, Unit: k.unit, Quantity: fmtQty(a.qty)}
	base, per := fmtQty(a.base), fmtQty(div(a.qty, a.base))
	if k.kind == api.PlanKindLivestock {
		name := k.name
		r.Name, r.HeadOut, r.PerHead = &name, &base, &per
		return r
	}
	r.AreaHa, r.PerHa = &base, &per
	return r
}

// yieldLess xếp dòng: cây trồng trước theo đơn vị, rồi vật nuôi theo tên, đơn vị.
func yieldLess(a, b yieldKey) int {
	if a.kind != b.kind {
		if a.kind == api.PlanKindCrop {
			return -1
		}
		return 1
	}
	if c := compareText(a.name, b.name); c != 0 {
		return c
	}
	return slices.Index(unitOrder, a.unit) - slices.Index(unitOrder, b.unit)
}

// Yield là DDNangSuat (FN-30 B4): năng suất = sản lượng / diện tích kế hoạch theo đơn vị của giống (BR-04), chỉ kế
// hoạch đã có đợt thu; không so mức quy ước (G8-02). Kế hoạch vật nuôi không có diện tích: tính khối lượng mỗi con
// xuất chuồng, mỗi vật nuôi một dòng; vật tư trên 1 ha và năng suất qua các vụ chỉ tính kế hoạch cây trồng.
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
	heads, err := s.headsOut(ctx, htxID, sc.planIDs())
	if err != nil {
		return out, err
	}
	rows, totals := map[yieldKey]*yieldAcc{}, map[yieldKey]*yieldAcc{}
	acc := func(m map[yieldKey]*yieldAcc, k yieldKey) *yieldAcc {
		a := m[k]
		if a == nil {
			a = &yieldAcc{qty: zero(), base: zero()}
			m[k] = a
		}
		return a
	}
	for _, p := range sc.Plans {
		q, ok := hv[p.ID]
		if !ok {
			continue
		}
		k := yieldKey{kind: api.PlanKindCrop, unit: p.Unit}
		base := p.Area
		if p.Kind == api.PlanKindLivestock {
			k.kind, k.name, base = api.PlanKindLivestock, p.CropName, orZero(heads[p.ID])
		}
		t := acc(totals, k)
		for _, pt := range sc.portions(p.ID) {
			sk := k
			sk.staff = staffKey(pt.Staff)
			a := acc(rows, sk)
			a.qty, a.base = add(a.qty, mul(q, pt.Frac)), add(a.base, mul(base, pt.Frac))
			t.qty, t.base = add(t.qty, mul(q, pt.Frac)), add(t.base, mul(base, pt.Frac))
		}
	}
	staffKeys := map[uuid.UUID]bool{}
	for k := range rows {
		staffKeys[k.staff] = true
	}
	keys := make([]uuid.UUID, 0, len(staffKeys))
	for k := range staffKeys {
		keys = append(keys, k)
	}
	for _, st := range sc.staffOrder(keys) {
		var mine []yieldKey
		for k := range rows {
			if k.staff == st {
				mine = append(mine, k)
			}
		}
		slices.SortFunc(mine, yieldLess)
		for _, k := range mine {
			r := rows[k].row(k)
			ref := sc.ref(st)
			r.Staff = &ref
			out.Items = append(out.Items, r)
		}
	}
	tkeys := make([]yieldKey, 0, len(totals))
	for k := range totals {
		tkeys = append(tkeys, k)
	}
	slices.SortFunc(tkeys, yieldLess)
	for _, k := range tkeys {
		out.Totals = append(out.Totals, totals[k].row(k))
	}

	if out.Materials, out.Unconverted, err = s.materialsPerHa(ctx, htxID, sc); err != nil {
		return out, err
	}
	out.History, err = s.yieldHistory(ctx, htxID, sc.Season, f.VarietyID)
	return out, err
}

// materialsPerHa là vật tư giống, phân (kg) trên 1 ha của kế hoạch cây trồng, theo thành viên và cả HTX, kèm tên vật tư
// chưa đổi được ra kg.
func (s *service) materialsPerHa(ctx context.Context, htxID uuid.UUID, all scope) ([]api.MaterialPerHa, []string, error) {
	sc := all
	sc.Shares = maps.Clone(all.Shares)
	sc.onlyCrops()
	out := []api.MaterialPerHa{}
	use, err := s.kgMaterials(ctx, htxID, sc.planIDs())
	if err != nil {
		return out, use.Unconverted, err
	}
	type mat struct{ seed, fert, area *big.Rat }
	ms, sum := map[uuid.UUID]*mat{}, &mat{seed: zero(), fert: zero(), area: zero()}
	for _, p := range sc.Plans {
		for _, pt := range sc.portions(p.ID) {
			k := staffKey(pt.Staff)
			m := ms[k]
			if m == nil {
				m = &mat{seed: zero(), fert: zero(), area: zero()}
				ms[k] = m
			}
			sd, fe, ar := mul(orZero(use.Seed[p.ID]), pt.Frac), mul(orZero(use.Fert[p.ID]), pt.Frac), mul(p.Area, pt.Frac)
			m.seed, m.fert, m.area = add(m.seed, sd), add(m.fert, fe), add(m.area, ar)
			sum.seed, sum.fert, sum.area = add(sum.seed, sd), add(sum.fert, fe), add(sum.area, ar)
		}
	}
	mkeys := make([]uuid.UUID, 0, len(ms))
	for k := range ms {
		mkeys = append(mkeys, k)
	}
	for _, k := range sc.staffOrder(mkeys) {
		m := ms[k]
		out = append(out, api.MaterialPerHa{Staff: sc.ref(k), SeedKgPerHa: fmtQty(div(m.seed, m.area)),
			FertilizerKgPerHa: fmtQty(div(m.fert, m.area))})
	}
	if len(sc.Plans) > 0 {
		out = append(out, api.MaterialPerHa{Staff: api.ReportStaffRef{}, SeedKgPerHa: fmtQty(div(sum.seed, sum.area)),
			FertilizerKgPerHa: fmtQty(div(sum.fert, sum.area))})
	}
	return out, use.Unconverted, nil
}

// yieldHistory là năng suất của 5 vụ gần nhất có sản lượng, tới vụ đang xem, cũ trước; chỉ kế hoạch cây trồng (năng
// suất theo ha).
func (s *service) yieldHistory(ctx context.Context, htxID uuid.UUID, cur api.SeasonWindow, variety *uuid.UUID) ([]api.YieldHistory, error) {
	list, err := s.seasons.ReportSeasons(ctx, htxID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT p.season_id, p.yield_unit, sum(h.q)::text, sum(p.area_ha)::text
FROM plan p JOIN (SELECT plan_id, sum(quantity) q FROM harvest_batch WHERE htx_id = $1 AND deleted_at IS NULL GROUP BY plan_id) h
  ON h.plan_id = p.id
WHERE p.htx_id = $1 AND p.kind = 'crop' AND ($2::uuid IS NULL OR p.variety_id = $2)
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
