package report

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// consumed là số liệu một vật tư trong báo cáo vật tư tiêu thụ.
type consumed struct {
	name, unit            string
	issued, norm, normDue *big.Rat
	value                 int64 // giá trị các dòng xuất có giá
	// normed là giá trị các dòng xuất có giá cho kế hoạch cây trồng: kế hoạch vật nuôi không có định mức theo ha nên
	// không đưa vào phần so với định mức.
	normed           int64
	priced, unpriced bool // có dòng tính được giá / có dòng chưa có giá
}

// consumptionPlan là phần của một kế hoạch: giá trị đã xuất và các bước nhật ký có phiếu xuất.
type consumptionPlan struct {
	value int64
	steps map[uuid.UUID]bool
}

// Consumption là BCTieuThu theo vụ (FN-17 B5; Diệu chốt 10/12 mở lại G5-08): phiếu xuất cho kế hoạch (chưa hủy) của
// các kế hoạch trong vụ. Giá trị tính theo đơn giá bình quân phiếu nhập Mua tới ngày xuất; định mức = lượng/ha của bước
// × diện tích kế hoạch; "So với định mức" so giá trị đã xuất với giá trị định mức của các bước đã đến hạn. Kế hoạch vật
// nuôi không có diện tích nên không có định mức; giá trị xuất cho kế hoạch vật nuôi không tính vào phần so định mức.
func (s *service) Consumption(ctx context.Context, htxID uuid.UUID, f Filter) (api.ConsumptionReport, error) {
	sc, err := s.load(ctx, htxID, Filter{SeasonID: f.SeasonID, VarietyID: f.VarietyID})
	if err != nil {
		return api.ConsumptionReport{}, err
	}
	out := api.ConsumptionReport{Season: sc.Season, AsOf: date(sc.Today), PlanCount: len(sc.Plans), Value: "0",
		Unpriced: []string{}, Items: []api.ConsumptionReportItem{}, ByMonth: []api.ConsumptionMonth{},
		ByPlan: []api.ConsumptionPlanRow{}}
	ids := sc.planIDs()
	if len(ids) == 0 {
		return out, nil
	}
	mats := map[uuid.UUID]*consumed{}
	plans := map[uuid.UUID]*consumptionPlan{}
	months := map[string]int64{}
	livestock := map[uuid.UUID]bool{}
	for _, p := range sc.Plans {
		livestock[p.ID] = p.Kind == api.PlanKindLivestock
	}
	if err := s.consumptionIssues(ctx, htxID, ids, livestock, mats, plans, months); err != nil {
		return out, err
	}
	if err := s.consumptionNorms(ctx, htxID, sc, mats); err != nil {
		return out, err
	}
	prices, err := s.avgPrices(ctx, htxID, sc.Today)
	if err != nil {
		return out, err
	}
	fillConsumption(&out, sc, mats, plans, months, prices)
	return out, nil
}

func (m *consumed) addIssue(qty string, value *int64, normed bool) {
	m.issued = add(m.issued, rat(qty))
	if value == nil {
		m.unpriced = true
		return
	}
	m.priced, m.value = true, m.value+*value
	if normed {
		m.normed += *value
	}
}

func material(mats map[uuid.UUID]*consumed, id uuid.UUID, name, unit string) *consumed {
	m := mats[id]
	if m == nil {
		m = &consumed{name: name, unit: unit, issued: zero(), norm: zero(), normDue: zero()}
		mats[id] = m
	}
	return m
}

// consumptionIssues đọc dòng phiếu xuất cho kế hoạch, mỗi dòng kèm giá trị theo giá bình quân phiếu nhập Mua tới ngày xuất.
func (s *service) consumptionIssues(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID, livestock map[uuid.UUID]bool,
	mats map[uuid.UUID]*consumed, plans map[uuid.UUID]*consumptionPlan, months map[string]int64) error {
	rows, err := s.pool.Query(ctx, `
SELECT i.plan_id, i.issued_on, i.diary_step_id, l.material_id, l.material_name, l.unit, l.qty::text,
       round(l.qty * p.price)::bigint
FROM stock_issue i
JOIN stock_issue_line l ON l.issue_id = i.id AND l.htx_id = i.htx_id
LEFT JOIN LATERAL (
  SELECT sum(rl.amount)::numeric / nullif(sum(rl.qty), 0) AS price
  FROM stock_receipt_line rl JOIN stock_receipt r ON r.id = rl.receipt_id AND r.htx_id = rl.htx_id
  WHERE rl.htx_id = $1 AND rl.material_id = l.material_id AND rl.unit_price > 0 AND r.source = 'purchase'
    AND r.cancelled_at IS NULL AND r.received_on <= i.issued_on
) p ON true
WHERE i.htx_id = $1 AND i.plan_id = ANY($2) AND i.purpose = 'plan' AND i.cancelled_at IS NULL
ORDER BY i.issued_on, l.material_name`, htxID, ids)
	if err != nil {
		return fmt.Errorf("report: đọc phiếu xuất: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			planID, matID   uuid.UUID
			on              time.Time
			step            *uuid.UUID
			name, unit, qty string
			value           *int64
		)
		if err := rows.Scan(&planID, &on, &step, &matID, &name, &unit, &qty, &value); err != nil {
			return fmt.Errorf("report: đọc phiếu xuất: %w", err)
		}
		material(mats, matID, name, unit).addIssue(qty, value, !livestock[planID])
		p := plans[planID]
		if p == nil {
			p = &consumptionPlan{steps: map[uuid.UUID]bool{}}
			plans[planID] = p
		}
		if step != nil {
			p.steps[*step] = true
		}
		if value != nil {
			p.value += *value
			months[on.Format("2006-01")] += *value
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("report: đọc phiếu xuất: %w", err)
	}
	return nil
}

// consumptionNorms cộng định mức (lượng/ha × diện tích kế hoạch, FN-04 BR-02) theo vật tư: cả vụ và các bước đã đến hạn.
func (s *service) consumptionNorms(ctx context.Context, htxID uuid.UUID, sc scope, mats map[uuid.UUID]*consumed) error {
	area := map[uuid.UUID]*big.Rat{}
	for _, p := range sc.Plans {
		area[p.ID] = p.Area
	}
	rows, err := s.pool.Query(ctx, `
SELECT plan_id, due_on, suggested_materials FROM diary_step WHERE htx_id = $1 AND plan_id = ANY($2)`, htxID, sc.planIDs())
	if err != nil {
		return fmt.Errorf("report: đọc định mức: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			planID uuid.UUID
			due    time.Time
			js     []byte
		)
		if err := rows.Scan(&planID, &due, &js); err != nil {
			return fmt.Errorf("report: đọc định mức: %w", err)
		}
		var sm []api.SuggestedMaterial
		if err := json.Unmarshal(js, &sm); err != nil {
			return fmt.Errorf("report: vật tư gợi ý: %w", err)
		}
		for _, x := range sm {
			m := material(mats, x.MaterialId, x.MaterialName, x.Unit)
			n := mul(rat(x.QtyPerHa), area[planID])
			m.norm = add(m.norm, n)
			if !day(due).After(sc.Today) {
				m.normDue = add(m.normDue, n)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("report: đọc định mức: %w", err)
	}
	return nil
}

// avgPrices là đơn giá bình quân phiếu nhập Mua (chưa hủy) tới ngày on, theo vật tư; dùng để định giá định mức.
func (s *service) avgPrices(ctx context.Context, htxID uuid.UUID, on time.Time) (map[uuid.UUID]*big.Rat, error) {
	rows, err := s.pool.Query(ctx, `
SELECT rl.material_id, sum(rl.amount)::text, sum(rl.qty)::text
FROM stock_receipt_line rl JOIN stock_receipt r ON r.id = rl.receipt_id AND r.htx_id = rl.htx_id
WHERE rl.htx_id = $1 AND rl.unit_price > 0 AND r.source = 'purchase' AND r.cancelled_at IS NULL AND r.received_on <= $2
GROUP BY rl.material_id`, htxID, on)
	if err != nil {
		return nil, fmt.Errorf("report: đọc giá nhập: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]*big.Rat{}
	for rows.Next() {
		var (
			id          uuid.UUID
			amount, qty string
		)
		if err := rows.Scan(&id, &amount, &qty); err != nil {
			return nil, fmt.Errorf("report: đọc giá nhập: %w", err)
		}
		if q := rat(qty); q.Sign() > 0 {
			out[id] = div(rat(amount), q)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("report: đọc giá nhập: %w", err)
	}
	return out, nil
}

// fillConsumption dựng các khối của báo cáo từ số liệu đã đọc.
func fillConsumption(out *api.ConsumptionReport, sc scope, mats map[uuid.UUID]*consumed, plans map[uuid.UUID]*consumptionPlan,
	months map[string]int64, prices map[uuid.UUID]*big.Rat) {
	var total int64
	issuedPriced, normDueValue := zero(), zero()
	var topName string
	topOver := zero()
	for id, m := range mats {
		item := api.ConsumptionReportItem{MaterialId: id, MaterialName: m.name, Unit: m.unit, Issued: fmtQty(m.issued),
			NormDue: fmtQty(m.normDue), Norm: fmtQty(m.norm)}
		if m.priced {
			v := money(m.value)
			item.Value = &v
			total += m.value
		}
		if m.unpriced && m.issued.Sign() > 0 {
			out.Unpriced = append(out.Unpriced, m.name)
		}
		out.Items = append(out.Items, item)
		price := prices[id]
		if price == nil {
			continue
		}
		used := new(big.Rat).SetInt64(m.normed)
		normValue := mul(m.normDue, price)
		issuedPriced, normDueValue = add(issuedPriced, used), add(normDueValue, normValue)
		if over := new(big.Rat).Sub(used, normValue); over.Cmp(topOver) > 0 {
			topOver, topName = over, m.name
		}
	}
	out.Value = money(total)
	if normDueValue.Sign() > 0 {
		pct := int(roundInt(mul(div(new(big.Rat).Sub(issuedPriced, normDueValue), normDueValue), big.NewRat(100, 1))))
		out.DeviationPct = &pct
	}
	if topName != "" {
		out.TopOver = &topName
	}
	slices.SortFunc(out.Items, func(a, b api.ConsumptionReportItem) int { return strings.Compare(a.MaterialName, b.MaterialName) })
	slices.Sort(out.Unpriced)
	for _, k := range slices.Sorted(maps.Keys(months)) {
		out.ByMonth = append(out.ByMonth, api.ConsumptionMonth{Month: k, Value: money(months[k])})
	}
	for _, p := range sc.Plans {
		row := api.ConsumptionPlanRow{PlanId: p.ID, Kind: p.Kind, CropName: p.CropName, VarietyName: p.Variety, AreaHa: fmtQty(p.Area), Value: "0"}
		if p.Kind == api.PlanKindLivestock {
			n := int(p.Heads)
			row.HeadCount = &n
		}
		if c := plans[p.ID]; c != nil {
			row.Steps, row.Value = len(c.steps), money(c.value)
		}
		out.ByPlan = append(out.ByPlan, row)
	}
}
