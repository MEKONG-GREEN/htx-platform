package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// FN-05 Danh mục quy trình canh tác có phiên bản.

// ProcessFilter là bộ lọc quy trình. Public: chỉ quy trình Đang dùng, số bước tính trên bản đã phát hành, trả mọi
// dòng (AC-02). CropID: chỉ quy trình của cây đó; LivestockID: chỉ quy trình của vật nuôi đó; Domain: chỉ quy trình
// cây trồng hoặc vật nuôi.
type ProcessFilter struct {
	Status      *api.ProcessStatus
	Domain      *api.ProcessDomain
	Q           *string
	CropID      *uuid.UUID
	LivestockID *uuid.UUID
	Page        *int
	PageSize    *int
	Public      bool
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

// defaultAnchorName là tên mốc gốc khi Admin không đặt (Thư viện SOP).
const defaultAnchorName = "Ngày bắt đầu"

// newProcessCode đặt mã quy trình khi Admin không nhập: QT- và 8 ký tự cuối (phần ngẫu nhiên) của UUIDv7.
func newProcessCode() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("catalog: tạo mã quy trình: %w", err)
	}
	hex := strings.ReplaceAll(id.String(), "-", "")
	return "QT-" + strings.ToUpper(hex[len(hex)-8:]), nil
}

// CreateProcess tạo SOP mới (Thư viện SOP): loại cây, giống (tùy chọn), tên quy trình, tên mốc gốc. Tạo xong là bản
// nháp 1, có sẵn các giai đoạn đã gửi hoặc một "Giai đoạn 1".
func (s *service) CreateProcess(ctx context.Context, actor uuid.UUID, in api.CreateProcess) (api.ProcessDetail, error) {
	var fe fieldErrors
	name := cleanName(in.Name)
	if name == "" {
		fe.add("name", "Nhập tên quy trình")
	}
	anchor := defaultAnchorName
	if in.AnchorName != nil {
		if anchor = cleanName(*in.AnchorName); anchor == "" {
			fe.add("anchorName", "Nhập tên mốc gốc")
		}
	}
	var code string
	if in.Code != nil {
		code = strings.ToUpper(strings.Join(strings.Fields(*in.Code), ""))
	}
	if code == "" {
		var err error
		if code, err = newProcessCode(); err != nil {
			return api.ProcessDetail{}, err
		}
	}
	if err := s.checkProcessSubject(ctx, &fe, in); err != nil {
		return api.ProcessDetail{}, err
	}
	stages := []string{"Giai đoạn 1"}
	if in.Stages != nil && len(*in.Stages) > 0 {
		stages = stages[:0]
		for i, st := range *in.Stages {
			n := cleanName(st)
			if n == "" {
				fe.add(fmt.Sprintf("stages[%d]", i), "Nhập tên giai đoạn")
			}
			stages = append(stages, n)
		}
	}
	if err := fe.err(); err != nil {
		return api.ProcessDetail{}, err
	}
	id, err := s.repo.createProcess(ctx, actor, newProcessRow{code: code, name: name, anchor: anchor, cropID: in.CropId,
		varietyID: in.VarietyId, livestockID: in.LivestockId, breedID: in.LivestockBreedId}, stages, s.now())
	if uniqueViolation(err, "process_code_key") {
		return api.ProcessDetail{}, invalidField("code", fmt.Sprintf("Mã quy trình %s đã có", code))
	}
	if err != nil {
		return api.ProcessDetail{}, err
	}
	return s.GetProcess(ctx, id, false)
}

// checkProcessSubject kiểm đối tượng của quy trình: đúng một trong cây trồng (giống cây tùy chọn, thuộc cây) hoặc
// vật nuôi (giống vật nuôi tùy chọn, thuộc vật nuôi).
func (s *service) checkProcessSubject(ctx context.Context, fe *fieldErrors, in api.CreateProcess) error {
	switch {
	case in.CropId == nil && in.LivestockId == nil:
		fe.add("cropId", "Chọn cây trồng hoặc vật nuôi")
		return nil
	case in.CropId != nil && in.LivestockId != nil:
		fe.add("livestockId", "Quy trình chỉ thuộc cây trồng hoặc vật nuôi")
		return nil
	case in.CropId != nil:
		if in.LivestockBreedId != nil {
			fe.add("livestockBreedId", "Giống vật nuôi chỉ dùng cho quy trình vật nuôi")
		}
		return s.checkProcessCrop(ctx, fe, *in.CropId, in.VarietyId)
	}
	if in.VarietyId != nil {
		fe.add("varietyId", "Giống cây chỉ dùng cho quy trình cây trồng")
	}
	found, err := s.repo.livestockExists(ctx, *in.LivestockId)
	if err != nil {
		return err
	}
	if !found {
		fe.add("livestockId", "Chọn vật nuôi")
	}
	if in.LivestockBreedId != nil {
		of, ok, err := s.repo.breedLivestock(ctx, *in.LivestockBreedId)
		if err != nil {
			return err
		}
		if !ok || of != *in.LivestockId {
			fe.add("livestockBreedId", "Giống không thuộc vật nuôi đã chọn")
		}
	}
	return nil
}

func (s *service) checkProcessCrop(ctx context.Context, fe *fieldErrors, cropID uuid.UUID, varietyID *uuid.UUID) error {
	_, found, err := s.repo.cropGroup(ctx, cropID)
	if err != nil {
		return err
	}
	if !found {
		fe.add("cropId", "Chọn cây trồng")
	}
	if varietyID != nil {
		cropOf, ok, err := s.repo.varietyCrop(ctx, *varietyID)
		if err != nil {
			return err
		}
		if !ok || cropOf != cropID {
			fe.add("varietyId", "Giống không thuộc cây đã chọn")
		}
	}
	return nil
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

// GetProcessVersion trả nội dung đúng bản version (Admin, kể cả bản nháp và bản cũ); danh sách các bản như GetProcess.
func (s *service) GetProcessVersion(ctx context.Context, id uuid.UUID, version int) (api.ProcessDetail, error) {
	var out api.ProcessDetail
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		out, _, err = loadProcessVersion(ctx, tx, id, false, version)
		return err
	})
	return out, err
}

// checkStage kiểm tên và khoảng ngày của giai đoạn (Thư viện SOP): "Đến" chỉ có khi có "Từ" và không nhỏ hơn "Từ".
func checkStage(fe *fieldErrors, p string, st api.ProcessStage) {
	if cleanName(st.Name) == "" {
		fe.add(p+".name", "Nhập tên giai đoạn")
	}
	switch {
	case st.DayFrom == nil && st.DayTo != nil:
		fe.add(p+".dayFrom", `Nhập "Từ" khi đã nhập "Đến"`)
	case st.DayFrom != nil && st.DayTo != nil && *st.DayTo < *st.DayFrom:
		fe.add(p+".dayTo", `Khoảng ngày giai đoạn: "Đến" phải lớn hơn hoặc bằng "Từ"`)
	}
}

// checkStep kiểm một bước: tên, loại việc, cách tính ngày và khoảng ngày, hướng dẫn bắt buộc (FN-05 B3), vật tư gợi ý
// không trùng, định mức/ha lớn hơn 0. Trả loại máy, vật tư để kiểm có trong danh mục.
func checkStep(fe *fieldErrors, sp string, st api.ProcessStage, step api.ProcessStep) (machines, materials []uuid.UUID) {
	if cleanName(step.Name) == "" {
		fe.add(sp+".name", "Nhập tên việc")
	}
	if !step.Kind.Valid() {
		fe.add(sp+".kind", "Chọn loại việc")
	}
	switch {
	case !step.DayRef.Valid():
		fe.add(sp+".dayRef", "Chọn cách tính ngày")
	case step.DayRef == api.ProcessDayRefStage && st.DayFrom == nil:
		fe.add(sp+".dayRef", `Giai đoạn chưa khai báo khoảng ngày: không chọn được cách tính "Theo giai đoạn"`)
	case step.DayRef != api.ProcessDayRefStage && step.DayRef != api.ProcessDayRefNone &&
		step.DayTo != nil && *step.DayTo < step.DayOffset:
		fe.add(sp+".dayTo", `"Đến" phải lớn hơn hoặc bằng "Từ"`)
	}
	if strings.TrimSpace(step.Guide) == "" {
		fe.add(sp+".guide", "Cần hướng dẫn để HTX làm đúng")
	}
	if step.MachineTypeId != nil {
		machines = append(machines, *step.MachineTypeId)
	}
	seen := map[uuid.UUID]bool{}
	for k, m := range step.Materials {
		mp := fmt.Sprintf("%s.materials[%d]", sp, k)
		if seen[m.MaterialId] {
			fe.add(mp+".materialId", "Vật tư đã có trong bước này")
		}
		seen[m.MaterialId] = true
		materials = append(materials, m.MaterialId)
		if q, ok := parseQuantity(&m.QtyPerHa); !ok || q.Sign() <= 0 {
			fe.add(mp+".qtyPerHa", "Định mức/ha phải là số lớn hơn 0")
		}
	}
	return machines, materials
}

// normalizeContent đưa khoảng ngày của bước về dạng lưu: "Không ngày" là Từ 0, Đến trống; "Theo giai đoạn" lấy
// đúng khoảng ngày của giai đoạn. Trả bản sao, không sửa đầu vào.
func normalizeContent(stages []api.ProcessStage) []api.ProcessStage {
	out := make([]api.ProcessStage, len(stages))
	for i, st := range stages {
		out[i] = st
		out[i].Steps = make([]api.ProcessStep, len(st.Steps))
		for j, step := range st.Steps {
			switch step.DayRef {
			case api.ProcessDayRefNone:
				step.DayOffset, step.DayTo = 0, nil
			case api.ProcessDayRefStage:
				if st.DayFrom != nil {
					step.DayOffset, step.DayTo = *st.DayFrom, st.DayTo
				}
			}
			out[i].Steps[j] = step
		}
	}
	return out
}

// checkContent kiểm giai đoạn và bước (FN-05 B3, ngoại lệ; Thư viện SOP); loại máy, vật tư gợi ý phải có trong
// danh mục; loại máy cùng lĩnh vực với quy trình; vật tư gợi ý thuộc nhóm dùng được cho lĩnh vực của quy trình
// (MaterialGroupAllowed).
func (s *service) checkContent(ctx context.Context, domain api.ProcessDomain, stages []api.ProcessStage) error {
	var fe fieldErrors
	if len(stages) == 0 {
		fe.add("stages", "Thêm ít nhất một giai đoạn")
	}
	var machineIDs, materialIDs []uuid.UUID
	for i, st := range stages {
		p := fmt.Sprintf("stages[%d]", i)
		checkStage(&fe, p, st)
		for j, step := range st.Steps {
			machines, materials := checkStep(&fe, fmt.Sprintf("%s.steps[%d]", p, j), st, step)
			machineIDs = append(machineIDs, machines...)
			materialIDs = append(materialIDs, materials...)
		}
	}
	machineDomains, err := s.repo.machineDomains(ctx, machineIDs)
	if err != nil {
		return err
	}
	groups, err := s.repo.materialGroups(ctx, materialIDs)
	if err != nil {
		return err
	}
	for i, st := range stages {
		for j, step := range st.Steps {
			sp := fmt.Sprintf("stages[%d].steps[%d]", i, j)
			if step.MachineTypeId != nil {
				switch d, ok := machineDomains[*step.MachineTypeId]; {
				case !ok:
					fe.add(sp+".machineTypeId", "Chọn loại máy trong danh mục")
				case string(d) != string(domain):
					fe.add(sp+".machineTypeId", machineDomainMessage(domain))
				}
			}
			for k, m := range step.Materials {
				mp := fmt.Sprintf("%s.materials[%d].materialId", sp, k)
				switch g, ok := groups[m.MaterialId]; {
				case !ok:
					fe.add(mp, "Chọn vật tư trong danh mục")
				case !MaterialGroupAllowed(domain, g):
					fe.add(mp, MaterialGroupMessage(domain))
				}
			}
		}
	}
	return fe.err()
}

// processNames kiểm tên quy trình, tên mốc gốc gửi kèm nội dung; không gửi thì giữ giá trị cũ (nil).
func processNames(in api.SaveProcessContent) (name, anchor *string, err error) {
	var fe fieldErrors
	if in.Name != nil {
		n := cleanName(*in.Name)
		if n == "" {
			fe.add("name", "Nhập tên quy trình")
		}
		name = &n
	}
	if in.AnchorName != nil {
		a := cleanName(*in.AnchorName)
		if a == "" {
			fe.add("anchorName", "Nhập tên mốc gốc")
		}
		anchor = &a
	}
	return name, anchor, fe.err()
}

// SaveProcessContent lưu nội dung vào bản nháp: còn bản nháp thì sửa bản nháp; bản mới nhất đã phát hành thì tạo bản
// nháp N+1. HTX vẫn dùng bản đã phát hành đến khi Admin "Phát hành bản mới"; kế hoạch đang chạy giữ bản cũ (BR-01).
func (s *service) SaveProcessContent(ctx context.Context, actor, id uuid.UUID, in api.SaveProcessContent) (api.ProcessDetail, error) {
	domain, err := s.repo.processDomain(ctx, id)
	if err != nil {
		return api.ProcessDetail{}, err
	}
	if err := s.checkContent(ctx, domain, in.Stages); err != nil {
		return api.ProcessDetail{}, err
	}
	name, anchor, err := processNames(in)
	if err != nil {
		return api.ProcessDetail{}, err
	}
	stages := normalizeContent(in.Stages)
	now := s.now()
	var out api.ProcessDetail
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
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
		if err := insertContent(ctx, tx, versionID, stages); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE process SET name = COALESCE($4, name), anchor_name = COALESCE($5, anchor_name), updated_by = $2, updated_at = $3
WHERE id = $1`, id, actor, now, name, anchor); err != nil {
			return fmt.Errorf("catalog: sửa quy trình: %w", err)
		}
		if out, err = loadProcess(ctx, tx, id, false); err != nil {
			return err
		}
		return audit(ctx, tx, actor, "process.content", "process", id, before.ProcessDetail, out, now)
	})
	return out, err
}

// DiscardProcessDraft hủy bản nháp (nút "Hủy" trong trình sửa SOP): đã có bản phát hành thì chỉ bỏ bản nháp; chưa
// phát hành bản nào thì xóa hẳn quy trình (SOP mới tạo rồi hủy).
func (s *service) DiscardProcessDraft(ctx context.Context, actor, id uuid.UUID) error {
	now := s.now()
	return s.repo.inTx(ctx, func(tx pgx.Tx) error {
		before, err := lockProcess(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.Published {
			return errConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM process_version WHERE id = $1`, before.versionID); err != nil {
			return fmt.Errorf("catalog: hủy bản nháp quy trình: %w", err)
		}
		if before.Version > 1 {
			if _, err := tx.Exec(ctx, `UPDATE process SET updated_by = $2, updated_at = $3 WHERE id = $1`, id, actor, now); err != nil {
				return fmt.Errorf("catalog: hủy bản nháp quy trình: %w", err)
			}
			return audit(ctx, tx, actor, "process.discard_draft", "process", id, before.ProcessDetail, nil, now)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM process WHERE id = $1`, id); err != nil {
			return fmt.Errorf("catalog: xóa quy trình chưa phát hành: %w", err)
		}
		return audit(ctx, tx, actor, "process.delete", "process", id, before.ProcessDetail, nil, now)
	})
}

// PublishProcess phát hành bản nháp ("Phát hành bản mới"); quy trình Nháp chuyển sang Đang dùng (AC-02).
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
		if _, err := tx.Exec(ctx, `
UPDATE process SET status = CASE WHEN status = 'draft' THEN 'active' ELSE status END, updated_by = $2, updated_at = $3
WHERE id = $1`, id, actor, now); err != nil {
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

// machineDomains trả lĩnh vực của các loại máy có trong danh mục; loại máy không có thì không có trong kết quả.
func (r *repository) machineDomains(ctx context.Context, machineIDs []uuid.UUID) (map[uuid.UUID]api.MachineDomain, error) {
	out := map[uuid.UUID]api.MachineDomain{}
	if len(machineIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, domain FROM machine_type WHERE id = ANY($1)`, machineIDs)
	if err != nil {
		return nil, fmt.Errorf("catalog: kiểm loại máy của bước: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			d  api.MachineDomain
		)
		if err := rows.Scan(&id, &d); err != nil {
			return nil, fmt.Errorf("catalog: kiểm loại máy của bước: %w", err)
		}
		out[id] = d
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: kiểm loại máy của bước: %w", err)
	}
	return out, nil
}

// materialGroups trả nhóm của các vật tư có trong danh mục; vật tư không có thì không có trong kết quả.
func (r *repository) materialGroups(ctx context.Context, materialIDs []uuid.UUID) (map[uuid.UUID]api.MaterialGroup, error) {
	out := map[uuid.UUID]api.MaterialGroup{}
	if len(materialIDs) == 0 {
		return out, nil
	}
	rows, err := r.pool.Query(ctx, `SELECT id, material_group FROM material WHERE id = ANY($1)`, materialIDs)
	if err != nil {
		return nil, fmt.Errorf("catalog: kiểm vật tư của bước: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			id uuid.UUID
			g  api.MaterialGroup
		)
		if err := rows.Scan(&id, &g); err != nil {
			return nil, fmt.Errorf("catalog: kiểm vật tư của bước: %w", err)
		}
		out[id] = g
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("catalog: kiểm vật tư của bước: %w", err)
	}
	return out, nil
}

// processDomain trả lĩnh vực của quy trình (vật nuôi khi có livestock_id).
func (r *repository) processDomain(ctx context.Context, id uuid.UUID) (api.ProcessDomain, error) {
	var livestock bool
	err := r.pool.QueryRow(ctx, `SELECT livestock_id IS NOT NULL FROM process WHERE id = $1`, id).Scan(&livestock)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errNotFound
	}
	if err != nil {
		return "", fmt.Errorf("catalog: đọc lĩnh vực quy trình: %w", err)
	}
	if livestock {
		return api.ProcessDomainLivestock, nil
	}
	return api.ProcessDomainCrop, nil
}

// newProcessRow là phần đầu của quy trình mới.
type newProcessRow struct {
	code, name, anchor   string
	cropID, varietyID    *uuid.UUID
	livestockID, breedID *uuid.UUID
}

func (r *repository) createProcess(ctx context.Context, actor uuid.UUID, p newProcessRow, stages []string, now time.Time) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("catalog: tạo id: %w", err)
	}
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
INSERT INTO process (id, code, name, anchor_name, crop_id, variety_id, livestock_id, livestock_breed_id, status, created_by,
                     created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft', $9, $10, $9, $10)`, id, p.code, p.name, p.anchor, p.cropID, p.varietyID,
			p.livestockID, p.breedID, actor, now); err != nil {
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
// Mọi câu INSERT gửi một lượt bằng pgx.Batch (id sinh trước ở server), theo đúng thứ tự giai đoạn → bước → vật tư.
func insertContent(ctx context.Context, tx pgx.Tx, versionID uuid.UUID, stages []api.ProcessStage) error {
	var (
		b      pgx.Batch
		labels []string // labels[i] mô tả câu thứ i của batch, dùng khi báo lỗi
	)
	queue := func(label, sql string, args ...any) {
		b.Queue(sql, args...)
		labels = append(labels, label)
	}
	pos := 0
	for i, st := range stages {
		stageID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("catalog: tạo id: %w", err)
		}
		queue("ghi giai đoạn", `
INSERT INTO process_stage (id, version_id, position, name, day_from, day_to) VALUES ($1, $2, $3, $4, $5, $6)`,
			stageID, versionID, i+1, cleanName(st.Name), st.DayFrom, st.DayTo)
		for _, step := range st.Steps {
			pos++
			stepID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			queue("ghi bước", `
INSERT INTO process_step (id, version_id, stage_id, position, name, kind, day_ref, day_offset, day_to, machine_type_id,
  photo_required, guide)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`, stepID, versionID, stageID, pos, cleanName(step.Name),
				step.Kind, step.DayRef, step.DayOffset, step.DayTo, step.MachineTypeId, step.PhotoRequired,
				strings.TrimSpace(step.Guide))
			for _, m := range step.Materials {
				queue("ghi vật tư của bước", `
INSERT INTO process_step_material (step_id, material_id, qty_per_ha) VALUES ($1, $2, $3::numeric)`, stepID, m.MaterialId, m.QtyPerHa)
			}
		}
	}
	if len(labels) == 0 {
		return nil
	}
	return sendBatch(ctx, tx, &b, labels)
}

// sendBatch gửi batch và kiểm lỗi của từng câu theo thứ tự; luôn đóng batch trước khi trả về.
func sendBatch(ctx context.Context, tx pgx.Tx, b *pgx.Batch, labels []string) (err error) {
	br := tx.SendBatch(ctx, b)
	defer func() {
		if cerr := br.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("catalog: đóng batch: %w", cerr)
		}
	}()
	for _, l := range labels {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("catalog: %s: %w", l, err)
		}
	}
	return nil
}

// processSubjectCols là các cột đối tượng của quy trình (lĩnh vực, cây và giống cây, vật nuôi và giống vật nuôi),
// dùng với processFrom.
const processSubjectCols = `
       CASE WHEN p.livestock_id IS NULL THEN 'crop' ELSE 'livestock' END, p.crop_id, c.name, p.variety_id, v.name,
       p.livestock_id, l.name, p.livestock_breed_id, b.name`

const processFrom = `
FROM process p LEFT JOIN crop c ON c.id = p.crop_id LEFT JOIN variety v ON v.id = p.variety_id
LEFT JOIN livestock l ON l.id = p.livestock_id LEFT JOIN livestock_breed b ON b.id = p.livestock_breed_id`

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
	d, vid, err := loadProcessVersion(ctx, tx, id, false, latestVersion)
	return lockedProcess{ProcessDetail: d, versionID: vid}, err
}

func loadProcess(ctx context.Context, tx pgx.Tx, id uuid.UUID, publishedOnly bool) (api.ProcessDetail, error) {
	d, _, err := loadProcessVersion(ctx, tx, id, publishedOnly, latestVersion)
	return d, err
}

// latestVersion: loadProcessVersion lấy bản mới nhất.
const latestVersion = 0

// loadProcessVersion đọc quy trình và nội dung bản want (latestVersion: bản mới nhất; publishedOnly: chỉ xét các bản
// đã phát hành của quy trình Đang dùng). Không có bản want thì NOT_FOUND.
func loadProcessVersion(ctx context.Context, tx pgx.Tx, id uuid.UUID, publishedOnly bool, want int) (api.ProcessDetail, uuid.UUID, error) {
	var d api.ProcessDetail
	err := tx.QueryRow(ctx, `
SELECT p.id, p.code, p.name, p.anchor_name,`+processSubjectCols+`, p.status, p.updated_at`+processFrom+`
WHERE p.id = $1 AND (NOT $2 OR p.status = 'active')`, id, publishedOnly).
		Scan(&d.Id, &d.Code, &d.Name, &d.AnchorName, &d.Domain, &d.CropId, &d.CropName, &d.VarietyId, &d.VarietyName,
			&d.LivestockId, &d.LivestockName, &d.LivestockBreedId, &d.LivestockBreedName, &d.Status, &d.UpdatedAt)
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
	pick := vers[0]
	if want != latestVersion {
		i := slices.IndexFunc(vers, func(v ver) bool { return v.Version == want })
		if i < 0 {
			return d, uuid.Nil, errNotFound
		}
		pick = vers[i]
	}
	d.Version, d.Published = pick.Version, pick.Published
	d.Stages, err = loadContent(ctx, tx, pick.id)
	return d, pick.id, err
}

func loadContent(ctx context.Context, tx pgx.Tx, versionID uuid.UUID) ([]api.ProcessStage, error) {
	rows, err := tx.Query(ctx, `SELECT id, name, day_from, day_to FROM process_stage WHERE version_id = $1 ORDER BY position`, versionID)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giai đoạn: %w", err)
	}
	type stage struct {
		id uuid.UUID
		api.ProcessStage
	}
	stageRows, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stage, error) {
		var s stage
		err := row.Scan(&s.id, &s.Name, &s.DayFrom, &s.DayTo)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc giai đoạn: %w", err)
	}
	out := make([]api.ProcessStage, len(stageRows))
	index := map[uuid.UUID]int{}
	for i, s := range stageRows {
		out[i] = s.ProcessStage
		out[i].Steps = []api.ProcessStep{}
		index[s.id] = i
	}
	rows, err = tx.Query(ctx, `
SELECT s.id, s.stage_id, s.name, s.kind, s.day_ref, s.day_offset, s.day_to, s.machine_type_id, m.name, s.photo_required,
       s.guide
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
		err := row.Scan(&s.id, &s.stage, &s.Name, &s.Kind, &s.DayRef, &s.DayOffset, &s.DayTo, &s.MachineTypeId,
			&s.MachineTypeName, &s.PhotoRequired, &s.Guide)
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
	var domain *string
	if f.Domain != nil {
		d := string(*f.Domain)
		domain = &d
	}
	const from = processFrom + `
WHERE ($1 = '' OR search_fold(p.code) LIKE search_fold($1) OR search_fold(p.name) LIKE search_fold($1) OR search_fold(c.name) LIKE search_fold($1) OR search_fold(v.name) LIKE search_fold($1) OR search_fold(l.name) LIKE search_fold($1)
       OR search_fold(b.name) LIKE search_fold($1))
  AND ($2::uuid IS NULL OR p.crop_id = $2)
  AND ($3::uuid IS NULL OR p.livestock_id = $3)
  AND ($4::text IS NULL OR (p.livestock_id IS NULL) = ($4 = 'crop'))`
	args := []any{likePattern(f.Q), f.CropID, f.LivestockID, domain}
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
SELECT p.id, p.code, p.name, p.anchor_name,`+processSubjectCols+`, p.status, p.updated_at,
       (SELECT max(pv.version) FROM process_version pv WHERE pv.process_id = p.id AND pv.published_at IS NOT NULL),
       (SELECT count(*) FROM process_stage s WHERE s.version_id = (
           SELECT pv.id FROM process_version pv WHERE pv.process_id = p.id AND (NOT $6 OR pv.published_at IS NOT NULL)
           ORDER BY pv.version DESC LIMIT 1)),
       (SELECT count(*) FROM process_step s WHERE s.version_id = (
           SELECT pv.id FROM process_version pv WHERE pv.process_id = p.id AND (NOT $6 OR pv.published_at IS NOT NULL)
           ORDER BY pv.version DESC LIMIT 1))`+from+`
  AND ($5::text IS NULL OR p.status = $5)
ORDER BY p.livestock_id IS NOT NULL, COALESCE(c.name, l.name), COALESCE(v.name, b.name) NULLS FIRST, p.name, p.code
LIMIT $7 OFFSET $8`, append(args, status, f.Public, limit, (pg-1)*max(size, 1))...)
	if err != nil {
		return out, fmt.Errorf("catalog: đọc quy trình: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ProcessSummary, error) {
		var p api.ProcessSummary
		err := row.Scan(&p.Id, &p.Code, &p.Name, &p.AnchorName, &p.Domain, &p.CropId, &p.CropName, &p.VarietyId,
			&p.VarietyName, &p.LivestockId, &p.LivestockName, &p.LivestockBreedId, &p.LivestockBreedName, &p.Status, &p.UpdatedAt, &p.PublishedVersion, &p.StageCount, &p.StepCount)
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
