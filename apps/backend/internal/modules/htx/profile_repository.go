package htx

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// SQL phần HTX tự khai. Mọi hàm nhận htxID ngay sau ctx và lọc theo nó. Tên loại đất lấy từ danh mục qua
// LandTypeLister (names), không truy vấn bảng land_type của module catalog.

func typeName(names map[uuid.UUID]string, id uuid.UUID) string {
	if n, ok := names[id]; ok {
		return n
	}
	return ""
}

// currentLand trả phiên bản diện tích hiện hành (mới nhất) của HTX; chưa khai thì id nil.
func (r *repository) currentLand(ctx context.Context, q querier, htxID uuid.UUID, names map[uuid.UUID]string) (*uuid.UUID, *time.Time, []api.LandArea, error) {
	var (
		id uuid.UUID
		on time.Time
	)
	err := q.QueryRow(ctx, `
SELECT id, effective_on FROM htx_land_version WHERE htx_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`, htxID).Scan(&id, &on)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, []api.LandArea{}, nil
	}
	if err != nil {
		return nil, nil, nil, fmt.Errorf("htx: đọc diện tích: %w", err)
	}
	areas, err := r.landAreas(ctx, q, htxID, []uuid.UUID{id}, names)
	if err != nil {
		return nil, nil, nil, err
	}
	return &id, &on, areas[id], nil
}

// landAreas đọc dòng diện tích của các phiên bản, sắp theo id loại đất (UUIDv7: theo lúc thêm loại vào danh mục).
func (r *repository) landAreas(ctx context.Context, q querier, htxID uuid.UUID, versions []uuid.UUID, names map[uuid.UUID]string) (map[uuid.UUID][]api.LandArea, error) {
	rows, err := q.Query(ctx, `
SELECT version_id, land_type_id, area_ha::text FROM htx_land_area
WHERE htx_id = $1 AND version_id = ANY($2) ORDER BY version_id, land_type_id`, htxID, versions)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc diện tích: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID][]api.LandArea, len(versions))
	for _, v := range versions {
		out[v] = []api.LandArea{}
	}
	for rows.Next() {
		var (
			v uuid.UUID
			a api.LandArea
		)
		if err := rows.Scan(&v, &a.LandTypeId, &a.AreaHa); err != nil {
			return nil, fmt.Errorf("htx: đọc diện tích: %w", err)
		}
		a.AreaHa = trimZeros(a.AreaHa)
		a.LandTypeName = typeName(names, a.LandTypeId)
		out[v] = append(out[v], a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("htx: đọc diện tích: %w", err)
	}
	return out, nil
}

// totalArea cộng diện tích các loại (BR-01).
func totalArea(areas []api.LandArea) string {
	sum := new(bigRat)
	for _, a := range areas {
		if r, ok := newRat(a.AreaHa); ok {
			sum.Add(sum, r)
		}
	}
	return formatArea(sum)
}

func (r *repository) profile(ctx context.Context, q querier, htxID uuid.UUID, names map[uuid.UUID]string) (api.HtxProfile, error) {
	var (
		p                     api.HtxProfile
		provinceName, commune *string
		legacy                *string
	)
	err := q.QueryRow(ctx, `
SELECT h.id, h.name, h.registration_no, h.province_code, p.name, h.commune_code, c.name, h.hamlet, h.street_address,
       h.address, h.representative, h.representative_phone, h.household_count, h.hq_lat::text, h.hq_lng::text,
       h.created_at, h.declared_at,
       EXISTS (SELECT 1 FROM terms_acceptance t WHERE t.htx_id = h.id),
       (SELECT count(*) FROM parcel pc WHERE pc.htx_id = h.id AND pc.status = 'active')
FROM htx h
LEFT JOIN adm_unit p ON p.code = h.province_code
LEFT JOIN adm_unit c ON c.code = h.commune_code
WHERE h.id = $1`, htxID).Scan(&p.Id, &p.Name, &p.RegistrationNo, &p.ProvinceCode, &provinceName, &p.CommuneCode, &commune,
		&p.Hamlet, &p.StreetAddress, &legacy, &p.Representative, &p.RepresentativePhone, &p.HouseholdCount, &p.HqLat, &p.HqLng,
		&p.CreatedAt, &p.DeclaredAt, &p.TermsAccepted, &p.ParcelCount)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, errNotFound
	}
	if err != nil {
		return p, fmt.Errorf("htx: đọc hồ sơ: %w", err)
	}
	p.Address = displayAddress(nil, p.Hamlet, commune, provinceName, legacy)
	for _, s := range []**string{&p.HqLat, &p.HqLng} {
		if *s != nil {
			t := trimZeros(**s)
			*s = &t
		}
	}
	_, on, areas, err := r.currentLand(ctx, q, htxID, names)
	if err != nil {
		return p, err
	}
	p.LandAreas = areas
	if on != nil {
		p.LandEffectiveOn = &openapi_types.Date{Time: *on}
	}
	p.TotalAreaHa = totalArea(areas)
	return p, nil
}

func (r *repository) profileStatus(ctx context.Context, htxID uuid.UUID) (ProfileStatus, error) {
	var s ProfileStatus
	err := r.pool.QueryRow(ctx, `
SELECT h.name, EXISTS (SELECT 1 FROM terms_acceptance t WHERE t.htx_id = h.id), h.declared_at IS NOT NULL,
       h.hq_lat::text, h.hq_lng::text
FROM htx h WHERE h.id = $1`, htxID).Scan(&s.Name, &s.TermsAccepted, &s.Declared, &s.HqLat, &s.HqLng)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, errNotFound
	}
	if err != nil {
		return s, fmt.Errorf("htx: đọc trạng thái khai báo: %w", err)
	}
	return s, nil
}

// saveProfile lưu hồ sơ trong một transaction, thêm phiên bản diện tích khi đổi (BR-03), ghi audit_log.
func (r *repository) saveProfile(ctx context.Context, htxID, actor uuid.UUID, before api.HtxProfile, v profileValues,
	newVersion bool, names map[uuid.UUID]string, now time.Time) (api.HtxProfile, error) {
	var out api.HtxProfile
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
UPDATE htx SET registration_no = $2, province_code = $3, commune_code = $4, hamlet = $5, street_address = $6,
               representative = $7, representative_phone = $8, household_count = $9, hq_lat = $10::numeric,
               hq_lng = $11::numeric, declared_at = COALESCE(declared_at, $13), updated_by = $12, updated_at = $13
WHERE id = $1`, htxID, v.regNo, v.province, v.commune, v.hamlet, v.street, v.representative, v.phone, v.households,
			v.lat, v.lng, actor, now); err != nil {
			if uniqueViolation(err, "htx_registration_no_key") {
				return registrationTaken(v.regNo)
			}
			return fmt.Errorf("htx: lưu hồ sơ: %w", err)
		}
		if newVersion {
			vid, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("htx: tạo id: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO htx_land_version (id, htx_id, effective_on, created_by, created_at) VALUES ($1, $2, $3, $4, $5)`,
				vid, htxID, today(now), actor, now); err != nil {
				return fmt.Errorf("htx: lưu phiên bản diện tích: %w", err)
			}
			for _, a := range v.areas {
				if _, err := tx.Exec(ctx, `
INSERT INTO htx_land_area (version_id, htx_id, land_type_id, area_ha) VALUES ($1, $2, $3, $4::numeric)`,
					vid, htxID, a.typeID, formatArea(a.area)); err != nil {
					return fmt.Errorf("htx: lưu diện tích: %w", err)
				}
			}
		}
		var err error
		if out, err = r.profile(ctx, tx, htxID, names); err != nil {
			return err
		}
		return audit(ctx, tx, actor, htxID, "htx.profile_save", before, out, now)
	})
	return out, err
}

func (r *repository) landHistory(ctx context.Context, htxID uuid.UUID, names map[uuid.UUID]string) ([]api.LandAreaVersion, error) {
	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.effective_on, v.created_at, u.full_name
FROM htx_land_version v JOIN "user" u ON u.id = v.created_by
WHERE v.htx_id = $1 ORDER BY v.created_at DESC, v.id DESC`, htxID)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc lịch sử diện tích: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.LandAreaVersion, error) {
		var (
			v  api.LandAreaVersion
			on time.Time
		)
		err := row.Scan(&v.Id, &on, &v.CreatedAt, &v.CreatedByName)
		v.EffectiveOn = openapi_types.Date{Time: on}
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("htx: đọc lịch sử diện tích: %w", err)
	}
	ids := make([]uuid.UUID, len(out))
	for i, v := range out {
		ids[i] = v.Id
	}
	areas, err := r.landAreas(ctx, r.pool, htxID, ids, names)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Items = areas[out[i].Id]
		out[i].TotalHa = totalArea(out[i].Items)
	}
	if out == nil {
		out = []api.LandAreaVersion{}
	}
	return out, nil
}

func (r *repository) terms(ctx context.Context, htxID uuid.UUID) (api.Terms, error) {
	var t api.Terms
	err := r.pool.QueryRow(ctx, `
SELECT tv.version, tv.content, a.version, a.accepted_at
FROM (SELECT version, content FROM terms_version ORDER BY published_at DESC, version DESC LIMIT 1) tv
LEFT JOIN LATERAL (SELECT version, accepted_at FROM terms_acceptance WHERE htx_id = $1 ORDER BY accepted_at DESC LIMIT 1) a ON true`,
		htxID).Scan(&t.Version, &t.Content, &t.AcceptedVersion, &t.AcceptedAt)
	if err != nil {
		return t, fmt.Errorf("htx: đọc điều khoản: %w", err)
	}
	return t, nil
}

func (r *repository) acceptTerms(ctx context.Context, htxID, actor uuid.UUID, version string, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("htx: tạo id: %w", err)
		}
		tag, err := tx.Exec(ctx, `
INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at) VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (htx_id, version) DO NOTHING`, id, htxID, actor, version, now)
		if err != nil {
			return fmt.Errorf("htx: lưu đồng ý điều khoản: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return auditEntity(ctx, tx, actor, htxID, "htx.terms_accept", "terms_acceptance", id.String(), nil,
			map[string]any{"version": version, "acceptedAt": now}, now)
	})
}

const parcelSelect = `
SELECT id, code, name, hamlet, land_type_id, area_ha::text, lat::text, lng::text, status::text, updated_at FROM parcel`

func scanParcel(row pgx.Row, names map[uuid.UUID]string) (api.Parcel, error) {
	var (
		p      api.Parcel
		status string
	)
	err := row.Scan(&p.Id, &p.Code, &p.Name, &p.Hamlet, &p.LandTypeId, &p.AreaHa, &p.Lat, &p.Lng, &status, &p.UpdatedAt)
	p.Status = api.RecordStatus(status)
	p.AreaHa = trimZeros(p.AreaHa)
	p.LandTypeName = typeName(names, p.LandTypeId)
	for _, s := range []**string{&p.Lat, &p.Lng} {
		if *s != nil {
			t := trimZeros(**s)
			*s = &t
		}
	}
	return p, err
}

func (r *repository) listParcels(ctx context.Context, htxID uuid.UUID, status *api.RecordStatus, names map[uuid.UUID]string) ([]api.Parcel, error) {
	var st *string
	if status != nil {
		s := string(*status)
		st = &s
	}
	rows, err := r.pool.Query(ctx, parcelSelect+`
WHERE htx_id = $1 AND ($2::text IS NULL OR status::text = $2) ORDER BY seq`, htxID, st)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc thửa: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Parcel, error) { return scanParcel(row, names) })
	if err != nil {
		return nil, fmt.Errorf("htx: đọc thửa: %w", err)
	}
	if out == nil {
		out = []api.Parcel{}
	}
	return out, nil
}

// parcel đọc một thửa của HTX; thửa của HTX khác trả NOT_FOUND.
func (r *repository) parcel(ctx context.Context, q querier, htxID, id uuid.UUID, names map[uuid.UUID]string) (api.Parcel, error) {
	p, err := scanParcel(q.QueryRow(ctx, parcelSelect+` WHERE htx_id = $1 AND id = $2`, htxID, id), names)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, errNotFound
	}
	if err != nil {
		return p, fmt.Errorf("htx: đọc thửa: %w", err)
	}
	return p, nil
}

// createParcel thêm thửa, sinh mã theo HTX (khóa dòng HTX để hai máy thêm cùng lúc không trùng số).
func (r *repository) createParcel(ctx context.Context, htxID, actor, id uuid.UUID, v parcelValues, names map[uuid.UUID]string, now time.Time) (api.Parcel, error) {
	var out api.Parcel
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM htx WHERE id = $1 FOR UPDATE`, htxID); err != nil {
			return fmt.Errorf("htx: khóa HTX: %w", err)
		}
		var seq int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(seq), 0) + 1 FROM parcel WHERE htx_id = $1`, htxID).Scan(&seq); err != nil {
			return fmt.Errorf("htx: sinh mã thửa: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO parcel (id, htx_id, seq, code, name, hamlet, land_type_id, area_ha, lat, lng, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::numeric, $9::numeric, $10::numeric, $11, $12, $11, $12)`,
			id, htxID, seq, parcelCode(seq), v.name, v.hamlet, v.landType, formatArea(v.area), v.lat, v.lng, actor, now); err != nil {
			if uniqueViolation(err, "parcel_pkey") {
				return apperr.New(shared.CodeConflict)
			}
			return fmt.Errorf("htx: thêm thửa: %w", err)
		}
		var err error
		if out, err = r.parcel(ctx, tx, htxID, id, names); err != nil {
			return err
		}
		return auditEntity(ctx, tx, actor, htxID, "parcel.create", "parcel", id.String(), nil, out, now)
	})
	return out, err
}

// parcelCode là mã thửa tự sinh (FN-12 B4): T và số thứ tự trong HTX, ít nhất 3 chữ số.
func parcelCode(seq int) string {
	return fmt.Sprintf("T%03d", seq)
}

func (r *repository) updateParcel(ctx context.Context, htxID, actor, id uuid.UUID, v parcelValues, names map[uuid.UUID]string, now time.Time) (api.Parcel, error) {
	var out api.Parcel
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := r.parcel(ctx, tx, htxID, id, names)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE parcel SET name = $3, hamlet = $4, land_type_id = $5, area_ha = $6::numeric, lat = $7::numeric, lng = $8::numeric,
                  updated_by = $9, updated_at = $10
WHERE htx_id = $1 AND id = $2`, htxID, id, v.name, v.hamlet, v.landType, formatArea(v.area), v.lat, v.lng, actor, now); err != nil {
			return fmt.Errorf("htx: sửa thửa: %w", err)
		}
		if out, err = r.parcel(ctx, tx, htxID, id, names); err != nil {
			return err
		}
		return auditEntity(ctx, tx, actor, htxID, "parcel.update", "parcel", id.String(), before, out, now)
	})
	return out, err
}

func (r *repository) setParcelStatus(ctx context.Context, htxID, actor, id uuid.UUID, status api.RecordStatus, names map[uuid.UUID]string, now time.Time) (api.Parcel, error) {
	var out api.Parcel
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := r.parcel(ctx, tx, htxID, id, names)
		if err != nil {
			return err
		}
		if before.Status == status {
			out = before
			return nil
		}
		if _, err := tx.Exec(ctx, `
UPDATE parcel SET status = $3::record_status, updated_by = $4, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
			htxID, id, string(status), actor, now); err != nil {
			return fmt.Errorf("htx: đổi trạng thái thửa: %w", err)
		}
		if out, err = r.parcel(ctx, tx, htxID, id, names); err != nil {
			return err
		}
		return auditEntity(ctx, tx, actor, htxID, "parcel.status", "parcel", id.String(), before, out, now)
	})
	return out, err
}
