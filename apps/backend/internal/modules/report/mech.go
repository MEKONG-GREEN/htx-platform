package report

import (
	"context"
	"fmt"
	"math/big"
	"slices"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// harvestStage là khâu của máy dùng ở đợt thu (FN-16 B2); đợt xuất chuồng của kế hoạch vật nuôi là outStage.
const (
	harvestStage = "Thu hoạch"
	outStage     = "Xuất chuồng"
)

var workUnitOrder = []api.WorkUnit{api.WorkUnitHa, api.WorkUnitMachineHour, api.WorkUnitTon}

// Mechanization là báo cáo cơ giới hóa (FN-30 B10, AC-03): máy móc sử dụng ở bước nhật ký đã xác nhận và đợt thu chưa
// xóa của kế hoạch trong vụ; mỗi dòng máy là một lượt, khối lượng cộng theo đơn vị của loại máy.
func (s *service) Mechanization(ctx context.Context, htxID uuid.UUID, f Filter) (api.MechanizationReport, error) {
	sc, err := s.load(ctx, htxID, Filter{SeasonID: f.SeasonID, VarietyID: f.VarietyID})
	if err != nil {
		return api.MechanizationReport{}, err
	}
	out := api.MechanizationReport{Season: sc.Season, ByMachine: []api.MechanizationMachine{}, ByCrop: []api.NamedCount{},
		ByStage: []api.NamedCount{}}
	ids := sc.planIDs()
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT mu.machine_type_id, mu.machine_type_name, mu.source, mu.work_unit, mu.workload::text, p.crop_name,
       COALESCE(ds.stage_name, CASE WHEN p.kind = 'livestock' THEN $4 ELSE $3 END)
FROM machine_usage mu
LEFT JOIN diary_step ds ON ds.id = mu.diary_step_id AND ds.htx_id = mu.htx_id
LEFT JOIN harvest_batch hb ON hb.id = mu.harvest_batch_id AND hb.htx_id = mu.htx_id
JOIN plan p ON p.id = COALESCE(ds.plan_id, hb.plan_id) AND p.htx_id = mu.htx_id
WHERE mu.htx_id = $1 AND p.id = ANY($2)
  AND ((ds.id IS NOT NULL AND ds.status = 'confirmed') OR (hb.id IS NOT NULL AND hb.deleted_at IS NULL))
ORDER BY mu.machine_type_name`, htxID, ids, harvestStage, outStage)
	if err != nil {
		return out, fmt.Errorf("report: đọc máy móc sử dụng: %w", err)
	}
	defer rows.Close()
	type acc struct {
		m    api.MechanizationMachine
		load map[api.WorkUnit]*big.Rat
	}
	by := map[uuid.UUID]*acc{}
	var order []uuid.UUID
	crops, stages := map[string]int{}, map[string]int{}
	var cropOrder, stageOrder []string
	for rows.Next() {
		var (
			id                 uuid.UUID
			name, src, unit, q string
			crop, stage        string
		)
		if err := rows.Scan(&id, &name, &src, &unit, &q, &crop, &stage); err != nil {
			return out, fmt.Errorf("report: đọc máy móc sử dụng: %w", err)
		}
		a := by[id]
		if a == nil {
			a = &acc{m: api.MechanizationMachine{MachineTypeId: id, Name: name}, load: map[api.WorkUnit]*big.Rat{}}
			by[id] = a
			order = append(order, id)
		}
		a.m.Uses++
		out.Uses++
		switch api.MachineSource(src) {
		case api.MachineSourceOwn:
			a.m.Own++
			out.Own++
		case api.MachineSourceRented:
			a.m.Rented++
			out.Rented++
		case api.MachineSourceStaff:
			a.m.Staff++
			out.Staff++
		}
		u := api.WorkUnit(unit)
		a.load[u] = add(orZero(a.load[u]), rat(q))
		if _, ok := crops[crop]; !ok {
			cropOrder = append(cropOrder, crop)
		}
		crops[crop]++
		if _, ok := stages[stage]; !ok {
			stageOrder = append(stageOrder, stage)
		}
		stages[stage]++
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("report: đọc máy móc sử dụng: %w", err)
	}
	slices.SortStableFunc(order, func(a, b uuid.UUID) int { return by[b].m.Uses - by[a].m.Uses })
	for _, id := range order {
		a := by[id]
		a.m.Workloads = []api.Workload{}
		for _, u := range workUnitOrder {
			if q := a.load[u]; q != nil {
				a.m.Workloads = append(a.m.Workloads, api.Workload{Unit: u, Quantity: fmtQty(q)})
			}
		}
		out.ByMachine = append(out.ByMachine, a.m)
	}
	named := func(order []string, m map[string]int) []api.NamedCount {
		slices.SortStableFunc(order, func(a, b string) int { return m[b] - m[a] })
		l := make([]api.NamedCount, 0, len(order))
		for _, n := range order {
			l = append(l, api.NamedCount{Name: n, Count: m[n]})
		}
		return l
	}
	out.ByCrop, out.ByStage = named(cropOrder, crops), named(stageOrder, stages)
	return out, nil
}
