package linking

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// priceDays là khoảng lấy giá nhập vật tư gần nhất (G7-12).
const priceDays = 90

// lotLimit là số lô QR tối đa trả về.
const lotLimit = 50

// View: XemLienKet (FN-26 B5, AC-01, AC-02; FN-07 BR-03). Kiểm quyền ở mỗi lần đọc.
func (s *service) View(ctx context.Context, htxID uuid.UUID, a Actor, id uuid.UUID, typ api.LinkDataType) (api.LinkView, error) {
	if !typ.Valid() {
		return api.LinkView{}, apperr.New(shared.CodeValidationFailed)
	}
	today := s.today()
	r, err := load(ctx, s.repo.pool, htxID, today, a.ID, id, false)
	if err != nil {
		return api.LinkView{}, err
	}
	switch {
	case r.viewer.Id != htxID || r.parentID != nil:
		return api.LinkView{}, apperr.New(shared.CodeForbidden)
	case r.eff != string(api.LinkStatusActive) || !r.ownerActive || !r.ownerModule || !r.viewerModule:
		return api.LinkView{}, apperr.New(shared.CodeLinkStatus)
	case !r.granted || !slices.Contains(r.types, string(typ)):
		return api.LinkView{}, apperr.New(shared.CodeForbidden)
	}
	out := api.LinkView{Link: s.toAPI(r, htxID, a), Type: typ, Rows: []api.LinkRow{}, Lots: []api.LinkLot{}}
	owner := r.owner.Id
	switch typ {
	case api.LinkDataTypePlanCalendar, api.LinkDataTypeDiary, api.LinkDataTypeYield:
		season, err := s.plans.CurrentSeason(ctx, htxID)
		if err != nil {
			return out, fmt.Errorf("linking: mùa đang chạy: %w", err)
		}
		if season == nil {
			return out, nil
		}
		out.Season = season
		of, err := s.plans.LinkFacts(ctx, owner, season.SeasonId, today)
		if err != nil {
			return out, fmt.Errorf("linking: số liệu HTX kia: %w", err)
		}
		mf, err := s.plans.LinkFacts(ctx, htxID, season.SeasonId, today)
		if err != nil {
			return out, fmt.Errorf("linking: số liệu HTX mình: %w", err)
		}
		out.Rows = factRows(typ, of, mf)
	case api.LinkDataTypeMaterialPrice:
		since := today.AddDate(0, 0, -priceDays)
		op, err := s.materials.RecentPrices(ctx, owner, since)
		if err != nil {
			return out, fmt.Errorf("linking: giá vật tư HTX kia: %w", err)
		}
		mp, err := s.materials.RecentPrices(ctx, htxID, since)
		if err != nil {
			return out, fmt.Errorf("linking: giá vật tư HTX mình: %w", err)
		}
		pr := pairs[uuid.UUID]{}
		for _, p := range op {
			pr.put(p.MaterialID, p.Name, p.Unit, money(p.UnitPrice), true)
		}
		for _, p := range mp {
			pr.put(p.MaterialID, p.Name, p.Unit, money(p.UnitPrice), false)
		}
		out.Rows = pr.rows(api.LinkMetricMaterialPrice, api.LinkValueKindMoney)
	case api.LinkDataTypeSalePrice:
		op, err := s.sales.RecentPrices(ctx, owner)
		if err != nil {
			return out, fmt.Errorf("linking: giá bán HTX kia: %w", err)
		}
		mp, err := s.sales.RecentPrices(ctx, htxID)
		if err != nil {
			return out, fmt.Errorf("linking: giá bán HTX mình: %w", err)
		}
		pr := pairs[string]{}
		for _, p := range op {
			pr.put(p.Product+"\x00"+p.Unit, p.Product, p.Unit, money(p.Price), true)
		}
		for _, p := range mp {
			pr.put(p.Product+"\x00"+p.Unit, p.Product, p.Unit, money(p.Price), false)
		}
		out.Rows = pr.rows(api.LinkMetricSalePrice, api.LinkValueKindMoney)
	case api.LinkDataTypeQrTrace:
		ol, err := s.qrLots(ctx, owner)
		if err != nil {
			return out, err
		}
		ml, err := s.qrLots(ctx, htxID)
		if err != nil {
			return out, err
		}
		out.Rows = []api.LinkRow{{Metric: api.LinkMetricLotCount, Kind: api.LinkValueKindCount,
			Owner: str(strconv.Itoa(len(ol))), Mine: str(strconv.Itoa(len(ml)))}}
		if len(ol) > lotLimit {
			ol = ol[:lotLimit]
		}
		out.Lots = append(out.Lots, ol...)
	}
	return out, nil
}

// qrLots trả lô có mã QR còn hiệu lực, mới nhất trước.
func (s *service) qrLots(ctx context.Context, htxID uuid.UUID) ([]api.LinkLot, error) {
	l, err := s.lots.List(ctx, htxID, nil)
	if err != nil {
		return nil, fmt.Errorf("linking: đọc lô QR: %w", err)
	}
	out := []api.LinkLot{}
	for _, c := range l.Items {
		if c.QrCode == nil || c.QrCreatedAt == nil {
			continue
		}
		out = append(out, api.LinkLot{Code: *c.QrCode, ProductName: c.ProductName, CreatedAt: c.QrCreatedAt.UTC(),
			Url: s.web + "/t/" + *c.QrCode})
	}
	slices.SortStableFunc(out, func(a, b api.LinkLot) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func str(v string) *string { return &v }

func money(v int64) *string { return str(strconv.FormatInt(v, 10)) }

func day(t *time.Time) *string {
	if t == nil {
		return nil
	}
	return str(t.Format(time.DateOnly))
}

// factRows dựng dòng so sánh Lịch vụ, Nhật ký, Sản lượng (G7-12).
func factRows(typ api.LinkDataType, o, m production.LinkFacts) []api.LinkRow {
	row := func(metric api.LinkMetric, kind api.LinkValueKind, ov, mv *string) api.LinkRow {
		return api.LinkRow{Metric: metric, Kind: kind, Owner: ov, Mine: mv}
	}
	pct := func(v *int) *string {
		if v == nil {
			return nil
		}
		return str(strconv.Itoa(*v))
	}
	ratio := func(f production.LinkFacts) *string {
		if f.StepsTotal == 0 {
			return nil
		}
		return str(strconv.Itoa(f.StepsDone) + "/" + strconv.Itoa(f.StepsTotal))
	}
	switch typ {
	case api.LinkDataTypePlanCalendar:
		return []api.LinkRow{
			row(api.LinkMetricSeasonStart, api.LinkValueKindDate, day(o.StartsOn), day(m.StartsOn)),
			row(api.LinkMetricRiceArea, api.LinkValueKindArea, str(o.RiceAreaHa), str(m.RiceAreaHa)),
			row(api.LinkMetricMainVariety, api.LinkValueKindText, o.MainVariety, m.MainVariety),
			row(api.LinkMetricSownPct, api.LinkValueKindPercent, pct(o.SownPct), pct(m.SownPct)),
			row(api.LinkMetricCurrentStep, api.LinkValueKindText, o.CurrentStep, m.CurrentStep),
		}
	case api.LinkDataTypeDiary:
		return []api.LinkRow{
			row(api.LinkMetricStepsDone, api.LinkValueKindRatio, ratio(o), ratio(m)),
			row(api.LinkMetricLastStep, api.LinkValueKindText, o.LastStep, m.LastStep),
			row(api.LinkMetricLastStepOn, api.LinkValueKindDate, day(o.LastStepOn), day(m.LastStepOn)),
		}
	}
	exp, got := pairs[string]{}, pairs[string]{}
	for i, f := range []production.LinkFacts{o, m} {
		for _, y := range f.Yields {
			k := y.Crop + "\x00" + y.Unit
			exp.put(k, y.Crop, y.Unit, str(y.Expected), i == 0)
			got.put(k, y.Crop, y.Unit, y.Harvested, i == 0)
		}
	}
	er, gr := exp.rows(api.LinkMetricExpectedYield, api.LinkValueKindQuantity), got.rows(api.LinkMetricHarvestedYield, api.LinkValueKindQuantity)
	out := make([]api.LinkRow, 0, 2*len(er))
	for i := range er {
		out = append(out, er[i], gr[i])
	}
	return out
}

// pairs gom giá trị hai HTX theo mặt hàng, giữ tên và đơn vị, xếp theo tên.
type pairs[K comparable] map[K]*api.LinkRow

func (p pairs[K]) put(k K, label, unit string, v *string, owner bool) {
	r, ok := p[k]
	if !ok {
		r = &api.LinkRow{Label: str(label), Unit: str(unit)}
		p[k] = r
	}
	if owner {
		r.Owner = v
	} else {
		r.Mine = v
	}
}

func (p pairs[K]) rows(metric api.LinkMetric, kind api.LinkValueKind) []api.LinkRow {
	out := make([]api.LinkRow, 0, len(p))
	for _, r := range p {
		r.Metric, r.Kind = metric, kind
		out = append(out, *r)
	}
	slices.SortFunc(out, func(a, b api.LinkRow) int {
		if c := compare(*a.Label, *b.Label); c != 0 {
			return c
		}
		return compare(*a.Unit, *b.Unit)
	})
	return out
}
