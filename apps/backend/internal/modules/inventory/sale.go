package inventory

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Phiếu xuất "Bán cho cán bộ" do module dịch vụ lập (FN-20, G6-05): tồn kho và công nợ vật tư chỉ có một nguồn là
// phiếu xuất. Các hàm chạy trong transaction của module gọi, sau LockStock, nên kiểm tồn rồi ghi không bị chen giữa.

// Sale là một dòng bán vật tư cho Cán bộ HTX.
type Sale struct {
	ID         uuid.UUID
	IssuedOn   time.Time
	StaffID    uuid.UUID
	StaffName  string
	Material   api.Material
	Qty        *big.Rat
	UnitPrice  int64
	Payment    api.PaymentStatus
	Note       *string
	QtyField   string
	ActorID    uuid.UUID
	ServiceRef string
}

// Querier là *pgxpool.Pool hoặc pgx.Tx.
type Querier = querier

// LockStock khóa kho của HTX trong tx (cùng khóa với phiếu kho của module).
func LockStock(ctx context.Context, tx pgx.Tx, htxID uuid.UUID) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('inventory'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("inventory: khóa kho: %w", err)
	}
	return nil
}

// Stock trả tồn hiện tại của các vật tư (FN-17 BR-01).
func Stock(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*big.Rat, error) {
	return balances(ctx, tx, htxID, ids)
}

// SellInTx lập phiếu xuất bán cho cán bộ: chặn bán quá tồn (FN-19 BR-01) bằng lỗi ở trường s.QtyField; trả số phiếu.
func SellInTx(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, s Sale, now time.Time) (string, error) {
	total, ok := amount(s.Qty, s.UnitPrice)
	if !ok {
		return "", httpx.InvalidField(s.QtyField, amountTooLarge)
	}
	bal, err := balances(ctx, tx, htxID, []uuid.UUID{s.Material.Id})
	if err != nil {
		return "", err
	}
	if s.Qty.Cmp(bal[s.Material.Id]) > 0 {
		return "", httpx.InvalidField(s.QtyField,
			"Kho chỉ còn "+viQty(bal[s.Material.Id])+" "+s.Material.Unit+". Nhập số nhỏ hơn hoặc lập phiếu nhập thêm.")
	}
	code, err := doccode.Next(ctx, tx, htxID, doccode.Issue, s.IssuedOn.Year())
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, staff_id, staff_name, payment, total, note, created_by, created_at)
VALUES ($1, $2, $3, $4, 'sale', $5, $6, $7, $8, $9, $10, $11)`, s.ID, htxID, code, s.IssuedOn, s.StaffID, s.StaffName, string(s.Payment),
		total, s.Note, s.ActorID, now); err != nil {
		return "", fmt.Errorf("inventory: lưu phiếu xuất bán: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO stock_issue_line (id, issue_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
VALUES ($1, $2, $3, 1, $4, $5, $6, $7::numeric, $8, $9)`, uuid.Must(uuid.NewV7()), s.ID, htxID, s.Material.Id, s.Material.Name,
		s.Material.Unit, s.Qty.FloatString(3), s.UnitPrice, total); err != nil {
		return "", fmt.Errorf("inventory: ghi dòng phiếu xuất bán: %w", err)
	}
	if err := move(ctx, tx, htxID, s.ActorID, s.Material.Id, new(big.Rat).Neg(s.Qty), "issue", s.ID, s.IssuedOn, now); err != nil {
		return "", err
	}
	return code, audit(ctx, tx, htxID, s.ActorID, "issue.create", "stock_issue", s.ID, nil, nil, map[string]any{
		"issuedOn": s.IssuedOn.Format(time.DateOnly), "purpose": api.IssuePurposeSale, "staffId": s.StaffID, "payment": s.Payment,
		"total": total, "service": s.ServiceRef,
		"lines": []map[string]any{{"materialId": s.Material.Id, "qty": fmtQty(s.Qty), "unitPrice": s.UnitPrice}}}, now)
}

// IssuePaid trả số đã thu của phiếu xuất (G5-06).
func IssuePaid(ctx context.Context, tx pgx.Tx, htxID, issueID uuid.UUID) (int64, error) {
	var paid int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(amount), 0) FROM debt_payment WHERE htx_id = $1 AND issue_id = $2`, htxID, issueID).
		Scan(&paid); err != nil {
		return 0, fmt.Errorf("inventory: đọc đã thu: %w", err)
	}
	return paid, nil
}

// CancelSaleInTx hủy phiếu xuất bán bằng dòng đảo (tồn được hoàn lại), không xóa. Phiếu đã hủy thì bỏ qua.
func CancelSaleInTx(ctx context.Context, tx pgx.Tx, htxID, actor, issueID uuid.UUID, reason string, now time.Time) error {
	var cancelled bool
	err := tx.QueryRow(ctx, `SELECT cancelled_at IS NOT NULL FROM stock_issue WHERE htx_id = $1 AND id = $2`, htxID, issueID).Scan(&cancelled)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
	}
	if cancelled {
		return nil
	}
	if _, err := reverse(ctx, tx, htxID, actor, issueID, vnToday(now), now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE stock_issue SET cancelled_at = $3, cancelled_by = $4, cancel_reason = $5 WHERE htx_id = $1 AND id = $2`,
		htxID, issueID, now, actor, reason); err != nil {
		return fmt.Errorf("inventory: hủy phiếu xuất: %w", err)
	}
	return audit(ctx, tx, htxID, actor, "issue.cancel", "stock_issue", issueID, &reason, nil, nil, now)
}

// Partners là danh bạ đối tác của HTX theo loại (đơn vị mua, phân phối cho hợp đồng bán; FN-21 BR-05).
func Partners(ctx context.Context, db Querier, htxID uuid.UUID, kind api.PartnerKind, q string) ([]api.Partner, error) {
	rows, err := db.Query(ctx, `
SELECT id, code, kind, name, phone, email, address FROM partner
WHERE htx_id = $1 AND kind = $2 AND ($3 = '' OR search_fold(name) LIKE search_fold($3) OR search_fold(code) LIKE search_fold($3)) ORDER BY name LIMIT 100`, htxID, string(kind), q)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc danh bạ đối tác: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Partner, error) {
		var p api.Partner
		err := row.Scan(&p.Id, &p.Code, &p.Kind, &p.Name, &p.Phone, &p.Email, &p.Address)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc danh bạ đối tác: %w", err)
	}
	return items, nil
}

// EnsurePartnerInTx trả đối tác theo id (chọn từ danh bạ) hoặc theo tên gõ tự do; tên mới được lưu vào danh bạ có mã
// (FN-21 BR-05). Email gõ ở hợp đồng được ghi vào đối tác khi đối tác chưa có email.
func EnsurePartnerInTx(ctx context.Context, tx pgx.Tx, htxID, actor uuid.UUID, kind api.PartnerKind, id *uuid.UUID, name string,
	email *string, now time.Time) (uuid.UUID, string, error) {
	var (
		pid  uuid.UUID
		real string
	)
	var err error
	if id != nil {
		err = tx.QueryRow(ctx, `SELECT id, name FROM partner WHERE htx_id = $1 AND id = $2 AND kind = $3`, htxID, *id, string(kind)).
			Scan(&pid, &real)
	} else {
		err = tx.QueryRow(ctx, `SELECT id, name FROM partner WHERE htx_id = $1 AND kind = $2 AND lower(name) = lower($3)`,
			htxID, string(kind), name).Scan(&pid, &real)
	}
	switch {
	case err == nil:
		if email != nil {
			if _, err := tx.Exec(ctx, `UPDATE partner SET email = $3, updated_by = $4, updated_at = $5
WHERE htx_id = $1 AND id = $2 AND email IS NULL`, htxID, pid, *email, actor, now); err != nil {
				return pid, real, fmt.Errorf("inventory: lưu email đối tác: %w", err)
			}
		}
		return pid, real, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return pid, real, fmt.Errorf("inventory: đọc đối tác: %w", err)
	case id != nil:
		return pid, real, apperr.New(shared.CodeNotFound)
	}
	code, err := doccode.Next(ctx, tx, htxID, doccode.Partner, 0)
	if err != nil {
		return pid, real, err
	}
	pid = uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `
INSERT INTO partner (id, htx_id, code, kind, name, email, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8)`, pid, htxID, code, string(kind), name, email, actor, now); err != nil {
		return pid, real, fmt.Errorf("inventory: lưu đối tác: %w", err)
	}
	return pid, name, nil
}
