package htx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// repository là SQL của HTX. Hàm đọc/ghi một HTX nhận id HTX từ path; list duyệt mọi HTX (ADR 0011).
type repository struct {
	pool *pgxpool.Pool
}

var errNotFound = apperr.New(shared.CodeNotFound)

type querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func (r *repository) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("htx: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("htx: commit: %w", err)
	}
	return nil
}

// audit ghi audit_log của HTX cùng transaction: người, thời điểm, giá trị cũ, mới (BRD VII).
func audit(ctx context.Context, tx pgx.Tx, actor, htxID uuid.UUID, action string, before, after any, now time.Time) error {
	return auditEntity(ctx, tx, actor, htxID, action, "htx", htxID.String(), before, after, now)
}

// auditEntity ghi audit_log cho một bản ghi thuộc HTX (hồ sơ, điều khoản).
func auditEntity(ctx context.Context, tx pgx.Tx, actor, htxID uuid.UUID, action, entity, entityID string, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("htx: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("htx: audit json: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, htxID, actor, action, entity, entityID, b, a, now); err != nil {
		return fmt.Errorf("htx: ghi audit_log: %w", err)
	}
	return nil
}

// validAddress: tỉnh còn hiệu lực ngày day và xã còn hiệu lực thuộc tỉnh đó.
func (r *repository) validAddress(ctx context.Context, province, commune string, day time.Time) (bool, error) {
	var ok bool
	err := r.pool.QueryRow(ctx, `
SELECT EXISTS (
  SELECT 1 FROM adm_unit p JOIN adm_unit c ON c.parent_code = p.code AND c.level = 'commune'
  WHERE p.code = $1 AND p.level = 'province' AND c.code = $2
    AND (p.expired_on IS NULL OR p.expired_on > $3) AND (c.expired_on IS NULL OR c.expired_on > $3))`,
		province, commune, day).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("htx: kiểm địa chỉ: %w", err)
	}
	return ok, nil
}

// htxByRegistration trả tên HTX đã dùng số ĐKKD (không phân biệt hoa thường), trừ HTX exclude.
func (r *repository) htxByRegistration(ctx context.Context, regNo string, exclude *uuid.UUID) (*string, error) {
	var name string
	err := r.pool.QueryRow(ctx, `
SELECT name FROM htx WHERE lower(registration_no) = lower($1) AND ($2::uuid IS NULL OR id <> $2) LIMIT 1`, regNo, exclude).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("htx: kiểm số ĐKKD: %w", err)
	}
	return &name, nil
}

const detailSelect = `
SELECT h.id, h.name, h.registration_no, h.representative, h.representative_phone,
       h.province_code, p.name, h.commune_code, c.name, h.hamlet, h.street_address, h.address,
       h.status::text, h.created_at, h.updated_at,
       ARRAY(SELECT hm.module::text FROM htx_module hm WHERE hm.htx_id = h.id AND hm.enabled),
       (SELECT count(*) FROM membership m WHERE m.htx_id = h.id),
       (SELECT count(*) FROM membership m JOIN "user" u ON u.id = m.user_id
        WHERE m.htx_id = h.id AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active')
FROM htx h
LEFT JOIN adm_unit p ON p.code = h.province_code
LEFT JOIN adm_unit c ON c.code = h.commune_code`

func scanDetail(row pgx.Row) (api.HtxDetail, error) {
	var (
		d       api.HtxDetail
		modules []string
		status  string
	)
	err := row.Scan(&d.Id, &d.Name, &d.RegistrationNo, &d.Representative, &d.RepresentativePhone,
		&d.ProvinceCode, &d.ProvinceName, &d.CommuneCode, &d.CommuneName, &d.Hamlet, &d.StreetAddress, &d.LegacyAddress,
		&status, &d.CreatedAt, &d.UpdatedAt, &modules, &d.UserCount, &d.ActiveManagerCount)
	d.Status = api.RecordStatus(status)
	d.EnabledModules = sortModules(modules)
	d.Address = displayAddress(d.StreetAddress, d.Hamlet, d.CommuneName, d.ProvinceName, d.LegacyAddress)
	return d, err
}

// displayAddress ghép "số nhà, ấp, xã, tỉnh"; HTX tạo trước G2 chưa chọn tỉnh, xã thì dùng địa chỉ cũ.
func displayAddress(street, hamlet, commune, province, legacy *string) string {
	if province == nil && legacy != nil {
		return *legacy
	}
	var parts []string
	for _, p := range []*string{street, hamlet, commune, province} {
		if p != nil && *p != "" {
			parts = append(parts, *p)
		}
	}
	return strings.Join(parts, ", ")
}

func (r *repository) get(ctx context.Context, q querier, id uuid.UUID) (api.HtxDetail, error) {
	d, err := scanDetail(q.QueryRow(ctx, detailSelect+` WHERE h.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return d, errNotFound
	}
	if err != nil {
		return d, fmt.Errorf("htx: đọc HTX: %w", err)
	}
	return d, nil
}

func uniqueViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}

// foreignKeyViolation cho biết err là vi phạm khóa ngoại có tên constraint.
func foreignKeyViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23503" && pg.ConstraintName == constraint
}

// save tạo (id nil) hoặc sửa HTX và cấu hình module trong một transaction, ghi audit_log. Tắt module chỉ đổi cờ
// enabled: quyền đã cấp giữ nguyên nhưng không còn hiệu lực (guard đọc cờ mỗi request, BR-03).
func (r *repository) save(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v values, now time.Time) (api.HtxDetail, error) {
	var out api.HtxDetail
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var (
			before *api.HtxDetail
			hid    uuid.UUID
			action = "htx.update"
		)
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("htx: tạo id: %w", err)
			}
			hid, action = newID, "htx.create"
			if _, err := tx.Exec(ctx, `
INSERT INTO htx (id, name, registration_no, representative, representative_phone, province_code, commune_code, hamlet,
                 street_address, created_by, updated_by, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10, $11, $11)`,
				hid, v.name, v.regNo, v.representative, v.phone, v.province, v.commune, v.hamlet, v.street, actor, now); err != nil {
				if uniqueViolation(err, "htx_registration_no_key") {
					return registrationTaken(v.regNo)
				}
				return fmt.Errorf("htx: thêm HTX: %w", err)
			}
		} else {
			hid = *id
			if _, err := tx.Exec(ctx, `SELECT 1 FROM htx WHERE id = $1 FOR UPDATE`, hid); err != nil {
				return fmt.Errorf("htx: khóa HTX: %w", err)
			}
			b, err := r.get(ctx, tx, hid)
			if err != nil {
				return err
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE htx SET name = $2, registration_no = $3, representative = $4, representative_phone = $5, province_code = $6,
               commune_code = $7, hamlet = $8, street_address = $9, updated_by = $10, updated_at = $11
WHERE id = $1`, hid, v.name, v.regNo, v.representative, v.phone, v.province, v.commune, v.hamlet, v.street, actor, now); err != nil {
				if uniqueViolation(err, "htx_registration_no_key") {
					return registrationTaken(v.regNo)
				}
				return fmt.Errorf("htx: sửa HTX: %w", err)
			}
		}
		for _, m := range shared.Modules() {
			if _, err := tx.Exec(ctx, `
INSERT INTO htx_module (htx_id, module, enabled, updated_at) VALUES ($1, $2::module_key, $3, $4)
ON CONFLICT (htx_id, module) DO UPDATE SET enabled = EXCLUDED.enabled, updated_at = EXCLUDED.updated_at
WHERE htx_module.enabled <> EXCLUDED.enabled`, hid, string(m), v.modules[m], now); err != nil {
				return fmt.Errorf("htx: bật/tắt module: %w", err)
			}
		}
		after, err := r.get(ctx, tx, hid)
		if err != nil {
			return err
		}
		out = after
		if before != nil {
			return audit(ctx, tx, actor, hid, action, before, after, now)
		}
		return audit(ctx, tx, actor, hid, action, nil, after, now)
	})
	return out, err
}

// setStatus ngừng hoạt động hoặc hoạt động lại (BR-04: không xóa HTX).
func (r *repository) setStatus(ctx context.Context, actor, id uuid.UUID, status api.RecordStatus, now time.Time) (api.HtxDetail, error) {
	var out api.HtxDetail
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM htx WHERE id = $1 FOR UPDATE`, id); err != nil {
			return fmt.Errorf("htx: khóa HTX: %w", err)
		}
		before, err := r.get(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status == status {
			out = before
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE htx SET status = $2::record_status, updated_by = $3, updated_at = $4 WHERE id = $1`,
			id, string(status), actor, now); err != nil {
			return fmt.Errorf("htx: đổi trạng thái: %w", err)
		}
		if out, err = r.get(ctx, tx, id); err != nil {
			return err
		}
		action := "htx.activate"
		if status == api.RecordStatusInactive {
			action = "htx.deactivate"
		}
		return audit(ctx, tx, actor, id, action, map[string]string{"status": string(before.Status)},
			map[string]string{"status": string(status)}, now)
	})
	return out, err
}

func (r *repository) list(ctx context.Context, status *api.RecordStatus, like string, page, size int) (api.HtxList, error) {
	out := api.HtxList{Items: []api.HtxSummary{}, Page: page, PageSize: size}
	var st *string
	if status != nil {
		s := string(*status)
		st = &s
	}
	const where = ` WHERE ($1 = '' OR search_fold(h.name) LIKE search_fold($1) OR search_fold(h.registration_no) LIKE search_fold($1))`
	if err := r.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE h.status = 'active'), count(*) FILTER (WHERE h.status = 'inactive')
FROM htx h`+where, like).Scan(&out.Counts.All, &out.Counts.Active, &out.Counts.Inactive); err != nil {
		return out, fmt.Errorf("htx: đếm HTX: %w", err)
	}
	switch {
	case st == nil:
		out.Total = out.Counts.All
	case *st == "active":
		out.Total = out.Counts.Active
	default:
		out.Total = out.Counts.Inactive
	}
	rows, err := r.pool.Query(ctx, detailSelect+where+` AND ($2::text IS NULL OR h.status::text = $2)
ORDER BY lower(h.name), h.id LIMIT $3 OFFSET $4`, like, st, size, (page-1)*size)
	if err != nil {
		return out, fmt.Errorf("htx: đọc danh sách HTX: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.HtxSummary, error) {
		d, err := scanDetail(row)
		return api.HtxSummary{
			Id: d.Id, Name: d.Name, RegistrationNo: d.RegistrationNo, Address: shortAddress(d),
			EnabledModules: d.EnabledModules, UserCount: d.UserCount, Status: d.Status,
		}, err
	})
	if err != nil {
		return out, fmt.Errorf("htx: đọc danh sách HTX: %w", err)
	}
	out.Items = items
	return out, nil
}

// shortAddress là địa bàn trên danh sách: xã, tỉnh (FN-06 B1).
func shortAddress(d api.HtxDetail) string {
	if d.ProvinceName == nil {
		return d.Address
	}
	return displayAddress(nil, nil, d.CommuneName, d.ProvinceName, nil)
}

func (r *repository) idsByRegistration(ctx context.Context) (map[string]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT lower(registration_no), id FROM htx`)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc số ĐKKD: %w", err)
	}
	out := map[string]uuid.UUID{}
	var (
		reg string
		id  uuid.UUID
	)
	if _, err := pgx.ForEachRow(rows, []any{&reg, &id}, func() error {
		out[reg] = id
		return nil
	}); err != nil {
		return nil, fmt.Errorf("htx: đọc số ĐKKD: %w", err)
	}
	return out, nil
}

func (r *repository) registrationOptions(ctx context.Context) ([]RegistrationOption, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT registration_no, name FROM htx WHERE status = 'active' ORDER BY name, registration_no`)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc danh sách mã HTX: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (RegistrationOption, error) {
		var o RegistrationOption
		err := row.Scan(&o.Code, &o.Name)
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("htx: đọc danh sách mã HTX: %w", err)
	}
	return out, nil
}

func (r *repository) info(ctx context.Context, id uuid.UUID) (*Info, error) {
	var (
		in      Info
		modules []string
	)
	err := r.pool.QueryRow(ctx, `
SELECT h.id, h.name, h.status = 'active',
       ARRAY(SELECT hm.module::text FROM htx_module hm WHERE hm.htx_id = h.id AND hm.enabled)
FROM htx h WHERE h.id = $1`, id).Scan(&in.ID, &in.Name, &in.Active, &modules)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("htx: đọc HTX: %w", err)
	}
	for _, m := range sortModules(modules) {
		in.EnabledModules = append(in.EnabledModules, shared.ModuleKey(m))
	}
	return &in, nil
}

func (r *repository) managerIDs(ctx context.Context, htxID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `
SELECT m.user_id FROM membership m JOIN "user" u ON u.id = m.user_id
WHERE m.htx_id = $1 AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active' ORDER BY m.user_id`, htxID)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc Quản lý HTX: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("htx: đọc Quản lý HTX: %w", err)
	}
	return ids, nil
}
