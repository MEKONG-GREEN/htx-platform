package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL dùng chung của module. Mọi hàm nhận htxID ngay sau ctx (hoặc sau querier) và lọc theo nó.

type repository struct {
	pool *pgxpool.Pool
}

// querier là *pgxpool.Pool hoặc pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// inTx chạy fn trong transaction đã khóa kho của HTX: mọi phiếu làm đổi tồn đi lần lượt nên kiểm tồn rồi ghi không bị
// chen giữa (FN-19 BR-01, AC-01).
func (r *repository) inTx(ctx context.Context, htxID uuid.UUID, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("inventory: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('inventory'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("inventory: khóa kho: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("inventory: commit: %w", err)
	}
	return nil
}

// idTaken đổi lỗi trùng khóa chính pkey (id do máy gửi đã thuộc HTX khác) thành CONFLICT; lỗi khác giữ nguyên.
// Kiểm trùng id trước khi ghi chỉ xem trong HTX của mình, nên id của HTX khác dừng ở đây.
func idTaken(err error, pkey string) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == pkey {
		return apperr.New(shared.CodeConflict).Wrap(err)
	}
	return err
}

func audit(ctx context.Context, q querier, htxID, actor uuid.UUID, action, entity string, id uuid.UUID, reason *string, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("inventory: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("inventory: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, reason, before, after, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, htxID, actor, action, entity, id.String(), reason, b, a, now); err != nil {
		return fmt.Errorf("inventory: ghi audit_log: %w", err)
	}
	return nil
}

// --- sổ biến động (FN-17 BR-01) ---

// balances trả tồn theo vật tư; ids nil là mọi vật tư đã có biến động.
func balances(ctx context.Context, q querier, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]*big.Rat, error) {
	rows, err := q.Query(ctx, `
SELECT material_id, sum(qty)::text FROM stock_movement
WHERE htx_id = $1 AND ($2::uuid[] IS NULL OR material_id = ANY($2)) GROUP BY material_id`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc tồn: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]*big.Rat{}
	for rows.Next() {
		var (
			id uuid.UUID
			s  string
		)
		if err := rows.Scan(&id, &s); err != nil {
			return nil, fmt.Errorf("inventory: đọc tồn: %w", err)
		}
		out[id] = rat(s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inventory: đọc tồn: %w", err)
	}
	for _, id := range ids {
		if _, ok := out[id]; !ok {
			out[id] = new(big.Rat)
		}
	}
	return out, nil
}

const insertMovement = `
INSERT INTO stock_movement (id, htx_id, material_id, qty, kind, doc_id, moved_on, created_by, created_at)
VALUES ($1, $2, $3, $4::numeric, $5, $6, $7, $8, $9)`

func move(ctx context.Context, tx pgx.Tx, htxID, actor, material uuid.UUID, qty *big.Rat, kind string, doc uuid.UUID, on, now time.Time) error {
	if _, err := tx.Exec(ctx, insertMovement, uuid.Must(uuid.NewV7()), htxID, material, qty.FloatString(3), kind, doc, on, actor, now); err != nil {
		return fmt.Errorf("inventory: ghi biến động kho: %w", err)
	}
	return nil
}

// queueMove xếp một dòng biến động kho vào batch (cùng câu với move).
func queueMove(b *pgx.Batch, htxID, actor, material uuid.UUID, qty *big.Rat, kind string, doc uuid.UUID, on, now time.Time) {
	b.Queue(insertMovement, uuid.Must(uuid.NewV7()), htxID, material, qty.FloatString(3), kind, doc, on, actor, now)
}

// sendBatch gửi b trong tx một lượt và kiểm kết quả từng câu; lỗi bọc với what.
func sendBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch, what string) error {
	br := tx.SendBatch(ctx, b)
	for range b.Len() {
		if _, err := br.Exec(); err != nil {
			if cerr := br.Close(); cerr != nil {
				err = errors.Join(err, cerr)
			}
			return fmt.Errorf("inventory: %s: %w", what, err)
		}
	}
	if err := br.Close(); err != nil {
		return fmt.Errorf("inventory: %s: %w", what, err)
	}
	return nil
}

// reverse ghi dòng đảo cho mọi biến động còn hiệu lực của chứng từ (hủy, sửa phiếu); trả vật tư bị ảnh hưởng.
func reverse(ctx context.Context, tx pgx.Tx, htxID, actor, doc uuid.UUID, on, now time.Time) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `
SELECT m.id, m.material_id, m.qty::text, m.kind FROM stock_movement m
WHERE m.htx_id = $1 AND m.doc_id = $2 AND m.reverses_id IS NULL
  AND NOT EXISTS (SELECT 1 FROM stock_movement r WHERE r.reverses_id = m.id)
ORDER BY m.id`, htxID, doc)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc biến động của phiếu: %w", err)
	}
	type mv struct {
		id, material uuid.UUID
		qty, kind    string
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mv, error) {
		var m mv
		err := row.Scan(&m.id, &m.material, &m.qty, &m.kind)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc biến động của phiếu: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(list))
	for _, m := range list {
		if _, err := tx.Exec(ctx, `
INSERT INTO stock_movement (id, htx_id, material_id, qty, kind, doc_id, moved_on, reverses_id, created_by, created_at)
VALUES ($1, $2, $3, -($4::numeric), $5, $6, $7, $8, $9, $10)`, uuid.Must(uuid.NewV7()), htxID, m.material, m.qty, m.kind, doc, on,
			m.id, actor, now); err != nil {
			return nil, fmt.Errorf("inventory: ghi dòng đảo: %w", err)
		}
		ids = append(ids, m.material)
	}
	return ids, nil
}

// checkNotNegative chặn khi tồn của vật tư bị ảnh hưởng âm (hủy, sửa phiếu nhập đã xuất; FN-18 ngoại lệ).
func checkNotNegative(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	bal, err := balances(ctx, tx, htxID, ids)
	if err != nil {
		return err
	}
	for _, b := range bal {
		if b.Sign() < 0 {
			return apperr.New(shared.CodeStockNegative)
		}
	}
	return nil
}

// HasSavedStocktake trả có phiếu kiểm kê Đã lưu với ngày kiểm trong [from, to] (FN-17 BR-05).
func (r *repository) HasSavedStocktake(ctx context.Context, htxID uuid.UUID, from, to time.Time) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM stocktake WHERE htx_id = $1 AND status = 'saved' AND counted_on BETWEEN $2 AND $3)`,
		htxID, from, to).Scan(&ok); err != nil {
		return false, fmt.Errorf("inventory: đọc kiểm kê: %w", err)
	}
	return ok, nil
}

// --- số ---

var (
	qtyRe   = regexp.MustCompile(`^\d{1,11}(\.\d{1,3})?$`)
	moneyRe = regexp.MustCompile(`^\d{1,15}$`)
	monthRe = regexp.MustCompile(`^(\d{4})-(\d{2})$`)
)

// parseQty đọc số lượng ≥ 0, tối đa 3 chữ số lẻ; không dùng float (CLAUDE.md).
func parseQty(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if !qtyRe.MatchString(s) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// parseMoney đọc số tiền nguyên đồng ≥ 0.
func parseMoney(s string) (int64, bool) {
	s = strings.TrimSpace(s)
	if !moneyRe.MatchString(s) {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil
}

// maxAmount là trần thành tiền và tổng phiếu (đồng), cùng trần với hợp đồng bán; vượt thì báo "Thành tiền quá lớn".
const maxAmount = 999_999_999_999_999

const amountTooLarge = "Thành tiền quá lớn"

// amount = số lượng × đơn giá, làm tròn nửa lên tới đồng (FN-18 BR-01, FN-19 BR-02); ok = false khi vượt maxAmount.
func amount(qty *big.Rat, price int64) (int64, bool) {
	r := new(big.Rat).Mul(qty, new(big.Rat).SetInt64(price))
	num := new(big.Int).Mul(r.Num(), big.NewInt(2))
	num.Add(num, r.Denom())
	a := new(big.Int).Quo(num, new(big.Int).Mul(r.Denom(), big.NewInt(2)))
	if !a.IsInt64() || a.Int64() > maxAmount {
		return 0, false
	}
	return a.Int64(), true
}

// addAmount cộng thành tiền một dòng vào tổng phiếu; ok = false khi tổng vượt maxAmount (hai số đều ≤ trần nên không tràn).
func addAmount(total, a int64) (int64, bool) {
	if total+a > maxAmount {
		return total, false
	}
	return total + a, true
}

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// fmtQty viết số gọn ("86.5", "173"); số âm giữ dấu.
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// viQty viết số kiểu Việt Nam cho câu lỗi ("7,5").
func viQty(r *big.Rat) string { return strings.Replace(fmtQty(r), ".", ",", 1) }

func money(n int64) string { return strconv.FormatInt(n, 10) }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// vnToday là ngày hôm nay theo giờ Việt Nam (UTC+7).
func vnToday(now time.Time) time.Time { return day(now.In(time.FixedZone("ICT", 7*3600))) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

// parseMonth đọc HSD tháng/năm "yyyy-MM" thành ngày 1 của tháng (G5-12).
func parseMonth(s string) (time.Time, bool) {
	m := monthRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return time.Time{}, false
	}
	y, _ := strconv.Atoi(m[1])
	mo, _ := strconv.Atoi(m[2])
	if y < 2000 || y > 2200 || mo < 1 || mo > 12 {
		return time.Time{}, false
	}
	return time.Date(y, time.Month(mo), 1, 0, 0, 0, 0, time.UTC), true
}
