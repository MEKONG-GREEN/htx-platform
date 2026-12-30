package catalog

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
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

// MachineTypeFilter là bộ lọc loại máy. Domain: chỉ loại máy của lĩnh vực đó; Domain livestock thì bỏ qua CropGroup.
// CropGroup: chỉ loại máy Trồng trọt áp dụng cho nhóm cây đó hoặc Mọi cây (AC-02). Không có cả hai: mọi lĩnh vực.
type MachineTypeFilter struct {
	Domain      *api.MachineDomain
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
	kgPerUnit  *string
	clearKg    bool
}

// checkMaterial kiểm vật tư (FN-03 B2, ngoại lệ): thiếu đơn vị, giá âm hoặc không phải số thì chặn. Không có
// ngưỡng "giá quá thấp" (BRD v1.4 bỏ các ngưỡng cảnh báo).
func checkMaterial(in api.MaterialInput) (materialValues, error) {
	var fe fieldErrors
	v := materialValues{name: cleanName(in.Name), unit: cleanName(in.Unit), group: in.Group, minStock: in.MinStock,
		kgPerUnit: in.KgPerUnit, clearKg: in.ClearKgPerUnit != nil && *in.ClearKgPerUnit}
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
	kg, ok := parseQuantity(in.KgPerUnit)
	switch {
	case !ok || kg != nil && kg.Sign() <= 0:
		fe.add("kgPerUnit", "Số kg mỗi đơn vị phải lớn hơn 0")
	case kg != nil && strings.EqualFold(v.unit, "kg") && kg.Cmp(big.NewRat(1, 1)) != 0:
		fe.add("kgPerUnit", "Đơn vị tính đã là kg thì để trống ô này")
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
	domain   api.MachineDomain
	stage    api.FarmingStage
	allCrops bool
	groups   []string
	workUnit api.WorkUnit
}

// checkMachineType kiểm loại máy (FN-03 B3): lĩnh vực bắt buộc. Máy Trồng trọt áp dụng cho một hoặc nhiều nhóm cây,
// hoặc Mọi cây; máy Chăn nuôi không chọn nhóm cây (lưu Mọi cây false, nhóm rỗng).
func (s *service) checkMachineType(ctx context.Context, in api.MachineTypeInput) (machineTypeValues, error) {
	var fe fieldErrors
	v := machineTypeValues{name: cleanName(in.Name), domain: in.Domain, stage: in.FarmingStage, allCrops: in.AllCrops,
		workUnit: in.WorkUnit, groups: []string{}}
	if v.name == "" {
		fe.add("name", "Nhập tên loại máy")
	}
	if !in.Domain.Valid() {
		fe.add("domain", "Chọn lĩnh vực Trồng trọt hoặc Chăn nuôi")
	}
	if !in.FarmingStage.Valid() {
		fe.add("farmingStage", "Chọn khâu canh tác")
	}
	if !in.WorkUnit.Valid() {
		fe.add("workUnit", "Chọn đơn vị đo công việc")
	}
	// Máy Chăn nuôi không có nhóm cây: chỉ bỏ qua phần kiểm nhóm cây.
	if in.Domain == api.MachineDomainLivestock {
		v.allCrops = false
		return v, fe.err()
	}
	seen := map[string]bool{}
	for _, g := range in.CropGroups {
		if !seen[g] && !in.AllCrops {
			seen[g] = true
			v.groups = append(v.groups, g)
		}
	}
	unknown, err := s.repo.unknownGroups(ctx, v.groups)
	if err != nil {
		return v, err
	}
	if len(unknown) > 0 {
		fe.add("cropGroups", "Nhóm cây không hợp lệ")
	}
	if !in.AllCrops && len(v.groups) == 0 {
		fe.add("cropGroups", "Chọn ít nhất một nhóm cây hoặc Mọi cây")
	}
	return v, fe.err()
}

func (s *service) CreateMachineType(ctx context.Context, actor uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
	v, err := s.checkMachineType(ctx, in)
	if err != nil {
		return api.MachineType{}, err
	}
	return s.repo.saveMachineType(ctx, actor, nil, v, s.now())
}

func (s *service) UpdateMachineType(ctx context.Context, actor, id uuid.UUID, in api.MachineTypeInput) (api.MachineType, error) {
	v, err := s.checkMachineType(ctx, in)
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

// Vật tư, loại máy đã có dữ liệu sử dụng (quy trình, nhật ký, phiếu kho, kiểm kê, thẻ kho, phiếu dịch vụ, lượt dùng
// máy) thì không đổi lĩnh vực. Mọi bảng lịch sử có khóa ngoại tới material/machine_type đều phải có ở đây;
// stock_min_override là cấu hình tồn tối thiểu, không phải lịch sử, nên không tính. Danh mục là dữ liệu chung của nền
// tảng nên kiểm mọi HTX.
const (
	materialInUseSQL = `
SELECT EXISTS (SELECT 1 FROM process_step_material WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM diary_material WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM stock_receipt_line WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM stock_issue_line WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM stocktake_line WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM stock_movement WHERE material_id = $1)
    OR EXISTS (SELECT 1 FROM service_ticket WHERE material_id = $1)`
	machineTypeInUseSQL = `
SELECT EXISTS (SELECT 1 FROM process_step WHERE machine_type_id = $1)
    OR EXISTS (SELECT 1 FROM diary_step WHERE machine_type_id = $1)
    OR EXISTS (SELECT 1 FROM machine_usage WHERE machine_type_id = $1)
    OR EXISTS (SELECT 1 FROM service_ticket WHERE machine_type_id = $1)`

	materialInUseMessage = "Vật tư đã có dữ liệu sử dụng (quy trình, nhật ký, phiếu kho, phiếu dịch vụ…) nên không đổi sang nhóm của " +
		"lĩnh vực khác. Hãy ẩn vật tư này rồi tạo vật tư mới"
	machineTypeInUseMessage = "Loại máy đã có dữ liệu sử dụng (quy trình, nhật ký, lượt dùng máy, phiếu dịch vụ…) nên không đổi lĩnh " +
		"vực được. Hãy ẩn loại máy này rồi tạo loại máy mới"
)

// lockRow khóa dòng danh mục (FOR UPDATE chặn bảng khác thêm khóa ngoại trỏ tới dòng này và chặn lượt sửa đồng thời
// cho tới khi transaction xong). Gọi trước khi đọc bản trước khi sửa để bản đó và bước kiểm đang dùng nhất quán.
func lockRow(ctx context.Context, tx pgx.Tx, lockSQL string, id uuid.UUID) error {
	var locked uuid.UUID
	if err := tx.QueryRow(ctx, lockSQL, id).Scan(&locked); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		return fmt.Errorf("catalog: khóa mục danh mục: %w", err)
	}
	return nil
}

// rejectIfUsed trả VALIDATION_FAILED ở trường path nếu mục đã được dùng (FN-03: đổi lĩnh vực của mục đã dùng thì ẩn và
// tạo mục mới). Người gọi phải khóa dòng bằng lockRow trước.
func rejectIfUsed(ctx context.Context, tx pgx.Tx, inUseSQL string, id uuid.UUID, path, message string) error {
	var inUse bool
	if err := tx.QueryRow(ctx, inUseSQL, id).Scan(&inUse); err != nil {
		return fmt.Errorf("catalog: kiểm mục danh mục đang dùng: %w", err)
	}
	if inUse {
		return invalidField(path, message)
	}
	return nil
}

const materialSelect = `
SELECT id, name, material_group, unit, reference_price::text, min_stock::text, kg_per_unit::text, hidden, updated_at FROM material`

var hideMaterial = hideSpec[api.Material]{update: `UPDATE material` + hideUpdate, entity: "material", get: getMaterial}

func scanMaterial(row pgx.Row) (api.Material, error) {
	var m api.Material
	err := row.Scan(&m.Id, &m.Name, &m.Group, &m.Unit, &m.ReferencePrice, &m.MinStock, &m.KgPerUnit, &m.Hidden, &m.UpdatedAt)
	if m.MinStock != nil {
		t := trimZeros(*m.MinStock)
		m.MinStock = &t
	}
	if m.KgPerUnit != nil {
		t := trimZeros(*m.KgPerUnit)
		m.KgPerUnit = &t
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

// rejectDuplicateMaterial chặn vật tư trùng tên, nhóm và đơn vị tính với vật tư khác, kể cả vật tư đang ẩn; không phân
// biệt hoa thường và kiểu gõ dấu (dựng sẵn hay tổ hợp). Dữ liệu cũ có thể đã trùng nên không đặt ràng buộc duy nhất trong DB: khóa theo tên để hai lượt lưu
// cùng lúc không lọt; dòng trùng cũ vẫn sửa được giá, mức nhắc vì chỉ kiểm khi đổi một trong ba ô.
func rejectDuplicateMaterial(ctx context.Context, tx pgx.Tx, id uuid.UUID, v materialValues) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('catalog.material'), hashtext(lower(normalize($1::text, NFC))))`, v.name); err != nil {
		return fmt.Errorf("catalog: khóa tên vật tư: %w", err)
	}
	var hidden bool
	err := tx.QueryRow(ctx, `
SELECT hidden FROM material
WHERE lower(normalize(name, NFC)) = lower(normalize($1::text, NFC)) AND material_group = $2
  AND lower(normalize(unit, NFC)) = lower(normalize($3::text, NFC)) AND id <> $4
ORDER BY hidden LIMIT 1`, v.name, string(v.group), v.unit, id).Scan(&hidden)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return nil
	case err != nil:
		return fmt.Errorf("catalog: kiểm vật tư trùng: %w", err)
	case hidden:
		return invalidField("name", fmt.Sprintf("Vật tư %s (%s) đã có và đang ẩn, hãy hiện lại vật tư đó", v.name, v.unit))
	}
	return invalidField("name", fmt.Sprintf("Vật tư %s (%s) đã có trong nhóm này", v.name, v.unit))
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
			if err := rejectDuplicateMaterial(ctx, tx, mid, v); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO material (id, name, material_group, unit, reference_price, min_stock, kg_per_unit, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6::numeric, $7::numeric, $8, $9, $8, $9)`,
				mid, v.name, string(v.group), v.unit, v.price, v.minStock, v.kgPerUnit, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo vật tư: %w", err)
			}
		} else {
			mid = *id
			if err := lockRow(ctx, tx, `SELECT id FROM material WHERE id = $1 FOR UPDATE`, mid); err != nil {
				return err
			}
			b, err := getMaterial(ctx, tx, mid)
			if err != nil {
				return err
			}
			before = &b
			if b.Name != v.name || b.Group != v.group || b.Unit != v.unit {
				if err := rejectDuplicateMaterial(ctx, tx, mid, v); err != nil {
					return err
				}
			}
			// Trang Admin mở từ trước khi có ô này không gửi số kg: giữ số đang lưu, không xóa mà người dùng không biết.
			if v.kgPerUnit == nil && !v.clearKg && b.Unit == v.unit && b.Group == v.group {
				v.kgPerUnit = b.KgPerUnit
			}
			if materialGroupLosesDomain(b.Group, v.group) {
				if err := rejectIfUsed(ctx, tx, materialInUseSQL, mid, "group", materialInUseMessage); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
UPDATE material SET name = $2, material_group = $3, unit = $4, reference_price = $5, min_stock = $6::numeric,
                    kg_per_unit = $7::numeric, updated_by = $8, updated_at = $9
WHERE id = $1`, mid, v.name, string(v.group), v.unit, v.price, v.minStock, v.kgPerUnit, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa vật tư: %w", err)
			}
		}
		var err error
		if out, err = getMaterial(ctx, tx, mid); err != nil {
			return err
		}
		if before == nil {
			if err := recordKg(ctx, tx, nil, out, now); err != nil {
				return err
			}
			return audit(ctx, tx, actor, "material.create", "material", mid, nil, out, now)
		}
		if err := recordKg(ctx, tx, before, out, now); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "material.update", "material", mid, *before, out, now)
	})
	return out, err
}

// recordKg ghi mốc mới của số kg mỗi đơn vị khi số đó hoặc đơn vị tính đổi, để báo cáo giữ số cũ cho nhật ký đã ghi.
func recordKg(ctx context.Context, tx pgx.Tx, before *api.Material, after api.Material, now time.Time) error {
	if before == nil && after.KgPerUnit == nil {
		return nil
	}
	if before != nil && before.Unit == after.Unit && sameKg(before.KgPerUnit, after.KgPerUnit) {
		return nil
	}
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("catalog: tạo id: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO material_kg_history (id, material_id, unit, kg_per_unit, effective_from) VALUES ($1, $2, $3, $4::numeric, $5)`,
		id, after.Id, after.Unit, after.KgPerUnit, now); err != nil {
		return fmt.Errorf("catalog: lưu lịch sử số kg mỗi đơn vị: %w", err)
	}
	return nil
}

// sameKg so hai số đọc từ cùng một cột nên cùng cách viết.
func sameKg(a, b *api.Quantity) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (r *repository) listMaterials(ctx context.Context, f MaterialFilter, pg, size int) (api.MaterialList, error) {
	out := api.MaterialList{Items: []api.Material{}, Page: pg, PageSize: size}
	var group *string
	if f.Group != nil {
		g := string(*f.Group)
		group = &g
	}
	const where = `
WHERE (NOT $1 OR NOT hidden) AND ($2 = '' OR search_fold(name) LIKE search_fold($2)) AND ($3::text IS NULL OR material_group = $3)`
	args := []any{f.VisibleOnly, likePattern(f.Q), group}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM material`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm vật tư: %w", err)
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, materialSelect+where+`
ORDER BY array_position(ARRAY['fertilizer','pesticide','seed','fuel','collection','feed','vet_medicine'], material_group), name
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
SELECT id, name, domain, farming_stage, all_crops, crop_groups, work_unit, hidden, updated_at FROM machine_type`

var hideMachineType = hideSpec[api.MachineType]{update: `UPDATE machine_type` + hideUpdate, entity: "machine_type", get: getMachineType}

func scanMachineType(row pgx.Row) (api.MachineType, error) {
	var m api.MachineType
	var groups []string
	err := row.Scan(&m.Id, &m.Name, &m.Domain, &m.FarmingStage, &m.AllCrops, &groups, &m.WorkUnit, &m.Hidden, &m.UpdatedAt)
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
		// Kiểm lại nhóm cây trong transaction: nhóm có thể vừa bị xóa sau bước kiểm ở service.
		if err := lockCropGroups(ctx, tx, v.groups); err != nil {
			return err
		}
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			mid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO machine_type (id, name, domain, farming_stage, all_crops, crop_groups, work_unit, created_by, created_at,
                          updated_by, updated_at)
VALUES ($1, $2, $9, $3, $4, $5, $6, $7, $8, $7, $8)`,
				mid, v.name, string(v.stage), v.allCrops, v.groups, string(v.workUnit), actor, now, string(v.domain)); err != nil {
				return fmt.Errorf("catalog: tạo loại máy: %w", err)
			}
		} else {
			mid = *id
			if err := lockRow(ctx, tx, `SELECT id FROM machine_type WHERE id = $1 FOR UPDATE`, mid); err != nil {
				return err
			}
			b, err := getMachineType(ctx, tx, mid)
			if err != nil {
				return err
			}
			before = &b
			if b.Domain != v.domain {
				if err := rejectIfUsed(ctx, tx, machineTypeInUseSQL, mid, "domain", machineTypeInUseMessage); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `
UPDATE machine_type SET name = $2, domain = $9, farming_stage = $3, all_crops = $4, crop_groups = $5, work_unit = $6,
                        updated_by = $7, updated_at = $8
WHERE id = $1`, mid, v.name, string(v.stage), v.allCrops, v.groups, string(v.workUnit), actor, now, string(v.domain)); err != nil {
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
	out := api.MachineTypeList{Items: []api.MachineType{}, Page: pg, PageSize: size, Counts: &api.MachineTypeCounts{}}
	var group, domain *string
	if f.Domain != nil {
		d := string(*f.Domain)
		domain = &d
	}
	// Máy Chăn nuôi không có nhóm cây: lọc theo nhóm chỉ áp dụng khi không chọn lĩnh vực Chăn nuôi.
	if f.CropGroup != nil && (f.Domain == nil || *f.Domain == api.MachineDomainCrop) {
		g := string(*f.CropGroup)
		group = &g
	}
	// $3, $4 lọc lĩnh vực, nhóm cây; phần đếm theo lĩnh vực chỉ dùng $1, $2 (tab lọc lĩnh vực của Admin).
	const base = `
WHERE (NOT $1 OR NOT hidden) AND ($2 = '' OR search_fold(name) LIKE search_fold($2))`
	const where = base + `
  AND ($3::text IS NULL OR domain = $3)
  AND ($4::text IS NULL OR (domain = 'crop' AND (all_crops OR $4 = ANY (crop_groups))))`
	if err := r.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE domain = 'crop'), count(*) FILTER (WHERE domain = 'livestock') FROM machine_type`+base,
		f.VisibleOnly, likePattern(f.Q)).Scan(&out.Counts.Crop, &out.Counts.Livestock); err != nil {
		return out, fmt.Errorf("catalog: đếm loại máy: %w", err)
	}
	args := []any{f.VisibleOnly, likePattern(f.Q), domain, group}
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM machine_type`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm loại máy: %w", err)
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, machineTypeSelect+where+`
ORDER BY array_position(ARRAY['land_prep','planting','care_spraying','irrigation','harvest','post_harvest'], farming_stage), name
LIMIT $5 OFFSET $6`, append(args, limit, (pg-1)*max(size, 1))...)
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
