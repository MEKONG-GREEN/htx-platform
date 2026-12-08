package report

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Sales là BCBanHang (FN-30 B6, AC-01): hợp đồng chưa hủy; theo năm (ngày tạo, giờ Việt Nam) hoặc theo vụ (kế hoạch
// của hợp đồng). Đã thu là tổng "Ghi đã thu" (G8-15); Khách còn nợ = doanh thu − đã thu.
func (s *service) Sales(ctx context.Context, htxID uuid.UUID, year *int, seasonID *uuid.UUID) (api.SalesReport, error) {
	today := vnToday(s.now())
	out := api.SalesReport{Years: []int{}, Seasons: []api.SeasonWindow{}, Revenue: "0", Collected: "0", Debt: "0",
		ByProduct: []api.NamedAmount{}, ByMonth: []api.MonthAmount{}, Customers: []api.SalesCustomer{}}
	list, err := s.seasons.ReportSeasons(ctx, htxID)
	if err != nil {
		return out, err
	}
	if seasonID != nil {
		w, err := s.seasons.SeasonWindow(ctx, htxID, *seasonID)
		if err != nil {
			return out, err
		}
		out.Season = &w
		y := w.StartsOn.Year()
		year = &y
	}
	y := today.Year()
	if year != nil {
		y = *year
	}
	if seasonID == nil {
		out.Year = &y
	}
	rows, err := s.pool.Query(ctx, `
SELECT DISTINCT extract(year FROM created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::int FROM sales_contract
WHERE htx_id = $1 AND status <> 'cancelled'`, htxID)
	if err != nil {
		return out, fmt.Errorf("report: đọc năm bán hàng: %w", err)
	}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			rows.Close()
			return out, fmt.Errorf("report: đọc năm bán hàng: %w", err)
		}
		out.Years = append(out.Years, v)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("report: đọc năm bán hàng: %w", err)
	}
	for _, v := range []int{y, today.Year()} {
		if !slices.Contains(out.Years, v) {
			out.Years = append(out.Years, v)
		}
	}
	slices.Sort(out.Years)

	from := time.Date(y, 1, 1, 0, 0, 0, 0, vnZone)
	rows, err = s.pool.Query(ctx, `
SELECT c.buyer_name, c.product_name, c.amount, (c.created_at AT TIME ZONE 'Asia/Ho_Chi_Minh')::date, p.season_id,
       (SELECT COALESCE(sum(amount), 0) FROM contract_payment cp WHERE cp.htx_id = c.htx_id AND cp.contract_id = c.id)
FROM sales_contract c JOIN plan p ON p.id = c.plan_id AND p.htx_id = c.htx_id
WHERE c.htx_id = $1 AND c.status <> 'cancelled'
  AND (($2::uuid IS NOT NULL AND p.season_id = $2) OR ($2::uuid IS NULL AND c.created_at >= $3 AND c.created_at < $4))
ORDER BY c.created_at`, htxID, seasonID, from, from.AddDate(1, 0, 0))
	if err != nil {
		return out, fmt.Errorf("report: đọc hợp đồng: %w", err)
	}
	defer rows.Close()
	var rev, paid int64
	product, month, cust := map[string]int64{}, map[int]int64{}, map[string]*api.SalesCustomer{}
	var products, custs []string
	seasons := map[uuid.UUID]bool{}
	for rows.Next() {
		var (
			buyer, prod string
			amt, p      int64
			on          time.Time
			season      uuid.UUID
		)
		if err := rows.Scan(&buyer, &prod, &amt, &on, &season, &p); err != nil {
			return out, fmt.Errorf("report: đọc hợp đồng: %w", err)
		}
		rev, paid = rev+amt, paid+p
		if _, ok := product[prod]; !ok {
			products = append(products, prod)
		}
		product[prod] += amt
		month[int(on.Month())] += amt
		seasons[season] = true
		c := cust[buyer]
		if c == nil {
			c = &api.SalesCustomer{Name: buyer}
			cust[buyer] = c
			custs = append(custs, buyer)
		}
		c.Contracts++
		c.Amount = money(atoi(c.Amount) + amt)
		c.Debt = money(atoi(c.Debt) + amt - p)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("report: đọc hợp đồng: %w", err)
	}
	out.Revenue, out.Collected, out.Debt = money(rev), money(paid), money(rev-paid)
	slices.SortStableFunc(products, func(a, b string) int { return cmpInt(product[b], product[a]) })
	for _, p := range products {
		out.ByProduct = append(out.ByProduct, api.NamedAmount{Name: p, Amount: money(product[p])})
	}
	for m := 1; m <= 12; m++ {
		if seasonID == nil || month[m] > 0 {
			out.ByMonth = append(out.ByMonth, api.MonthAmount{Month: m, Amount: money(month[m])})
		}
	}
	slices.SortStableFunc(custs, func(a, b string) int { return cmpInt(atoi(cust[b].Amount), atoi(cust[a].Amount)) })
	for _, c := range custs {
		out.Customers = append(out.Customers, *cust[c])
	}
	// Tab vụ: vụ bắt đầu trong năm đang xem hoặc có hợp đồng trong năm, cũ trước.
	for _, w := range slices.Backward(list.Items) {
		if w.StartsOn.Year() == y || seasons[w.SeasonId] {
			out.Seasons = append(out.Seasons, w)
		}
	}
	return out, nil
}

func atoi(s string) int64 {
	var n int64
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return n
		}
		n = n*10 + int64(s[i]-'0')
	}
	return n
}

func cmpInt(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// ledgerMoney là các khoản tiền của một vụ cho SoSachVu.
type ledgerMoney struct {
	sales, material, service int64
	area                     *big.Rat
}

func (s *service) ledgerMoney(ctx context.Context, htxID uuid.UUID, w api.SeasonWindow) (ledgerMoney, error) {
	m := ledgerMoney{area: zero()}
	var area string
	if err := s.pool.QueryRow(ctx, `
SELECT
  (SELECT COALESCE(sum(c.amount), 0) FROM sales_contract c JOIN plan p ON p.id = c.plan_id AND p.htx_id = c.htx_id
   WHERE c.htx_id = $1 AND p.season_id = $2 AND c.status <> 'cancelled'),
  (SELECT COALESCE(sum(total), 0) FROM stock_receipt WHERE htx_id = $1 AND cancelled_at IS NULL AND received_on BETWEEN $3 AND $4),
  (SELECT COALESCE(sum(amount), 0) FROM service_ticket WHERE htx_id = $1 AND cancelled_at IS NULL AND work_on BETWEEN $3 AND $4),
  (SELECT COALESCE(sum(area_ha), 0)::text FROM plan WHERE htx_id = $1 AND season_id = $2 AND NOT intercrop)`,
		htxID, w.SeasonId, w.StartsOn.Time, w.EndsOn.Time).Scan(&m.sales, &m.material, &m.service, &area); err != nil {
		return m, fmt.Errorf("report: đọc sổ sách vụ: %w", err)
	}
	m.area = rat(area)
	return m, nil
}

func (m ledgerMoney) profit() int64 { return m.sales - m.material - m.service }

func (m ledgerMoney) perHa() int64 {
	return roundInt(div(big.NewRat(m.profit(), 1), m.area))
}

// Ledger là SoSachVu (FN-30 B7, AC-02; G8-16 theo thiết kế): Thu là doanh thu hợp đồng; Chi là vật tư theo phiếu nhập
// và dịch vụ (máy, ngày công). Giá bán chỉnh tay chỉ mô phỏng trên màn (BR-02), API trả giá bình quân hợp đồng làm mốc.
func (s *service) Ledger(ctx context.Context, htxID uuid.UUID, f Filter) (api.LedgerReport, error) {
	sc, err := s.load(ctx, htxID, Filter{SeasonID: f.SeasonID})
	if err != nil {
		return api.LedgerReport{}, err
	}
	m, err := s.ledgerMoney(ctx, htxID, sc.Season)
	if err != nil {
		return api.LedgerReport{}, err
	}
	out := api.LedgerReport{Season: sc.Season, SalesRevenue: money(m.sales), MaterialCost: money(m.material),
		ServiceCost: money(m.service), Profit: money(m.profit()), AreaHa: fmtQty(m.area), ProfitPerHa: money(m.perHa()),
		Production: []api.UnitQuantity{}, History: []api.LedgerHistory{}}
	hv, err := s.harvests(ctx, htxID, sc.planIDs())
	if err != nil {
		return out, err
	}
	units, kg := map[api.YieldUnit]*big.Rat{}, zero()
	for _, p := range sc.Plans {
		q, ok := hv[p.ID]
		if !ok {
			continue
		}
		units[p.Unit] = add(orZero(units[p.Unit]), q)
		switch p.Unit {
		case api.YieldUnitTon:
			kg = add(kg, mul(q, big.NewRat(1000, 1)))
		case api.YieldUnitKg:
			kg = add(kg, q)
		}
	}
	for _, u := range unitOrder {
		if q := units[u]; q != nil {
			out.Production = append(out.Production, api.UnitQuantity{Unit: u, Quantity: fmtQty(q)})
		}
	}
	if kg.Sign() > 0 {
		v := fmtQty(kg)
		out.MainKg = &v
	}
	var avg *string
	if err := s.pool.QueryRow(ctx, `
SELECT round(sum(c.price * c.qty) / NULLIF(sum(c.qty), 0))::bigint::text
FROM sales_contract c JOIN plan p ON p.id = c.plan_id AND p.htx_id = c.htx_id
WHERE c.htx_id = $1 AND p.season_id = $2 AND c.status <> 'cancelled' AND c.product = 'main'`, htxID, sc.Season.SeasonId).Scan(&avg); err != nil {
		return out, fmt.Errorf("report: đọc giá bình quân: %w", err)
	}
	out.AvgPrice = avg
	list, err := s.seasons.ReportSeasons(ctx, htxID)
	if err != nil {
		return out, err
	}
	var hist []api.LedgerHistory
	for _, w := range list.Items {
		if w.StartsOn.After(sc.Season.StartsOn.Time) {
			continue
		}
		hm := m
		if w.SeasonId != sc.Season.SeasonId {
			if hm, err = s.ledgerMoney(ctx, htxID, w); err != nil {
				return out, err
			}
		}
		hist = append(hist, api.LedgerHistory{SeasonId: w.SeasonId, Kind: w.Kind, Year: w.Year, ProfitPerHa: money(hm.perHa())})
		if len(hist) == 4 {
			break
		}
	}
	slices.Reverse(hist)
	out.History = append(out.History, hist...)
	return out, nil
}
