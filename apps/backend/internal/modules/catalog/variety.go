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
// mọi dòng, không phân trang. CropID: chỉ giống của cây đó (cột phải màn Admin khi chọn một cây).
type VarietyFilter struct {
	CropGroup   *api.CropGroup
	CropID      *uuid.UUID
	Q           *string
	Page        *int
	PageSize    *int
	VisibleOnly bool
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
		switch msg := strawGroupMismatch(group, in.StrawTonPerHa); {
		case msg != "":
			fe.add("strawTonPerHa", msg)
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

// strawGroupMismatch trả câu lỗi khi hệ số rơm không hợp nhóm cây (BR-03: lúa bắt buộc, cây khác không nhận); hợp thì
// trả rỗng.
func strawGroupMismatch(group api.CropGroup, straw *string) string {
	switch {
	case group == api.CropGroupRice && straw == nil:
		return "Chưa nhập hệ số rơm"
	case group != api.CropGroupRice && straw != nil:
		return "Hệ số rơm chỉ dùng cho lúa"
	}
	return ""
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
		if err := lockVarietyCrop(ctx, tx, v); err != nil {
			return err
		}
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

// lockVarietyCrop khóa dòng cây của giống (FOR SHARE, chặn đổi nhóm hoặc xóa cây đến hết transaction) rồi kiểm lại
// nhóm cây với hệ số rơm: bước kiểm trước transaction có thể đã đọc nhóm cũ.
func lockVarietyCrop(ctx context.Context, tx pgx.Tx, v varietyValues) error {
	var group api.CropGroup
	err := tx.QueryRow(ctx, `SELECT crop_group FROM crop WHERE id = $1 FOR SHARE`, v.cropID).Scan(&group)
	if errors.Is(err, pgx.ErrNoRows) {
		return invalidField("cropId", "Chọn cây trồng")
	}
	if err != nil {
		return fmt.Errorf("catalog: khóa cây trồng của giống: %w", err)
	}
	if msg := strawGroupMismatch(group, v.straw); msg != "" {
		return invalidField("strawTonPerHa", msg)
	}
	return nil
}

func (r *repository) listVarieties(ctx context.Context, f VarietyFilter, pg, size int) (api.VarietyList, error) {
	out := api.VarietyList{Items: []api.Variety{}, Page: pg, PageSize: size}
	like := likePattern(f.Q)
	var group *string
	if f.CropGroup != nil {
		g := string(*f.CropGroup)
		group = &g
	}
	// counts chỉ theo $1, $2 (tab nhóm cây vẫn đếm đủ); total theo cả nhóm ($3) và cây ($4).
	const where = `
WHERE (NOT $1 OR (NOT v.hidden AND NOT c.hidden))
  AND ($2 = '' OR search_fold(v.name) LIKE search_fold($2) OR search_fold(c.name) LIKE search_fold($2))`
	const narrow = `($3::text IS NULL OR c.crop_group = $3) AND ($4::uuid IS NULL OR v.crop_id = $4)`
	args := []any{f.VisibleOnly, like, group, f.CropID}
	if err := r.pool.QueryRow(ctx, `
SELECT COALESCE(sum(n), 0)::int, COALESCE(jsonb_object_agg(g, n), '{}'), COALESCE(sum(m), 0)::int
FROM (SELECT c.crop_group AS g, count(*) AS n, count(*) FILTER (WHERE `+narrow+`) AS m
      FROM variety v JOIN crop c ON c.id = v.crop_id`+where+`
      GROUP BY c.crop_group) t`, args...).Scan(&out.Counts.All, &out.Counts.Groups, &out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm giống: %w", err)
	}
	limit := size
	if limit == 0 {
		limit = out.Total
		out.PageSize = out.Total
	}
	rows, err := r.pool.Query(ctx, varietySelect+where+`
  AND `+narrow+`
ORDER BY c.name, v.name
LIMIT $5 OFFSET $6`, append(args, limit, (pg-1)*max(size, 1))...)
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
