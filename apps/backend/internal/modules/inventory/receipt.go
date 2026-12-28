package inventory

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/storage"
)

// Phiếu nhập kho (FN-18).

const (
	maxPhotos = 5 // ảnh hóa đơn tối đa mỗi phiếu (G5-13)
	urlTTL    = 15 * time.Minute
)

type receiptLine struct {
	material      api.Material
	qty           *big.Rat
	price, amount int64
	lot           *string
	expiry        *time.Time
	expiryText    *string
	materialID    uuid.UUID
	position      int
}

type receiptValues struct {
	receivedOn   time.Time
	source       api.StockSource
	supplierID   *uuid.UUID
	supplierName *string
	note, reason *string
	lines        []receiptLine
	total        int64
}

// validateReceipt kiểm form PhieuNhap, SuaPhieuNhap (FN-18 B2, B3, ngoại lệ; G5-10..12).
// update = true là sửa phiếu: bắt buộc "Vì sao sửa?" và cho giữ vật tư cũ đã ẩn (old).
func (s *service) validateReceipt(ctx context.Context, in api.ReceiptInput, old map[uuid.UUID]bool, update bool) (receiptValues, error) {
	var fe httpx.FieldErrors
	v := receiptValues{receivedOn: day(in.ReceivedOn.Time), source: in.Source, supplierID: in.SupplierId,
		supplierName: httpx.OptionalText(in.SupplierName), note: httpx.OptionalText(in.Note), reason: httpx.OptionalText(in.Reason)}
	if !in.Source.Valid() {
		fe.Add("source", "Chọn nguồn vật tư")
	}
	if update && v.reason == nil {
		fe.Add("reason", "Nhập lý do sửa")
	}
	if v.supplierName != nil && len([]rune(*v.supplierName)) > 200 {
		fe.Add("supplierName", "Tên nhà cung cấp tối đa 200 ký tự")
	}
	if len(in.Lines) == 0 {
		fe.Add("lines", "Thêm ít nhất một vật tư")
	}
	ids := make([]uuid.UUID, 0, len(in.Lines))
	for _, l := range in.Lines {
		ids = append(ids, l.MaterialId)
	}
	mats, err := s.materials(ctx, ids, old)
	if err != nil {
		return v, err
	}
	for i, l := range in.Lines {
		p := fmt.Sprintf("lines.%d.", i)
		line := receiptLine{materialID: l.MaterialId, position: i + 1, lot: httpx.OptionalText(l.LotNo)}
		m, ok := mats[l.MaterialId]
		if !ok {
			fe.Add(p+"materialId", "Chọn vật tư")
		}
		line.material = m
		if q, ok := parseQty(l.Qty); !ok || q.Sign() <= 0 {
			fe.Add(p+"qty", "Số lượng phải lớn hơn 0")
		} else {
			line.qty = q
		}
		switch {
		case l.UnitPrice == nil || strings.TrimSpace(*l.UnitPrice) == "":
			// Nguồn Mua bắt buộc đơn giá; được cấp, hỗ trợ để trống là 0 (G5-11).
			if in.Source == api.StockSourcePurchase {
				fe.Add(p+"unitPrice", "Chưa nhập đơn giá")
			}
		default:
			n, ok := parseMoney(*l.UnitPrice)
			switch {
			case !ok:
				fe.Add(p+"unitPrice", "Đơn giá không hợp lệ")
			case n == 0 && in.Source == api.StockSourcePurchase:
				fe.Add(p+"unitPrice", "Đơn giá phải lớn hơn 0")
			default:
				line.price = n
			}
		}
		if line.lot != nil && len([]rune(*line.lot)) > 50 {
			fe.Add(p+"lotNo", "Số lô tối đa 50 ký tự")
		}
		if l.Expiry != nil && strings.TrimSpace(*l.Expiry) != "" {
			exp, ok := parseMonth(*l.Expiry)
			switch {
			case !ok:
				fe.Add(p+"expiry", "Hạn sử dụng không hợp lệ")
			case exp.Before(time.Date(v.receivedOn.Year(), v.receivedOn.Month(), 1, 0, 0, 0, 0, time.UTC)):
				// Quá hạn khi tháng HSD trước tháng của ngày nhập (AC-02, G5-12).
				fe.Add(p+"expiry", "Hàng đã quá hạn sử dụng, không nhập được")
			default:
				line.expiry = &exp
				t := exp.Format("2006-01")
				line.expiryText = &t
			}
		}
		if line.qty != nil {
			a, ok := amount(line.qty, line.price)
			if ok {
				v.total, ok = addAmount(v.total, a)
			}
			if !ok {
				fe.Add(p+"qty", amountTooLarge)
			}
			line.amount = a
		}
		v.lines = append(v.lines, line)
	}
	return v, fe.Err()
}

// supplier trả nhà cung cấp của phiếu: chọn từ danh bạ, hoặc gõ mới thì lưu vào danh bạ đối tác (FN-18 B2).
func (s *service) supplier(ctx context.Context, tx pgx.Tx, htxID, actor uuid.UUID, v *receiptValues, now time.Time) error {
	if v.supplierID != nil {
		var name string
		err := tx.QueryRow(ctx, `SELECT name FROM partner WHERE htx_id = $1 AND id = $2 AND kind = 'supplier'`, htxID, *v.supplierID).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.InvalidField("supplierId", "Nhà cung cấp không hợp lệ")
		}
		if err != nil {
			return fmt.Errorf("inventory: đọc nhà cung cấp: %w", err)
		}
		v.supplierName = &name
		return nil
	}
	if v.supplierName == nil {
		return nil
	}
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM partner WHERE htx_id = $1 AND kind = 'supplier' AND lower(name) = lower($2)`, htxID, *v.supplierName).Scan(&id)
	if err == nil {
		v.supplierID = &id
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("inventory: đọc nhà cung cấp: %w", err)
	}
	code, err := doccode.Next(ctx, tx, htxID, doccode.Partner, 0)
	if err != nil {
		return err
	}
	id = uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `
INSERT INTO partner (id, htx_id, code, kind, name, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, 'supplier', $4, $5, $6, $5, $6)`, id, htxID, code, *v.supplierName, actor, now); err != nil {
		return fmt.Errorf("inventory: lưu nhà cung cấp: %w", err)
	}
	v.supplierID = &id
	return nil
}

func insertReceiptLines(ctx context.Context, tx pgx.Tx, htxID, actor, receiptID uuid.UUID, v receiptValues, now time.Time) error {
	b := &pgx.Batch{}
	for _, l := range v.lines {
		b.Queue(`
INSERT INTO stock_receipt_line (id, receipt_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount, lot_no, expiry_month)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::numeric, $9, $10, $11, $12)`, uuid.Must(uuid.NewV7()), receiptID, htxID, l.position,
			l.materialID, l.material.Name, l.material.Unit, l.qty.FloatString(3), l.price, l.amount, l.lot, l.expiry)
		queueMove(b, htxID, actor, l.materialID, l.qty, "receipt", receiptID, v.receivedOn, now)
	}
	return sendBatch(ctx, tx, b, "ghi dòng phiếu nhập")
}

func receiptAudit(v receiptValues) map[string]any {
	lines := make([]map[string]any, 0, len(v.lines))
	for _, l := range v.lines {
		lines = append(lines, map[string]any{"materialId": l.materialID, "qty": fmtQty(l.qty), "unitPrice": l.price,
			"lotNo": l.lot, "expiry": l.expiryText})
	}
	return map[string]any{"receivedOn": v.receivedOn.Format(time.DateOnly), "source": v.source, "supplier": v.supplierName,
		"total": v.total, "lines": lines}
}

// CreateReceipt lưu phiếu nhập: số PN-yyyy-xxxx tự sinh, tồn tăng đúng từng vật tư (AC-01).
func (s *service) CreateReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ReceiptInput) (api.Receipt, error) {
	if in.Id == nil || *in.Id == uuid.Nil {
		return api.Receipt{}, httpx.InvalidField("id", "Thiếu id phiếu")
	}
	id := *in.Id
	v, err := s.validateReceipt(ctx, in, nil, false)
	if err != nil {
		return api.Receipt{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_receipt WHERE htx_id = $1 AND id = $2)`, htxID, id).Scan(&exists); err != nil {
			return fmt.Errorf("inventory: kiểm phiếu nhập: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		if err := s.supplier(ctx, tx, htxID, actor.ID, &v, now); err != nil {
			return err
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Receipt, v.receivedOn.Year())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO stock_receipt (id, htx_id, code, received_on, source, supplier_id, supplier_name, total, note, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $10, $11)`, id, htxID, code, v.receivedOn, string(v.source), v.supplierID,
			v.supplierName, v.total, v.note, actor.ID, now); err != nil {
			return idTaken(fmt.Errorf("inventory: lưu phiếu nhập: %w", err), "stock_receipt_pkey")
		}
		if err := insertReceiptLines(ctx, tx, htxID, actor.ID, id, v, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "receipt.create", "stock_receipt", id, nil, nil, receiptAudit(v), now)
	})
	if err != nil {
		return api.Receipt{}, err
	}
	return s.Receipt(ctx, htxID, id)
}

// UpdateReceipt sửa phiếu nhập (SuaPhieuNhap): bắt buộc "Vì sao sửa?", đảo biến động cũ rồi ghi lại, tồn âm thì chặn.
func (s *service) UpdateReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReceiptInput) (api.Receipt, error) {
	before, err := s.Receipt(ctx, htxID, id)
	if err != nil {
		return api.Receipt{}, err
	}
	old := map[uuid.UUID]bool{}
	for _, l := range before.Lines {
		old[l.MaterialId] = true
	}
	v, err := s.validateReceipt(ctx, in, old, true)
	if err != nil {
		return api.Receipt{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var cancelled bool
		if err := tx.QueryRow(ctx, `SELECT cancelled_at IS NOT NULL FROM stock_receipt WHERE htx_id = $1 AND id = $2`, htxID, id).Scan(&cancelled); err != nil {
			return fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
		}
		if cancelled {
			return apperr.New(shared.CodeDocumentCancelled)
		}
		if err := s.supplier(ctx, tx, htxID, actor.ID, &v, now); err != nil {
			return err
		}
		affected, err := reverse(ctx, tx, htxID, actor.ID, id, v.receivedOn, now)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM stock_receipt_line WHERE htx_id = $1 AND receipt_id = $2`, htxID, id); err != nil {
			return fmt.Errorf("inventory: sửa dòng phiếu nhập: %w", err)
		}
		if err := insertReceiptLines(ctx, tx, htxID, actor.ID, id, v, now); err != nil {
			return err
		}
		if err := checkNotNegative(ctx, tx, htxID, affected); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE stock_receipt SET received_on = $3, source = $4, supplier_id = $5, supplier_name = $6, total = $7, note = $8,
  updated_by = $9, updated_at = $10 WHERE htx_id = $1 AND id = $2`, htxID, id, v.receivedOn, string(v.source), v.supplierID,
			v.supplierName, v.total, v.note, actor.ID, now); err != nil {
			return fmt.Errorf("inventory: sửa phiếu nhập: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "receipt.update", "stock_receipt", id, v.reason, receiptAuditOf(before), receiptAudit(v), now)
	})
	if err != nil {
		return api.Receipt{}, err
	}
	return s.Receipt(ctx, htxID, id)
}

func receiptAuditOf(r api.Receipt) map[string]any {
	lines := make([]map[string]any, 0, len(r.Lines))
	for _, l := range r.Lines {
		lines = append(lines, map[string]any{"materialId": l.MaterialId, "qty": l.Qty, "unitPrice": l.UnitPrice, "lotNo": l.LotNo, "expiry": l.Expiry})
	}
	return map[string]any{"receivedOn": r.ReceivedOn.Format(time.DateOnly), "source": r.Source, "supplier": r.SupplierName,
		"total": r.Total, "lines": lines}
}

// CancelReceipt hủy phiếu: tồn trừ lại số đã nhập bằng dòng đảo; vật tư đã xuất làm tồn âm thì chặn (FN-18 luồng phụ,
// BR-04).
func (s *service) CancelReceipt(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Receipt, error) {
	reason := httpx.OptionalText(&in.Reason)
	if reason == nil {
		return api.Receipt{}, httpx.InvalidField("reason", "Nhập lý do hủy")
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var cancelled bool
		err := tx.QueryRow(ctx, `SELECT cancelled_at IS NOT NULL FROM stock_receipt WHERE htx_id = $1 AND id = $2`, htxID, id).Scan(&cancelled)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(shared.CodeNotFound)
		}
		if err != nil {
			return fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
		}
		if cancelled {
			return apperr.New(shared.CodeDocumentCancelled)
		}
		affected, err := reverse(ctx, tx, htxID, actor.ID, id, vnToday(now), now)
		if err != nil {
			return err
		}
		if err := checkNotNegative(ctx, tx, htxID, affected); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE stock_receipt SET cancelled_at = $3, cancelled_by = $4, cancel_reason = $5, updated_by = $4, updated_at = $3
WHERE htx_id = $1 AND id = $2`, htxID, id, now, actor.ID, *reason); err != nil {
			return fmt.Errorf("inventory: hủy phiếu nhập: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "receipt.cancel", "stock_receipt", id, reason, nil, nil, now)
	})
	if err != nil {
		return api.Receipt{}, err
	}
	return s.Receipt(ctx, htxID, id)
}

func (s *service) Receipt(ctx context.Context, htxID, id uuid.UUID) (api.Receipt, error) {
	var (
		r          api.Receipt
		source     string
		received   time.Time
		cancelled  *time.Time
		creator    *string
		totalMoney int64
	)
	err := s.repo.pool.QueryRow(ctx, `
SELECT r.id, r.code, r.received_on, r.source, r.supplier_id, r.supplier_name, r.total, r.note, r.cancelled_at, r.cancel_reason,
       u.full_name, r.created_at
FROM stock_receipt r LEFT JOIN "user" u ON u.id = r.created_by
WHERE r.htx_id = $1 AND r.id = $2`, htxID, id).Scan(&r.Id, &r.Code, &received, &source, &r.SupplierId, &r.SupplierName, &totalMoney,
		&r.Note, &cancelled, &r.CancelReason, &creator, &r.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return r, fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
	}
	r.ReceivedOn, r.Source, r.Total, r.Cancelled = date(received), api.StockSource(source), money(totalMoney), cancelled != nil
	if creator != nil {
		r.CreatedByName = *creator
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT id, material_id, material_name, unit, qty::text, unit_price, amount, lot_no, expiry_month
FROM stock_receipt_line WHERE htx_id = $1 AND receipt_id = $2 ORDER BY position`, htxID, id)
	if err != nil {
		return r, fmt.Errorf("inventory: đọc dòng phiếu nhập: %w", err)
	}
	r.Lines, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ReceiptLine, error) {
		var (
			l          api.ReceiptLine
			price, amt int64
			exp        *time.Time
		)
		if err := row.Scan(&l.Id, &l.MaterialId, &l.MaterialName, &l.Unit, &l.Qty, &price, &amt, &l.LotNo, &exp); err != nil {
			return l, err
		}
		l.Qty, l.UnitPrice, l.Amount = fmtQty(rat(l.Qty)), money(price), money(amt)
		if exp != nil {
			t := exp.Format("2006-01")
			l.Expiry = &t
		}
		return l, nil
	})
	if err != nil {
		return r, fmt.Errorf("inventory: đọc dòng phiếu nhập: %w", err)
	}
	if r.Photos, err = s.receiptPhotos(ctx, htxID, id); err != nil {
		return r, err
	}
	ids := make([]uuid.UUID, 0, len(r.Lines))
	for _, l := range r.Lines {
		ids = append(ids, l.MaterialId)
	}
	if r.Stock, err = s.stockItems(ctx, s.repo.pool, htxID, ids); err != nil {
		return r, err
	}
	return r, nil
}

// Receipts là DSPhieuNhap: tìm theo số phiếu, nhà cung cấp; tab Mua / Được cấp (FN-18 B1).
func (s *service) Receipts(ctx context.Context, htxID uuid.UUID, f ListFilter, tab *api.ReceiptTab) (api.ReceiptList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.ReceiptList{Items: []api.ReceiptSummary{}, Page: page, PageSize: size}
	var t *string
	if tab != nil {
		v := string(*tab)
		t = &v
	}
	const where = `
WHERE r.htx_id = $1 AND ($2 = '' OR r.code ILIKE $2 OR r.supplier_name ILIKE $2)
  AND ($3::text IS NULL OR ($3 = 'purchase' AND r.source = 'purchase') OR ($3 = 'supplied' AND r.source IN ('supplied', 'support')))`
	args := []any{htxID, httpx.LikePattern(f.Q), t}
	if err := s.repo.pool.QueryRow(ctx, `SELECT count(*) FROM stock_receipt r`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("inventory: đếm phiếu nhập: %w", err)
	}
	// Số trên chip tab: theo ô tìm kiếm, không theo tab đang chọn.
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE r.source = 'purchase'), count(*) FILTER (WHERE r.source IN ('supplied', 'support'))
FROM stock_receipt r WHERE r.htx_id = $1 AND ($2 = '' OR r.code ILIKE $2 OR r.supplier_name ILIKE $2)`,
		htxID, httpx.LikePattern(f.Q)).Scan(&out.Counts.All, &out.Counts.Purchase, &out.Counts.Supplied); err != nil {
		return out, fmt.Errorf("inventory: đếm phiếu nhập theo tab: %w", err)
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT r.id, r.code, r.received_on, r.source, r.supplier_name, r.total, r.cancelled_at IS NOT NULL,
       ARRAY(SELECT l.material_name FROM stock_receipt_line l WHERE l.receipt_id = r.id ORDER BY l.position),
       ARRAY(SELECT l.qty::text FROM stock_receipt_line l WHERE l.receipt_id = r.id ORDER BY l.position),
       ARRAY(SELECT l.unit FROM stock_receipt_line l WHERE l.receipt_id = r.id ORDER BY l.position)
FROM stock_receipt r`+where+`
ORDER BY r.received_on DESC, r.code DESC LIMIT $4 OFFSET $5`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
	}
	out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ReceiptSummary, error) {
		var (
			it       api.ReceiptSummary
			received time.Time
			source   string
			total    int64
			qtys     []string
			units    []string
		)
		if err := row.Scan(&it.Id, &it.Code, &received, &source, &it.SupplierName, &total, &it.Cancelled, &it.Materials, &qtys, &units); err != nil {
			return it, err
		}
		it.ReceivedOn, it.Source, it.Total = date(received), api.StockSource(source), money(total)
		it.Lines = make([]api.ReceiptSummaryLine, 0, len(it.Materials))
		for i, name := range it.Materials {
			if i < len(qtys) && i < len(units) {
				it.Lines = append(it.Lines, api.ReceiptSummaryLine{MaterialName: name, Qty: fmtQty(rat(qtys[i])), Unit: units[i]})
			}
		}
		return it, nil
	})
	if err != nil {
		return out, fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
	}
	return out, nil
}

// --- ảnh hóa đơn (G5-13) ---

func receiptPhotoKey(htxID, receiptID, id uuid.UUID) string {
	return fmt.Sprintf("htx/%s/receipt/%s/%s.jpg", htxID, receiptID, id)
}

type photoRow struct {
	api.ReceiptPhoto
	receiptID uuid.UUID
	key       string
}

func (s *service) photoRow(ctx context.Context, htxID, id uuid.UUID) (photoRow, error) {
	var (
		p        photoRow
		uploaded *time.Time
	)
	err := s.repo.pool.QueryRow(ctx, `SELECT id, receipt_id, object_key, uploaded_at FROM stock_receipt_photo WHERE htx_id = $1 AND id = $2`,
		htxID, id).Scan(&p.Id, &p.receiptID, &p.key, &uploaded)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return p, fmt.Errorf("inventory: đọc ảnh hóa đơn: %w", err)
	}
	p.Uploaded = uploaded != nil
	return p, nil
}

func (s *service) withURL(ctx context.Context, p photoRow) (api.ReceiptPhoto, error) {
	out := p.ReceiptPhoto
	if !p.Uploaded || s.store == nil {
		return out, nil
	}
	u, err := s.store.PresignGet(ctx, p.key, urlTTL)
	if err != nil {
		return out, fmt.Errorf("inventory: link xem ảnh: %w", err)
	}
	out.Url = &u
	return out, nil
}

func (s *service) receiptPhotos(ctx context.Context, htxID, receiptID uuid.UUID) ([]api.ReceiptPhoto, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT id, receipt_id, object_key, uploaded_at IS NOT NULL FROM stock_receipt_photo WHERE htx_id = $1 AND receipt_id = $2 ORDER BY created_at, id`,
		htxID, receiptID)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc ảnh hóa đơn: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (photoRow, error) {
		var p photoRow
		err := row.Scan(&p.Id, &p.receiptID, &p.key, &p.Uploaded)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc ảnh hóa đơn: %w", err)
	}
	out := make([]api.ReceiptPhoto, 0, len(list))
	for _, p := range list {
		ph, err := s.withURL(ctx, p)
		if err != nil {
			return nil, err
		}
		out = append(out, ph)
	}
	return out, nil
}

// AddReceiptPhoto khai báo ảnh hóa đơn (tối đa 5); gửi lại cùng id không tạo bản trùng.
func (s *service) AddReceiptPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, receiptID uuid.UUID, in api.PhotoInput) (api.ReceiptPhoto, error) {
	if in.Id == uuid.Nil {
		return api.ReceiptPhoto{}, httpx.InvalidField("id", "Thiếu id ảnh")
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var n int
		err := tx.QueryRow(ctx, `
SELECT (SELECT count(*) FROM stock_receipt_photo WHERE htx_id = r.htx_id AND receipt_id = r.id) FROM stock_receipt r WHERE r.htx_id = $1 AND r.id = $2`,
			htxID, receiptID).Scan(&n)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(shared.CodeNotFound)
		}
		if err != nil {
			return fmt.Errorf("inventory: đọc phiếu nhập: %w", err)
		}
		var owner uuid.UUID
		err = tx.QueryRow(ctx, `SELECT receipt_id FROM stock_receipt_photo WHERE htx_id = $1 AND id = $2`, htxID, in.Id).Scan(&owner)
		if err == nil {
			if owner != receiptID {
				return apperr.New(shared.CodeConflict)
			}
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("inventory: đọc ảnh hóa đơn: %w", err)
		}
		if n >= maxPhotos {
			return httpx.InvalidField("id", fmt.Sprintf("Mỗi phiếu tối đa %d ảnh", maxPhotos))
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO stock_receipt_photo (id, htx_id, receipt_id, object_key, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			in.Id, htxID, receiptID, receiptPhotoKey(htxID, receiptID, in.Id), actor.ID, now); err != nil {
			return idTaken(fmt.Errorf("inventory: lưu ảnh hóa đơn: %w", err), "stock_receipt_photo_pkey")
		}
		return audit(ctx, tx, htxID, actor.ID, "receipt.photo", "stock_receipt", receiptID, nil, nil, map[string]uuid.UUID{"photoId": in.Id}, now)
	})
	if err != nil {
		return api.ReceiptPhoto{}, err
	}
	p, err := s.photoRow(ctx, htxID, in.Id)
	if err != nil {
		return api.ReceiptPhoto{}, err
	}
	return s.withURL(ctx, p)
}

func (s *service) ReceiptPhotoUploadURL(ctx context.Context, htxID, id uuid.UUID) (api.ReceiptPhotoUpload, error) {
	p, err := s.photoRow(ctx, htxID, id)
	if err != nil {
		return api.ReceiptPhotoUpload{}, err
	}
	if s.store == nil {
		return api.ReceiptPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	u, err := s.store.PresignPut(ctx, storage.UploadKey(p.key, p.Uploaded), urlTTL)
	if err != nil {
		return api.ReceiptPhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	ph, err := s.withURL(ctx, p)
	if err != nil {
		return api.ReceiptPhotoUpload{}, err
	}
	return api.ReceiptPhotoUpload{Photo: ph, UploadUrl: u, ExpiresAt: s.now().Add(urlTTL)}, nil
}

func (s *service) ReceiptPhotoUploaded(ctx context.Context, htxID, id uuid.UUID) (api.ReceiptPhoto, error) {
	p, err := s.photoRow(ctx, htxID, id)
	if err != nil {
		return api.ReceiptPhoto{}, err
	}
	if s.store == nil {
		return api.ReceiptPhoto{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	if !p.Uploaded {
		ok, err := s.store.Exists(ctx, p.key)
		if err != nil {
			return api.ReceiptPhoto{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
		}
		if !ok {
			return api.ReceiptPhoto{}, httpx.InvalidField("id", "Ảnh chưa lên kho, vui lòng tải lại")
		}
		if _, err := s.repo.pool.Exec(ctx, `UPDATE stock_receipt_photo SET uploaded_at = $3 WHERE htx_id = $1 AND id = $2`, htxID, id, s.now()); err != nil {
			return api.ReceiptPhoto{}, fmt.Errorf("inventory: đánh dấu ảnh đã lên kho: %w", err)
		}
		p.Uploaded = true
	}
	return s.withURL(ctx, p)
}
