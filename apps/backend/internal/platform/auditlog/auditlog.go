// Package auditlog ghi nhật ký truy cập của Admin vào audit_log: Admin xem chi tiết hoặc xuất dữ liệu có thông tin
// cá nhân thì lưu ai, lúc nào, xem gì (Nghị định 13/2023/NĐ-CP; kế hoạch G2, O-05). Không lưu nội dung đã xem.
package auditlog

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// Hành động nhật ký truy cập.
const (
	ActionView   = "access.view"
	ActionExport = "access.export"
)

// Execer là *pgxpool.Pool hoặc pgx.Tx.
type Execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// Access ghi một dòng nhật ký truy cập. htxID nil khi dữ liệu không thuộc HTX nào (tài khoản Admin).
func Access(ctx context.Context, db Execer, actor uuid.UUID, htxID *uuid.UUID, action, entity, entityID string, now time.Time) error {
	if _, err := db.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, created_at)
VALUES ($1, $2, $3, $4, $5, $6)`, htxID, actor, action, entity, entityID, now); err != nil {
		return fmt.Errorf("auditlog: ghi nhật ký truy cập: %w", err)
	}
	return nil
}
