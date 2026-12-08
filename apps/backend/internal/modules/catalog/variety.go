package catalog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// FN-02 Danh mục cây trồng, giống.

// VarietyFilter là bộ lọc danh sách giống. VisibleOnly: chỉ giống và cây đang hiện (route công khai); khi đó trả
// mọi dòng, không phân trang.
type VarietyFilter struct {
	CropGroup   *api.CropGroup
	Q           *string
	Page        *int
	PageSize    *int
	VisibleOnly bool
}

func (s *service) ListCrops(ctx context.Context) (api.CropList, error) {
	items, err := s.repo.listCrops(ctx)
	if err != nil {
		return api.CropList{}, err
	}
	return api.CropList{Items: items}, nil
}

func (s *service) CreateCrop(ctx context.Context, actor uuid.UUID, in api.CropInput) (api.Crop, error) {
	var fe fieldErrors
	name := cleanName(in.Name)
	if name == "" {
		fe.add("name", "Nhập tên cây trồng")
	}
	if !in.CropGroup.Valid() {
		fe.add("cropGroup", "Chọn nhóm cây")
	}
	if err := fe.err(); err != nil {
		return api.Crop{}, err
	}
	c, err := s.repo.createCrop(ctx, actor, name, in.CropGroup, s.now())
	if uniqueViolation(err, "crop_name_key") {
		return api.Crop{}, invalidField("name", fmt.Sprintf("Cây %s đã có", name))
	}
	return c, err
}

// varietyValues là dữ liệu giống đã kiểm.
type varietyValues struct {
	cropID               uuid.UUID
	name                 string
	lifecycle            api.CropLifecycle
	growthMin, growthMax *int
	seasonKinds          []string
	yieldUnit            api.YieldUnit
	harvestMode          api.HarvestMode
	straw                *string
}

// checkVariety kiểm dữ liệu giống (FN-02 B2). Hệ số rơm (tấn/ha) chỉ dùng cho lúa (BR-03): lúa thì bắt buộc,
// cây khác thì không nhận.
func (s *service) checkVariety(ctx context.Context, in api.VarietyInput) (varietyValues, error) {
	var fe fieldErrors
	v := varietyValues{cropID: in.CropId, name: cleanName(in.Name), lifecycle: in.Lifecycle, yieldUnit: in.YieldUnit, harvestMode: in.HarvestMode}
	if v.name == "" {
		fe.add("name", "Nhập tên giống")
	}
	group, found, err := s.repo.cropGroup(ctx, in.CropId)
	if err != nil {
		return v, err
	}
	if !found {
		fe.add("cropId", "Chọn cây trồng")
	}
	if !in.Lifecycle.Valid() {
		fe.add("lifecycle", "Chọn loại cây ngắn ngày hoặc lâu năm")
	}
	if !in.YieldUnit.Valid() {
		fe.add("yieldUnit", "Chọn đơn vị sản lượng")
	}
	if !in.HarvestMode.Valid() {
		fe.add("harvestMode", "Chọn thu hoạch một lần hoặc nhiều đợt")
	}
	seen := map[api.SeasonKind]bool{}
	for _, k := range in.SeasonKinds {
		if !k.Valid() {
			fe.add("seasonKinds", "Mùa vụ không hợp lệ")
			break
		}
		if !seen[k] {
			seen[k] = true
			v.seasonKinds = append(v.seasonKinds, string(k))
		}
	}
	if v.seasonKinds == nil {
		v.seasonKinds = []string{}
	}
	switch {
	case in.GrowthDaysMin == nil && in.GrowthDaysMax == nil:
	case in.GrowthDaysMin == nil || *in.GrowthDaysMin <= 0:
		fe.add("growthDaysMin", "Thời gian sinh trưởng phải lớn hơn 0 ngày")
	default:
		lo, hi := *in.GrowthDaysMin, *in.GrowthDaysMin
		if in.GrowthDaysMax != nil {
			hi = *in.GrowthDaysMax
		}
		if hi < lo {
			fe.add("growthDaysMax", fmt.Sprintf("Phải từ %d ngày trở lên", lo))
		}
		v.growthMin, v.growthMax = &lo, &hi
	}
	if found {
		switch {
		case group == api.CropGroupRice && in.StrawTonPerHa == nil:
			fe.add("strawTonPerHa", "Chưa nhập hệ số rơm")
		case group != api.CropGroupRice && in.StrawTonPerHa != nil:
			fe.add("strawTonPerHa", "Hệ số rơm chỉ dùng cho lúa")
		case in.StrawTonPerHa != nil:
			if q, ok := parseQuantity(in.StrawTonPerHa); !ok || q.Sign() <= 0 {
				fe.add("strawTonPerHa", "Hệ số rơm (tấn/ha) phải là số lớn hơn 0")
			} else {
				v.straw = in.StrawTonPerHa
			}
		}
	}
	return v, fe.err()
}

func (s *service) CreateVariety(ctx context.Context, actor uuid.UUID, in api.VarietyInput) (api.Variety, error) {
	v, err := s.checkVariety(ctx, in)
	if err != nil {
		return api.Variety{}, err
	}
	out, err := s.repo.saveVariety(ctx, actor, nil, v, s.now())
	return out, duplicateVariety(err, v.name)
}

func (s *service) UpdateVariety(ctx context.Context, actor, id uuid.UUID, in api.VarietyInput) (api.Variety, error) {
	v, err := s.checkVariety(ctx, in)
	if err != nil {
		return api.Variety{}, err
	}
	out, err := s.repo.saveVariety(ctx, actor, &id, v, s.now())
	return out, duplicateVariety(err, v.name)
}

// duplicateVariety đổi lỗi trùng tên trong cùng cây thành lỗi trường (AC-01).
func duplicateVariety(err error, name string) error {
	if uniqueViolation(err, "variety_crop_name_key") {
		return invalidField("name", fmt.Sprintf("Giống %s đã có", name))
	}
	return err
}

func (s *service) SetVarietyHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Variety, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideVariety)
}

func (s *service) ListVarieties(ctx context.Context, f VarietyFilter) (api.VarietyList, error) {
	pg, size := page(f.Page, f.PageSize)
	if f.VisibleOnly {
		pg, size = 1, 0
	}
	return s.repo.listVarieties(ctx, f, pg, size)
}

// --- repository ---

func (r *repository) listCrops(ctx context.Context) ([]api.Crop, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, name, crop_group, hidden FROM crop
ORDER BY array_position(ARRAY['rice','vegetable','fruit'], crop_group), name`)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Crop, error) {
		var c api.Crop
		err := row.Scan(&c.Id, &c.Name, &c.CropGroup, &c.Hidden)
		return c, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	if out == nil {
		out = []api.Crop{}
	}
	return out, nil
}

func (r *repository) cropGroup(ctx context.Context, id uuid.UUID) (api.CropGroup, bool, error) {
	var g api.CropGroup
	err := r.pool.QueryRow(ctx, `SELECT crop_group FROM crop WHERE id = $1`, id).Scan(&g)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	return g, true, nil
}

func (r *repository) createCrop(ctx context.Context, actor uuid.UUID, name string, group api.CropGroup, now time.Time) (api.Crop, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return api.Crop{}, fmt.Errorf("catalog: tạo id: %w", err)
	}
	c := api.Crop{Id: id, Name: name, CropGroup: group}
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
INSERT INTO crop (id, name, crop_group, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5, $4, $5)`,
			id, name, string(group), actor, now); err != nil {
			return fmt.Errorf("catalog: tạo cây trồng: %w", err)
		}
		return audit(ctx, tx, actor, "crop.create", "crop", id, nil, c, now)
	})
	return c, err
}

const varietySelect = `
SELECT v.id, v.crop_id, c.name, c.crop_group, v.name, v.lifecycle, v.growth_days_min, v.growth_days_max, v.season_kinds,
       v.yield_unit, v.harvest_mode, v.straw_t_per_ha::text, v.hidden, v.updated_at
FROM variety v JOIN crop c ON c.id = v.crop_id`

func scanVariety(row pgx.Row) (api.Variety, error) {
	var v api.Variety
	var kinds []string
	err := row.Scan(&v.Id, &v.CropId, &v.CropName, &v.CropGroup, &v.Name, &v.Lifecycle, &v.GrowthDaysMin, &v.GrowthDaysMax,
		&kinds, &v.YieldUnit, &v.HarvestMode, &v.StrawTonPerHa, &v.Hidden, &v.UpdatedAt)
	v.SeasonKinds = make([]api.SeasonKind, 0, len(kinds))
	for _, k := range kinds {
		v.SeasonKinds = append(v.SeasonKinds, api.SeasonKind(k))
	}
	if v.StrawTonPerHa != nil {
		t := trimZeros(*v.StrawTonPerHa)
		v.StrawTonPerHa = &t
	}
	return v, err
}

var hideVariety = hideSpec[api.Variety]{update: `UPDATE variety` + hideUpdate, entity: "variety", get: getVariety}

func getVariety(ctx context.Context, q pgx.Tx, id uuid.UUID) (api.Variety, error) {
	v, err := scanVariety(q.QueryRow(ctx, varietySelect+` WHERE v.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errNotFound
	}
	if err != nil {
		return v, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	return v, nil
}

// saveVariety tạo (id nil) hoặc sửa giống, ghi audit_log trong cùng transaction.
func (r *repository) saveVariety(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v varietyValues, now time.Time) (api.Variety, error) {
	var out api.Variety
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.Variety
		var vid uuid.UUID
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			vid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO variety (id, crop_id, name, lifecycle, growth_days_min, growth_days_max, season_kinds, yield_unit, harvest_mode,
                     straw_t_per_ha, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::numeric, $11, $12, $11, $12)`,
				vid, v.cropID, v.name, string(v.lifecycle), v.growthMin, v.growthMax, v.seasonKinds, string(v.yieldUnit),
				string(v.harvestMode), v.straw, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo giống: %w", err)
			}
		} else {
			vid = *id
			b, err := getVariety(ctx, tx, vid)
			if err != nil {
				return err
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE variety SET crop_id = $2, name = $3, lifecycle = $4, growth_days_min = $5, growth_days_max = $6, season_kinds = $7,
                   yield_unit = $8, harvest_mode = $9, straw_t_per_ha = $10::numeric, updated_by = $11, updated_at = $12
WHERE id = $1`,
				vid, v.cropID, v.name, string(v.lifecycle), v.growthMin, v.growthMax, v.seasonKinds, string(v.yieldUnit),
				string(v.harvestMode), v.straw, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa giống: %w", err)
			}
		}
		var err error
		out, err = getVariety(ctx, tx, vid)
		if err != nil {
			return err
		}
		action := "variety.create"
		if before != nil {
			action = "variety.update"
		}
		if before != nil {
			return audit(ctx, tx, actor, action, "variety", vid, *before, out, now)
		}
		return audit(ctx, tx, actor, action, "variety", vid, nil, out, now)
	})
	return out, err
}

func (r *repository) listVarieties(ctx context.Context, f VarietyFilter, pg, size int) (api.VarietyList, error) {
	out := api.VarietyList{Items: []api.Variety{}, Page: pg, PageSize: size}
	like := likePattern(f.Q)
	var group *string
	if f.CropGroup != nil {
		g := string(*f.CropGroup)
		group = &g
	}
	const where = `
WHERE (NOT $1 OR (NOT v.hidden AND NOT c.hidden))
  AND ($2 = '' OR v.name ILIKE $2 OR c.name ILIKE $2)`
	if err := r.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE c.crop_group = 'rice'), count(*) FILTER (WHERE c.crop_group = 'vegetable'),
       count(*) FILTER (WHERE c.crop_group = 'fruit')
FROM variety v JOIN crop c ON c.id = v.crop_id`+where, f.VisibleOnly, like).Scan(
		&out.Counts.All, &out.Counts.Rice, &out.Counts.Vegetable, &out.Counts.Fruit); err != nil {
		return out, fmt.Errorf("catalog: đếm giống: %w", err)
	}
	out.Total = out.Counts.All
	if group != nil {
		out.Total = map[string]int{"rice": out.Counts.Rice, "vegetable": out.Counts.Vegetable, "fruit": out.Counts.Fruit}[*group]
	}
	limit := size
	if limit == 0 {
		limit = out.Total
		out.PageSize = out.Total
	}
	rows, err := r.pool.Query(ctx, varietySelect+where+`
  AND ($3::text IS NULL OR c.crop_group = $3)
ORDER BY c.name, v.name
LIMIT $4 OFFSET $5`, f.VisibleOnly, like, group, limit, (pg-1)*max(size, 1))
	if err != nil {
		return out, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Variety, error) { return scanVariety(row) })
	if err != nil {
		return out, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}

func (s *service) VarietiesByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Variety, error) {
	out := map[uuid.UUID]api.Variety{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.repo.pool.Query(ctx, varietySelect+` WHERE v.id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Variety, error) { return scanVariety(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	for _, v := range items {
		out[v.Id] = v
	}
	return out, nil
}
