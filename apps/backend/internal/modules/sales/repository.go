package sales

import (
	"context"
	"encoding/json"
	"errors"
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

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL dùng chung của module. Mọi hàm nhận htxID ngay sau ctx (hoặc sau querier) và lọc theo nó, trừ tra link công khai
// theo mã băm (linkByHash) vì bên mua không có HTX.

type repository struct {
	pool *pgxpool.Pool
}

// querier là *pgxpool.Pool hoặc pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// inTx chạy fn trong transaction đã khóa phần Kinh doanh của HTX: kiểm sản lượng còn bán (BR-02), trạng thái hợp đồng,
// lô cân rồi ghi không bị chen giữa.
func (r *repository) inTx(ctx context.Context, htxID uuid.UUID, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("sales: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('sales'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("sales: khóa: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("sales: commit: %w", err)
	}
	return nil
}

// audit ghi audit_log. actor nil là bên mua (không có tài khoản, ký qua link).
func audit(ctx context.Context, q querier, htxID uuid.UUID, actor *uuid.UUID, action, entity string, id uuid.UUID, reason *string,
	before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("sales: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("sales: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, reason, before, after, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, htxID, actor, action, entity, id.String(), reason, b, a, now); err != nil {
		return fmt.Errorf("sales: ghi audit_log: %w", err)
	}
	return nil
}

func notFound(err error, what string) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.New(shared.CodeNotFound)
	}
	return fmt.Errorf("sales: đọc %s: %w", what, err)
}

// userNames trả họ tên tài khoản (người tạo, người ký, người duyệt).
func userNames(ctx context.Context, q querier, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := map[uuid.UUID]string{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `SELECT id, full_name FROM "user" WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("sales: đọc tên người dùng: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id   uuid.UUID
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("sales: đọc tên người dùng: %w", err)
		}
		out[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales: đọc tên người dùng: %w", err)
	}
	return out, nil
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

// roundRat làm tròn nửa lên về số nguyên.
func roundRat(v *big.Rat) *big.Int {
	q, r := new(big.Int).QuoRem(v.Num(), v.Denom(), new(big.Int))
	if new(big.Int).Mul(r, big.NewInt(2)).Cmp(v.Denom()) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	return q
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

var vnZone = time.FixedZone("ICT", 7*3600)

// vnToday là ngày hôm nay theo giờ Việt Nam.
func vnToday(now time.Time) time.Time { return day(now.In(vnZone)) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

// vnDate là dd/MM/yyyy theo giờ Việt Nam (email, PDF).
func vnDate(t time.Time) string { return t.In(vnZone).Format("02/01/2006") }

// vnQty là số lượng kiểu Việt Nam: "120,5".
func vnQty(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] == '.' {
			b[i] = ','
		}
	}
	return string(b)
}

// idTaken báo INSERT trùng khóa chính constraint (id đã có ở HTX khác, vì bước kiểm trước đó chỉ xem HTX mình).
func idTaken(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}
