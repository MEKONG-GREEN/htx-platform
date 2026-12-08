package staff

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pii"
)

// SQL của module. Mọi hàm nhận htxID ngay sau ctx (hoặc sau querier) và lọc theo nó.

type repository struct {
	pool *pgxpool.Pool
}

// querier là *pgxpool.Pool hoặc pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// inTx chạy fn trong transaction, khóa hồ sơ Cán bộ HTX của một HTX: hai người lưu cùng lúc không cùng qua bước kiểm
// trùng SĐT, CCCD (AC-01) và thửa phụ trách (BR-06).
func (r *repository) inTx(ctx context.Context, htxID uuid.UUID, fn func(tx pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("staff: mở transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('staff'), hashtext($1::text))`, htxID); err != nil {
		return fmt.Errorf("staff: khóa HTX: %w", err)
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("staff: commit: %w", err)
	}
	return nil
}

func audit(ctx context.Context, q querier, htxID, actor uuid.UUID, action, entity string, id uuid.UUID, before, after any, now time.Time) error {
	enc := func(v any) ([]byte, error) {
		if v == nil {
			return nil, nil
		}
		return json.Marshal(v)
	}
	b, err := enc(before)
	if err != nil {
		return fmt.Errorf("staff: audit json: %w", err)
	}
	a, err := enc(after)
	if err != nil {
		return fmt.Errorf("staff: audit json: %w", err)
	}
	if _, err := q.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`, htxID, actor, action, entity, id.String(), b, a, now); err != nil {
		return fmt.Errorf("staff: ghi audit_log: %w", err)
	}
	return nil
}

// --- hồ sơ ---

const listWhere = `
WHERE s.htx_id = $1
  AND ($2 = '' OR s.code ILIKE $2 OR s.full_name ILIKE $2 OR ($3 <> '' AND (s.national_id LIKE $3 OR s.phone LIKE $3)))
  AND ($4::text IS NULL OR s.hamlet = $4)`

func (r *repository) list(ctx context.Context, htxID uuid.UUID, f Filter, page, size int) (api.StaffProfileList, error) {
	out := api.StaffProfileList{Items: []api.StaffSummary{}, Hamlets: []string{}, Page: page, PageSize: size}
	like := httpx.LikePattern(f.Q)
	digits := ""
	if f.Q != nil {
		if d := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, *f.Q); d != "" {
			digits = "%" + d + "%"
		}
	}
	hamlet := httpx.OptionalText(f.Hamlet)
	args := []any{htxID, like, digits, hamlet}
	if err := r.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE s.status = 'active'), count(*) FILTER (WHERE s.status = 'inactive')
FROM staff_profile s`+listWhere, args...).Scan(&out.AllCount, &out.ActiveCount, &out.InactiveCount); err != nil {
		return out, fmt.Errorf("staff: đếm hồ sơ: %w", err)
	}
	var status *string
	out.Total = out.AllCount
	if f.Status != nil {
		st := string(*f.Status)
		status = &st
		if *f.Status == api.RecordStatusActive {
			out.Total = out.ActiveCount
		} else {
			out.Total = out.InactiveCount
		}
	}
	rows, err := r.pool.Query(ctx, `
SELECT s.id, s.code, s.full_name, s.hamlet, s.phone, s.crop_area_ha::text, s.livestock_area_ha::text, s.status
FROM staff_profile s`+listWhere+` AND ($5::text IS NULL OR s.status::text = $5)
ORDER BY s.code LIMIT $6 OFFSET $7`, append(args, status, size, (page-1)*size)...)
	if err != nil {
		return out, fmt.Errorf("staff: đọc hồ sơ: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			s      api.StaffSummary
			status string
		)
		if err := rows.Scan(&s.Id, &s.Code, &s.FullName, &s.Hamlet, &s.Phone, &s.CropAreaHa, &s.LivestockAreaHa, &status); err != nil {
			return out, fmt.Errorf("staff: đọc hồ sơ: %w", err)
		}
		s.Status = api.RecordStatus(status)
		if s.Phone != nil {
			m := pii.MaskPhone(*s.Phone)
			s.Phone = &m
		}
		s.CropAreaHa, s.LivestockAreaHa = trimArea(s.CropAreaHa), trimArea(s.LivestockAreaHa)
		out.Items = append(out.Items, s)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("staff: đọc hồ sơ: %w", err)
	}
	hamlets, err := r.pool.Query(ctx, `
SELECT DISTINCT hamlet FROM staff_profile WHERE htx_id = $1 AND hamlet IS NOT NULL ORDER BY hamlet`, htxID)
	if err != nil {
		return out, fmt.Errorf("staff: đọc ấp: %w", err)
	}
	defer hamlets.Close()
	for hamlets.Next() {
		var h string
		if err := hamlets.Scan(&h); err != nil {
			return out, fmt.Errorf("staff: đọc ấp: %w", err)
		}
		out.Hamlets = append(out.Hamlets, h)
	}
	if err := hamlets.Err(); err != nil {
		return out, fmt.Errorf("staff: đọc ấp: %w", err)
	}
	return out, nil
}

// profileRow là hồ sơ đầy đủ (SĐT, CCCD chưa che) kèm tài khoản liên kết.
type profileRow struct {
	api.StaffProfile
	userID *uuid.UUID
}

func (r *repository) get(ctx context.Context, q querier, htxID, id uuid.UUID) (profileRow, error) {
	var (
		p      profileRow
		status string
		joined *time.Time
	)
	err := q.QueryRow(ctx, `
SELECT s.id, s.code, s.full_name, s.contact_person, s.phone, s.national_id, s.hamlet, s.crop_area_ha::text,
       s.livestock_area_ha::text, s.joined_on, s.status, s.user_id, s.created_at, u.full_name
FROM staff_profile s LEFT JOIN "user" u ON u.id = s.created_by
WHERE s.htx_id = $1 AND s.id = $2`, htxID, id).Scan(&p.Id, &p.Code, &p.FullName, &p.ContactPerson, &p.Phone, &p.NationalId,
		&p.Hamlet, &p.CropAreaHa, &p.LivestockAreaHa, &joined, &status, &p.userID, &p.CreatedAt, &p.CreatedByName)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return p, fmt.Errorf("staff: đọc hồ sơ: %w", err)
	}
	p.Status, p.HasAccount = api.RecordStatus(status), p.userID != nil
	p.CropAreaHa, p.LivestockAreaHa = trimArea(p.CropAreaHa), trimArea(p.LivestockAreaHa)
	if joined != nil {
		d := date(*joined)
		p.JoinedOn = &d
	}
	p.Parcels, p.Teams, p.Plans = []api.StaffParcel{}, []api.TeamRef{}, []api.StaffPlan{}
	return p, nil
}

// checkUnique chặn trùng SĐT, CCCD trong HTX (BR-01, AC-01, luồng ngoại lệ).
func (r *repository) checkUnique(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID, v values) error {
	var fe httpx.FieldErrors
	check := func(field, col string, val *string) error {
		if val == nil {
			return nil
		}
		var name string
		err := tx.QueryRow(ctx, `SELECT full_name FROM staff_profile WHERE htx_id = $1 AND id <> $2 AND `+col+` = $3 LIMIT 1`,
			htxID, id, *val).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("staff: kiểm trùng: %w", err)
		}
		fe.Add(field, "Số này đã đăng ký ở cán bộ "+name+". Mỗi cán bộ chỉ một số.")
		return nil
	}
	if err := check("phone", "phone", v.phone); err != nil {
		return err
	}
	if err := check("nationalId", "national_id", v.nationalID); err != nil {
		return err
	}
	return fe.Err()
}

// linkUser trả tài khoản trong HTX có cùng SĐT và chưa liên kết hồ sơ khác (G5-19).
func linkUser(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID, phone *string) (*uuid.UUID, error) {
	if phone == nil {
		return nil, nil
	}
	var user uuid.UUID
	err := tx.QueryRow(ctx, `
SELECT u.id FROM "user" u JOIN membership m ON m.user_id = u.id
WHERE m.htx_id = $1 AND u.phone = $2
  AND NOT EXISTS (SELECT 1 FROM staff_profile s WHERE s.user_id = u.id AND s.id <> $3)
LIMIT 1`, htxID, *phone, id).Scan(&user)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("staff: tìm tài khoản liên kết: %w", err)
	}
	return &user, nil
}

func (r *repository) insert(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v values, now time.Time) error {
	code, err := doccode.Next(ctx, tx, htxID, doccode.Staff, 0)
	if err != nil {
		return err
	}
	user, err := linkUser(ctx, tx, htxID, id, v.phone)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO staff_profile (id, htx_id, code, full_name, contact_person, phone, national_id, hamlet, crop_area_ha,
  livestock_area_ha, joined_on, user_id, status, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::numeric, $10::numeric, $11, $12, 'active', $13, $14, $13, $14)`,
		id, htxID, code, v.fullName, v.contact, v.phone, v.nationalID, v.hamlet, v.cropArea, v.livestock, v.joinedOn, user,
		actor, now); err != nil {
		return fmt.Errorf("staff: thêm hồ sơ: %w", err)
	}
	return nil
}

func (r *repository) update(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, v values, relink bool, now time.Time) error {
	var user *uuid.UUID
	if relink {
		var err error
		if user, err = linkUser(ctx, tx, htxID, id, v.phone); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `
UPDATE staff_profile SET full_name = $3, contact_person = $4, phone = $5, national_id = $6, hamlet = $7,
  crop_area_ha = $8::numeric, livestock_area_ha = $9::numeric, joined_on = $10, user_id = COALESCE(user_id, $11),
  updated_by = $12, updated_at = $13
WHERE htx_id = $1 AND id = $2`, htxID, id, v.fullName, v.contact, v.phone, v.nationalID, v.hamlet, v.cropArea, v.livestock,
		v.joinedOn, user, actor, now); err != nil {
		return fmt.Errorf("staff: sửa hồ sơ: %w", err)
	}
	return nil
}

func (r *repository) setStatus(ctx context.Context, tx pgx.Tx, htxID, actor, id uuid.UUID, status api.RecordStatus, now time.Time) error {
	if _, err := tx.Exec(ctx, `
UPDATE staff_profile SET status = $3::record_status, updated_by = $4, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
		htxID, id, string(status), actor, now); err != nil {
		return fmt.Errorf("staff: đổi trạng thái: %w", err)
	}
	return nil
}

// lockAccount khóa tài khoản liên kết khi cán bộ ngừng làm việc (BR-02): như Admin khóa tài khoản (FN-07 BR-04),
// thu hồi mọi phiên; Quản lý HTX cuối cùng thì không khóa được (LAST_MANAGER).
func (r *repository) lockAccount(ctx context.Context, tx pgx.Tx, htxID, actor, user uuid.UUID, now time.Time) error {
	var role string
	err := tx.QueryRow(ctx, `SELECT role::text FROM membership WHERE htx_id = $1 AND user_id = $2`, htxID, user).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("staff: đọc tài khoản liên kết: %w", err)
	}
	if role == string(shared.RoleManager) {
		var others int
		if err := tx.QueryRow(ctx, `
SELECT count(*) FROM membership m JOIN "user" u ON u.id = m.user_id
WHERE m.htx_id = $1 AND m.user_id <> $2 AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active'`,
			htxID, user).Scan(&others); err != nil {
			return fmt.Errorf("staff: đếm Quản lý HTX: %w", err)
		}
		if others == 0 {
			return apperr.New(shared.CodeLastManager)
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE "user" SET status = 'inactive', updated_by = $2, updated_at = $3 WHERE id = $1 AND status = 'active'`,
		user, actor, now)
	if err != nil {
		return fmt.Errorf("staff: khóa tài khoản liên kết: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_session SET revoked_at = $2 WHERE user_id = $1 AND revoked_at IS NULL`, user, now); err != nil {
		return fmt.Errorf("staff: thu hồi phiên: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, before, after, created_at)
VALUES ($1, $2, 'user.lock', 'user', $3, '{"status":"active"}', '{"status":"inactive"}', $4)`, htxID, actor, user.String(), now); err != nil {
		return fmt.Errorf("staff: ghi audit_log: %w", err)
	}
	return nil
}

// --- thửa phụ trách (BR-06, G5-04) ---

type assignment struct {
	parcelID uuid.UUID
	from     time.Time
}

func (r *repository) openAssignments(ctx context.Context, htxID, staffID uuid.UUID) ([]assignment, error) {
	rows, err := r.pool.Query(ctx, `
SELECT parcel_id, from_on FROM parcel_assignment WHERE htx_id = $1 AND staff_id = $2 AND to_on IS NULL ORDER BY from_on, parcel_id`,
		htxID, staffID)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (assignment, error) {
		var a assignment
		err := row.Scan(&a.parcelID, &a.from)
		return a, err
	})
}

type owner struct {
	id   uuid.UUID
	name string
}

func (r *repository) parcelOwners(ctx context.Context, htxID uuid.UUID) (map[uuid.UUID]owner, error) {
	rows, err := r.pool.Query(ctx, `
SELECT a.parcel_id, s.id, s.full_name FROM parcel_assignment a JOIN staff_profile s ON s.id = a.staff_id
WHERE a.htx_id = $1 AND a.to_on IS NULL`, htxID)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]owner{}
	for rows.Next() {
		var (
			p uuid.UUID
			o owner
		)
		if err := rows.Scan(&p, &o.id, &o.name); err != nil {
			return nil, fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
		}
		out[p] = o
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
	}
	return out, nil
}

// assign đặt thửa đang phụ trách của cán bộ bằng parcelIDs: thửa bỏ ra thì đóng từ hôm nay; thửa thêm mà cán bộ khác
// đang phụ trách thì PARCEL_ASSIGNED, trừ khi transfer (đóng của người cũ, mở cho người mới). Lịch sử giữ để báo cáo vụ
// cũ đúng người.
func (r *repository) assign(ctx context.Context, tx pgx.Tx, htxID, actor, staffID uuid.UUID, parcelIDs []uuid.UUID, transfer bool, today, now time.Time) error {
	if parcelIDs == nil {
		// Mảng nil thành NULL trong SQL, ANY(NULL) không khớp dòng nào.
		parcelIDs = []uuid.UUID{}
	}
	if _, err := tx.Exec(ctx, `
UPDATE parcel_assignment SET to_on = $3
WHERE htx_id = $1 AND staff_id = $2 AND to_on IS NULL AND NOT (parcel_id = ANY($4))`, htxID, staffID, today, parcelIDs); err != nil {
		return fmt.Errorf("staff: bỏ thửa phụ trách: %w", err)
	}
	if len(parcelIDs) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `
SELECT a.parcel_id, a.staff_id, s.full_name, COALESCE(p.name, '')
FROM parcel_assignment a JOIN staff_profile s ON s.id = a.staff_id LEFT JOIN parcel p ON p.id = a.parcel_id
WHERE a.htx_id = $1 AND a.to_on IS NULL AND a.parcel_id = ANY($2)`, htxID, parcelIDs)
	if err != nil {
		return fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
	}
	type current struct {
		staff       uuid.UUID
		name, label string
	}
	cur := map[uuid.UUID]current{}
	for rows.Next() {
		var (
			p uuid.UUID
			c current
		)
		if err := rows.Scan(&p, &c.staff, &c.name, &c.label); err != nil {
			rows.Close()
			return fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
		}
		cur[p] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("staff: đọc thửa phụ trách: %w", err)
	}
	var taken []api.ParcelAssigned
	for _, p := range parcelIDs {
		if c, ok := cur[p]; ok && c.staff != staffID {
			taken = append(taken, api.ParcelAssigned{ParcelId: p, ParcelName: c.label, StaffName: c.name})
		}
	}
	if len(taken) > 0 && !transfer {
		return apperr.New(shared.CodeParcelAssigned).WithDetails(taken)
	}
	for _, p := range parcelIDs {
		c, ok := cur[p]
		if ok && c.staff == staffID {
			continue
		}
		if ok {
			if _, err := tx.Exec(ctx, `UPDATE parcel_assignment SET to_on = $3 WHERE htx_id = $1 AND parcel_id = $2 AND to_on IS NULL`,
				htxID, p, today); err != nil {
				return fmt.Errorf("staff: chuyển thửa: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO parcel_assignment (id, htx_id, parcel_id, staff_id, from_on, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			uuid.Must(uuid.NewV7()), htxID, p, staffID, today, actor, now); err != nil {
			return fmt.Errorf("staff: giao thửa: %w", err)
		}
	}
	return nil
}

// --- lựa chọn cho module khác ---

func (r *repository) options(ctx context.Context, htxID uuid.UUID, id *uuid.UUID) ([]api.StaffOption, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, code, full_name, hamlet FROM staff_profile
WHERE htx_id = $1 AND status = 'active' AND ($2::uuid IS NULL OR id = $2) ORDER BY full_name, code`, htxID, id)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc cán bộ: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.StaffOption, error) {
		var o api.StaffOption
		err := row.Scan(&o.Id, &o.Code, &o.FullName, &o.Hamlet)
		return o, err
	})
	if err != nil {
		return nil, fmt.Errorf("staff: đọc cán bộ: %w", err)
	}
	return out, nil
}

// --- tiện ích ---

// day đưa ngày về 00:00 UTC (cột DATE).
func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// vnToday là ngày hôm nay theo giờ Việt Nam (UTC+7).
func vnToday(now time.Time) time.Time { return day(now.In(time.FixedZone("ICT", 7*3600))) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

func itoa(n int) string { return strconv.Itoa(n) }

// fmtQty viết số gọn ("2.5", "3").
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func trimArea(s *string) *string {
	if s == nil {
		return nil
	}
	r, ok := new(big.Rat).SetString(*s)
	if !ok {
		return s
	}
	t := fmtQty(r)
	return &t
}

func (r *repository) userIDs(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := r.pool.Query(ctx, `SELECT id, user_id FROM staff_profile WHERE htx_id = $1 AND id = ANY($2) AND user_id IS NOT NULL`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc tài khoản cán bộ: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID]uuid.UUID{}
	for rows.Next() {
		var id, user uuid.UUID
		if err := rows.Scan(&id, &user); err != nil {
			return nil, fmt.Errorf("staff: đọc tài khoản cán bộ: %w", err)
		}
		out[id] = user
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("staff: đọc tài khoản cán bộ: %w", err)
	}
	return out, nil
}
