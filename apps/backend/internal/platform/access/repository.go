package access

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

type repository struct {
	pool *pgxpool.Pool
}

// loadFacts đọc mọi dữ liệu phân quyền trong một truy vấn. Trạng thái tài khoản đọc từ DB (không tin token)
// để khóa tài khoản, khóa HTX, tắt module, bỏ quyền có hiệu lực ngay.
func (r *repository) loadFacts(ctx context.Context, htxID, userID uuid.UUID, module shared.ModuleKey) (Facts, error) {
	const q = `
SELECT h.status = 'active',
       COALESCE(hm.enabled, false),
       m.role::text,
       p.level::text,
       EXISTS (SELECT 1 FROM "user" a WHERE a.id = $2 AND a.status = 'active' AND a.is_platform_admin),
       EXISTS (SELECT 1 FROM terms_acceptance t WHERE t.htx_id = h.id)
FROM htx h
LEFT JOIN htx_module hm ON hm.htx_id = h.id AND hm.module = $3::module_key
LEFT JOIN (membership m JOIN "user" u ON u.id = m.user_id AND u.status = 'active')
       ON m.htx_id = h.id AND m.user_id = $2 AND m.status = 'active'
LEFT JOIN user_permission p ON p.membership_id = m.id AND p.module = $3::module_key
WHERE h.id = $1`
	var (
		f       Facts
		role    *string
		granted *string
	)
	err := r.pool.QueryRow(ctx, q, htxID, userID, string(module)).Scan(&f.HtxActive, &f.ModuleEnabled, &role, &granted, &f.PlatformAdmin, &f.TermsAccepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Facts{}, nil
	}
	if err != nil {
		return Facts{}, fmt.Errorf("access: đọc quyền: %w", err)
	}
	if role != nil {
		f.Member = &Member{Role: shared.Role(*role)}
		if granted != nil {
			f.Member.Granted = shared.PermissionLevel(*granted)
		}
	}
	return f, nil
}

// loadMemberFacts đọc dữ liệu phân quyền của phần Nền tảng (không thuộc module nào).
func (r *repository) loadMemberFacts(ctx context.Context, htxID, userID uuid.UUID) (Facts, error) {
	const q = `
SELECT h.status = 'active',
       m.role::text,
       EXISTS (SELECT 1 FROM terms_acceptance t WHERE t.htx_id = h.id)
FROM htx h
LEFT JOIN (membership m JOIN "user" u ON u.id = m.user_id AND u.status = 'active')
       ON m.htx_id = h.id AND m.user_id = $2 AND m.status = 'active'
WHERE h.id = $1`
	var (
		f    Facts
		role *string
	)
	err := r.pool.QueryRow(ctx, q, htxID, userID).Scan(&f.HtxActive, &role, &f.TermsAccepted)
	if errors.Is(err, pgx.ErrNoRows) {
		return Facts{}, nil
	}
	if err != nil {
		return Facts{}, fmt.Errorf("access: đọc quyền: %w", err)
	}
	f.ModuleEnabled = true
	if role != nil {
		f.Member = &Member{Role: shared.Role(*role)}
	}
	return f, nil
}

// isActivePlatformAdmin cho biết tài khoản là Admin nền tảng đang hoạt động.
func (r *repository) isActivePlatformAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM "user" WHERE id = $1 AND status = 'active' AND is_platform_admin)`, userID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("access: đọc quyền Admin: %w", err)
	}
	return ok, nil
}
