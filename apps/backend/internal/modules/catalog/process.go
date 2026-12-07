package catalog

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// FN-05 Danh mục quy trình canh tác có phiên bản.

// ProcessFilter là bộ lọc quy trình. Public: chỉ quy trình Đang dùng, số bước tính trên bản đã phát hành, trả mọi
// dòng (AC-02).
type ProcessFilter struct {
	Status   *api.ProcessStatus
	Q        *string
	CropID   *uuid.UUID
	Page     *int
	PageSize *int
	Public   bool
}

func (s *service) ListProcesses(ctx context.Context, f ProcessFilter) (api.ProcessList, error) {
	pg, size := page(f.Page, f.PageSize)
	if f.Public {
		active := api.ProcessStatusActive
		f.Status = &active
		pg, size = 1, 0
	}
	return s.repo.listProcesses(ctx, f, pg, size)
}

func (s *service) CreateProcess(ctx context.Context, actor uuid.UUID, in api.CreateProcess) (api.ProcessDetail, error) {
	var fe fieldErrors
	code := strings.ToUpper(strings.Join(strings.Fields(in.Code), ""))
	if code == "" {
		fe.add("code", "Nhập mã quy trình")
	}
	_, found, err := s.repo.cropGroup(ctx, in.CropId)
	if err != nil {
		return api.ProcessDetail{}, err
	}
	if !found {
		fe.add("cropId", "Chọn cây trồng")
	}
	if in.VarietyId != nil {
		cropOf, ok, err := s.repo.varietyCrop(ctx, *in.VarietyId)
		if err != nil {
			return api.ProcessDetail{}, err
		}
		if !ok || cropOf != in.CropId {
			fe.add("varietyId", "Giống không thuộc cây đã chọn")
		}
	}
	var stages []string
	for i, name := range in.Stages {
		n := cleanName(name)
		if n == "" {
			fe.add(fmt.Sprintf("stages[%d]", i), "Nhập tên giai đoạn")
		}
		stages = append(stages, n)
	}
	if len(stages) == 0 {
		fe.add("stages", "Thêm ít nhất một giai đoạn")
	}
	if err := fe.err(); err != nil {
		return api.ProcessDetail{}, err
	}
	id, err := s.repo.createProcess(ctx, actor, code, in.CropId, in.VarietyId, stages, s.now())
	if uniqueViolation(err, "process_code_key") {
		return api.ProcessDetail{}, invalidField("code", fmt.Sprintf("Mã quy trình %s đã có", code))
	}
	if err != nil {
		return api.ProcessDetail{}, err
	}
	return s.GetProcess(ctx, id, false)
}

// GetProcess trả nội dung bản mới nhất (Admin: kể cả bản nháp). publishedOnly: chỉ quy trình Đang dùng, bản mới
// nhất đã phát hành; khác thì NOT_FOUND (route công khai).
func (s *service) GetProcess(ctx context.Context, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, error) {
	var out api.ProcessDetail
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, err = loadProcess(ctx, tx, id, publishedOnly)
		return err
	})
	return out, err
}

// checkContent kiểm giai đoạn và bước (FN-05 B3, ngoại lệ): tên bước, ngày thứ số nguyên từ 0 (BR-04), hướng dẫn
// bắt buộc; loại máy, vật tư gợi ý phải có trong danh mục; định mức/ha lớn hơn 0.
func (s *service) checkContent(ctx context.Context, stages []api.ProcessStage) error {
	var fe fieldErrors
	if len(stages) == 0 {
		fe.add("stages", "Thêm ít nhất một giai đoạn")
	}
	var machineIDs, materialIDs []uuid.UUID
	for i, st := range stages {
		p := fmt.Sprintf("stages[%d]", i)
		if cleanName(st.Name) == "" {
			fe.add(p+".name", "Nhập tên giai đoạn")
		}
		for j, step := range st.Steps {
			sp := fmt.Sprintf("%s.steps[%d]", p, j)
			if cleanName(step.Name) == "" {
				fe.add(sp+".name", "Nhập tên bước")
			}
			if step.DayOffset < 0 {
				fe.add(sp+".dayOffset", "Ngày thứ phải từ 0 trở lên")
			}
			if strings.TrimSpace(step.Guide) == "" {
				fe.add(sp+".guide", "Cần hướng dẫn để HTX làm đúng")
			}
			if step.MachineTypeId != nil {
				machineIDs = append(machineIDs, *step.MachineTypeId)
			}
			seen := map[uuid.UUID]bool{}
			for k, m := range step.Materials {
				mp := fmt.Sprintf("%s.materials[%d]", sp, k)
				if seen[m.MaterialId] {
					fe.add(mp+".materialId", "Vật tư đã có trong bước này")
				}
				seen[m.MaterialId] = true
				materialIDs = append(materialIDs, m.MaterialId)
				if q, ok := parseQuantity(&m.QtyPerHa); !ok || q.Sign() <= 0 {
					fe.add(mp+".qtyPerHa", "Định mức/ha phải là số lớn hơn 0")
				}
			}
		}
	}
	missingMachines, missingMaterials, err := s.repo.missingRefs(ctx, machineIDs, materialIDs)
	if err != nil {
		return err
	}
	for i, st := range stages {
		for j, step := range st.Steps {
			sp := fmt.Sprintf("stages[%d].steps[%d]", i, j)
			if step.MachineTypeId != nil && missingMachines[*step.MachineTypeId] {
				fe.add(sp+".machineTypeId", "Chọn loại máy trong danh mục")
			}
			for k, m := range step.Materials {
				if missingMaterials[m.MaterialId] {
					fe.add(fmt.Sprintf("%s.materials[%d].materialId", sp, k), "Chọn vật tư trong danh mục")
				}
			}
		}
	}
	return fe.err()
}

// SaveProcessContent lưu nội dung: còn bản nháp thì sửa bản nháp; bản mới nhất đã phát hành thì tạo và phát hành
// bản N+1, kế hoạch đang chạy giữ bản cũ (BR-01, AC-01).
func (s *service) SaveProcessContent(ctx context.Context, actor, id uuid.UUID, in api.SaveProcessContent) (api.ProcessDetail, error) {
	if err := s.checkContent(ctx, in.Stages); err != nil {
		return api.ProcessDetail{}, err
	}
	now := s.now()
	var out api.ProcessDetail
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		before, err := lockProcess(ctx, tx, id)
		if err != nil {
			return err
		}
		if in.BaseVersion != before.Version {
			return errConflict
		}
		versionID := before.versionID
		if before.Published {
			if versionID, err = newVersion(ctx, tx, actor, id, before.Version+1, now); err != nil {
				return err
			}
		} else if _, err := tx.Exec(ctx, `DELETE FROM process_stage WHERE version_id = $1`, versionID); err != nil {
			return fmt.Errorf("catalog: xóa nội dung bản nháp: %w", err)
		}
		if err := insertContent(ctx, tx, versionID, in.Stages); err != nil {
			return err
		}
		if before.Published {
			if _, err := tx.Exec(ctx, `UPDATE process_version SET published_at = $2 WHERE id = $1`, versionID, now); err != nil {
				return fmt.Errorf("catalog: phát hành bản quy trình: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE process SET updated_by = $2, updated_at = $3 WHERE id = $1`, id, actor, now); err != nil {
			return fmt.Errorf("catalog: sửa quy trình: %w", err)
		}
		if out, err = loadProcess(ctx, tx, id, false); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "process.content", "process", id, before.ProcessDetail, out, now)
	})
	return out, err
}

// PublishProcess phát hành bản nháp, quy trình chuyển sang Đang dùng (AC-02).
func (s *service) PublishProcess(ctx context.Context, actor, id uuid.UUID) (api.ProcessDetail, error) {
	now := s.now()
	var out api.ProcessDetail
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		before, err := lockProcess(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Published {
			return errConflict
		}
		steps := 0
		for _, st := range before.Stages {
			steps += len(st.Steps)
		}
		if steps == 0 {
			return invalidField("stages", "Thêm ít nhất một bước trước khi phát hành")
		}
		if _, err := tx.Exec(ctx, `UPDATE process_version SET published_at = $2 WHERE id = $1`, before.versionID, now); err != nil {
			return fmt.Errorf("catalog: phát hành bản quy trình: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE process SET status = 'active', updated_by = $2, updated_at = $3 WHERE id = $1`, id, actor, now); err != nil {
			return fmt.Errorf("catalog: phát hành quy trình: %w", err)
		}
		if out, err = loadProcess(ctx, tx, id, false); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "process.publish", "process", id, before.ProcessDetail, out, now)
	})
	return out, err
}

// CloseProcess đóng quy trình: HTX không chọn được nữa; kế hoạch đã gắn giữ bản đã gắn.
func (s *service) CloseProcess(ctx context.Context, actor, id uuid.UUID) (api.ProcessDetail, error) {
	now := s.now()
	var out api.ProcessDetail
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		before, err := lockProcess(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Status == api.ProcessStatusClosed {
			out = before.ProcessDetail
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE process SET status = 'closed', updated_by = $2, updated_at = $3 WHERE id = $1`, id, actor, now); err != nil {
			return fmt.Errorf("catalog: đóng quy trình: %w", err)
		}
		if out, err = loadProcess(ctx, tx, id, false); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "process.close", "process", id, before.ProcessDetail, out, now)
	})
	return out, err
}

// --- repository ---

func (r *repository) varietyCrop(ctx context.Context, varietyID uuid.UUID) (uuid.UUID, bool, error) {
	var crop uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT crop_id FROM variety WHERE id = $1`, varietyID).Scan(&crop)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("catalog: đọc giống: %w", err)
	}
	return crop, true, nil
}

// missingRefs trả loại máy và vật tư không có trong danh mục.
func (r *repository) missingRefs(ctx context.Context, machineIDs, materialIDs []uuid.UUID) (machines, materials map[uuid.UUID]bool, err error) {
	machines, materials = map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, q := range []struct {
		sql string
		ids []uuid.UUID
		out map[uuid.UUID]bool
	}{
		{`SELECT x FROM unnest($1::uuid[]) x WHERE NOT EXISTS (SELECT 1 FROM machine_type m WHERE m.id = x)`, machineIDs, machines},
		{`SELECT x FROM unnest($1::uuid[]) x WHERE NOT EXISTS (SELECT 1 FROM material m WHERE m.id = x)`, materialIDs, materials},
	} {
		if len(q.ids) == 0 {
			continue
		}
		rows, err := r.pool.Query(ctx, q.sql, q.ids)
		if err != nil {
			return nil, nil, fmt.Errorf("catalog: kiểm danh mục của bước: %w", err)
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return nil, nil, fmt.Errorf("catalog: kiểm danh mục của bước: %w", err)
		}
		for _, id := range ids {
			q.out[id] = true
		}
	}
	return machines, materials, nil
}

func (r *repository) createProcess(ctx context.Context, actor uuid.UUID, code string, cropID uuid.UUID, varietyID *uuid.UUID, stages []string, now time.Time) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("catalog: tạo id: %w", err)
	}
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
INSERT INTO process (id, code, crop_id, variety_id, status, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, 'draft', $5, $6, $5, $6)`, id, code, cropID, varietyID, actor, now); err != nil {
			return fmt.Errorf("catalog: tạo quy trình: %w", err)
		}
		versionID, err := newVersion(ctx, tx, actor, id, 1, now)
		if err != nil {
			return err
		}
		content := make([]api.ProcessStage, 0, len(stages))
		for _, s := range stages {
			content = append(content, api.ProcessStage{Name: s})
		}
		if err := insertContent(ctx, tx, versionID, content); err != nil {
			return err
		}
		after, err := loadProcess(ctx, tx, id, false)
		if err != nil {
			return err
		}
		return audit(ctx, tx, actor, "process.create", "process", id, nil, after, now)
	})
	return id, err
}

func newVersion(ctx context.Context, tx pgx.Tx, actor, processID uuid.UUID, version int, now time.Time) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("catalog: tạo id: %w", err)
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO process_version (id, process_id, version, created_by, created_at) VALUES ($1, $2, $3, $4, $5)`,
		id, processID, version, actor, now); err != nil {
		return uuid.Nil, fmt.Errorf("catalog: tạo bản quy trình: %w", err)
	}
	return id, nil
}

// insertContent ghi giai đoạn, bước, vật tư gợi ý của một bản chưa phát hành. Bước đánh số liên tục theo thứ tự
// giai đoạn; xóa một bước thì các bước sau tự dời lên (FN-05 luồng phụ).
func insertContent(ctx context.Context, tx pgx.Tx, versionID uuid.UUID, stages []api.ProcessStage) error {
	pos := 0
	for i, st := range stages {
		stageID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("catalog: tạo id: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO process_stage (id, version_id, position, name) VALUES ($1, $2, $3, $4)`,
			stageID, versionID, i+1, cleanName(st.Name)); err != nil {
			return fmt.Errorf("catalog: ghi giai đoạn: %w", err)
		}
		for _, step := range st.Steps {
			pos++
			stepID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO process_step (id, version_id, stage_id, position, name, day_offset, machine_type_id, photo_required, guide)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, stepID, versionID, stageID, pos, cleanName(step.Name), step.DayOffset,
				step.MachineTypeId, step.PhotoRequired, strings.TrimSpace(step.Guide)); err != nil {
				return fmt.Errorf("catalog: ghi bước: %w", err)
			}
			for _, m := range step.Materials {
				if _, err := tx.Exec(ctx, `
INSERT INTO process_step_material (step_id, material_id, qty_per_ha) VALUES ($1, $2, $3::numeric)`, stepID, m.MaterialId, m.QtyPerHa); err != nil {
					return fmt.Errorf("catalog: ghi vật tư của bước: %w", err)
				}
			}
		}
	}
	return nil
}

// lockedProcess là quy trình đã khóa dòng kèm id của bản trả về.
type lockedProcess struct {
	api.ProcessDetail
	versionID uuid.UUID
}

func lockProcess(ctx context.Context, tx pgx.Tx, id uuid.UUID) (lockedProcess, error) {
	if err := tx.QueryRow(ctx, `SELECT id FROM process WHERE id = $1 FOR UPDATE`, id).Scan(&id); errors.Is(err, pgx.ErrNoRows) {
		return lockedProcess{}, errNotFound
	} else if err != nil {
		return lockedProcess{}, fmt.Errorf("catalog: khóa quy trình: %w", err)
	}
	d, vid, err := loadProcessVersion(ctx, tx, id, false)
	return lockedProcess{ProcessDetail: d, versionID: vid}, err
}

func loadProcess(ctx context.Context, tx pgx.Tx, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, error) {
	d, _, err := loadProcessVersion(ctx, tx, id, publishedOnly)
	return d, err
}

// loadProcessVersion đọc quy trình và nội dung bản mới nhất (publishedOnly: bản mới nhất đã phát hành của quy
// trình Đang dùng).
func loadProcessVersion(ctx context.Context, tx pgx.Tx, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, uuid.UUID, error) {
	var d api.ProcessDetail
	err := tx.QueryRow(ctx, `
SELECT p.id, p.code, p.crop_id, c.name, p.variety_id, v.name, p.status, p.updated_at
FROM process p JOIN crop c ON c.id = p.crop_id LEFT JOIN variety v ON v.id = p.variety_id
WHERE p.id = $1 AND (NOT $2 OR p.status = 'active')`, id, publishedOnly).
		Scan(&d.Id, &d.Code, &d.CropId, &d.CropName, &d.VarietyId, &d.VarietyName, &d.Status, &d.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return d, uuid.Nil, errNotFound
	}
	if err != nil {
		return d, uuid.Nil, fmt.Errorf("catalog: đọc quy trình: %w", err)
	}
	rows, err := tx.Query(ctx, `
SELECT id, version, published_at FROM process_version
WHERE process_id = $1 AND (NOT $2 OR published_at IS NOT NULL) ORDER BY version DESC`, id, publishedOnly)
	if err != nil {
		return d, uuid.Nil, fmt.Errorf("catalog: đọc bản quy trình: %w", err)
	}
	type ver struct {
		id uuid.UUID
		api.ProcessVersionInfo
	}
	vers, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (ver, error) {
		var v ver
		err := row.Scan(&v.id, &v.Version, &v.PublishedAt)
		v.Published = v.PublishedAt != nil
		return v, err
	})
	if err != nil {
		return d, uuid.Nil, fmt.Errorf("catalog: đọc bản quy trình: %w", err)
	}
	if len(vers) == 0 {
		return d, uuid.Nil, errNotFound
	}
	d.Versions = make([]api.ProcessVersionInfo, 0, len(vers))
	for _, v := range vers {
		d.Versions = append(d.Versions, v.ProcessVersionInfo)
	}
	latest := vers[0]
	d.Version, d.Published = latest.Version, latest.Published
	d.Stages, err = loadContent(ctx, tx, latest.id)
	return d, latest.id, err
}

func loadContent(ctx context.Context, tx pgx.Tx, versionID uuid.UUID) ([]api.ProcessStage, error) {
	rows, err := tx.Query(ctx, `SELECT id, name FROM process_stage WHERE version_id = $1 ORDER BY position`, versionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giai đoạn: %w", err)
	}
	type stage struct {
		id   uuid.UUID
		name string
	}
	stageRows, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stage, error) {
		var s stage
		err := row.Scan(&s.id, &s.name)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giai đoạn: %w", err)
	}
	out := make([]api.ProcessStage, len(stageRows))
	index := map[uuid.UUID]int{}
	for i, s := range stageRows {
		out[i] = api.ProcessStage{Name: s.name, Steps: []api.ProcessStep{}}
		index[s.id] = i
	}
	rows, err = tx.Query(ctx, `
SELECT s.id, s.stage_id, s.name, s.day_offset, s.machine_type_id, m.name, s.photo_required, s.guide
FROM process_step s LEFT JOIN machine_type m ON m.id = s.machine_type_id
WHERE s.version_id = $1 ORDER BY s.position`, versionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc bước: %w", err)
	}
	type step struct {
		id, stage uuid.UUID
		api.ProcessStep
	}
	steps, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (step, error) {
		var s step
		err := row.Scan(&s.id, &s.stage, &s.Name, &s.DayOffset, &s.MachineTypeId, &s.MachineTypeName, &s.PhotoRequired, &s.Guide)
		s.Materials = []api.ProcessStepMaterial{}
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc bước: %w", err)
	}
	rows, err = tx.Query(ctx, `
SELECT sm.step_id, sm.material_id, m.name, m.unit, sm.qty_per_ha::text
FROM process_step_material sm JOIN process_step s ON s.id = sm.step_id JOIN material m ON m.id = sm.material_id
WHERE s.version_id = $1 ORDER BY s.position, m.name`, versionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc vật tư của bước: %w", err)
	}
	byStep := map[uuid.UUID][]api.ProcessStepMaterial{}
	type mat struct {
		step uuid.UUID
		api.ProcessStepMaterial
	}
	mats, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mat, error) {
		var m mat
		var name, unit string
		err := row.Scan(&m.step, &m.MaterialId, &name, &unit, &m.QtyPerHa)
		m.MaterialName, m.Unit, m.QtyPerHa = &name, &unit, trimZeros(m.QtyPerHa)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc vật tư của bước: %w", err)
	}
	for _, m := range mats {
		byStep[m.step] = append(byStep[m.step], m.ProcessStepMaterial)
	}
	for _, s := range steps {
		if ms := byStep[s.id]; ms != nil {
			s.Materials = ms
		}
		i := index[s.stage]
		out[i].Steps = append(out[i].Steps, s.ProcessStep)
	}
	return out, nil
}

func (r *repository) listProcesses(ctx context.Context, f ProcessFilter, pg, size int) (api.ProcessList, error) {
	out := api.ProcessList{Items: []api.ProcessSummary{}, Page: pg, PageSize: size}
	var status *string
	if f.Status != nil {
		st := string(*f.Status)
		status = &st
	}
	const from = `
FROM process p JOIN crop c ON c.id = p.crop_id LEFT JOIN variety v ON v.id = p.variety_id
WHERE ($1 = '' OR p.code ILIKE $1 OR c.name ILIKE $1 OR v.name ILIKE $1) AND ($2::uuid IS NULL OR p.crop_id = $2)`
	args := []any{likePattern(f.Q), f.CropID}
	if err := r.pool.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE p.status = 'draft'), count(*) FILTER (WHERE p.status = 'active'),
       count(*) FILTER (WHERE p.status = 'closed')`+from, args...).Scan(&out.Counts.Draft, &out.Counts.Active, &out.Counts.Closed); err != nil {
		return out, fmt.Errorf("catalog: đếm quy trình: %w", err)
	}
	out.Total = out.Counts.Draft + out.Counts.Active + out.Counts.Closed
	if status != nil {
		out.Total = map[string]int{"draft": out.Counts.Draft, "active": out.Counts.Active, "closed": out.Counts.Closed}[*status]
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, `
SELECT p.id, p.code, p.crop_id, c.name, p.variety_id, v.name, p.status, p.updated_at,
       (SELECT max(pv.version) FROM process_version pv WHERE pv.process_id = p.id AND pv.published_at IS NOT NULL),
       (SELECT count(*) FROM process_step s WHERE s.version_id = (
           SELECT pv.id FROM process_version pv WHERE pv.process_id = p.id AND (NOT $4 OR pv.published_at IS NOT NULL)
           ORDER BY pv.version DESC LIMIT 1))`+from+`
  AND ($3::text IS NULL OR p.status = $3)
ORDER BY p.code
LIMIT $5 OFFSET $6`, append(args, status, f.Public, limit, (pg-1)*max(size, 1))...)
	if err != nil {
		return out, fmt.Errorf("catalog: đọc quy trình: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ProcessSummary, error) {
		var p api.ProcessSummary
		err := row.Scan(&p.Id, &p.Code, &p.CropId, &p.CropName, &p.VarietyId, &p.VarietyName, &p.Status, &p.UpdatedAt,
			&p.PublishedVersion, &p.StepCount)
		return p, err
	})
	if err != nil {
		return out, fmt.Errorf("catalog: đọc quy trình: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}
