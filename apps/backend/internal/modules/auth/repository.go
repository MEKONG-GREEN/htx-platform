package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// repository đọc ghi bảng user, membership, refresh_session, password_reset. Các bảng này không thuộc riêng HTX
// nào nên không có tham số htxID như module nghiệp vụ; không bảng nghiệp vụ nào được đọc ở đây.
type repository struct {
	pool *pgxpool.Pool
}

type userRecord struct {
	ID                 uuid.UUID
	FullName           string
	Phone              string
	Email              *string
	PasswordHash       string
	IsPlatformAdmin    bool
	Active             bool
	FailedLoginCount   int
	LockedUntil        *time.Time
	MustChangePassword bool
	// LastLoginAt: lần đăng nhập bằng mật khẩu gần nhất (Login); nil khi chưa đăng nhập lần nào.
	LastLoginAt *time.Time
}

const userColumns = `id, full_name, phone, email, password_hash, is_platform_admin, status = 'active',
       failed_login_count, locked_until, must_change_password, last_login_at`

func scanUser(row pgx.Row) (*userRecord, error) {
	var u userRecord
	err := row.Scan(&u.ID, &u.FullName, &u.Phone, &u.Email, &u.PasswordHash, &u.IsPlatformAdmin, &u.Active,
		&u.FailedLoginCount, &u.LockedUntil, &u.MustChangePassword, &u.LastLoginAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("auth: đọc người dùng: %w", err)
	}
	return &u, nil
}

func (r *repository) userByPhone(ctx context.Context, phone string) (*userRecord, error) {
	return scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE phone = $1`, phone))
}

func (r *repository) userByEmail(ctx context.Context, email string) (*userRecord, error) {
	return scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE lower(email) = $1`, email))
}

func (r *repository) userByID(ctx context.Context, id uuid.UUID) (*userRecord, error) {
	return scanUser(r.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id = $1`, id))
}

// userForLogin đọc user và khóa dòng (FOR UPDATE) trong tx: các lần kiểm mật khẩu song song vào cùng tài khoản
// chạy lần lượt, lần sau thấy số lần sai và khóa của lần trước (H6).
func userForLogin(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*userRecord, error) {
	return scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM "user" WHERE id = $1 FOR UPDATE`, id))
}

// recordFailedLogin tăng số lần sai; đủ maxFailed thì khóa tới lockUntil và đếm lại từ 0. Trả locked và số lần thử
// còn lại. Khóa cũ đã hết hạn (locked_until <= now) không tính là đang khóa. Gọi trong tx đã khóa dòng user.
func recordFailedLogin(ctx context.Context, tx pgx.Tx, id uuid.UUID, maxFailed int, lockUntil, now time.Time) (locked bool, remaining int, err error) {
	const q = `
UPDATE "user" SET
  failed_login_count = CASE WHEN failed_login_count + 1 >= $2 THEN 0 ELSE failed_login_count + 1 END,
  locked_until       = CASE WHEN failed_login_count + 1 >= $2 THEN $3 ELSE locked_until END,
  updated_at         = $4
WHERE id = $1
RETURNING locked_until IS NOT NULL AND locked_until > $4, failed_login_count`
	var count int
	if err := tx.QueryRow(ctx, q, id, maxFailed, lockUntil, now).Scan(&locked, &count); err != nil {
		return false, 0, fmt.Errorf("auth: ghi lần đăng nhập sai: %w", err)
	}
	return locked, maxFailed - count, nil
}

func resetFailedLogins(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) error {
	_, err := tx.Exec(ctx, `UPDATE "user" SET failed_login_count = 0, locked_until = NULL, updated_at = $2 WHERE id = $1`, id, now)
	if err != nil {
		return fmt.Errorf("auth: xóa đếm đăng nhập sai: %w", err)
	}
	return nil
}

// recordLogin lưu thời điểm đăng nhập gần nhất (FN-08 B1, danh sách tài khoản của Admin).
func (r *repository) recordLogin(ctx context.Context, id uuid.UUID, now time.Time) error {
	if _, err := r.pool.Exec(ctx, `UPDATE "user" SET last_login_at = $2 WHERE id = $1`, id, now); err != nil {
		return fmt.Errorf("auth: ghi đăng nhập gần nhất: %w", err)
	}
	return nil
}

type sessionRecord struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	DeviceID  string
	TokenHash string
	ExpiresAt time.Time
	// PasswordLoginAt là mốc phiên đăng nhập bằng mật khẩu, giữ nguyên khi làm mới token; nil khi phiên không do đăng
	// nhập bằng mật khẩu tạo ra (vừa đổi mật khẩu) hoặc có từ trước khi lưu mốc này.
	PasswordLoginAt *time.Time
}

func (r *repository) createSession(ctx context.Context, s sessionRecord) error {
	_, err := r.pool.Exec(ctx,
		`INSERT INTO refresh_session (id, user_id, device_id, token_hash, expires_at, password_login_at) VALUES ($1, $2, $3, $4, $5, $6)`,
		s.ID, s.UserID, s.DeviceID, s.TokenHash, s.ExpiresAt, s.PasswordLoginAt)
	if err != nil {
		return fmt.Errorf("auth: tạo phiên: %w", err)
	}
	return nil
}

// rotateSession thu hồi refresh token còn hiệu lực trong một câu lệnh, để hai request cùng token chỉ một cái thắng, và
// đánh dấu token đã bị thay (rotated_at). Không thu hồi được mà token đã bị thay trước đó quá reuseGrace thì
// reused = true (nghi lộ token). Token bị thu hồi vì lý do khác (đăng xuất, đổi mật khẩu, Admin khóa) hoặc vừa bị thay
// trong reuseGrace (hai request làm mới song song của cùng một máy) chỉ bị từ chối. Trả kèm mốc đăng nhập bằng mật khẩu
// của phiên để phiên mới giữ lại.
func (r *repository) rotateSession(ctx context.Context, tokenHash string, now time.Time, reuseGrace time.Duration) (userID uuid.UUID, deviceID string, passwordLoginAt *time.Time, ok, reused bool, err error) {
	err = r.pool.QueryRow(ctx, `
UPDATE refresh_session SET revoked_at = $2, rotated_at = $2
WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2
RETURNING user_id, device_id, password_login_at`, tokenHash, now).Scan(&userID, &deviceID, &passwordLoginAt)
	if err == nil {
		return userID, deviceID, passwordLoginAt, true, false, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", nil, false, false, fmt.Errorf("auth: xoay phiên: %w", err)
	}
	var rotatedAt *time.Time
	err = r.pool.QueryRow(ctx, `SELECT user_id, device_id, rotated_at FROM refresh_session WHERE token_hash = $1`, tokenHash).
		Scan(&userID, &deviceID, &rotatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, "", nil, false, false, nil
	}
	if err != nil {
		return uuid.Nil, "", nil, false, false, fmt.Errorf("auth: đọc phiên: %w", err)
	}
	return userID, deviceID, nil, false, rotatedAt != nil && now.Sub(*rotatedAt) > reuseGrace, nil
}

func (r *repository) revokeDeviceSessions(ctx context.Context, userID uuid.UUID, deviceID string, now time.Time) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_session SET revoked_at = $3 WHERE user_id = $1 AND device_id = $2 AND revoked_at IS NULL`,
		userID, deviceID, now)
	if err != nil {
		return fmt.Errorf("auth: thu hồi phiên của máy: %w", err)
	}
	return nil
}

// revokeOwnSession thu hồi refresh token nếu nó thuộc người dùng đang đăng nhập.
func (r *repository) revokeOwnSession(ctx context.Context, userID uuid.UUID, tokenHash string, now time.Time) error {
	_, err := r.pool.Exec(ctx,
		`UPDATE refresh_session SET revoked_at = $3 WHERE user_id = $1 AND token_hash = $2 AND revoked_at IS NULL`,
		userID, tokenHash, now)
	if err != nil {
		return fmt.Errorf("auth: đăng xuất: %w", err)
	}
	return nil
}

type membershipRecord struct {
	HtxID          uuid.UUID
	HtxName        string
	Role           string
	Position       *string
	EnabledModules []string
	PermModules    []string
	PermLevels     []string
	HouseholdCount *int
	LastSelectedAt *time.Time
	FullName       string
}

// memberships trả HTX đang hoạt động của người dùng (BRD: tối đa một), kèm module HTX đã bật và quyền đã cấp.
func (r *repository) memberships(ctx context.Context, userID uuid.UUID) ([]membershipRecord, error) {
	rows, err := r.pool.Query(ctx, `
SELECT m.htx_id, h.name, m.role::text, m.position::text,
       ARRAY(SELECT hm.module::text FROM htx_module hm WHERE hm.htx_id = m.htx_id AND hm.enabled ORDER BY hm.module),
       ARRAY(SELECT p.module::text FROM user_permission p WHERE p.membership_id = m.id ORDER BY p.module),
       ARRAY(SELECT p.level::text FROM user_permission p WHERE p.membership_id = m.id ORDER BY p.module),
       h.household_count, m.last_selected_at, u.full_name
FROM membership m
JOIN htx h ON h.id = m.htx_id AND h.status = 'active'
JOIN "user" u ON u.id = m.user_id AND u.status = 'active'
WHERE m.user_id = $1 AND m.status = 'active'
ORDER BY m.created_at, m.id`, userID)
	if err != nil {
		return nil, fmt.Errorf("auth: đọc HTX của người dùng: %w", err)
	}
	defer rows.Close()
	var out []membershipRecord
	for rows.Next() {
		var m membershipRecord
		if err := rows.Scan(&m.HtxID, &m.HtxName, &m.Role, &m.Position, &m.EnabledModules, &m.PermModules, &m.PermLevels,
			&m.HouseholdCount, &m.LastSelectedAt, &m.FullName); err != nil {
			return nil, fmt.Errorf("auth: đọc HTX của người dùng: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: đọc HTX của người dùng: %w", err)
	}
	return out, nil
}

// setLastSelected ghi lần chọn vai trò ở HTX (FN-11 B1 "Lần trước"); ok = false khi người dùng không thuộc HTX
// đang hoạt động đó.
func (r *repository) setLastSelected(ctx context.Context, userID, htxID uuid.UUID, now time.Time) (ok bool, err error) {
	tag, err := r.pool.Exec(ctx, `
UPDATE membership m SET last_selected_at = $3
FROM htx h, "user" u
WHERE m.user_id = $1 AND m.htx_id = $2 AND m.status = 'active'
  AND h.id = m.htx_id AND h.status = 'active' AND u.id = m.user_id AND u.status = 'active'`, userID, htxID, now)
	if err != nil {
		return false, fmt.Errorf("auth: ghi vai trò lần trước: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

// inTx chạy fn trong một transaction; fn lỗi thì rollback.
func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("auth: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("auth: commit: %w", err)
	}
	return nil
}

// setPasswordTx đổi mật khẩu, bỏ cờ mật khẩu tạm, mở khóa, thu hồi mọi phiên (FN-10 BR-03) và ghi audit_log.
func setPasswordTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID, passwordHash, action string, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE "user" SET password_hash = $2, must_change_password = false, failed_login_count = 0, locked_until = NULL,
                  updated_at = $3
WHERE id = $1`, userID, passwordHash, now); err != nil {
		return fmt.Errorf("auth: đổi mật khẩu: %w", err)
	}
	if _, err := tx.Exec(ctx,
		`UPDATE refresh_session SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, userID, now); err != nil {
		return fmt.Errorf("auth: thu hồi phiên: %w", err)
	}
	// Không ghi hash hay mật khẩu vào audit_log.
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, created_at)
VALUES (NULL, $1, $2, 'user', $3, $4)`, userID, action, userID.String(), now); err != nil {
		return fmt.Errorf("auth: ghi audit_log: %w", err)
	}
	return nil
}

func (r *repository) changePassword(ctx context.Context, userID uuid.UUID, passwordHash string, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		return setPasswordTx(ctx, tx, userID, passwordHash, "password.change", now)
	})
}

// changeTempPassword như changePassword cho người không nhập lại mật khẩu tạm: khóa dòng user rồi kiểm phiên còn hiệu lực,
// để không đè lên mật khẩu Admin vừa đặt lại. Trả false khi phiên đã bị thu hồi.
func (r *repository) changeTempPassword(ctx context.Context, userID, sessionID uuid.UUID, passwordHash string, now time.Time) (bool, error) {
	changed := false
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		u, err := userForLogin(ctx, tx, userID)
		if err != nil || u == nil || !u.Active || !u.MustChangePassword {
			return err
		}
		live, err := tempSessionLive(ctx, tx, userID, sessionID, now)
		if err != nil || !live {
			return err
		}
		changed = true
		return setPasswordTx(ctx, tx, userID, passwordHash, "password.change", now)
	})
	return changed && err == nil, err
}

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// tempSessionLive: phiên thuộc người dùng, chưa bị thu hồi (đăng xuất, đặt lại mật khẩu, làm mới), chưa hết hạn, và
// chính phiên đó đăng nhập bằng mật khẩu trong TempPasswordWindow (mốc giữ nguyên qua các lần làm mới token).
func tempSessionLive(ctx context.Context, q querier, userID, sessionID uuid.UUID, now time.Time) (bool, error) {
	var live bool
	if err := q.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM refresh_session WHERE id = $1 AND user_id = $2 AND revoked_at IS NULL AND expires_at > $3
  AND password_login_at IS NOT NULL AND password_login_at <= $3 AND password_login_at >= $4)`,
		sessionID, userID, now, now.Add(-TempPasswordWindow)).Scan(&live); err != nil {
		return false, fmt.Errorf("auth: kiểm phiên: %w", err)
	}
	return live, nil
}

type passwordReset struct {
	ID           uuid.UUID
	UserID       uuid.UUID
	OTPHash      string
	OTPExpiresAt time.Time
}

// createPasswordReset tạo lần quên mật khẩu mới nếu chưa vượt giới hạn gửi (gửi lại sau resendAfter, tối đa
// maxPerHour lần mỗi giờ) và hủy các lần cũ chưa dùng. created = false nghĩa là bỏ qua, không gửi email.
func (r *repository) createPasswordReset(ctx context.Context, pr passwordReset, resendAfter time.Duration, maxPerHour int, now time.Time) (created bool, err error) {
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		// Khóa dòng người dùng để hai yêu cầu song song không cùng vượt giới hạn.
		if _, err := tx.Exec(ctx, `SELECT 1 FROM "user" WHERE id = $1 FOR UPDATE`, pr.UserID); err != nil {
			return fmt.Errorf("auth: khóa người dùng: %w", err)
		}
		var recent, lastHour int
		if err := tx.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE created_at > $2), count(*) FILTER (WHERE created_at > $3)
FROM password_reset WHERE user_id = $1`, pr.UserID, now.Add(-resendAfter), now.Add(-time.Hour)).Scan(&recent, &lastHour); err != nil {
			return fmt.Errorf("auth: đếm lần gửi OTP: %w", err)
		}
		if recent > 0 || lastHour >= maxPerHour {
			return nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE password_reset SET consumed_at = $2 WHERE user_id = $1 AND consumed_at IS NULL`, pr.UserID, now); err != nil {
			return fmt.Errorf("auth: hủy OTP cũ: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO password_reset (id, user_id, otp_hash, otp_expires_at, created_at) VALUES ($1, $2, $3, $4, $5)`,
			pr.ID, pr.UserID, pr.OTPHash, pr.OTPExpiresAt, now); err != nil {
			return fmt.Errorf("auth: tạo OTP: %w", err)
		}
		created = true
		return nil
	})
	return created, err
}

// verifyOTP kiểm OTP của lần quên mật khẩu mới nhất trong transaction (khóa dòng). match so OTP với hash.
// Sai thì tăng số lần sai; đúng thì gắn mã đặt lại mật khẩu (resetTokenHash) hết hạn lúc resetExpiresAt.
func (r *repository) verifyOTP(ctx context.Context, userID uuid.UUID, match func(resetID uuid.UUID, otpHash string) bool,
	maxAttempts int, resetTokenHash string, resetExpiresAt, now time.Time,
) (ok bool, err error) {
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		var (
			id        uuid.UUID
			otpHash   string
			expiresAt time.Time
			attempts  int
		)
		err := tx.QueryRow(ctx, `
SELECT id, otp_hash, otp_expires_at, failed_attempts FROM password_reset
WHERE user_id = $1 AND consumed_at IS NULL AND verified_at IS NULL
ORDER BY created_at DESC LIMIT 1 FOR UPDATE`, userID).Scan(&id, &otpHash, &expiresAt, &attempts)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: đọc OTP: %w", err)
		}
		if !expiresAt.After(now) || attempts >= maxAttempts {
			return nil
		}
		if !match(id, otpHash) {
			if _, err := tx.Exec(ctx, `UPDATE password_reset SET failed_attempts = failed_attempts + 1 WHERE id = $1`, id); err != nil {
				return fmt.Errorf("auth: ghi OTP sai: %w", err)
			}
			return nil
		}
		if _, err := tx.Exec(ctx, `
UPDATE password_reset SET verified_at = $2, reset_token_hash = $3, reset_expires_at = $4 WHERE id = $1`,
			id, now, resetTokenHash, resetExpiresAt); err != nil {
			return fmt.Errorf("auth: xác nhận OTP: %w", err)
		}
		ok = true
		return nil
	})
	return ok, err
}

// resetPassword dùng mã đặt lại (một lần) để đổi mật khẩu. ok = false khi mã sai, đã dùng hoặc hết hạn.
func (r *repository) resetPassword(ctx context.Context, resetTokenHash, passwordHash string, now time.Time) (ok bool, err error) {
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		var id, userID uuid.UUID
		err := tx.QueryRow(ctx, `
SELECT pr.id, pr.user_id FROM password_reset pr JOIN "user" u ON u.id = pr.user_id AND u.status = 'active'
WHERE pr.reset_token_hash = $1 AND pr.consumed_at IS NULL AND pr.reset_expires_at > $2
FOR UPDATE OF pr`, resetTokenHash, now).Scan(&id, &userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("auth: đọc mã đặt lại: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE password_reset SET consumed_at = $2 WHERE id = $1`, id, now); err != nil {
			return fmt.Errorf("auth: dùng mã đặt lại: %w", err)
		}
		if err := setPasswordTx(ctx, tx, userID, passwordHash, "password.reset", now); err != nil {
			return err
		}
		ok = true
		return nil
	})
	return ok, err
}

func (r *repository) otpEnabled(ctx context.Context) (bool, error) {
	var on bool
	if err := r.pool.QueryRow(ctx, `SELECT otp_enabled FROM system_setting WHERE id`).Scan(&on); err != nil {
		return false, fmt.Errorf("auth: đọc công tắc OTP: %w", err)
	}
	return on, nil
}

// setOtpEnabled đổi công tắc nếu adminID là Admin đang hoạt động; ghi audit_log trong cùng transaction. Bật lại kèm
// requireChange thì tài khoản Admin đặt mật khẩu (lúc Tắt) phải đổi mật khẩu ở lần đăng nhập tới (FN-08 luồng phụ).
func (r *repository) setOtpEnabled(ctx context.Context, adminID uuid.UUID, enabled, requireChange bool, reason string, now time.Time) (ok bool, err error) {
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		var isAdmin bool
		if err := tx.QueryRow(ctx,
			`SELECT EXISTS (SELECT 1 FROM "user" WHERE id = $1 AND status = 'active' AND is_platform_admin)`, adminID).Scan(&isAdmin); err != nil {
			return fmt.Errorf("auth: kiểm Admin: %w", err)
		}
		if !isAdmin {
			return nil
		}
		var before bool
		if err := tx.QueryRow(ctx, `SELECT otp_enabled FROM system_setting WHERE id FOR UPDATE`).Scan(&before); err != nil {
			return fmt.Errorf("auth: đọc công tắc OTP: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`UPDATE system_setting SET otp_enabled = $1, updated_at = $2, updated_by = $3 WHERE id`, enabled, now, adminID); err != nil {
			return fmt.Errorf("auth: đổi công tắc OTP: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, reason, before, after, created_at)
VALUES (NULL, $1, 'setting.otp_enabled', 'system_setting', 'otp_enabled', $2,
        jsonb_build_object('otpEnabled', $3::boolean), jsonb_build_object('otpEnabled', $4::boolean), $5)`,
			adminID, reason, before, enabled, now); err != nil {
			return fmt.Errorf("auth: ghi audit_log: %w", err)
		}
		if enabled && requireChange {
			if _, err := tx.Exec(ctx, `
UPDATE "user" SET must_change_password = true, updated_at = $1, updated_by = $2
WHERE activation = 'admin_set' AND NOT must_change_password`, now, adminID); err != nil {
				return fmt.Errorf("auth: bắt đổi mật khẩu: %w", err)
			}
		}
		ok = true
		return nil
	})
	return ok, err
}
