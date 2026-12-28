package sales

import (
	"context"
	"fmt"
	"math/big"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// --- sản phẩm từ kế hoạch (FN-21 B2, BR-02; G6-10) ---

// product là một sản phẩm bán được của kế hoạch.
type product struct {
	plan    production.SalesPlan
	kind    api.ContractProduct
	name    string
	unit    string
	perUnit string
	// factor: thành tiền = số lượng × factor × giá (tấn bán theo đ/kg nên factor 1000).
	factor int64
	// integer: số lượng là số nguyên (rơm cuộn).
	integer bool
	total   *big.Rat
	basis   api.ContractProductOptionBasis
}

var yieldUnits = map[api.YieldUnit]struct {
	unit, perUnit string
	factor        int64
}{
	api.YieldUnitTon:   {"tấn", "đ/kg", 1000},
	api.YieldUnitKg:    {"kg", "đ/kg", 1},
	api.YieldUnitFruit: {"trái", "đ/trái", 1},
	api.YieldUnitBunch: {"bó", "đ/bó", 1},
}

const (
	strawUnit    = "cuộn"
	strawPerUnit = "đ/cuộn"
)

// straw là loại phụ phẩm Rơm đang hiện (FN-04): loại có tên bắt đầu bằng "Rơm".
func (s *service) straw(ctx context.Context) (*api.Byproduct, error) {
	list, err := s.cat.ListByproducts(ctx, true)
	if err != nil {
		return nil, err
	}
	for i := range list.Items {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(list.Items[i].Name)), "rơm") {
			return &list.Items[i], nil
		}
	}
	return nil, nil
}

// strawParamAt trả thông số rơm hiệu lực tại ngày (BR-05); nil khi chưa có.
func (s *service) strawParamAt(ctx context.Context, b *api.Byproduct, on time.Time) (*api.ByproductParam, error) {
	if b == nil {
		return nil, nil
	}
	list, err := s.cat.ListByproductParams(ctx, b.Id)
	if err != nil {
		return nil, err
	}
	var best *api.ByproductParam
	for i := range list.Items {
		p := &list.Items[i]
		if day(p.EffectiveFrom.In(vnZone)).After(on) {
			continue
		}
		if best == nil || p.EffectiveFrom.After(best.EffectiveFrom) {
			best = p
		}
	}
	return best, nil
}

// strawForecast = diện tích (ha) × hệ số rơm (tấn/ha) × 1.000 ÷ kg/cuộn (FN-23 BR-03), làm tròn cuộn; tấn kèm theo.
func strawForecast(areaHa string, tonPerHa, kgPerRoll *string) (rolls *int, ton *string) {
	if tonPerHa == nil || kgPerRoll == nil {
		return nil, nil
	}
	kg := rat(*kgPerRoll)
	if kg.Sign() <= 0 {
		return nil, nil
	}
	t := new(big.Rat).Mul(rat(areaHa), rat(*tonPerHa))
	r := roundRat(new(big.Rat).Quo(new(big.Rat).Mul(t, big.NewRat(1000, 1)), kg))
	n := int(r.Int64())
	ts := fmtQty(t)
	return &n, &ts
}

// products trả sản phẩm của mọi kế hoạch: sản phẩm chính (dự kiến khi chưa có đợt thu, thực tế khi đã có; BR-02) và
// rơm cuộn của kế hoạch lúa (dự báo BR-03 của FN-23; G6-10). Kế hoạch vật nuôi chỉ có sản phẩm chính.
func (s *service) products(ctx context.Context, htxID uuid.UUID) ([]product, error) {
	plans, err := s.plans.SalesPlans(ctx, htxID)
	if err != nil {
		return nil, err
	}
	var varietyIDs []uuid.UUID
	for _, p := range plans {
		if p.CropGroup == api.CropGroupRice {
			varietyIDs = append(varietyIDs, p.VarietyID)
		}
	}
	var (
		varieties map[uuid.UUID]api.Variety
		param     *api.ByproductParam
		strawName string
	)
	if len(varietyIDs) > 0 {
		if varieties, err = s.cat.VarietiesByID(ctx, varietyIDs); err != nil {
			return nil, err
		}
		b, err := s.straw(ctx)
		if err != nil {
			return nil, err
		}
		if param, err = s.strawParamAt(ctx, b, vnToday(s.now())); err != nil {
			return nil, err
		}
		if b != nil {
			strawName = b.Name
		}
	}
	out := make([]product, 0, len(plans))
	for _, p := range plans {
		u, ok := yieldUnits[p.YieldUnit]
		if !ok {
			continue
		}
		main := product{plan: p, kind: api.ContractProductMain, name: p.CropName + " " + p.VarietyName, unit: u.unit, perUnit: u.perUnit,
			factor: u.factor, total: rat(p.Expected), basis: api.ContractProductOptionBasisExpected}
		if p.Harvested != nil {
			main.total, main.basis = rat(*p.Harvested), api.ContractProductOptionBasisActual
		}
		out = append(out, main)
		// Rơm chỉ của kế hoạch lúa; kế hoạch vật nuôi chỉ bán sản phẩm chính (tên vật nuôi và giống, đơn vị xuất chuồng).
		if p.Kind == api.PlanKindLivestock || p.CropGroup != api.CropGroupRice || param == nil || param.AvgKgPerUnit == nil {
			continue
		}
		rolls, _ := strawForecast(p.AreaHa, varieties[p.VarietyID].StrawTonPerHa, param.AvgKgPerUnit)
		if rolls == nil || *rolls <= 0 {
			continue
		}
		out = append(out, product{plan: p, kind: api.ContractProductStraw, name: strawName + " " + p.VarietyName, unit: strawUnit,
			perUnit: strawPerUnit, factor: 1, integer: true, total: big.NewRat(int64(*rolls), 1), basis: api.ContractProductOptionBasisForecast})
	}
	return out, nil
}

// contracted trả tổng số lượng các hợp đồng chưa hủy theo (kế hoạch, sản phẩm), trừ hợp đồng exclude (BR-02).
func contracted(ctx context.Context, q querier, htxID uuid.UUID, exclude *uuid.UUID) (map[string]*big.Rat, error) {
	rows, err := q.Query(ctx, `
SELECT plan_id, product, sum(qty)::text FROM sales_contract
WHERE htx_id = $1 AND status <> 'cancelled' AND ($2::uuid IS NULL OR id <> $2)
GROUP BY plan_id, product`, htxID, exclude)
	if err != nil {
		return nil, fmt.Errorf("sales: cộng số lượng hợp đồng: %w", err)
	}
	defer rows.Close()
	out := map[string]*big.Rat{}
	for rows.Next() {
		var (
			plan uuid.UUID
			kind string
			sum  string
		)
		if err := rows.Scan(&plan, &kind, &sum); err != nil {
			return nil, fmt.Errorf("sales: cộng số lượng hợp đồng: %w", err)
		}
		out[plan.String()+"/"+kind] = rat(sum)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales: cộng số lượng hợp đồng: %w", err)
	}
	return out, nil
}

func (p product) key() string { return p.plan.ID.String() + "/" + string(p.kind) }

func available(p product, used map[string]*big.Rat) (sold, left *big.Rat) {
	sold = new(big.Rat)
	if u, ok := used[p.key()]; ok {
		sold = u
	}
	left = new(big.Rat).Sub(p.total, sold)
	if left.Sign() < 0 {
		left = new(big.Rat)
	}
	return sold, left
}

func (s *service) ProductOptions(ctx context.Context, htxID uuid.UUID, exclude *uuid.UUID) (api.ContractProductOptionList, error) {
	out := api.ContractProductOptionList{Items: []api.ContractProductOption{}}
	prods, err := s.products(ctx, htxID)
	if err != nil {
		return out, err
	}
	used, err := contracted(ctx, s.repo.pool, htxID, exclude)
	if err != nil {
		return out, err
	}
	for _, p := range prods {
		if p.total.Sign() <= 0 {
			continue
		}
		sold, left := available(p, used)
		out.Items = append(out.Items, api.ContractProductOption{
			PlanId: p.plan.ID, PlanName: p.plan.CropName + " " + p.plan.VarietyName, SeasonKind: p.plan.SeasonKind, SeasonYear: p.plan.SeasonYear,
			Product: p.kind, ProductName: p.name, Unit: p.unit, PriceUnit: p.perUnit, Basis: p.basis,
			Total: fmtQty(p.total), Contracted: fmtQty(sold), Available: fmtQty(left),
		})
	}
	return out, nil
}

func (s *service) Partners(ctx context.Context, htxID uuid.UUID, kind *api.PartnerKind, q *string) (api.PartnerList, error) {
	k := api.PartnerKindBuyer
	if kind != nil {
		k = *kind
	}
	if k != api.PartnerKindBuyer && k != api.PartnerKindDistributor {
		return api.PartnerList{}, httpx.InvalidField("kind", "Chọn đơn vị mua hoặc đơn vị phân phối")
	}
	items, err := inventory.Partners(ctx, s.repo.pool, htxID, k, httpx.LikePattern(q))
	if err != nil {
		return api.PartnerList{}, err
	}
	if items == nil {
		items = []api.Partner{}
	}
	return api.PartnerList{Items: items}, nil
}

// --- form TaoDonBan / SuaDonBan ---

type contractValues struct {
	buyerName, buyerEmail string
	buyerContact          *string
	distributorName       *string
	prod                  product
	qty                   *big.Rat
	price, amount         int64
	from, to              time.Time
}

// validate kiểm form (FN-21 B2, ngoại lệ; G6-08). Kiểm sản lượng còn bán làm trong transaction (checkAvailable).
func (s *service) validate(ctx context.Context, htxID uuid.UUID, in api.ContractInput) (contractValues, error) {
	var fe httpx.FieldErrors
	v := contractValues{buyerName: httpx.CleanText(in.BuyerName), buyerContact: httpx.OptionalText(in.BuyerContact),
		distributorName: httpx.OptionalText(in.DistributorName), from: day(in.DeliverFrom.Time), to: day(in.DeliverTo.Time)}
	switch {
	case v.buyerName == "" && in.BuyerPartnerId == nil:
		fe.Add("buyerName", "Chưa nhập tên đơn vị mua")
	case len([]rune(v.buyerName)) > 200:
		fe.Add("buyerName", "Tên đơn vị mua tối đa 200 ký tự")
	}
	if v.buyerContact != nil && len([]rune(*v.buyerContact)) > 100 {
		fe.Add("buyerContact", "Người liên hệ tối đa 100 ký tự")
	}
	if v.distributorName != nil && len([]rune(*v.distributorName)) > 200 {
		fe.Add("distributorName", "Tên đơn vị phân phối tối đa 200 ký tự")
	}
	email := strings.TrimSpace(in.BuyerEmail)
	if email == "" {
		fe.Add("buyerEmail", "Nhập email bên mua để gửi link ký")
	} else if a, err := mail.ParseAddress(email); err != nil || a.Address != email || len(email) > 254 {
		fe.Add("buyerEmail", "Email không đúng định dạng")
	} else {
		v.buyerEmail = strings.ToLower(email)
	}
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id hợp đồng")
	}
	prods, err := s.products(ctx, htxID)
	if err != nil {
		return v, err
	}
	found := false
	for _, p := range prods {
		if p.plan.ID == in.PlanId && p.kind == in.Product {
			v.prod, found = p, true
		}
	}
	if !found {
		fe.Add("planId", "Chọn sản phẩm từ kế hoạch")
	}
	qty, ok := parseQty(in.Qty)
	switch {
	case !ok || qty.Sign() <= 0:
		fe.Add("qty", "Nhập số lượng")
	case found && v.prod.integer && !qty.IsInt():
		fe.Add("qty", "Số cuộn là số nguyên")
	default:
		v.qty = qty
	}
	price, ok := parseMoney(in.Price)
	if !ok || price <= 0 {
		fe.Add("price", "Nhập giá")
	}
	v.price = price
	if in.DeliverFrom.IsZero() || in.DeliverTo.IsZero() {
		fe.Add("deliverFrom", "Chọn thời gian giao")
	} else if v.to.Before(v.from) {
		fe.Add("deliverTo", "Ngày giao cuối phải từ ngày giao đầu trở đi")
	}
	if v.qty != nil && found {
		a := roundRat(new(big.Rat).Mul(v.qty, big.NewRat(v.prod.factor*price, 1)))
		if !a.IsInt64() || a.Int64() > 999_999_999_999_999 {
			fe.Add("qty", "Thành tiền quá lớn")
		} else {
			v.amount = a.Int64()
		}
	}
	return v, fe.Err()
}

// checkAvailable chặn số lượng vượt sản lượng còn bán (BR-02, AC-01), trong transaction đã khóa.
func checkAvailable(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, v contractValues, exclude *uuid.UUID) error {
	used, err := contracted(ctx, tx, htxID, exclude)
	if err != nil {
		return err
	}
	_, left := available(v.prod, used)
	if v.qty.Cmp(left) > 0 {
		return httpx.InvalidField("qty", fmt.Sprintf("Kế hoạch chỉ còn %s %s chưa có hợp đồng", vnQty(fmtQty(left)), v.prod.unit))
	}
	return nil
}

// --- đọc ---

const contractCols = `
SELECT c.id, c.code, c.buyer_partner_id, c.buyer_name, c.buyer_contact, c.buyer_email, c.distributor_partner_id, c.distributor_name,
       c.plan_id, c.product, c.product_name, c.unit, c.qty::text, c.price, c.amount, c.deliver_from, c.deliver_to, c.status,
       c.seller_signature_key, c.seller_signer_name, c.seller_signed_at, c.buyer_signer_name, c.buyer_signed_at, c.effective_on,
       c.cancel_requested_at, c.cancel_reason, c.created_by, c.created_at, c.seller_signer_id,
       l.created_at, l.expires_at,
       (SELECT COALESCE(sum(amount), 0) FROM contract_payment cp WHERE cp.htx_id = c.htx_id AND cp.contract_id = c.id)
FROM sales_contract c
LEFT JOIN LATERAL (SELECT created_at, expires_at FROM contract_link
                   WHERE htx_id = c.htx_id AND contract_id = c.id AND revoked_at IS NULL AND used_at IS NULL
                   ORDER BY created_at DESC LIMIT 1) l ON true`

type contractRow struct {
	api.Contract
	createdBy      uuid.UUID
	sellerSignerID *uuid.UUID
	sellerSigKey   *string
	cancelAt       *time.Time
	price, amount  int64
	paid           int64
}

func scanContract(row pgx.Row) (contractRow, error) {
	var (
		c       contractRow
		from    time.Time
		to      time.Time
		eff     *time.Time
		product string
		status  string
	)
	err := row.Scan(&c.Id, &c.Code, &c.BuyerPartnerId, &c.BuyerName, &c.BuyerContact, &c.BuyerEmail, &c.DistributorPartnerId,
		&c.DistributorName, &c.PlanId, &product, &c.ProductName, &c.Unit, &c.Qty, &c.price, &c.amount, &from, &to, &status,
		&c.sellerSigKey, &c.SellerSignerName, &c.SellerSignedAt, &c.BuyerSignerName, &c.BuyerSignedAt, &eff, &c.cancelAt, &c.CancelReason,
		&c.createdBy, &c.CreatedAt, &c.sellerSignerID, &c.LinkSentAt, &c.LinkExpiresAt, &c.paid)
	if err != nil {
		return c, err
	}
	c.Product, c.Status = api.ContractProduct(product), api.ContractStatus(status)
	c.Qty = fmtQty(rat(c.Qty))
	c.Price, c.Amount, c.Paid = money(c.price), money(c.amount), money(c.paid)
	c.Payments = []api.ContractPayment{}
	c.DeliverFrom, c.DeliverTo = date(from), date(to)
	if eff != nil {
		d := date(*eff)
		c.EffectiveOn = &d
	}
	c.CancelRequested = c.cancelAt != nil && c.Status == api.ContractStatusSigned
	c.PriceUnit = strawPerUnit
	for _, u := range yieldUnits {
		if u.unit == c.Unit {
			c.PriceUnit = u.perUnit
		}
	}
	return c, nil
}

func (s *service) loadContract(ctx context.Context, q querier, htxID, id uuid.UUID, lock bool) (contractRow, error) {
	sql := contractCols + ` WHERE c.htx_id = $1 AND c.id = $2`
	if lock {
		sql += ` FOR UPDATE OF c`
	}
	c, err := scanContract(q.QueryRow(ctx, sql, htxID, id))
	if err != nil {
		return c, notFound(err, "hợp đồng")
	}
	return c, nil
}

// fill thêm tên kế hoạch, vụ, người tạo, đã có QR.
func (s *service) fill(ctx context.Context, htxID uuid.UUID, rows []contractRow) ([]api.Contract, error) {
	out := make([]api.Contract, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	plans, err := s.plans.SalesPlans(ctx, htxID)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]production.SalesPlan{}
	for _, p := range plans {
		byID[p.ID] = p
	}
	ids, users := make([]uuid.UUID, 0, len(rows)), make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		ids, users = append(ids, r.Id), append(users, r.createdBy)
	}
	names, err := userNames(ctx, s.repo.pool, users)
	if err != nil {
		return nil, err
	}
	hasQr := map[uuid.UUID]bool{}
	if s.qr != nil {
		if hasQr, err = s.qr.ActiveContracts(ctx, htxID, ids); err != nil {
			return nil, err
		}
	}
	for _, r := range rows {
		c := r.Contract
		p := byID[r.PlanId]
		c.PlanName, c.SeasonKind, c.SeasonYear = p.CropName+" "+p.VarietyName, p.SeasonKind, p.SeasonYear
		c.CreatedByName, c.HasQr = names[r.createdBy], hasQr[r.Id]
		out = append(out, c)
	}
	return out, nil
}

func (s *service) Contract(ctx context.Context, htxID, id uuid.UUID) (api.Contract, error) {
	r, err := s.loadContract(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Contract{}, err
	}
	out, err := s.fill(ctx, htxID, []contractRow{r})
	if err != nil {
		return api.Contract{}, err
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT id, amount, paid_on, created_at FROM contract_payment WHERE htx_id = $1 AND contract_id = $2
ORDER BY paid_on DESC, created_at DESC`, htxID, id)
	if err != nil {
		return api.Contract{}, fmt.Errorf("sales: đọc khoản đã thu: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			p   api.ContractPayment
			amt int64
			on  time.Time
		)
		if err := rows.Scan(&p.Id, &amt, &on, &p.CreatedAt); err != nil {
			return api.Contract{}, fmt.Errorf("sales: đọc khoản đã thu: %w", err)
		}
		p.Amount, p.PaidOn = money(amt), date(on)
		out[0].Payments = append(out[0].Payments, p)
	}
	if err := rows.Err(); err != nil {
		return api.Contract{}, fmt.Errorf("sales: đọc khoản đã thu: %w", err)
	}
	return out[0], nil
}

// AddContractPayment là "Ghi đã thu" của hợp đồng (G8-15): chỉ hợp đồng Đã ký hoặc Hoàn thành, không thu quá giá trị
// còn lại; ghi trong transaction đã khóa hợp đồng kèm audit_log (tiền).
func (s *service) AddContractPayment(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PaymentInput) (api.Contract, error) {
	var fe httpx.FieldErrors
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id")
	}
	amt, err := strconv.ParseInt(strings.TrimSpace(in.Amount), 10, 64)
	if err != nil || amt <= 0 {
		fe.Add("amount", "Số tiền phải lớn hơn 0")
	}
	if in.PaidOn.After(vnToday(s.now())) {
		fe.Add("paidOn", "Ngày thu không được sau hôm nay")
	}
	if err := fe.Err(); err != nil {
		return api.Contract{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM contract_payment WHERE htx_id = $1 AND id = $2)`, htxID, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("sales: kiểm khoản thu: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		c, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if c.Status != api.ContractStatusSigned && c.Status != api.ContractStatusCompleted {
			return apperr.New(shared.CodeContractStatus)
		}
		if c.CancelRequested {
			return httpx.InvalidField("amount", "Bên mua đang được hỏi xác nhận hủy hợp đồng nên chưa ghi thu được.")
		}
		if amt > c.amount-c.paid {
			return httpx.InvalidField("amount", "Số tiền lớn hơn số khách còn nợ")
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO contract_payment (id, htx_id, contract_id, amount, paid_on, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			in.Id, htxID, id, amt, day(in.PaidOn.Time), actor.ID, now); err != nil {
			if idTaken(err, "contract_payment_pkey") {
				return apperr.New(shared.CodeConflict).Wrap(err)
			}
			return fmt.Errorf("sales: ghi đã thu: %w", err)
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.payment", "sales_contract", id, nil, nil,
			map[string]any{"paymentId": in.Id, "amount": amt, "paidOn": day(in.PaidOn.Time).Format(time.DateOnly)}, now)
	})
	if err != nil {
		return api.Contract{}, err
	}
	return s.Contract(ctx, htxID, id)
}

func (s *service) Contracts(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.ContractTab) (api.ContractList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.ContractList{Items: []api.Contract{}, Page: page, PageSize: size}
	like := httpx.LikePattern(f.Q)
	const where = ` WHERE c.htx_id = $1 AND c.status <> 'cancelled' AND ($2 = '' OR search_fold(c.code) LIKE search_fold($2) OR search_fold(c.buyer_name) LIKE search_fold($2))`
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE c.status = 'pending'), count(*) FILTER (WHERE c.status = 'signed'),
       count(*) FILTER (WHERE c.status = 'completed')
FROM sales_contract c`+where, htxID, like).Scan(&out.Counts.All, &out.Counts.Pending, &out.Counts.Signed, &out.Counts.Completed); err != nil {
		return out, fmt.Errorf("sales: đếm hợp đồng: %w", err)
	}
	out.Total = out.Counts.All
	var status *string
	if tab != nil {
		st := string(*tab)
		status = &st
		out.Total = map[api.ContractTab]int{api.ContractTabPending: out.Counts.Pending, api.ContractTabSigned: out.Counts.Signed,
			api.ContractTabCompleted: out.Counts.Completed}[*tab]
	}
	rows, err := s.repo.pool.Query(ctx, contractCols+where+` AND ($3::text IS NULL OR c.status = $3)
ORDER BY c.created_at DESC, c.id LIMIT $4 OFFSET $5`, htxID, like, status, size, (page-1)*size)
	if err != nil {
		return out, fmt.Errorf("sales: đọc hợp đồng: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (contractRow, error) { return scanContract(row) })
	if err != nil {
		return out, fmt.Errorf("sales: đọc hợp đồng: %w", err)
	}
	items, err := s.fill(ctx, htxID, list)
	if err != nil {
		return out, err
	}
	out.Items = items
	return out, nil
}

func (s *service) ContractsForQr(ctx context.Context, htxID uuid.UUID, q *string) ([]api.Contract, error) {
	rows, err := s.repo.pool.Query(ctx, contractCols+`
WHERE c.htx_id = $1 AND c.status <> 'cancelled' AND ($2 = '' OR search_fold(c.code) LIKE search_fold($2) OR search_fold(c.buyer_name) LIKE search_fold($2))
ORDER BY c.created_at DESC, c.id LIMIT 200`, htxID, httpx.LikePattern(q))
	if err != nil {
		return nil, fmt.Errorf("sales: đọc hợp đồng: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (contractRow, error) { return scanContract(row) })
	if err != nil {
		return nil, fmt.Errorf("sales: đọc hợp đồng: %w", err)
	}
	return s.fill(ctx, htxID, list)
}

// --- ghi ---

// mailOut là email gửi sau commit.
type mailOut struct {
	contractID uuid.UUID
	link       *newLink
}

func (s *service) CreateContract(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ContractInput) (api.Contract, error) {
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.Contract{}, err
	}
	now := s.now()
	var link *newLink
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM sales_contract WHERE htx_id = $1 AND id = $2)`, htxID, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("sales: kiểm id hợp đồng: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		if err := checkAvailable(ctx, tx, htxID, v, nil); err != nil {
			return err
		}
		buyerID, buyerName, distID, distName, err := partners(ctx, tx, htxID, actor, in, v, now)
		if err != nil {
			return err
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Contract, 0)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO sales_contract (id, htx_id, code, buyer_partner_id, buyer_name, buyer_contact, buyer_email, distributor_partner_id,
  distributor_name, plan_id, product, product_name, unit, qty, price, amount, deliver_from, deliver_to, status,
  created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, 'pending', $19, $20, $19, $20)`,
			in.Id, htxID, code, buyerID, buyerName, v.buyerContact, v.buyerEmail, distID, distName, v.prod.plan.ID, string(v.prod.kind),
			v.prod.name, v.prod.unit, v.qty.FloatString(3), v.price, v.amount, v.from, v.to, actor.ID, now); err != nil {
			if idTaken(err, "sales_contract_pkey") {
				return apperr.New(shared.CodeConflict).Wrap(err)
			}
			return fmt.Errorf("sales: lưu hợp đồng: %w", err)
		}
		if link, err = s.createLink(ctx, tx, htxID, in.Id, linkSign, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.create", "sales_contract", in.Id, nil, nil,
			map[string]any{"code": code, "planId": v.prod.plan.ID, "product": v.prod.kind, "qty": fmtQty(v.qty), "price": v.price, "amount": v.amount}, now)
	})
	if err != nil {
		return api.Contract{}, err
	}
	out, err := s.Contract(ctx, htxID, in.Id)
	if err != nil {
		return out, err
	}
	s.afterWrite(ctx, htxID, out, mailOut{contractID: out.Id, link: link})
	// BR-07: Cán bộ HTX tạo thì Quản lý HTX nhận thông báo chờ ký.
	if !actor.Manager {
		s.notifyManagers(ctx, htxID, notification.Draft{Type: api.NotificationTypeContractPending,
			Title: "Hợp đồng chờ ký · " + out.Code, Body: out.BuyerName + " · " + out.ProductName + " " + vnQty(out.Qty) + " " + out.Unit,
			Link: "KyHopDong?id=" + out.Id.String()})
	}
	return out, nil
}

// partners lưu đơn vị mua, phân phối vào danh bạ khi gõ tên mới (BR-05).
func partners(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, actor Actor, in api.ContractInput, v contractValues, now time.Time) (
	buyerID uuid.UUID, buyerName string, distID *uuid.UUID, distName *string, err error) {
	email := v.buyerEmail
	buyerID, buyerName, err = inventory.EnsurePartnerInTx(ctx, tx, htxID, actor.ID, api.PartnerKindBuyer, in.BuyerPartnerId, v.buyerName, &email, now)
	if err != nil {
		if isCode(err, shared.CodeNotFound) {
			return buyerID, buyerName, nil, nil, httpx.InvalidField("buyerName", "Chưa nhập tên đơn vị mua")
		}
		return buyerID, buyerName, nil, nil, err
	}
	if in.DistributorPartnerId == nil && v.distributorName == nil {
		return buyerID, buyerName, nil, nil, nil
	}
	name := ""
	if v.distributorName != nil {
		name = *v.distributorName
	}
	id, n, err := inventory.EnsurePartnerInTx(ctx, tx, htxID, actor.ID, api.PartnerKindDistributor, in.DistributorPartnerId, name, nil, now)
	if err != nil {
		if isCode(err, shared.CodeNotFound) {
			return buyerID, buyerName, nil, nil, httpx.InvalidField("distributorName", "Không tìm thấy đơn vị phân phối")
		}
		return buyerID, buyerName, nil, nil, err
	}
	return buyerID, buyerName, &id, &n, nil
}

// UpdateContract: SuaDonBan "Lưu, gửi ký lại". Đã ký thì xóa hai chữ ký, về Chờ ký (BR-03, AC-03); link cũ hết hạn.
func (s *service) UpdateContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ContractInput) (api.Contract, error) {
	in.Id = id
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.Contract{}, err
	}
	now := s.now()
	var link *newLink
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		before, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		// Đã ghi thu tiền thì không sửa: sửa sẽ về Chờ ký và xóa chữ ký của hợp đồng đang có tiền thu.
		if (before.Status != api.ContractStatusPending && before.Status != api.ContractStatusSigned) || before.CancelRequested {
			return apperr.New(shared.CodeContractStatus)
		}
		if before.paid > 0 {
			return httpx.InvalidField("payment", "Hợp đồng đã ghi thu tiền nên không sửa được. Hủy hợp đồng rồi lập hợp đồng mới.")
		}
		if err := checkAvailable(ctx, tx, htxID, v, &id); err != nil {
			return err
		}
		buyerID, buyerName, distID, distName, err := partners(ctx, tx, htxID, actor, in, v, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET buyer_partner_id = $3, buyer_name = $4, buyer_contact = $5, buyer_email = $6, distributor_partner_id = $7,
  distributor_name = $8, plan_id = $9, product = $10, product_name = $11, unit = $12, qty = $13, price = $14, amount = $15,
  deliver_from = $16, deliver_to = $17, status = 'pending', seller_signature_key = NULL, seller_signer_id = NULL, seller_signer_name = NULL,
  seller_signed_at = NULL, buyer_signature_key = NULL, buyer_signer_name = NULL, buyer_signed_at = NULL, effective_on = NULL,
  updated_by = $18, updated_at = $19
WHERE htx_id = $1 AND id = $2`, htxID, id, buyerID, buyerName, v.buyerContact, v.buyerEmail, distID, distName, v.prod.plan.ID,
			string(v.prod.kind), v.prod.name, v.prod.unit, v.qty.FloatString(3), v.price, v.amount, v.from, v.to, actor.ID, now); err != nil {
			return fmt.Errorf("sales: sửa hợp đồng: %w", err)
		}
		if err := revokeLinks(ctx, tx, htxID, id, now); err != nil {
			return err
		}
		if link, err = s.createLink(ctx, tx, htxID, id, linkSign, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.update", "sales_contract", id, nil,
			map[string]any{"status": before.Status, "qty": before.Qty, "price": before.Price, "buyerName": before.BuyerName},
			map[string]any{"status": api.ContractStatusPending, "qty": fmtQty(v.qty), "price": v.price, "buyerName": buyerName}, now)
	})
	if err != nil {
		return api.Contract{}, err
	}
	out, err := s.Contract(ctx, htxID, id)
	if err != nil {
		return out, err
	}
	s.afterWrite(ctx, htxID, out, mailOut{contractID: id, link: link})
	return out, nil
}

// signatureOK kiểm chữ ký vẽ tay: nét trong khung 0..1, có giới hạn để chặn dữ liệu quá lớn.
func signatureOK(sig api.Signature) bool {
	if len(sig.Strokes) == 0 || len(sig.Strokes) > 200 {
		return false
	}
	total := 0
	for _, st := range sig.Strokes {
		total += len(st)
		if len(st) == 0 || total > 10000 {
			return false
		}
		for _, p := range st {
			if len(p) != 2 || p[0] < 0 || p[0] > 1 || p[1] < 0 || p[1] > 1 {
				return false
			}
		}
	}
	return true
}

// SignContract: KyHopDong "Ký xác nhận" phía HTX, chỉ Quản lý HTX (BR-07). Ký lại khi đang Chờ ký thì thay chữ ký cũ.
func (s *service) SignContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.SellerSignInput) (api.Contract, error) {
	if !actor.Manager {
		return api.Contract{}, apperr.New(shared.CodeForbidden)
	}
	var fe httpx.FieldErrors
	if !signatureOK(in.Signature) {
		fe.Add("signature", "Ký tên vào khung trước khi xác nhận")
	}
	if !in.Agreed {
		fe.Add("agreed", "Tích đồng ý các điều khoản trước khi ký")
	}
	if err := fe.Err(); err != nil {
		return api.Contract{}, err
	}
	// Kiểm trạng thái trước khi ghi ảnh lên kho để không để lại tệp thừa; transaction kiểm lại.
	cur, err := s.loadContract(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Contract{}, err
	}
	if cur.Status != api.ContractStatusPending {
		return api.Contract{}, apperr.New(shared.CodeContractStatus)
	}
	key, err := s.storeSignature(ctx, htxID, id, "seller", in.Signature)
	if err != nil {
		return api.Contract{}, err
	}
	now := s.now()
	signed := false
	var oldKey *string
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if c.Status != api.ContractStatusPending {
			return apperr.New(shared.CodeContractStatus)
		}
		oldKey = c.sellerSigKey
		names, err := userNames(ctx, tx, []uuid.UUID{actor.ID})
		if err != nil {
			return err
		}
		signed = c.BuyerSignedAt != nil
		if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET seller_signature_key = $3, seller_signer_id = $4, seller_signer_name = $5, seller_signed_at = $6,
  status = CASE WHEN $7 THEN 'signed' ELSE status END, effective_on = CASE WHEN $7 THEN $8::date ELSE effective_on END,
  updated_by = $4, updated_at = $6
WHERE htx_id = $1 AND id = $2`, htxID, id, key, actor.ID, names[actor.ID], now, signed, vnToday(now)); err != nil {
			return fmt.Errorf("sales: ký hợp đồng: %w", err)
		}
		after := map[string]any{"seller": "signed"}
		if signed {
			after["status"] = api.ContractStatusSigned
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.sign", "sales_contract", id, nil, map[string]any{"status": c.Status}, after, now)
	})
	if err != nil {
		s.dropSignature(ctx, key)
		return api.Contract{}, err
	}
	if oldKey != nil {
		// Ký lại khi bên mua chưa ký: ảnh cũ không còn dùng.
		s.dropSignature(ctx, *oldKey)
	}
	out, err := s.Contract(ctx, htxID, id)
	if err != nil {
		return out, err
	}
	if signed {
		s.afterSigned(ctx, htxID, out)
	}
	return out, nil
}

// ResendLink gửi lại link ký (Chờ ký) hoặc link xác nhận hủy (đang chờ bên mua xác nhận hủy); link cũ hết hạn.
func (s *service) ResendLink(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Contract, error) {
	now := s.now()
	var link *newLink
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		purpose := linkSign
		switch {
		case c.Status == api.ContractStatusPending && c.BuyerSignedAt == nil:
		case c.CancelRequested:
			purpose = linkCancel
		default:
			return apperr.New(shared.CodeContractStatus)
		}
		if err := revokeLinks(ctx, tx, htxID, id, now); err != nil {
			return err
		}
		if link, err = s.createLink(ctx, tx, htxID, id, purpose, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.resend", "sales_contract", id, nil, nil, map[string]any{"purpose": purpose}, now)
	})
	if err != nil {
		return api.Contract{}, err
	}
	out, err := s.Contract(ctx, htxID, id)
	if err != nil {
		return out, err
	}
	s.afterWrite(ctx, htxID, out, mailOut{contractID: id, link: link})
	return out, nil
}

// CompleteContract: "Đã giao đủ", chỉ Quản lý HTX (BR-06, G6-07).
func (s *service) CompleteContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Contract, error) {
	if !actor.Manager {
		return api.Contract{}, apperr.New(shared.CodeForbidden)
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if c.Status != api.ContractStatusSigned || c.CancelRequested {
			return apperr.New(shared.CodeContractStatus)
		}
		if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET status = 'completed', completed_at = $3, completed_by = $4, updated_by = $4, updated_at = $3
WHERE htx_id = $1 AND id = $2`, htxID, id, now, actor.ID); err != nil {
			return fmt.Errorf("sales: hoàn thành hợp đồng: %w", err)
		}
		return audit(ctx, tx, htxID, &actor.ID, "contract.complete", "sales_contract", id, nil,
			map[string]any{"status": c.Status}, map[string]any{"status": api.ContractStatusCompleted}, now)
	})
	if err != nil {
		return api.Contract{}, err
	}
	return s.Contract(ctx, htxID, id)
}

// CancelContract: Chờ ký thì hủy ngay; Đã ký thì gửi link cho bên mua xác nhận hủy, trong lúc chờ vẫn Đã ký (G6-09).
func (s *service) CancelContract(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Contract, error) {
	reason := httpx.CleanText(in.Reason)
	switch {
	case reason == "":
		return api.Contract{}, httpx.InvalidField("reason", "Nhập lý do hủy")
	case len([]rune(reason)) > 500:
		return api.Contract{}, httpx.InvalidField("reason", "Lý do tối đa 500 ký tự")
	}
	now := s.now()
	var link *newLink
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := s.loadContract(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if err := revokeLinks(ctx, tx, htxID, id, now); err != nil {
			return err
		}
		switch c.Status {
		case api.ContractStatusPending:
			if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET status = 'cancelled', cancel_reason = $3, cancelled_at = $4, cancelled_by = $5, updated_by = $5, updated_at = $4
WHERE htx_id = $1 AND id = $2`, htxID, id, reason, now, actor.ID); err != nil {
				return fmt.Errorf("sales: hủy hợp đồng: %w", err)
			}
			return audit(ctx, tx, htxID, &actor.ID, "contract.cancel", "sales_contract", id, &reason,
				map[string]any{"status": c.Status}, map[string]any{"status": api.ContractStatusCancelled}, now)
		case api.ContractStatusSigned:
			if _, err := tx.Exec(ctx, `
UPDATE sales_contract SET cancel_requested_at = $3, cancel_reason = $4, updated_by = $5, updated_at = $3
WHERE htx_id = $1 AND id = $2`, htxID, id, now, reason, actor.ID); err != nil {
				return fmt.Errorf("sales: yêu cầu hủy hợp đồng: %w", err)
			}
			if link, err = s.createLink(ctx, tx, htxID, id, linkCancel, now); err != nil {
				return err
			}
			return audit(ctx, tx, htxID, &actor.ID, "contract.cancel_request", "sales_contract", id, &reason, nil, nil, now)
		default:
			return apperr.New(shared.CodeContractStatus)
		}
	})
	if err != nil {
		return api.Contract{}, err
	}
	out, err := s.Contract(ctx, htxID, id)
	if err != nil {
		return out, err
	}
	if link != nil {
		s.afterWrite(ctx, htxID, out, mailOut{contractID: id, link: link})
	}
	return out, nil
}

// notifyManagers gửi thông báo cho mọi Quản lý HTX đang hoạt động.
func (s *service) notifyManagers(ctx context.Context, htxID uuid.UUID, d notification.Draft, extra ...uuid.UUID) {
	ids, err := s.htx.ManagerIDs(ctx, htxID)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc Quản lý HTX để thông báo thất bại", "err", err)
		return
	}
	s.notifyUsers(ctx, htxID, append(ids, extra...), d)
}
