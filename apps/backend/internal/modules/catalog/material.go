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

// FN-03 Danh mục vật tư, loại máy.

// MaterialFilter là bộ lọc vật tư. VisibleOnly: chỉ vật tư đang hiện, trả mọi dòng (route công khai).
type MaterialFilter struct {
	Group       *api.MaterialGroup
	Q           *string
	Page        *int
	PageSize    *int
	VisibleOnly bool
}

// MachineTypeFilter là bộ lọc loại máy. CropGroup: chỉ loại máy áp dụng cho nhóm cây đó hoặc Mọi cây (AC-02).
type MachineTypeFilter struct {
	CropGroup   *api.CropGroup
	Q           *string
	Page        *int
	PageSize    *int
	VisibleOnly bool
}

type materialValues struct {
	name, unit string
	group      api.MaterialGroup
	price      *int64
	minStock   *string
}

// checkMaterial kiểm vật tư (FN-03 B2, ngoại lệ): thiếu đơn vị, giá âm hoặc không phải số thì chặn. Không có
// ngưỡng "giá quá thấp" (BRD v1.4 bỏ các ngưỡng cảnh báo).
func checkMaterial(in api.MaterialInput) (materialValues, error) {
	var fe fieldErrors
	v := materialValues{name: cleanName(in.Name), unit: cleanName(in.Unit), group: in.Group, minStock: in.MinStock}
	if v.name == "" {
		fe.add("name", "Nhập tên vật tư")
	}
	if !in.Group.Valid() {
		fe.add("group", "Chọn nhóm vật tư")
	}
	if v.unit == "" {
		fe.add("unit", "Chọn đơn vị tính")
	}
	price, ok := parseMoney(in.ReferencePrice)
	if !ok {
		fe.add("referencePrice", "Giá phải là số nguyên đồng, không âm")
	}
	v.price = price
	if _, ok := parseQuantity(in.MinStock); !ok {
		fe.add("minStock", "Mức nhắc phải là số không âm")
	}
	return v, fe.err()
}

func (s *service) CreateMaterial(ctx context.Context, actor uuid.UUID, in api.MaterialInput) (api.Material, error) {
	v, err := checkMaterial(in)
	if err != nil {
		return api.Material{}, err
	}
	return s.repo.saveMaterial(ctx, actor, nil, v, s.now())
}

func (s *service) UpdateMaterial(ctx context.Context, actor, id uuid.UUID, in api.MaterialInput) (api.Material, error) {
	v, err := checkMaterial(in)
	if err != nil {
		return api.Material{}, err
	}
	return s.repo.saveMaterial(ctx, actor, &id, v, s.now())
}

func (s *service) SetMaterialHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Material, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideMaterial)
}

func (s *service) ListMaterials(ctx context.Context, f MaterialFilter) (api.MaterialList, error) {
	pg, size := page(f.Page, f.PageSize)
	if f.VisibleOnly {
		pg, size = 1, 0
	}
	return s.repo.listMaterials(ctx, f, pg, size)
}

// MaterialsByID trả vật tư theo id, kể cả vật tư đã ẩn (phiếu kho cũ vẫn hiện tên, FN-03 BR-01). Id không có thì bỏ qua.
func (s *service) MaterialsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]api.Material, error) {
	out := map[uuid.UUID]api.Material{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.repo.pool.Query(ctx, materialSelect+` WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc vật tư: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		m, err := scanMaterial(rows)
		if err != nil {
			return nil, fmt.Errorf("catalog: đọc vật tư: %w", err)
		}
		out[m.Id] = m
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: đọc vật tư: %w", err)
	}
	return out, nil
}

type machineTypeValues struct {
	name     string
	stage    api.FarmingStage
	allCrops bool
	groups   []string
	workUnit api.WorkUnit
}

// checkMachineType kiểm loại máy (FN-03 B3): nhóm cây áp dụng một hoặc nhiều, hoặc Mọi cây.
func checkMachineType(in api.MachineTypeInput) (machineTypeValues, error) {
	var fe fieldErrors
	v := machineTypeValues{name: cleanName(in.Name), stage: in.FarmingStage, allCrops: in.AllCrops, workUnit: in.WorkUnit, groups: []string{}}
	if v.name == "" {
		fe.add("name", "Nhập tên loại máy")
	}
	if !in.FarmingStage.Valid() {
		fe.add("farmingStage", "Chọn khâu canh tác")
	}
	if !in.WorkUnit.Valid() {
		fe.add("workUnit", "Chọn đơn vị đo công việc")
	}
	seen := map[api.CropGroup]bool{}
	for _, g := range in.CropGroups {
		if !g.Valid() {
			fe.add("cropGroups", "Nhóm cây không hợp lệ")
			break
		}
		if !seen[g] && !in.AllCrops {
			seen[g] = true
			v.groups = append(v.groups, string(g))
		}
	}
	if !in.AllCrops && len(v.groups) == 0 {
		fe.add("cropGroups", "Chọn ít nhất một nhóm cây hoặc Mọi cây")
	}
	return v, fe.err()
}

func (s *service) CreateMachineType(ctx context.Context, actor uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
	v, err := checkMachineType(in)
	if err != nil {
		return api.MachineType{}, err
	}
	return s.repo.saveMachineType(ctx, actor, nil, v, s.now())
}

func (s *service) UpdateMachineType(ctx context.Context, actor, id uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
	v, err := checkMachineType(in)
	if err != nil {
		return api.MachineType{}, err
	}
	return s.repo.saveMachineType(ctx, actor, &id, v, s.now())
}

func (s *service) SetMachineTypeHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.MachineType, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideMachineType)
}

func (s *service) ListMachineTypes(ctx context.Context, f MachineTypeFilter) (api.MachineTypeList, error) {
	pg, size := page(f.Page, f.PageSize)
	if f.VisibleOnly {
		pg, size = 1, 0
	}
	return s.repo.listMachineTypes(ctx, f, pg, size)
}

// --- repository: vật tư ---

const materialSelect = `
SELECT id, name, material_group, unit, reference_price::text, min_stock::text, hidden, updated_at FROM material`

var hideMaterial = hideSpec[api.Material]{update: `UPDATE material` + hideUpdate, entity: "material", get: getMaterial}

func scanMaterial(row pgx.Row) (api.Material, error) {
	var m api.Material
	err := row.Scan(&m.Id, &m.Name, &m.Group, &m.Unit, &m.ReferencePrice, &m.MinStock, &m.Hidden, &m.UpdatedAt)
	if m.MinStock != nil {
		t := trimZeros(*m.MinStock)
		m.MinStock = &t
	}
	return m, err
}

func getMaterial(ctx context.Context, q pgx.Tx, id uuid.UUID) (api.Material, error) {
	m, err := scanMaterial(q.QueryRow(ctx, materialSelect+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return m, errNotFound
	}
	if err != nil {
		return m, fmt.Errorf("catalog: đọc vật tư: %w", err)
	}
	return m, nil
}

func (r *repository) saveMaterial(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v materialValues, now time.Time) (api.Material, error) {
	var out api.Material
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.Material
		var mid uuid.UUID
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			mid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO material (id, name, material_group, unit, reference_price, min_stock, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6::numeric, $7, $8, $7, $8)`,
				mid, v.name, string(v.group), v.unit, v.price, v.minStock, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo vật tư: %w", err)
			}
		} else {
			mid = *id
			b, err := getMaterial(ctx, tx, mid)
			if err != nil {
				return err
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE material SET name = $2, material_group = $3, unit = $4, reference_price = $5, min_stock = $6::numeric,
                    updated_by = $7, updated_at = $8
WHERE id = $1`, mid, v.name, string(v.group), v.unit, v.price, v.minStock, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa vật tư: %w", err)
			}
		}
		var err error
		if out, err = getMaterial(ctx, tx, mid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "material.create", "material", mid, nil, out, now)
		}
		return audit(ctx, tx, actor, "material.update", "material", mid, *before, out, now)
	})
	return out, err
}

func (r *repository) listMaterials(ctx context.Context, f MaterialFilter, pg, size int) (api.MaterialList, error) {
	out := api.MaterialList{Items: []api.Material{}, Page: pg, PageSize: size}
	var group *string
	if f.Group != nil {
		g := string(*f.Group)
		group = &g
	}
	const where = `
WHERE (NOT $1 OR NOT hidden) AND ($2 = '' OR name ILIKE $2) AND ($3::text IS NULL OR material_group = $3)`
	args := []any{f.VisibleOnly, likePattern(f.Q), group}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM material`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm vật tư: %w", err)
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, materialSelect+where+`
ORDER BY array_position(ARRAY['fertilizer','pesticide','seed','fuel','collection'], material_group), name
LIMIT $4 OFFSET $5`, append(args, limit, (pg-1)*max(size, 1))...)
	if err != nil {
		return out, fmt.Errorf("catalog: đọc vật tư: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Material, error) { return scanMaterial(row) })
	if err != nil {
		return out, fmt.Errorf("catalog: đọc vật tư: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}

// --- repository: loại máy ---

const machineTypeSelect = `
SELECT id, name, farming_stage, all_crops, crop_groups, work_unit, hidden, updated_at FROM machine_type`

var hideMachineType = hideSpec[api.MachineType]{update: `UPDATE machine_type` + hideUpdate, entity: "machine_type", get: getMachineType}

func scanMachineType(row pgx.Row) (api.MachineType, error) {
	var m api.MachineType
	var groups []string
	err := row.Scan(&m.Id, &m.Name, &m.FarmingStage, &m.AllCrops, &groups, &m.WorkUnit, &m.Hidden, &m.UpdatedAt)
	m.CropGroups = make([]api.CropGroup, 0, len(groups))
	for _, g := range groups {
		m.CropGroups = append(m.CropGroups, api.CropGroup(g))
	}
	return m, err
}

func getMachineType(ctx context.Context, q pgx.Tx, id uuid.UUID) (api.MachineType, error) {
	m, err := scanMachineType(q.QueryRow(ctx, machineTypeSelect+` WHERE id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return m, errNotFound
	}
	if err != nil {
		return m, fmt.Errorf("catalog: đọc loại máy: %w", err)
	}
	return m, nil
}

func (r *repository) saveMachineType(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v machineTypeValues, now time.Time) (api.MachineType, error) {
	var out api.MachineType
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.MachineType
		var mid uuid.UUID
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			mid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO machine_type (id, name, farming_stage, all_crops, crop_groups, work_unit, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8)`,
				mid, v.name, string(v.stage), v.allCrops, v.groups, string(v.workUnit), actor, now); err != nil {
				return fmt.Errorf("catalog: tạo loại máy: %w", err)
			}
		} else {
			mid = *id
			b, err := getMachineType(ctx, tx, mid)
			if err != nil {
				return err
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE machine_type SET name = $2, farming_stage = $3, all_crops = $4, crop_groups = $5, work_unit = $6,
                        updated_by = $7, updated_at = $8
WHERE id = $1`, mid, v.name, string(v.stage), v.allCrops, v.groups, string(v.workUnit), actor, now); err != nil {
				return fmt.Errorf("catalog: sửa loại máy: %w", err)
			}
		}
		var err error
		if out, err = getMachineType(ctx, tx, mid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "machine_type.create", "machine_type", mid, nil, out, now)
		}
		return audit(ctx, tx, actor, "machine_type.update", "machine_type", mid, *before, out, now)
	})
	return out, err
}

func (r *repository) listMachineTypes(ctx context.Context, f MachineTypeFilter, pg, size int) (api.MachineTypeList, error) {
	out := api.MachineTypeList{Items: []api.MachineType{}, Page: pg, PageSize: size}
	var group *string
	if f.CropGroup != nil {
		g := string(*f.CropGroup)
		group = &g
	}
	const where = `
WHERE (NOT $1 OR NOT hidden) AND ($2 = '' OR name ILIKE $2) AND ($3::text IS NULL OR all_crops OR $3 = ANY (crop_groups))`
	args := []any{f.VisibleOnly, likePattern(f.Q), group}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM machine_type`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm loại máy: %w", err)
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, machineTypeSelect+where+`
ORDER BY array_position(ARRAY['land_prep','planting','care_spraying','irrigation','harvest','post_harvest'], farming_stage), name
LIMIT $4 OFFSET $5`, append(args, limit, (pg-1)*max(size, 1))...)
	if err != nil {
		return out, fmt.Errorf("catalog: đọc loại máy: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.MachineType, error) { return scanMachineType(row) })
	if err != nil {
		return out, fmt.Errorf("catalog: đọc loại máy: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}
