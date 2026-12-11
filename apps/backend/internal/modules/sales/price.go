package sales

import (
	"context"
	"fmt"
	"sort"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

const priceHistory = 12

// Prices: BangGia (FN-24). Giá Admin nhập theo tỉnh của HTX (G6-19, không chọn khu vực). Đang áp dụng / sắp áp dụng tính
// theo ngày lúc đọc nên giá tự chuyển khi tới ngày (AC-01). Mỗi loại phụ phẩm và điểm giao một dòng; loại chưa có giá ở
// tỉnh thì một dòng không có giá ("Chưa có giá cho khu vực này"). Chưa có giá toàn quốc (G6-22, chờ xác nhận).
func (s *service) Prices(ctx context.Context, htxID uuid.UUID) (api.PriceBoard, error) {
	out := api.PriceBoard{Items: []api.PriceItem{}}
	profile, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return out, err
	}
	byproducts, err := s.cat.ListByproducts(ctx, true)
	if err != nil {
		return out, err
	}
	var prices []api.ByproductPrice
	if profile.ProvinceCode != nil {
		out.ProvinceCode = profile.ProvinceCode
		provinces, err := s.cat.ListProvinces(ctx)
		if err != nil {
			return out, err
		}
		for _, p := range provinces.Items {
			if p.Code == *profile.ProvinceCode {
				name := p.Name
				out.ProvinceName = &name
			}
		}
		list, err := s.cat.ListByproductPrices(ctx, nil, profile.ProvinceCode)
		if err != nil {
			return out, err
		}
		prices = list.Items
	}
	return priceBoard(out, byproducts.Items, prices, vnToday(s.now()).Format("2006-01-02"))
}

// priceBoard gom giá theo (loại phụ phẩm, điểm giao). today dạng yyyy-MM-dd.
func priceBoard(out api.PriceBoard, byproducts []api.Byproduct, prices []api.ByproductPrice, today string) (api.PriceBoard, error) {
	type key struct {
		id    uuid.UUID
		point api.DeliveryPoint
	}
	groups := map[key][]api.ByproductPrice{}
	var order []key
	for _, p := range prices {
		k := key{p.ByproductId, p.DeliveryPoint}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], p)
	}
	point := func(p api.ByproductPrice) *api.PricePoint {
		return &api.PricePoint{EffectiveOn: p.EffectiveOn, Price: p.Price, MarketMin: p.MarketMin, MarketMax: p.MarketMax}
	}
	for _, b := range byproducts {
		found := false
		for _, k := range order {
			if k.id != b.Id {
				continue
			}
			found = true
			list := groups[k]
			sort.Slice(list, func(i, j int) bool { return list[i].EffectiveOn.Before(list[j].EffectiveOn.Time) })
			dp := k.point
			item := api.PriceItem{ByproductId: b.Id, Name: b.Name, Unit: b.Unit, DeliveryPoint: &dp, History: []api.PricePoint{}}
			var past []api.ByproductPrice
			for _, p := range list {
				if p.EffectiveOn.Format("2006-01-02") <= today {
					past = append(past, p)
				} else if item.Upcoming == nil {
					item.Upcoming = point(p)
				}
			}
			if n := len(past); n > 0 {
				item.Current = point(past[n-1])
				if n > 1 {
					t, err := priceTrend(past[n-1], past[n-2])
					if err != nil {
						return out, err
					}
					item.Trend = &t
				}
				for _, p := range past[max(0, n-priceHistory):] {
					item.History = append(item.History, *point(p))
				}
			}
			out.Items = append(out.Items, item)
		}
		if !found {
			out.Items = append(out.Items, api.PriceItem{ByproductId: b.Id, Name: b.Name, Unit: b.Unit, History: []api.PricePoint{}})
		}
	}
	return out, nil
}

// priceTrend so giá hiện tại với lần giá trước; giá sai định dạng báo lỗi thay vì coi là 0.
func priceTrend(cur, prev api.ByproductPrice) (api.PriceTrend, error) {
	c, err := moneyInt(cur.Price)
	if err != nil {
		return "", fmt.Errorf("sales: giá phụ phẩm hiện tại: %w", err)
	}
	p, err := moneyInt(prev.Price)
	if err != nil {
		return "", fmt.Errorf("sales: giá phụ phẩm lần trước: %w", err)
	}
	return trend(c, p), nil
}

// trend là biến động so với lần giá trước (FN-24 B2): ▲ / ▼ / =.
func trend(cur, prev int64) api.PriceTrend {
	switch {
	case cur > prev:
		return api.PriceTrendUp
	case cur < prev:
		return api.PriceTrendDown
	default:
		return api.PriceTrendSame
	}
}
