package catalog

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// repository là SQL của danh mục dùng chung. Bảng danh mục không có htx_id nên hàm không nhận htxID (ADR 0010).
type repository struct {
	pool *pgxpool.Pool
}

func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("catalog: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("catalog: commit: %w", err)
	}
	return nil
}

// audit ghi audit_log trong cùng transaction với thay đổi: người, thời điểm, giá trị cũ, mới (BRD VII). Danh mục
// dùng chung không thuộc HTX nên htx_id để trống.
func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, entity string, entityID uuid.UUID, before, after any, now time.Time) error {
	return auditKey(ctx, tx, actor, action, entity, entityID.String(), before, after, now)
}

// auditKey ghi audit_log cho mục có khóa dạng chuỗi (mã nhóm cây rice, vegetable, fruit hoặc UUID).
func auditKey(ctx context.Context, tx pgx.Tx, actor uuid.UUID, action, entity, key string, before, after any, now time.Time) error {
	b, err := jsonOrNil(before)
	if err != nil {
		return err
	}
	a, err := jsonOrNil(after)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES (NULL, $1, $2, $3, $4, $5, $6, $7)`, actor, action, entity, key, b, a, now); err != nil {
		return fmt.Errorf("catalog: ghi audit_log: %w", err)
	}
	return nil
}

func jsonOrNil(v any) ([]byte, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("catalog: audit json: %w", err)
	}
	return b, nil
}

// hideUpdate là câu UPDATE chung của cột hidden; bảng ghi sẵn trong hằng để không ghép chuỗi SQL lúc chạy.
const hideUpdate = ` SET hidden = $2, updated_by = $3, updated_at = $4 WHERE id = $1 AND hidden <> $2`

// hideSpec mô tả một bảng danh mục có cột hidden (ẩn thay cho xóa).
type hideSpec[T any] struct {
	// update là câu UPDATE đặt hidden = $2, updated_by = $3, updated_at = $4 cho id = $1 khi hidden đổi.
	update, entity string
	get            func(ctx context.Context, q pgx.Tx, id uuid.UUID) (T, error)
}

// setHidden ẩn hoặc hiện một mục danh mục: ẩn thì không chọn mới được, dữ liệu cũ giữ nguyên (FN-02 BR-01,
// FN-03 BR-01, FN-04 BR-02). Ghi audit_log khi trạng thái đổi.
func setHidden[T any](ctx context.Context, r *repository, actor, id uuid.UUID, hidden bool, now time.Time, spec hideSpec[T]) (T, error) {
	var out T
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := spec.get(ctx, tx, id)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, spec.update, id, hidden, actor, now)
		if err != nil {
			return fmt.Errorf("catalog: ẩn/hiện %s: %w", spec.entity, err)
		}
		out, err = spec.get(ctx, tx, id)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		action := spec.entity + ".show"
		if hidden {
			action = spec.entity + ".hide"
		}
		return audit(ctx, tx, actor, action, spec.entity, id, before, out, now)
	})
	return out, err
}

// trimZeros bỏ số 0 thừa sau dấu chấm của số NUMERIC đọc từ DB ("35.000" → "35", "0.350" → "0.35").
func trimZeros(s string) string {
	if !strings.Contains(s, ".") {
		return s
	}
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
