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

// FN-02 Cây trồng: thêm, đổi tên, đổi nhóm (khi chưa có giống), ẩn/hiện; xóa hẳn khi chưa dùng ở đâu.

func (s *service) ListCrops(ctx context.Context, visibleOnly bool) (api.CropList, error) {
	items, err := s.repo.listCrops(ctx, visibleOnly)
	if err != nil {
		return api.CropList{}, err
	}
	return api.CropList{Items: items}, nil
}

func (s *service) CreateCrop(ctx context.Context, actor uuid.UUID, in api.CropInput) (api.Crop, error) {
	name, err := s.checkCrop(ctx, in)
	if err != nil {
		return api.Crop{}, err
	}
	c, err := s.repo.saveCrop(ctx, actor, nil, name, in.CropGroup, s.now())
	return c, cropNameTaken(err, name)
}

func (s *service) UpdateCrop(ctx context.Context, actor, id uuid.UUID, in api.CropInput) (api.Crop, error) {
	name, err := s.checkCrop(ctx, in)
	if err != nil {
		return api.Crop{}, err
	}
	c, err := s.repo.saveCrop(ctx, actor, &id, name, in.CropGroup, s.now())
	return c, cropNameTaken(err, name)
}

func (s *service) SetCropHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Crop, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideCrop)
}

func (s *service) DeleteCrop(ctx context.Context, actor, id uuid.UUID) error {
	return s.repo.deleteCrop(ctx, actor, id, s.now())
}

func (s *service) checkCrop(ctx context.Context, in api.CropInput) (string, error) {
	var fe fieldErrors
	name := cleanName(in.Name)
	switch {
	case name == "":
		fe.add("name", "Nhập tên cây trồng")
	case len([]rune(name)) > 100:
		fe.add("name", "Tên cây trồng tối đa 100 ký tự")
	}
	unknown, err := s.repo.unknownGroups(ctx, []string{in.CropGroup})
	if err != nil {
		return "", err
	}
	if in.CropGroup == "" || len(unknown) > 0 {
		fe.add("cropGroup", "Chọn nhóm cây")
	}
	return name, fe.err()
}

func cropNameTaken(err error, name string) error {
	if uniqueViolation(err, "crop_name_key") {
		return invalidField("name", fmt.Sprintf("Cây %s đã có", name))
	}
	return err
}

// cropSelect đọc cây kèm tên nhóm, số giống và cờ đang dùng (giống, quy trình, kế hoạch, diện tích HTX khai). Chỉ
// kiểm có dòng hay không, không đọc dữ liệu của HTX nào.
const cropSelect = `
SELECT c.id, c.name, c.crop_group, g.name, c.hidden,
       (SELECT count(*) FROM variety v WHERE v.crop_id = c.id)::int,
       EXISTS (SELECT 1 FROM variety v WHERE v.crop_id = c.id)
         OR EXISTS (SELECT 1 FROM process p WHERE p.crop_id = c.id)
         OR EXISTS (SELECT 1 FROM plan p WHERE p.crop_id = c.id)
         OR EXISTS (SELECT 1 FROM htx_land_use u WHERE u.crop_id = c.id)
FROM crop c JOIN crop_group g ON g.code = c.crop_group`

func scanCrop(row pgx.Row) (api.Crop, error) {
	var c api.Crop
	err := row.Scan(&c.Id, &c.Name, &c.CropGroup, &c.CropGroupName, &c.Hidden, &c.VarietyCount, &c.InUse)
	return c, err
}

func (r *repository) listCrops(ctx context.Context, visibleOnly bool) ([]api.Crop, error) {
	rows, err := r.pool.Query(ctx, cropSelect+`
WHERE NOT ($1 AND c.hidden)
ORDER BY g.seq, c.name`, visibleOnly)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Crop, error) { return scanCrop(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	if out == nil {
		out = []api.Crop{}
	}
	return out, nil
}

// getCrop đọc cây và khóa dòng trong transaction; không có trả NOT_FOUND.
func getCrop(ctx context.Context, tx pgx.Tx, id uuid.UUID) (api.Crop, error) {
	c, err := scanCrop(tx.QueryRow(ctx, cropSelect+` WHERE c.id = $1 FOR UPDATE OF c`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return c, errNotFound
	}
	if err != nil {
		return c, fmt.Errorf("catalog: đọc cây trồng: %w", err)
	}
	return c, nil
}

var hideCrop = hideSpec[api.Crop]{update: `UPDATE crop` + hideUpdate, entity: "crop", get: getCrop}

// saveCrop thêm (id nil) hoặc sửa cây. Đổi nhóm chỉ khi cây chưa có giống: giống lúa gắn hệ số rơm, giống của nhóm
// khác không có, nên chuyển nhóm sẽ làm sai dữ liệu giống.
func (r *repository) saveCrop(ctx context.Context, actor uuid.UUID, id *uuid.UUID, name, group string, now time.Time) (api.Crop, error) {
	var out api.Crop
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.Crop
		var cid uuid.UUID
		if id == nil {
			nid, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			cid = nid
			if _, err := tx.Exec(ctx, `
INSERT INTO crop (id, name, crop_group, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5, $4, $5)`,
				cid, name, group, actor, now); err != nil {
				if foreignKeyViolation(err, "crop_crop_group_fkey") {
					return errConflict // nhóm cây vừa bị xóa
				}
				return fmt.Errorf("catalog: tạo cây trồng: %w", err)
			}
		} else {
			cid = *id
			cur, err := getCrop(ctx, tx, cid)
			if err != nil {
				return err
			}
			if cur.CropGroup != group {
				// Đếm lại sau khi đã khóa cây: câu getCrop có thể đã chờ khóa và đếm theo ảnh dữ liệu cũ.
				varieties, _, err := cropUsage(ctx, tx, cid)
				if err != nil {
					return err
				}
				if varieties > 0 {
					return invalidField("cropGroup", fmt.Sprintf("Cây đã có %d giống, không đổi nhóm được", varieties))
				}
			}
			if cur.Name == name && cur.CropGroup == group {
				out = cur
				return nil
			}
			before = &cur
			if _, err := tx.Exec(ctx, `UPDATE crop SET name = $2, crop_group = $3, updated_by = $4, updated_at = $5 WHERE id = $1`,
				cid, name, group, actor, now); err != nil {
				if foreignKeyViolation(err, "crop_crop_group_fkey") {
					return errConflict // nhóm cây vừa bị xóa
				}
				return fmt.Errorf("catalog: sửa cây trồng: %w", err)
			}
		}
		var err error
		if out, err = getCrop(ctx, tx, cid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "crop.create", "crop", cid, nil, out, now)
		}
		return audit(ctx, tx, actor, "crop.update", "crop", cid, *before, out, now)
	})
	return out, err
}

// deleteCrop xóa cây chưa dùng ở đâu; cây đang dùng trả CONFLICT (Admin ẩn cây thay cho xóa).
func (r *repository) deleteCrop(ctx context.Context, actor, id uuid.UUID, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getCrop(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.InUse {
			return errConflict
		}
		// Đếm lại sau khi đã khóa cây: câu getCrop có thể đã chờ khóa (giống, quy trình... đang thêm) và đọc ảnh cũ.
		_, inUse, err := cropUsage(ctx, tx, id)
		if err != nil {
			return err
		}
		if inUse {
			return errConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM crop WHERE id = $1`, id); err != nil {
			if cropReferenced(err) {
				return errConflict // vừa có giống, quy trình, kế hoạch hoặc diện tích HTX trỏ tới cây
			}
			return fmt.Errorf("catalog: xóa cây trồng: %w", err)
		}
		return audit(ctx, tx, actor, "crop.delete", "crop", id, before, nil, now)
	})
}

// cropUsage đếm giống và cờ đang dùng của cây bằng một câu đọc mới (gọi sau khi đã khóa dòng cây).
func cropUsage(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int, bool, error) {
	var varieties int
	var inUse bool
	if err := tx.QueryRow(ctx, `
SELECT (SELECT count(*) FROM variety WHERE crop_id = $1)::int,
       EXISTS (SELECT 1 FROM variety WHERE crop_id = $1)
         OR EXISTS (SELECT 1 FROM process WHERE crop_id = $1)
         OR EXISTS (SELECT 1 FROM plan WHERE crop_id = $1)
         OR EXISTS (SELECT 1 FROM htx_land_use WHERE crop_id = $1)`, id).Scan(&varieties, &inUse); err != nil {
		return 0, false, fmt.Errorf("catalog: kiểm cây trồng đang dùng: %w", err)
	}
	return varieties, inUse, nil
}

// cropReferenced cho biết err là vi phạm khóa ngoại của một bảng trỏ tới crop.
func cropReferenced(err error) bool {
	for _, c := range []string{"variety_crop_id_fkey", "process_crop_id_fkey", "plan_crop_id_fkey", "htx_land_use_crop_id_fkey"} {
		if foreignKeyViolation(err, c) {
			return true
		}
	}
	return false
}
