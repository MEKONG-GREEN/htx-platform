package inventory

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Actor là người thao tác.
type Actor struct {
	ID uuid.UUID
}

// ListFilter là bộ lọc danh sách phiếu.
type ListFilter struct {
	Q              *string
	Page, PageSize *int
}

// Service là nghiệp vụ kho vật tư. htxID đã qua access.Guard (module inventory).
type Service interface {
	// RecentPrices: giá nhập gần nhất cho liên kết HTX (FN-26, G7-12).
	RecentPrices(ctx context.Context, htxID uuid.UUID, since time.Time) ([]MaterialPrice, error)
	// FN-17 Kho: tồn, mức tối thiểu, báo cáo tiêu thụ.
	Overview(ctx context.Context, htxID uuid.UUID) (api.InventoryOverview, error)
	SetMinimum(ctx context.Context, htxID uuid.UUID, actor Actor, materialID uuid.UUID, in api.MinStockInput) (api.StockItem, error)
	Suppliers(ctx context.Context, htxID uuid.UUID, q *string) (api.PartnerList, error)
	StaffOptions(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error)
	PlanOptions(ctx context.Context, htxID uuid.UUID, includeClosed bool) (api.PlanOptionList, error)
	Consumption(ctx context.Context, htxID, planID uuid.UUID) (api.Consumption, error)

	// FN-18 Phiếu nhập.
	Receipts(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.ReceiptTab) (api.ReceiptList, error)
	Receipt(ctx context.Context, htxID, id uuid.UUID) (api.Receipt, error)
	CreateReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ReceiptInput) (api.Receipt, error)
	UpdateReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReceiptInput) (api.Receipt, error)
	CancelReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Receipt, error)
	AddReceiptPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, receiptID uuid.UUID, in api.PhotoInput) (api.ReceiptPhoto, error)
	ReceiptPhotoUploadURL(ctx context.Context, htxID, id uuid.UUID) (api.ReceiptPhotoUpload, error)
	ReceiptPhotoUploaded(ctx context.Context, htxID, id uuid.UUID) (api.ReceiptPhoto, error)

	// FN-19 Phiếu xuất, công nợ vật tư.
	Issues(ctx context.Context, htxID uuid.UUID, f ListFilter, purpose *api.IssuePurpose) (api.IssueList, error)
	Issue(ctx context.Context, htxID, id uuid.UUID) (api.Issue, error)
	CreateIssue(ctx context.Context, htxID uuid.UUID, actor Actor, in api.IssueInput) (api.Issue, error)
	CancelIssue(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Issue, error)
	AddPayment(ctx context.Context, htxID uuid.UUID, actor Actor, issueID uuid.UUID, in api.PaymentInput) (api.Issue, error)
	StaffDebt(ctx context.Context, htxID, staffID uuid.UUID) (api.StaffDebt, error)

	// FN-17 Kiểm kê.
	Stocktakes(ctx context.Context, htxID uuid.UUID) (api.StocktakeList, error)
	Stocktake(ctx context.Context, htxID, id uuid.UUID) (api.Stocktake, error)
	OpenStocktake(ctx context.Context, htxID uuid.UUID, actor Actor, in api.StocktakeCreate) (api.Stocktake, error)
	SaveStocktake(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.StocktakeInput) (api.Stocktake, error)
}

type service struct {
	repo     *repository
	cat      Catalog
	htx      Htx
	staff    Staff
	plans    Plans
	store    Storage
	services ServiceDebts
	now      func() time.Time
}

var _ Service = (*service)(nil)

var groupOrder = []api.MaterialGroup{api.MaterialGroupFertilizer, api.MaterialGroupPesticide, api.MaterialGroupSeed,
	api.MaterialGroupFuel, api.MaterialGroupCollection, api.MaterialGroupFeed, api.MaterialGroupVetMedicine}

// warehouseName trả tên kho của HTX, tạo kho "Kho <tên HTX>" khi mở lần đầu (1 kho mỗi HTX, quyết định 08/12).
func (s *service) warehouseName(ctx context.Context, htxID uuid.UUID) (string, error) {
	var name string
	err := s.repo.pool.QueryRow(ctx, `SELECT name FROM warehouse WHERE htx_id = $1`, htxID).Scan(&name)
	if err == nil {
		return name, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("inventory: đọc kho: %w", err)
	}
	info, err := s.htx.Info(ctx, htxID)
	if err != nil {
		return "", err
	}
	if info == nil {
		return "", apperr.New(shared.CodeNotFound)
	}
	name = "Kho " + info.Name
	if _, err := s.repo.pool.Exec(ctx, `INSERT INTO warehouse (htx_id, name, updated_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
		htxID, name, s.now()); err != nil {
		return "", fmt.Errorf("inventory: tạo kho: %w", err)
	}
	return name, nil
}

// stockItems trả tồn và mức tối thiểu của vật tư (ids nil là mọi vật tư đã có trong kho), sắp theo nhóm rồi tên.
func (s *service) stockItems(ctx context.Context, q querier, htxID uuid.UUID, ids []uuid.UUID) ([]api.StockItem, error) {
	bal, err := balances(ctx, q, htxID, ids)
	if err != nil {
		return nil, err
	}
	keys := make([]uuid.UUID, 0, len(bal))
	for id := range bal {
		keys = append(keys, id)
	}
	mats, err := s.cat.MaterialsByID(ctx, keys)
	if err != nil {
		return nil, err
	}
	mins := map[uuid.UUID]string{}
	rows, err := q.Query(ctx, `SELECT material_id, min_qty::text FROM stock_min_override WHERE htx_id = $1 AND material_id = ANY($2)`, htxID, keys)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc mức tối thiểu: %w", err)
	}
	for rows.Next() {
		var (
			id uuid.UUID
			v  string
		)
		if err := rows.Scan(&id, &v); err != nil {
			rows.Close()
			return nil, fmt.Errorf("inventory: đọc mức tối thiểu: %w", err)
		}
		mins[id] = v
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inventory: đọc mức tối thiểu: %w", err)
	}
	out := make([]api.StockItem, 0, len(keys))
	for _, id := range keys {
		m, ok := mats[id]
		if !ok {
			continue
		}
		it := api.StockItem{MaterialId: id, Name: m.Name, Group: m.Group, Unit: m.Unit, Qty: fmtQty(bal[id])}
		var minQty *big.Rat
		if v, ok := mins[id]; ok {
			minQty, it.MinCustom = rat(v), true
		} else if m.MinStock != nil {
			minQty = rat(*m.MinStock)
		}
		if minQty != nil {
			f := fmtQty(minQty)
			it.MinQty = &f
			// Sắp hết khi tồn < mức tối thiểu (BR-02).
			it.Low = bal[id].Cmp(minQty) < 0
		}
		out = append(out, it)
	}
	slices.SortFunc(out, func(a, b api.StockItem) int {
		if d := slices.Index(groupOrder, a.Group) - slices.Index(groupOrder, b.Group); d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out, nil
}

func (s *service) Overview(ctx context.Context, htxID uuid.UUID) (api.InventoryOverview, error) {
	name, err := s.warehouseName(ctx, htxID)
	if err != nil {
		return api.InventoryOverview{}, err
	}
	items, err := s.stockItems(ctx, s.repo.pool, htxID, nil)
	if err != nil {
		return api.InventoryOverview{}, err
	}
	out := api.InventoryOverview{WarehouseName: name, Items: items, MaterialCount: len(items)}
	for _, it := range items {
		if it.Low {
			out.LowCount++
		}
	}
	today := vnToday(s.now())
	month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	var last *time.Time
	if err := s.repo.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM stock_receipt WHERE htx_id = $1 AND cancelled_at IS NULL AND received_on >= $2),
       (SELECT count(*) FROM stock_issue WHERE htx_id = $1 AND cancelled_at IS NULL AND issued_on >= $2),
       (SELECT max(counted_on) FROM stocktake WHERE htx_id = $1 AND status = 'saved'),
       (SELECT id FROM stocktake WHERE htx_id = $1 AND status = 'draft' ORDER BY created_at LIMIT 1)`,
		htxID, month).Scan(&out.ReceiptsThisMonth, &out.IssuesThisMonth, &last, &out.DraftStocktakeId); err != nil {
		return out, fmt.Errorf("inventory: đọc tổng quan kho: %w", err)
	}
	if last != nil {
		d := date(*last)
		out.LastStocktakeOn = &d
	}
	return out, nil
}

// SetMinimum đặt mức tối thiểu riêng của HTX; null là dùng mức của danh mục (BR-02, G5-15).
func (s *service) SetMinimum(ctx context.Context, htxID uuid.UUID, actor Actor, materialID uuid.UUID, in api.MinStockInput) (api.StockItem, error) {
	mats, err := s.cat.MaterialsByID(ctx, []uuid.UUID{materialID})
	if err != nil {
		return api.StockItem{}, err
	}
	if _, ok := mats[materialID]; !ok {
		return api.StockItem{}, apperr.New(shared.CodeNotFound)
	}
	var minQty *big.Rat
	if in.MinQty != nil && strings.TrimSpace(*in.MinQty) != "" {
		q, ok := parseQty(*in.MinQty)
		if !ok {
			return api.StockItem{}, httpx.InvalidField("minQty", "Mức tối thiểu không hợp lệ")
		}
		minQty = q
	}
	now := s.now()
	var out api.StockItem
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		if minQty == nil {
			if _, err := tx.Exec(ctx, `DELETE FROM stock_min_override WHERE htx_id = $1 AND material_id = $2`, htxID, materialID); err != nil {
				return fmt.Errorf("inventory: bỏ mức tối thiểu: %w", err)
			}
		} else if _, err := tx.Exec(ctx, `
INSERT INTO stock_min_override (htx_id, material_id, min_qty, updated_by, updated_at) VALUES ($1, $2, $3::numeric, $4, $5)
ON CONFLICT (htx_id, material_id) DO UPDATE SET min_qty = EXCLUDED.min_qty, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
			htxID, materialID, minQty.FloatString(3), actor.ID, now); err != nil {
			return fmt.Errorf("inventory: đặt mức tối thiểu: %w", err)
		}
		var after any
		if minQty != nil {
			after = map[string]string{"minQty": fmtQty(minQty)}
		}
		if err := audit(ctx, tx, htxID, actor.ID, "stock.minimum", "material", materialID, nil, nil, after, now); err != nil {
			return err
		}
		items, err := s.stockItems(ctx, tx, htxID, []uuid.UUID{materialID})
		if err != nil {
			return err
		}
		if len(items) == 1 {
			out = items[0]
		}
		return nil
	})
	return out, err
}

func (s *service) Suppliers(ctx context.Context, htxID uuid.UUID, q *string) (api.PartnerList, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT id, code, kind, name, phone, email, address FROM partner
WHERE htx_id = $1 AND kind = 'supplier' AND ($2 = '' OR search_fold(name) LIKE search_fold($2) OR search_fold(code) LIKE search_fold($2)) ORDER BY name LIMIT 100`,
		htxID, httpx.LikePattern(q))
	if err != nil {
		return api.PartnerList{}, fmt.Errorf("inventory: đọc nhà cung cấp: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Partner, error) {
		var (
			p    api.Partner
			kind string
		)
		err := row.Scan(&p.Id, &p.Code, &kind, &p.Name, &p.Phone, &p.Email, &p.Address)
		p.Kind = api.PartnerKind(kind)
		return p, err
	})
	if err != nil {
		return api.PartnerList{}, fmt.Errorf("inventory: đọc nhà cung cấp: %w", err)
	}
	return api.PartnerList{Items: items}, nil
}

func (s *service) StaffOptions(ctx context.Context, htxID uuid.UUID) (api.StaffOptionList, error) {
	return s.staff.Options(ctx, htxID)
}

func (s *service) PlanOptions(ctx context.Context, htxID uuid.UUID, includeClosed bool) (api.PlanOptionList, error) {
	items, err := s.plans.MaterialPlans(ctx, htxID, includeClosed)
	return api.PlanOptionList{Items: items}, err
}

// Consumption là báo cáo vật tư tiêu thụ của một kế hoạch: Định mức theo quy trình, Đã xuất cho kế hoạch (phiếu xuất),
// Ghi trong nhật ký; ba số tách riêng, không liên kết, không cảnh báo chênh lệch (FN-17 BR-04, AC-03; G5-08).
func (s *service) Consumption(ctx context.Context, htxID, planID uuid.UUID) (api.Consumption, error) {
	plan, err := s.plans.MaterialPlan(ctx, htxID, planID)
	if err != nil {
		return api.Consumption{}, err
	}
	type row struct {
		name, unit          string
		norm, issued, diary *big.Rat
	}
	byID := map[uuid.UUID]*row{}
	get := func(id uuid.UUID, name, unit string) *row {
		r, ok := byID[id]
		if !ok {
			r = &row{name: name, unit: unit, norm: new(big.Rat), issued: new(big.Rat), diary: new(big.Rat)}
			byID[id] = r
		}
		return r
	}
	for _, st := range plan.Steps {
		for _, m := range st.Materials {
			r := get(m.MaterialId, m.MaterialName, m.Unit)
			r.norm.Add(r.norm, rat(m.Norm))
		}
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT l.material_id, min(l.material_name), min(l.unit), sum(l.qty)::text
FROM stock_issue_line l JOIN stock_issue i ON i.id = l.issue_id
WHERE i.htx_id = $1 AND l.htx_id = $1 AND i.plan_id = $2 AND i.purpose = 'plan' AND i.cancelled_at IS NULL
GROUP BY l.material_id`, htxID, planID)
	if err != nil {
		return api.Consumption{}, fmt.Errorf("inventory: đọc vật tư đã xuất: %w", err)
	}
	for rows.Next() {
		var (
			id              uuid.UUID
			name, unit, qty string
		)
		if err := rows.Scan(&id, &name, &unit, &qty); err != nil {
			rows.Close()
			return api.Consumption{}, fmt.Errorf("inventory: đọc vật tư đã xuất: %w", err)
		}
		r := get(id, name, unit)
		r.issued.Add(r.issued, rat(qty))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return api.Consumption{}, fmt.Errorf("inventory: đọc vật tư đã xuất: %w", err)
	}
	diary, err := s.plans.DiaryMaterials(ctx, htxID, planID)
	if err != nil {
		return api.Consumption{}, err
	}
	for id, m := range diary {
		r := get(id, m.Name, m.Unit)
		r.diary.Add(r.diary, rat(m.Qty))
	}
	out := api.Consumption{Plan: plan, Items: make([]api.ConsumptionItem, 0, len(byID))}
	out.Plan.Steps = []api.PlanStepOption{}
	for id, r := range byID {
		out.Items = append(out.Items, api.ConsumptionItem{MaterialId: id, MaterialName: r.name, Unit: r.unit,
			Norm: fmtQty(r.norm), Issued: fmtQty(r.issued), Diary: fmtQty(r.diary)})
	}
	slices.SortFunc(out.Items, func(a, b api.ConsumptionItem) int { return strings.Compare(a.MaterialName, b.MaterialName) })
	return out, nil
}

// materials đọc vật tư của các dòng phiếu; vật tư mới chọn phải đang dùng (FN-03 BR-01: ẩn thì không chọn mới được).
func (s *service) materials(ctx context.Context, ids []uuid.UUID, allowHidden map[uuid.UUID]bool) (map[uuid.UUID]api.Material, error) {
	mats, err := s.cat.MaterialsByID(ctx, ids)
	if err != nil {
		return nil, err
	}
	for id, m := range mats {
		if m.Hidden && !allowHidden[id] {
			delete(mats, id)
		}
	}
	return mats, nil
}
