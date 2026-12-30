package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// repository là SQL của tài khoản (bảng user, membership, user_permission, refresh_session). Lọc theo HTX là tham
// số tùy chọn vì tài khoản Admin không thuộc HTX nào (ADR 0011).
type repository struct {
	pool *pgxpool.Pool
}

var errNotFound = apperr.New(shared.CodeNotFound)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("account: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("account: commit: %w", err)
	}
	return nil
}

// audit ghi audit_log cùng transaction. Không bao giờ đưa mật khẩu hay hash vào before/after.
func audit(ctx context.Context, tx pgx.Tx, actor uuid.UUID, htxID *uuid.UUID, action string, id uuid.UUID, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("account: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("account: audit json: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, $3, 'user', $4, $5, $6, $7)`, htxID, actor, action, id.String(), b, a, now); err != nil {
		return fmt.Errorf("account: ghi audit_log: %w", err)
	}
	return nil
}

func (r *repository) otpEnabled(ctx context.Context) (bool, error) {
	var on bool
	if err := r.pool.QueryRow(ctx, `SELECT otp_enabled FROM system_setting WHERE id`).Scan(&on); err != nil {
		return false, fmt.Errorf("account: đọc công tắc OTP: %w", err)
	}
	return on, nil
}

const accountSelect = `
SELECT u.id, u.full_name, u.phone, u.email, u.is_platform_admin, m.role::text, m.htx_id, h.name, m.position::text,
       u.status::text, u.activation, u.activation_email_failed_at IS NOT NULL, u.must_change_password, u.last_login_at,
       u.created_at, u.updated_at,
       ARRAY(SELECT p.module::text FROM user_permission p WHERE p.membership_id = m.id ORDER BY p.module),
       ARRAY(SELECT p.level::text FROM user_permission p WHERE p.membership_id = m.id ORDER BY p.module),
       ARRAY(SELECT hm.module::text FROM htx_module hm WHERE hm.htx_id = m.htx_id AND hm.enabled)
FROM "user" u
LEFT JOIN membership m ON m.user_id = u.id
LEFT JOIN htx h ON h.id = m.htx_id`

func scanAccount(row pgx.Row) (api.Account, error) {
	var (
		a                  api.Account
		admin              bool
		role, position     *string
		status             string
		activation         *string
		permMods, permLvls []string
		enabled            []string
	)
	err := row.Scan(&a.Id, &a.FullName, &a.Phone, &a.Email, &admin, &role, &a.HtxId, &a.HtxName, &position,
		&status, &activation, &a.ActivationEmailFailed, &a.MustChangePassword, &a.LastLoginAt, &a.CreatedAt, &a.UpdatedAt,
		&permMods, &permLvls, &enabled)
	if err != nil {
		return a, err
	}
	a.Status = api.RecordStatus(status)
	a.ViewHtx = []api.HtxRef{}
	a.Activation = (*api.Activation)(activation)
	a.Position = (*api.Position)(position)
	switch {
	case admin:
		a.Role = api.AccountRoleAdmin
	case role != nil:
		a.Role = api.AccountRole(*role)
	default:
		a.Role = api.AccountRoleStaff
	}
	a.Permissions = api.PermissionGrants{}
	granted := map[string]shared.PermissionLevel{}
	for i, m := range permMods {
		a.Permissions[m] = api.PermissionLevel(permLvls[i])
		granted[m] = shared.PermissionLevel(permLvls[i])
	}
	a.EffectivePermissions = api.PermissionGrants{}
	if a.HtxId != nil && !admin {
		on := map[string]bool{}
		for _, m := range enabled {
			on[m] = true
		}
		for _, m := range shared.Modules() {
			if l := access.EffectiveLevel(shared.Role(a.Role), on[string(m)], granted[string(m)]); l != shared.LevelNone {
				a.EffectivePermissions[string(m)] = api.PermissionLevel(l)
			}
		}
	}
	return a, nil
}

func (r *repository) get(ctx context.Context, q querier, id uuid.UUID) (api.Account, error) {
	a, err := scanAccount(q.QueryRow(ctx, accountSelect+` WHERE u.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return a, errNotFound
	}
	if err != nil {
		return a, fmt.Errorf("account: đọc tài khoản: %w", err)
	}
	return a, nil
}

const listWhere = `
WHERE ($1::uuid IS NULL OR m.htx_id = $1)
  AND ($2::text IS NULL OR CASE WHEN u.is_platform_admin THEN 'admin' ELSE m.role::text END = $2)
  AND ($3 = '' OR search_fold(u.full_name) LIKE search_fold($3) OR search_fold(u.phone) LIKE search_fold($3) OR search_fold(u.email) LIKE search_fold($3))`

func (r *repository) list(ctx context.Context, f Filter, like string, page, size int) (api.AccountList, error) {
	out := api.AccountList{Items: []api.Account{}, Page: page, PageSize: size}
	var role, status *string
	if f.Role != nil {
		s := string(*f.Role)
		role = &s
	}
	if f.Status != nil {
		s := string(*f.Status)
		status = &s
	}
	if err := r.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE u.status = 'active'), count(*) FILTER (WHERE u.status = 'inactive')
FROM "user" u LEFT JOIN membership m ON m.user_id = u.id`+listWhere, f.HtxID, role, like).
		Scan(&out.Counts.All, &out.Counts.Active, &out.Counts.Inactive); err != nil {
		return out, fmt.Errorf("account: đếm tài khoản: %w", err)
	}
	switch {
	case status == nil:
		out.Total = out.Counts.All
	case *status == "active":
		out.Total = out.Counts.Active
	default:
		out.Total = out.Counts.Inactive
	}
	rows, err := r.pool.Query(ctx, accountSelect+listWhere+` AND ($4::text IS NULL OR u.status::text = $4)
ORDER BY lower(u.full_name), u.id LIMIT $5 OFFSET $6`, f.HtxID, role, like, status, size, (page-1)*size)
	if err != nil {
		return out, fmt.Errorf("account: đọc danh sách: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Account, error) { return scanAccount(row) })
	if err != nil {
		return out, fmt.Errorf("account: đọc danh sách: %w", err)
	}
	out.Items = items
	return out, nil
}

// owner là tài khoản đang giữ SĐT hoặc email, để báo lỗi trùng.
type owner struct {
	name    string
	admin   bool
	htxName *string
}

func (o owner) where() string {
	switch {
	case o.admin:
		return "Admin"
	case o.htxName != nil:
		return "HTX " + *o.htxName
	}
	return "chưa thuộc HTX"
}

func (r *repository) ownerBy(ctx context.Context, cond string, value string, exclude *uuid.UUID) (*owner, error) {
	var o owner
	err := r.pool.QueryRow(ctx, `
SELECT u.full_name, u.is_platform_admin, h.name FROM "user" u
LEFT JOIN membership m ON m.user_id = u.id LEFT JOIN htx h ON h.id = m.htx_id
WHERE `+cond+` AND ($2::uuid IS NULL OR u.id <> $2) LIMIT 1`, value, exclude).Scan(&o.name, &o.admin, &o.htxName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("account: kiểm trùng: %w", err)
	}
	return &o, nil
}

func (r *repository) ownerByPhone(ctx context.Context, phone string, exclude *uuid.UUID) (*owner, error) {
	return r.ownerBy(ctx, `u.phone = $1`, phone, exclude)
}

func (r *repository) ownerByEmail(ctx context.Context, email string, exclude *uuid.UUID) (*owner, error) {
	return r.ownerBy(ctx, `lower(u.email) = $1`, email, exclude)
}

func uniqueViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}

// conflictErr đổi vi phạm duy nhất (hai Admin tạo cùng lúc) thành lỗi theo trường.
func conflictErr(err error) error {
	switch {
	case uniqueViolation(err, "user_phone_key"):
		return httpx.InvalidField("phone", "Số này đã là người dùng khác")
	case uniqueViolation(err, "user_email_key"):
		return httpx.InvalidField("email", "Email này đã dùng cho tài khoản khác")
	}
	return nil
}

type newAccount struct {
	id                    uuid.UUID
	fullName, phone, hash string
	email                 *string
	role                  api.AccountRole
	htxID                 *uuid.UUID
	htxName               string
	position              *shared.Position
	perms                 map[shared.ModuleKey]shared.PermissionLevel
	otpOn                 bool
}

func insertPerms(ctx context.Context, tx pgx.Tx, membershipID uuid.UUID, perms map[shared.ModuleKey]shared.PermissionLevel) error {
	if _, err := tx.Exec(ctx, `DELETE FROM user_permission WHERE membership_id = $1`, membershipID); err != nil {
		return fmt.Errorf("account: xóa quyền: %w", err)
	}
	for _, m := range shared.Modules() {
		l, ok := perms[m]
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `INSERT INTO user_permission (membership_id, module, level) VALUES ($1, $2::module_key, $3::permission_level)`,
			membershipID, string(m), string(l)); err != nil {
			return fmt.Errorf("account: cấp quyền: %w", err)
		}
	}
	return nil
}

// create thêm tài khoản, membership và quyền trong một transaction (FN-07 B5, FN-08 B2). Công tắc OTP Bật: kích
// hoạt qua email, lần đầu phải đổi mật khẩu; Tắt: hệ thống cấp mật khẩu tạm, Admin giao trực tiếp; cả hai lần đầu phải đổi.
func (r *repository) create(ctx context.Context, actor uuid.UUID, a newAccount, now time.Time) (api.Account, error) {
	var out api.Account
	activation := "admin_set"
	if a.otpOn {
		activation = "email"
	}
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if a.htxID != nil {
			// Khóa HTX: tạo tài khoản và đổi Quản lý HTX của cùng HTX chạy lần lượt.
			if _, err := tx.Exec(ctx, `SELECT 1 FROM htx WHERE id = $1 FOR UPDATE`, *a.htxID); err != nil {
				return fmt.Errorf("account: khóa HTX: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO "user" (id, full_name, phone, email, password_hash, is_platform_admin, must_change_password, activation,
                    created_by, updated_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, true, $7, $8, $8, $9, $9)`,
			// Mật khẩu do hệ thống cấp luôn là mật khẩu tạm: lần đầu đăng nhập phải đổi, kể cả khi công tắc OTP Tắt.
			a.id, a.fullName, a.phone, a.email, a.hash, a.role == api.AccountRoleAdmin, activation, actor, now); err != nil {
			if c := conflictErr(err); c != nil {
				return c
			}
			return fmt.Errorf("account: thêm tài khoản: %w", err)
		}
		if a.htxID != nil {
			mid, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("account: tạo id: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO membership (id, user_id, htx_id, role, position, created_at) VALUES ($1, $2, $3, $4::htx_role, $5::"position", $6)`,
				mid, a.id, *a.htxID, string(a.role), (*string)(a.position), now); err != nil {
				return fmt.Errorf("account: thêm vào HTX: %w", err)
			}
			if a.role == api.AccountRoleStaff {
				if err := insertPerms(ctx, tx, mid, a.perms); err != nil {
					return err
				}
			}
		}
		acc, err := r.get(ctx, tx, a.id)
		if err != nil {
			return err
		}
		out = acc
		return audit(ctx, tx, actor, a.htxID, "user.create", a.id, nil, acc, now)
	})
	return out, err
}

// lastManager cho biết tài khoản là Quản lý HTX đang hoạt động cuối cùng của HTX (FN-07 BR-01). Gọi trong
// transaction đã khóa dòng HTX.
func lastManager(ctx context.Context, tx pgx.Tx, htxID, userID uuid.UUID) (bool, error) {
	var others int
	err := tx.QueryRow(ctx, `
SELECT count(*) FROM membership m JOIN "user" u ON u.id = m.user_id
WHERE m.htx_id = $1 AND m.user_id <> $2 AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active'`,
		htxID, userID).Scan(&others)
	if err != nil {
		return false, fmt.Errorf("account: đếm Quản lý HTX: %w", err)
	}
	return others == 0, nil
}

// lockFor khóa HTX của tài khoản (nếu có) rồi đọc tài khoản trong transaction.
func (r *repository) lockFor(ctx context.Context, tx pgx.Tx, id uuid.UUID) (api.Account, error) {
	if _, err := tx.Exec(ctx, `
SELECT 1 FROM htx WHERE id = (SELECT htx_id FROM membership WHERE user_id = $1) FOR UPDATE`, id); err != nil {
		return api.Account{}, fmt.Errorf("account: khóa HTX: %w", err)
	}
	if _, err := tx.Exec(ctx, `SELECT 1 FROM "user" WHERE id = $1 FOR UPDATE`, id); err != nil {
		return api.Account{}, fmt.Errorf("account: khóa tài khoản: %w", err)
	}
	return r.get(ctx, tx, id)
}

type accountChange struct {
	fullName string
	email    *string
	role     api.AccountRole
	position *shared.Position
	perms    map[shared.ModuleKey]shared.PermissionLevel
}

// update sửa tài khoản (FN-07, FN-08 luồng phụ). Hạ Quản lý HTX đang hoạt động cuối cùng trả LAST_MANAGER.
func (r *repository) update(ctx context.Context, actor, id uuid.UUID, c accountChange, now time.Time) (api.Account, error) {
	var out api.Account
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := r.lockFor(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.HtxId != nil && before.Role == api.AccountRoleManager && c.role == api.AccountRoleStaff &&
			before.Status == api.RecordStatusActive {
			last, err := lastManager(ctx, tx, *before.HtxId, id)
			if err != nil {
				return err
			}
			if last {
				return apperr.New(shared.CodeLastManager)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE "user" SET full_name = $2, email = $3, updated_by = $4, updated_at = $5 WHERE id = $1`,
			id, c.fullName, c.email, actor, now); err != nil {
			if e := conflictErr(err); e != nil {
				return e
			}
			return fmt.Errorf("account: sửa tài khoản: %w", err)
		}
		if before.HtxId != nil {
			var mid uuid.UUID
			if err := tx.QueryRow(ctx, `
UPDATE membership SET role = $2::htx_role, position = $3::"position" WHERE user_id = $1 RETURNING id`,
				id, string(c.role), (*string)(c.position)).Scan(&mid); err != nil {
				return fmt.Errorf("account: sửa vai trò: %w", err)
			}
			// Quản lý HTX có quyền theo vai trò, không lưu từng module (ADR 0008).
			if err := insertPerms(ctx, tx, mid, c.perms); err != nil {
				return err
			}
		}
		if out, err = r.get(ctx, tx, id); err != nil {
			return err
		}
		return audit(ctx, tx, actor, before.HtxId, "user.update", id, before, out, now)
	})
	return out, err
}

func revokeSessions(ctx context.Context, tx pgx.Tx, id uuid.UUID, now time.Time) error {
	if _, err := tx.Exec(ctx, `UPDATE refresh_session SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, id, now); err != nil {
		return fmt.Errorf("account: thu hồi phiên: %w", err)
	}
	return nil
}

// setStatus khóa hoặc mở khóa (FN-07 BR-04): khóa thì thu hồi mọi phiên, dữ liệu đã nhập giữ nguyên.
func (r *repository) setStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus, now time.Time) (api.Account, error) {
	var out api.Account
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := r.lockFor(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status == status {
			out = before
			return nil
		}
		if status == api.RecordStatusInactive && before.HtxId != nil && before.Role == api.AccountRoleManager {
			last, err := lastManager(ctx, tx, *before.HtxId, id)
			if err != nil {
				return err
			}
			if last {
				return apperr.New(shared.CodeLastManager)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE "user" SET status = $2::record_status, updated_by = $3, updated_at = $4 WHERE id = $1`,
			id, string(status), actor, now); err != nil {
			return fmt.Errorf("account: đổi trạng thái: %w", err)
		}
		action := "user.unlock"
		if status == api.RecordStatusInactive {
			action = "user.lock"
			if err := revokeSessions(ctx, tx, id, now); err != nil {
				return err
			}
		}
		if out, err = r.get(ctx, tx, id); err != nil {
			return err
		}
		return audit(ctx, tx, actor, before.HtxId, action, id,
			map[string]string{"status": string(before.Status)}, map[string]string{"status": string(status)}, now)
	})
	return out, err
}

type resetTarget struct {
	id              uuid.UUID
	fullName, phone string
	email           *string
	htxID           *uuid.UUID
}

func (r *repository) resetTargets(ctx context.Context, ids []uuid.UUID) ([]resetTarget, error) {
	rows, err := r.pool.Query(ctx, `
SELECT u.id, u.full_name, u.phone, u.email, m.htx_id FROM "user" u LEFT JOIN membership m ON m.user_id = u.id
WHERE u.id = ANY($1) ORDER BY u.full_name, u.id`, ids)
	if err != nil {
		return nil, fmt.Errorf("account: đọc tài khoản: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (resetTarget, error) {
		var t resetTarget
		err := row.Scan(&t.id, &t.fullName, &t.phone, &t.email, &t.htxID)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("account: đọc tài khoản: %w", err)
	}
	return out, nil
}

type passwordReset struct {
	target         resetTarget
	password, hash string
}

// resetPasswords đổi hash, cách kích hoạt, bật cờ bắt đổi mật khẩu (mật khẩu tạm), xóa đếm sai và thu hồi phiên của từng tài khoản
// trong một transaction; audit_log không chứa mật khẩu.
func (r *repository) resetPasswords(ctx context.Context, actor uuid.UUID, resets []passwordReset, otpOn bool, now time.Time) error {
	activation := "admin_set"
	if otpOn {
		activation = "email"
	}
	return r.inTx(ctx, func(tx pgx.Tx) error {
		for _, p := range resets {
			if _, err := tx.Exec(ctx, `
UPDATE "user" SET password_hash = $2, must_change_password = true, activation = $3, failed_login_count = 0,
                  locked_until = NULL, updated_by = $4, updated_at = $5
WHERE id = $1`, p.target.id, p.hash, activation, actor, now); err != nil {
				return fmt.Errorf("account: đặt lại mật khẩu: %w", err)
			}
			if err := revokeSessions(ctx, tx, p.target.id, now); err != nil {
				return err
			}
			if err := audit(ctx, tx, actor, p.target.htxID, "user.reset_password", p.target.id, nil,
				map[string]any{"activation": activation, "mustChangePassword": true}, now); err != nil {
				return err
			}
		}
		return nil
	})
}

// recordEmailResult ghi lần gửi email mật khẩu tạm gần nhất thất bại hay thành công.
func (r *repository) recordEmailResult(ctx context.Context, id uuid.UUID, sent bool, now time.Time) error {
	var failedAt *time.Time
	if !sent {
		failedAt = &now
	}
	if _, err := r.pool.Exec(ctx, `UPDATE "user" SET activation_email_failed_at = $2 WHERE id = $1`, id, failedAt); err != nil {
		return fmt.Errorf("account: ghi kết quả gửi email: %w", err)
	}
	return nil
}

// otpHistory đọc lịch sử công tắc OTP từ audit_log (FN-08 BR-04), mới nhất trước.
func (r *repository) otpHistory(ctx context.Context) (api.OtpSettingHistory, error) {
	rows, err := r.pool.Query(ctx, `
SELECT COALESCE((a.after->>'otpEnabled')::boolean, false), a.reason, u.full_name, a.created_at
FROM audit_log a LEFT JOIN "user" u ON u.id = a.user_id
WHERE a.action = 'setting.otp_enabled' ORDER BY a.created_at DESC, a.id DESC LIMIT 200`)
	if err != nil {
		return api.OtpSettingHistory{}, fmt.Errorf("account: đọc lịch sử OTP: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.OtpSettingChange, error) {
		var c api.OtpSettingChange
		err := row.Scan(&c.Enabled, &c.Reason, &c.ChangedBy, &c.ChangedAt)
		return c, err
	})
	if err != nil {
		return api.OtpSettingHistory{}, fmt.Errorf("account: đọc lịch sử OTP: %w", err)
	}
	return api.OtpSettingHistory{Items: items}, nil
}
