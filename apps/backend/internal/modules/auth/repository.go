package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

type repository struct {
	pool *pgxpool.Pool
}

const userColumns = `id, full_name, phone, email, password_hash, is_platform_admin, must_change_password, status = 'active', failed_login_count, locked_until`

func scanUser(row pgx.Row) (*userRecord, error) {
	var u userRecord
	err := row.Scan(&u.ID, &u.FullName, &u.Phone, &u.Email, &u.PasswordHash, &u.IsPlatformAdmin, &u.MustChangePassword, &u.Active, &u.FailedLoginCount, &u.LockedUntil)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *repository) findUserByPhone(ctx context.Context, phone string) (*userRecord, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE phone = $1`, phone))
	if err != nil {
		return nil, fmt.Errorf("auth: tìm user theo SĐT: %w", err)
	}
	return u, nil
}

func (r *repository) findUserByID(ctx context.Context, id uuid.UUID) (*userRecord, error) {
	u, err := scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("auth: tìm user theo id: %w", err)
	}
	return u, nil
}

// recordFailedLogin tăng số lần sai trong một câu UPDATE (không mất lượt khi nhiều request song song).
// Đủ maxFailedLogins thì đặt locked_until và đếm lại từ 0. Trả true khi vừa khóa.
func (r *repository) recordFailedLogin(ctx context.Context, userID uuid.UUID, lockUntil time.Time) (bool, error) {
	const q = `
UPDATE "user" SET
  failed_login_count = CASE WHEN failed_login_count + 1 >= $2 THEN 0 ELSE failed_login_count + 1 END,
  locked_until       = CASE WHEN failed_login_count + 1 >= $2 THEN $3 ELSE locked_until END,
  updated_at         = now()
WHERE id = $1
RETURNING failed_login_count = 0`
	var locked bool
	if err := r.pool.QueryRow(ctx, q, userID, maxFailedLogins, lockUntil).Scan(&locked); err != nil {
		return false, fmt.Errorf("auth: ghi lần đăng nhập sai: %w", err)
	}
	return locked, nil
}

func (r *repository) resetFailedLogins(ctx context.Context, userID uuid.UUID) error {
	_, err := r.pool.Exec(ctx, `UPDATE "user" SET failed_login_count = 0, locked_until = NULL, updated_at = now() WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("auth: xóa đếm đăng nhập sai: %w", err)
	}
	return nil
}

// listMemberships trả HTX người dùng đang thuộc (membership và HTX còn hoạt động; tối đa một theo ADR 0008),
// kèm module HTX bật và quyền cấp.
func (r *repository) listMemberships(ctx context.Context, userID uuid.UUID) ([]membershipRecord, error) {
	const q = `
SELECT m.htx_id, h.name, m.role::text, m.position::text,
       COALESCE(array_agg(hm.module::text) FILTER (WHERE hm.enabled), '{}') AS enabled_modules,
       COALESCE((SELECT jsonb_object_agg(up.module::text, up.level::text) FROM user_permission up WHERE up.membership_id = m.id), '{}'::jsonb) AS permissions
FROM membership m
JOIN htx h ON h.id = m.htx_id AND h.status = 'active'
LEFT JOIN htx_module hm ON hm.htx_id = m.htx_id
WHERE m.user_id = $1 AND m.status = 'active'
GROUP BY m.id, m.htx_id, h.name, m.role, m.position, m.created_at
ORDER BY m.created_at, m.id`
	rows, err := r.pool.Query(ctx, q, userID)
	if err != nil {
		return nil, fmt.Errorf("auth: đọc membership: %w", err)
	}
	defer rows.Close()
	var out []membershipRecord
	for rows.Next() {
		var m membershipRecord
		var role string
		var position *string
		var enabled []string
		var perms map[string]string
		if err := rows.Scan(&m.HtxID, &m.HtxName, &role, &position, &enabled, &perms); err != nil {
			return nil, fmt.Errorf("auth: đọc membership: %w", err)
		}
		m.Role = shared.Role(role)
		if position != nil {
			p := shared.Position(*position)
			m.Position = &p
		}
		m.EnabledModules = make(map[shared.ModuleKey]bool, len(enabled))
		for _, e := range enabled {
			m.EnabledModules[shared.ModuleKey(e)] = true
		}
		m.Permissions = make(map[shared.ModuleKey]shared.PermissionLevel, len(perms))
		for k, v := range perms {
			m.Permissions[shared.ModuleKey(k)] = shared.PermissionLevel(v)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: đọc membership: %w", err)
	}
	return out, nil
}

func (r *repository) createSession(ctx context.Context, s sessionRecord, tokenHash string) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO refresh_session (id, user_id, device_id, token_hash, expires_at) VALUES ($1, $2, $3, $4, $5)`,
		s.ID, s.UserID, s.DeviceID, tokenHash, s.ExpiresAt)
	if err != nil {
		return fmt.Errorf("auth: tạo phiên: %w", err)
	}
	return nil
}

func (r *repository) findSessionByHash(ctx context.Context, tokenHash string) (*sessionRecord, error) {
	var s sessionRecord
	err := r.pool.QueryRow(ctx,
		`SELECT id, user_id, device_id, expires_at, revoked_at FROM refresh_session WHERE token_hash = $1`, tokenHash).
		Scan(&s.ID, &s.UserID, &s.DeviceID, &s.ExpiresAt, &s.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: tìm phiên: %w", err)
	}
	return &s, nil
}

// revokeSession thu hồi phiên nếu chưa thu hồi; false nghĩa là request khác vừa dùng token này trước.
func (r *repository) revokeSession(ctx context.Context, id uuid.UUID) (bool, error) {
	tag, err := r.pool.Exec(ctx, `UPDATE refresh_session SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, id)
	if err != nil {
		return false, fmt.Errorf("auth: thu hồi phiên: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *repository) revokeDeviceSessions(ctx context.Context, userID uuid.UUID, deviceID string) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_session SET revoked_at = now() WHERE user_id = $1 AND device_id = $2 AND revoked_at IS NULL`, userID, deviceID)
	if err != nil {
		return fmt.Errorf("auth: thu hồi phiên của máy: %w", err)
	}
	return nil
}
