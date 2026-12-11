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
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// SQL phần HTX tự khai. Mọi hàm nhận htxID ngay sau ctx và lọc theo nó.

// currentLand trả phiên bản diện tích hiện hành (mới nhất) của HTX: ngày hiệu lực và tổng diện tích; chưa khai thì
// ngày nil, diện tích "0".
func (r *repository) currentLand(ctx context.Context, q querier, htxID uuid.UUID) (*time.Time, string, error) {
	var (
		on    time.Time
		total string
	)
	err := q.QueryRow(ctx, `
SELECT effective_on, total_area_ha::text FROM htx_land_version WHERE htx_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1`,
		htxID).Scan(&on, &total)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, "0", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("htx: đọc diện tích: %w", err)
	}
	return &on, trimZeros(total), nil
}

func (r *repository) profile(ctx context.Context, q querier, htxID uuid.UUID) (api.HtxProfile, error) {
	var (
		p                     api.HtxProfile
		provinceName, commune *string
		legacy                *string
	)
	err := q.QueryRow(ctx, `
SELECT h.id, h.name, h.registration_no, h.province_code, p.name, h.commune_code, c.name, h.hamlet, h.street_address,
       h.address, h.representative, h.representative_phone, h.household_count, h.hq_lat::text, h.hq_lng::text,
       h.created_at, h.declared_at,
       EXISTS (SELECT 1 FROM terms_acceptance t WHERE t.htx_id = h.id)
FROM htx h
LEFT JOIN adm_unit p ON p.code = h.province_code
LEFT JOIN adm_unit c ON c.code = h.commune_code
WHERE h.id = $1`, htxID).Scan(&p.Id, &p.Name, &p.RegistrationNo, &p.ProvinceCode, &provinceName, &p.CommuneCode, &commune,
		&p.Hamlet, &p.StreetAddress, &legacy, &p.Representative, &p.RepresentativePhone, &p.HouseholdCount, &p.HqLat, &p.HqLng,
		&p.CreatedAt, &p.DeclaredAt, &p.TermsAccepted)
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
	on, total, err := r.currentLand(ctx, q, htxID)
	if err != nil {
		return p, err
	}
	if on != nil {
		p.LandEffectiveOn = &openapi_types.Date{Time: *on}
	}
	p.TotalAreaHa = total
	if p.Areas, err = r.currentLandUse(ctx, q, htxID); err != nil {
		return p, err
	}
	return p, nil
}

// currentLandUse trả diện tích theo cây trồng của phiên bản hiện hành, sắp như danh mục cây trồng (nhóm cây rồi tên).
func (r *repository) currentLandUse(ctx context.Context, q querier, htxID uuid.UUID) ([]api.LandUseArea, error) {
	rows, err := q.Query(ctx, `
SELECT u.crop_id, c.name, c.crop_group, u.area_ha::text
FROM htx_land_use u JOIN crop c ON c.id = u.crop_id JOIN crop_group g ON g.code = c.crop_group
WHERE u.htx_id = $1 AND u.version_id = (
  SELECT id FROM htx_land_version WHERE htx_id = $1 ORDER BY created_at DESC, id DESC LIMIT 1)
ORDER BY g.seq, c.name`, htxID)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc diện tích theo loại: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.LandUseArea, error) {
		var a api.LandUseArea
		err := row.Scan(&a.CropId, &a.CropName, &a.CropGroup, &a.AreaHa)
		a.AreaHa = trimZeros(a.AreaHa)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("htx: đọc diện tích theo loại: %w", err)
	}
	if out == nil {
		out = []api.LandUseArea{}
	}
	return out, nil
}

// cropsHidden trả cây trồng có trong danh mục (danh mục chung, không theo HTX) kèm cờ đang ẩn; id không có thì
// không có trong map.
func (r *repository) cropsHidden(ctx context.Context, q querier, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := q.Query(ctx, `SELECT id, hidden FROM crop WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("htx: đọc cây trồng: %w", err)
	}
	defer rows.Close()
	out := make(map[uuid.UUID]bool, len(ids))
	for rows.Next() {
		var (
			id     uuid.UUID
			hidden bool
		)
		if err := rows.Scan(&id, &hidden); err != nil {
			return nil, fmt.Errorf("htx: đọc cây trồng: %w", err)
		}
		out[id] = hidden
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("htx: đọc cây trồng: %w", err)
	}
	return out, nil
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

// saveProfile lưu hồ sơ trong một transaction: khóa dòng HTX, đọc hồ sơ hiện hành, kiểm cây trồng (checkCrops), thêm
// phiên bản diện tích khi đổi (BR-03), ghi audit_log.
func (r *repository) saveProfile(ctx context.Context, htxID, actor uuid.UUID, v profileValues, now time.Time) (api.HtxProfile, error) {
	var out api.HtxProfile
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := r.lockedProfile(ctx, tx, htxID, v.areas)
		if err != nil {
			return err
		}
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
		if !sameArea(before, v.areas) {
			vid, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("htx: tạo id: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO htx_land_version (id, htx_id, effective_on, total_area_ha, created_by, created_at)
VALUES ($1, $2, $3, $4::numeric, $5, $6)`,
				vid, htxID, today(now), formatArea(v.area), actor, now); err != nil {
				return fmt.Errorf("htx: lưu phiên bản diện tích: %w", err)
			}
			for i, a := range v.areas {
				if _, err := tx.Exec(ctx, `
INSERT INTO htx_land_use (version_id, htx_id, crop_id, area_ha) VALUES ($1, $2, $3, $4::numeric)`,
					vid, htxID, a.crop, formatArea(a.area)); err != nil {
					if foreignKeyViolation(err, "htx_land_use_crop_id_fkey") {
						// Cây vừa bị Admin xóa khỏi danh mục sau bước kiểm.
						return httpx.InvalidField(cropFieldPath(i), "Cây trồng không có trong danh mục")
					}
					return fmt.Errorf("htx: lưu diện tích theo loại: %w", err)
				}
			}
		}
		if out, err = r.profile(ctx, tx, htxID); err != nil {
			return err
		}
		return audit(ctx, tx, actor, htxID, "htx.profile_save", before, out, now)
	})
	return out, err
}

// lockedProfile khóa dòng HTX (FOR UPDATE, đến hết transaction) rồi đọc hồ sơ hiện hành và kiểm cây trồng của các
// dòng diện tích theo hồ sơ đó.
func (r *repository) lockedProfile(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, areas []landUse) (api.HtxProfile, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM htx WHERE id = $1 FOR UPDATE`, htxID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return api.HtxProfile{}, errNotFound
	}
	if err != nil {
		return api.HtxProfile{}, fmt.Errorf("htx: khóa HTX: %w", err)
	}
	before, err := r.profile(ctx, tx, htxID)
	if err != nil {
		return before, err
	}
	ids := make([]uuid.UUID, len(areas))
	for i, a := range areas {
		ids[i] = a.crop
	}
	hidden, err := r.cropsHidden(ctx, tx, ids)
	if err != nil {
		return before, err
	}
	return before, checkCrops(before, areas, hidden)
}

func (r *repository) landHistory(ctx context.Context, htxID uuid.UUID) ([]api.LandAreaVersion, error) {
	rows, err := r.pool.Query(ctx, `
SELECT v.id, v.effective_on, v.total_area_ha::text, v.created_at, u.full_name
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
		err := row.Scan(&v.Id, &on, &v.TotalHa, &v.CreatedAt, &v.CreatedByName)
		v.EffectiveOn = openapi_types.Date{Time: on}
		v.TotalHa = trimZeros(v.TotalHa)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("htx: đọc lịch sử diện tích: %w", err)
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
