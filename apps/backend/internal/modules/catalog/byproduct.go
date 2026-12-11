package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// FN-04 Danh mục phụ phẩm, thông số quy đổi; bảng giá phụ phẩm theo tỉnh (luồng phụ, FN-24).

type byproductValues struct {
	name, sourceGroup, unit string
}

func checkByproduct(in api.ByproductInput) (byproductValues, error) {
	var fe fieldErrors
	v := byproductValues{name: cleanName(in.Name), sourceGroup: cleanName(in.SourceGroup), unit: cleanName(in.Unit)}
	if v.name == "" {
		fe.add("name", "Nhập tên loại phụ phẩm")
	}
	if v.sourceGroup == "" {
		fe.add("sourceGroup", "Nhập nhóm phụ phẩm")
	}
	if v.unit == "" {
		fe.add("unit", "Nhập đơn vị thu gom")
	}
	return v, fe.err()
}

func duplicateByproduct(err error, name string) error {
	if uniqueViolation(err, "byproduct_name_key") {
		return invalidField("name", fmt.Sprintf("Phụ phẩm %s đã có", name))
	}
	return err
}

func (s *service) CreateByproduct(ctx context.Context, actor uuid.UUID, in api.ByproductInput) (api.Byproduct, error) {
	v, err := checkByproduct(in)
	if err != nil {
		return api.Byproduct{}, err
	}
	out, err := s.repo.saveByproduct(ctx, actor, nil, v, s.now())
	return out, duplicateByproduct(err, v.name)
}

func (s *service) UpdateByproduct(ctx context.Context, actor, id uuid.UUID, in api.ByproductInput) (api.Byproduct, error) {
	v, err := checkByproduct(in)
	if err != nil {
		return api.Byproduct{}, err
	}
	out, err := s.repo.saveByproduct(ctx, actor, &id, v, s.now())
	return out, duplicateByproduct(err, v.name)
}

func (s *service) SetByproductHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Byproduct, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideByproduct)
}

func (s *service) ListByproducts(ctx context.Context, visibleOnly bool) (api.ByproductList, error) {
	items, err := s.repo.listByproducts(ctx, visibleOnly)
	if err != nil {
		return api.ByproductList{}, err
	}
	return api.ByproductList{Items: items}, nil
}

func (s *service) ListByproductParams(ctx context.Context, id uuid.UUID) (api.ByproductParamList, error) {
	items, err := s.repo.listByproductParams(ctx, id)
	if err != nil {
		return api.ByproductParamList{}, err
	}
	return api.ByproductParamList{Items: items}, nil
}

// SaveByproductParams lưu thông số mới, áp dụng từ lúc lưu (BR-01). Khối lượng "từ" phải lớn hơn 0 và nhỏ hơn
// "đến" (ngoại lệ FN-04).
func (s *service) SaveByproductParams(ctx context.Context, actor, id uuid.UUID, in api.ByproductParamInput) (api.ByproductParam, error) {
	var fe fieldErrors
	lo, okLo := parseQuantity(&in.UnitWeightMinKg)
	hi, okHi := parseQuantity(&in.UnitWeightMaxKg)
	switch {
	case !okLo || lo.Sign() <= 0:
		fe.add("unitWeightMinKg", "Khối lượng phải lớn hơn 0")
	case !okHi || hi.Sign() <= 0:
		fe.add("unitWeightMaxKg", "Khối lượng phải lớn hơn 0")
	case hi.Cmp(lo) <= 0:
		fe.add("unitWeightMaxKg", fmt.Sprintf("Phải lớn hơn mức “từ” (%s kg)", kgNumber(in.UnitWeightMinKg)))
	}
	if avg, ok := parseQuantity(in.AvgKgPerUnit); !ok || (avg != nil && avg.Sign() <= 0) {
		fe.add("avgKgPerUnit", "Quy đổi bình quân phải lớn hơn 0")
	}
	if pct, ok := parseQuantity(in.EquivalencePct); !ok || (pct != nil && pct.Cmp(bigInt(100)) > 0) {
		fe.add("equivalencePct", "Ngưỡng tương đương từ 0 đến 100%")
	}
	if in.MinSamples != nil && *in.MinSamples <= 0 {
		fe.add("minSamples", "Số cuộn kiểm mẫu phải lớn hơn 0")
	}
	if err := fe.err(); err != nil {
		return api.ByproductParam{}, err
	}
	return s.repo.saveByproductParams(ctx, actor, id, in, s.now())
}

func (s *service) ListByproductPrices(ctx context.Context, byproductID *uuid.UUID, provinceCode *string) (api.ByproductPriceList, error) {
	items, err := s.repo.listByproductPrices(ctx, byproductID, provinceCode, s.now())
	if err != nil {
		return api.ByproductPriceList{}, err
	}
	return api.ByproductPriceList{Items: items}, nil
}

// CreateByproductPrice nhập giá theo loại phụ phẩm, tỉnh, điểm giao, ngày áp dụng (FN-04 luồng phụ).
func (s *service) CreateByproductPrice(ctx context.Context, actor uuid.UUID, in api.ByproductPriceInput) (api.ByproductPrice, error) {
	var fe fieldErrors
	if !in.DeliveryPoint.Valid() {
		fe.add("deliveryPoint", "Chọn điểm giao")
	}
	if _, ok := parseMoney(&in.Price); !ok {
		fe.add("price", "Giá phải là số nguyên đồng, không âm")
	}
	lo, okLo := parseMoney(in.MarketMin)
	hi, okHi := parseMoney(in.MarketMax)
	switch {
	case !okLo:
		fe.add("marketMin", "Giá phải là số nguyên đồng, không âm")
	case !okHi:
		fe.add("marketMax", "Giá phải là số nguyên đồng, không âm")
	case lo != nil && hi != nil && *hi < *lo:
		fe.add("marketMax", "Giá “đến” phải từ giá “từ” trở lên")
	}
	exists, isProvince, err := s.repo.priceRefs(ctx, in.ByproductId, in.ProvinceCode, today(s.now()))
	if err != nil {
		return api.ByproductPrice{}, err
	}
	if !exists {
		fe.add("byproductId", "Chọn loại phụ phẩm")
	}
	if !isProvince {
		fe.add("provinceCode", "Chọn tỉnh")
	}
	if err := fe.err(); err != nil {
		return api.ByproductPrice{}, err
	}
	now := s.now()
	out, err := s.repo.createByproductPrice(ctx, actor, in, now)
	if uniqueViolation(err, "byproduct_price_key") {
		return out, invalidField("effectiveOn", "Đã có giá của loại, tỉnh và điểm giao này cho ngày áp dụng này")
	}
	return out, err
}

func (s *service) ListProvinces(ctx context.Context) (api.AdmUnitList, error) {
	items, err := s.repo.listProvinces(ctx, today(s.now()))
	if err != nil {
		return api.AdmUnitList{}, err
	}
	return api.AdmUnitList{Items: items}, nil
}

func (s *service) ListCommunes(ctx context.Context, provinceCode string) (api.AdmUnitList, error) {
	items, err := s.repo.listCommunes(ctx, provinceCode, today(s.now()))
	if err != nil {
		return api.AdmUnitList{}, err
	}
	return api.AdmUnitList{Items: items}, nil
}

// --- repository ---

const paramCols = `id, unit_weight_min_kg::text, unit_weight_max_kg::text, avg_kg_per_unit::text, equivalence_pct::text,
       min_samples, effective_from`

func scanParam(row pgx.Row) (api.ByproductParam, error) {
	var p api.ByproductParam
	err := row.Scan(&p.Id, &p.UnitWeightMinKg, &p.UnitWeightMaxKg, &p.AvgKgPerUnit, &p.EquivalencePct, &p.MinSamples, &p.EffectiveFrom)
	p.UnitWeightMinKg, p.UnitWeightMaxKg = trimZeros(p.UnitWeightMinKg), trimZeros(p.UnitWeightMaxKg)
	for _, s := range []**string{&p.AvgKgPerUnit, &p.EquivalencePct} {
		if *s != nil {
			t := trimZeros(**s)
			*s = &t
		}
	}
	return p, err
}

var hideByproduct = hideSpec[api.Byproduct]{update: `UPDATE byproduct` + hideUpdate, entity: "byproduct", get: getByproduct}

func getByproduct(ctx context.Context, q pgx.Tx, id uuid.UUID) (api.Byproduct, error) {
	var b api.Byproduct
	err := q.QueryRow(ctx, `SELECT id, name, source_group, unit, hidden, updated_at FROM byproduct WHERE id = $1`, id).
		Scan(&b.Id, &b.Name, &b.SourceGroup, &b.Unit, &b.Hidden, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return b, errNotFound
	}
	if err != nil {
		return b, fmt.Errorf("catalog: đọc phụ phẩm: %w", err)
	}
	p, err := scanParam(q.QueryRow(ctx, `SELECT `+paramCols+` FROM byproduct_param
WHERE byproduct_id = $1 ORDER BY effective_from DESC, id DESC LIMIT 1`, id))
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return b, fmt.Errorf("catalog: đọc thông số phụ phẩm: %w", err)
	default:
		b.CurrentParam = &p
	}
	return b, nil
}

func (r *repository) saveByproduct(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v byproductValues, now time.Time) (api.Byproduct, error) {
	var out api.Byproduct
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.Byproduct
		var bid uuid.UUID
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			bid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO byproduct (id, name, source_group, unit, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $5, $6)`, bid, v.name, v.sourceGroup, v.unit, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo phụ phẩm: %w", err)
			}
		} else {
			bid = *id
			b, err := getByproduct(ctx, tx, bid)
			if err != nil {
				return err
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE byproduct SET name = $2, source_group = $3, unit = $4, updated_by = $5, updated_at = $6 WHERE id = $1`,
				bid, v.name, v.sourceGroup, v.unit, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa phụ phẩm: %w", err)
			}
		}
		var err error
		if out, err = getByproduct(ctx, tx, bid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "byproduct.create", "byproduct", bid, nil, out, now)
		}
		return audit(ctx, tx, actor, "byproduct.update", "byproduct", bid, *before, out, now)
	})
	return out, err
}

func (r *repository) listByproducts(ctx context.Context, visibleOnly bool) ([]api.Byproduct, error) {
	out := []api.Byproduct{}
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM byproduct WHERE NOT $1 OR NOT hidden ORDER BY name`, visibleOnly)
		if err != nil {
			return fmt.Errorf("catalog: đọc phụ phẩm: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return fmt.Errorf("catalog: đọc phụ phẩm: %w", err)
		}
		for _, id := range ids {
			b, err := getByproduct(ctx, tx, id)
			if err != nil {
				return err
			}
			out = append(out, b)
		}
		return nil
	})
	return out, err
}

func (r *repository) listByproductParams(ctx context.Context, id uuid.UUID) ([]api.ByproductParam, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM byproduct WHERE id = $1)`, id).Scan(&exists); err != nil {
		return nil, fmt.Errorf("catalog: đọc phụ phẩm: %w", err)
	}
	if !exists {
		return nil, errNotFound
	}
	rows, err := r.pool.Query(ctx, `SELECT `+paramCols+` FROM byproduct_param WHERE byproduct_id = $1 ORDER BY effective_from DESC, id DESC`, id)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc thông số phụ phẩm: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ByproductParam, error) { return scanParam(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc thông số phụ phẩm: %w", err)
	}
	if out == nil {
		out = []api.ByproductParam{}
	}
	return out, nil
}

func (r *repository) saveByproductParams(ctx context.Context, actor, byproductID uuid.UUID, in api.ByproductParamInput, now time.Time) (api.ByproductParam, error) {
	var out api.ByproductParam
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getByproduct(ctx, tx, byproductID)
		if err != nil {
			return err
		}
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("catalog: tạo id: %w", err)
		}
		out, err = scanParam(tx.QueryRow(ctx, `
INSERT INTO byproduct_param (id, byproduct_id, unit_weight_min_kg, unit_weight_max_kg, avg_kg_per_unit, equivalence_pct,
                             min_samples, effective_from, created_by, created_at)
VALUES ($1, $2, $3::numeric, $4::numeric, $5::numeric, $6::numeric, $7, $8, $9, $8)
RETURNING `+paramCols, id, byproductID, in.UnitWeightMinKg, in.UnitWeightMaxKg, in.AvgKgPerUnit, in.EquivalencePct,
			in.MinSamples, now, actor))
		if err != nil {
			return fmt.Errorf("catalog: lưu thông số phụ phẩm: %w", err)
		}
		return audit(ctx, tx, actor, "byproduct.params", "byproduct", byproductID, before.CurrentParam, out, now)
	})
	return out, err
}

// priceRefs kiểm phụ phẩm có, mã tỉnh là tỉnh còn hiệu lực ngày day.
func (r *repository) priceRefs(ctx context.Context, byproductID uuid.UUID, provinceCode string, day time.Time) (exists, isProvince bool, err error) {
	err = r.pool.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM byproduct WHERE id = $1),
       EXISTS (SELECT 1 FROM adm_unit WHERE code = $2 AND level = 'province' AND (expired_on IS NULL OR expired_on > $3))`, byproductID, provinceCode, day).Scan(&exists, &isProvince)
	if err != nil {
		return false, false, fmt.Errorf("catalog: kiểm phụ phẩm, tỉnh: %w", err)
	}
	return exists, isProvince, nil
}

const priceSelect = `
SELECT p.id, p.byproduct_id, b.name, b.unit, p.province_code, a.name, p.delivery_point, p.price::text, p.effective_on,
       p.market_min::text, p.market_max::text, p.created_at
FROM byproduct_price p JOIN byproduct b ON b.id = p.byproduct_id JOIN adm_unit a ON a.code = p.province_code`

func scanPrice(row pgx.Row, now time.Time) (api.ByproductPrice, error) {
	var p api.ByproductPrice
	var on time.Time
	err := row.Scan(&p.Id, &p.ByproductId, &p.ByproductName, &p.Unit, &p.ProvinceCode, &p.ProvinceName, &p.DeliveryPoint,
		&p.Price, &on, &p.MarketMin, &p.MarketMax, &p.CreatedAt)
	p.EffectiveOn = openapi_types.Date{Time: on}
	// FN-04 luồng phụ: giá có ngày áp dụng trong tương lai hiện "Sắp áp dụng".
	p.Upcoming = on.After(today(now))
	return p, err
}

func (r *repository) createByproductPrice(ctx context.Context, actor uuid.UUID, in api.ByproductPriceInput, now time.Time) (api.ByproductPrice, error) {
	var out api.ByproductPrice
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("catalog: tạo id: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO byproduct_price (id, byproduct_id, province_code, delivery_point, price, effective_on, market_min, market_max,
                             created_by, created_at)
VALUES ($1, $2, $3, $4, $5::bigint, $6, $7::bigint, $8::bigint, $9, $10)`,
			id, in.ByproductId, in.ProvinceCode, string(in.DeliveryPoint), in.Price, in.EffectiveOn.Time, in.MarketMin,
			in.MarketMax, actor, now); err != nil {
			return fmt.Errorf("catalog: tạo giá phụ phẩm: %w", err)
		}
		if out, err = scanPrice(tx.QueryRow(ctx, priceSelect+` WHERE p.id = $1`, id), now); err != nil {
			return fmt.Errorf("catalog: đọc giá phụ phẩm: %w", err)
		}
		return audit(ctx, tx, actor, "byproduct_price.create", "byproduct_price", id, nil, out, now)
	})
	return out, err
}

func (r *repository) listByproductPrices(ctx context.Context, byproductID *uuid.UUID, provinceCode *string, now time.Time) ([]api.ByproductPrice, error) {
	rows, err := r.pool.Query(ctx, priceSelect+`
WHERE ($1::uuid IS NULL OR p.byproduct_id = $1) AND ($2::text IS NULL OR p.province_code = $2)
ORDER BY p.effective_on DESC, b.name, a.name, p.delivery_point`, byproductID, provinceCode)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giá phụ phẩm: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ByproductPrice, error) { return scanPrice(row, now) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giá phụ phẩm: %w", err)
	}
	if out == nil {
		out = []api.ByproductPrice{}
	}
	return out, nil
}

// listCommunes trả xã/phường còn hiệu lực ngày day của một tỉnh.
func (r *repository) listCommunes(ctx context.Context, provinceCode string, day time.Time) ([]api.AdmUnit, error) {
	rows, err := r.pool.Query(ctx, `
SELECT code, name FROM adm_unit
WHERE level = 'commune' AND parent_code = $1 AND (expired_on IS NULL OR expired_on > $2) ORDER BY name`, provinceCode, day)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc xã: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.AdmUnit, error) {
		var a api.AdmUnit
		err := row.Scan(&a.Code, &a.Name)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc xã: %w", err)
	}
	return out, nil
}

// listProvinces trả tỉnh còn hiệu lực ngày day (tỉnh đã gộp có ngày hết hiệu lực).
func (r *repository) listProvinces(ctx context.Context, day time.Time) ([]api.AdmUnit, error) {
	rows, err := r.pool.Query(ctx, `SELECT code, name FROM adm_unit WHERE level = 'province' AND (expired_on IS NULL OR expired_on > $1) ORDER BY name`, day)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc tỉnh: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.AdmUnit, error) {
		var a api.AdmUnit
		err := row.Scan(&a.Code, &a.Name)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc tỉnh: %w", err)
	}
	if out == nil {
		out = []api.AdmUnit{}
	}
	return out, nil
}
