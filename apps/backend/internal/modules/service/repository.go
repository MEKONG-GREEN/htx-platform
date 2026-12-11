package service

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"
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

// inTx chạy fn trong transaction đã khóa lịch dịch vụ của HTX: kiểm lịch máy rồi ghi không bị chen giữa (BR-02).
func (r *repository) inTx(ctx context.Context, htxID uuid.UUID, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("service: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('service'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("service: khóa lịch: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("service: commit: %w", err)
	}
	return nil
}

func audit(ctx context.Context, q querier, htxID, actor uuid.UUID, action string, id uuid.UUID, reason *string, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("service: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("service: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, reason, before, after, created_at)
VALUES ($1, $2, $3, 'service_ticket', $4, $5, $6, $7, $8)`, htxID, actor, action, id.String(), reason, b, a, now); err != nil {
		return fmt.Errorf("service: ghi audit_log: %w", err)
	}
	return nil
}

// machineBusy trả có phiếu chưa hủy dùng máy Của HTX cùng loại trong ngày (BR-02); exclude là phiếu đang sửa.
func machineBusy(ctx context.Context, q querier, htxID, machineType uuid.UUID, on time.Time, exclude *uuid.UUID) (bool, error) {
	var busy bool
	if err := q.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM service_ticket WHERE htx_id = $1 AND machine_type_id = $2 AND work_on = $3 AND machine_source = 'own'
  AND cancelled_at IS NULL AND ($4::uuid IS NULL OR id <> $4))`, htxID, machineType, on, exclude).Scan(&busy); err != nil {
		return false, fmt.Errorf("service: kiểm lịch máy: %w", err)
	}
	return busy, nil
}

// servicePaid trả số đã thu của dịch vụ thuê máy Ghi nợ.
func servicePaid(ctx context.Context, q querier, htxID, id uuid.UUID) (int64, error) {
	var paid int64
	if err := q.QueryRow(ctx, `SELECT COALESCE(sum(amount), 0) FROM service_payment WHERE htx_id = $1 AND service_id = $2`, htxID, id).
		Scan(&paid); err != nil {
		return 0, fmt.Errorf("service: đọc đã thu: %w", err)
	}
	return paid, nil
}

// --- số ---

var qtyPattern = regexp.MustCompile(`^\d{1,11}(\.\d{1,3})?$`)

func parseQty(s string) (*big.Rat, bool) {
	if !qtyPattern.MatchString(s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	return r, ok
}

func parseMoney(s string) (int64, bool) {
	if len(s) == 0 || len(s) > 15 {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= 0
}

// maxAmount là trần thành tiền (đồng), cùng trần với hợp đồng bán; vượt thì báo "Thành tiền quá lớn".
const maxAmount = 999_999_999_999_999

const amountTooLarge = "Thành tiền quá lớn"

// amount = số lượng × đơn giá, làm tròn đồng (BR-01); ok = false khi vượt maxAmount.
func amount(qty *big.Rat, price int64) (int64, bool) {
	v := new(big.Rat).Mul(qty, new(big.Rat).SetInt64(price))
	q, r := new(big.Int).QuoRem(v.Num(), v.Denom(), new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(v.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if !q.IsInt64() || q.Int64() > maxAmount {
		return 0, false
	}
	return q.Int64(), true
}

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// fmtQty bỏ số 0 thừa: "2.500" → "2.5".
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	for len(s) > 0 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if len(s) > 0 && s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	return s
}

func money(n int64) string { return strconv.FormatInt(n, 10) }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// vnToday là ngày hôm nay theo giờ Việt Nam.
func vnToday(now time.Time) time.Time { return day(now.In(time.FixedZone("ICT", 7*3600))) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }
