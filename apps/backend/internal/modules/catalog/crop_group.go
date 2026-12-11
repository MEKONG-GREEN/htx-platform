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

// FN-02 B1 Danh mục nhóm cây (Q-17 đổi 09/12): ba nhóm gốc Lúa, Hoa màu, Cây ăn trái và nhóm Admin thêm. Đổi tên được
// mọi nhóm (mã giữ nguyên); chỉ xóa được nhóm Admin thêm khi chưa có cây trồng, chưa loại máy nào dùng.

func (s *service) ListCropGroups(ctx context.Context) (api.CropGroupList, error) {
	items, err := s.repo.listCropGroups(ctx)
	if err != nil {
		return api.CropGroupList{}, err
	}
	return api.CropGroupList{Items: items}, nil
}

func (s *service) CreateCropGroup(ctx context.Context, actor uuid.UUID, in api.CropGroupInput) (api.CropGroupItem, error) {
	name, err := checkCropGroupName(in)
	if err != nil {
		return api.CropGroupItem{}, err
	}
	g, err := s.repo.createCropGroup(ctx, actor, name, s.now())
	return g, cropGroupNameTaken(err, name)
}

func (s *service) UpdateCropGroup(ctx context.Context, actor uuid.UUID, code string, in api.CropGroupInput) (api.CropGroupItem, error) {
	name, err := checkCropGroupName(in)
	if err != nil {
		return api.CropGroupItem{}, err
	}
	g, err := s.repo.renameCropGroup(ctx, actor, code, name, s.now())
	return g, cropGroupNameTaken(err, name)
}

func (s *service) DeleteCropGroup(ctx context.Context, actor uuid.UUID, code string) error {
	return s.repo.deleteCropGroup(ctx, actor, code, s.now())
}

func checkCropGroupName(in api.CropGroupInput) (string, error) {
	name := cleanName(in.Name)
	switch {
	case name == "":
		return "", invalidField("name", "Nhập tên nhóm cây")
	case len([]rune(name)) > 100:
		return "", invalidField("name", "Tên nhóm cây tối đa 100 ký tự")
	}
	return name, nil
}

func cropGroupNameTaken(err error, name string) error {
	if uniqueViolation(err, "crop_group_name_key") {
		return invalidField("name", fmt.Sprintf("Nhóm %s đã có", name))
	}
	return err
}

// unknownGroups trả các mã nhóm cây không có trong danh mục (giữ thứ tự gửi lên).
func (r *repository) unknownGroups(ctx context.Context, codes []string) ([]string, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	rows, err := r.pool.Query(ctx, `
SELECT c FROM unnest($1::text[]) WITH ORDINALITY AS t(c, n)
WHERE NOT EXISTS (SELECT 1 FROM crop_group g WHERE g.code = t.c) ORDER BY n`, codes)
	if err != nil {
		return nil, fmt.Errorf("catalog: kiểm nhóm cây: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("catalog: kiểm nhóm cây: %w", err)
	}
	return out, nil
}

// lockCropGroups khóa chia sẻ các nhóm cây trong transaction (nhóm không bị xóa tới khi transaction xong); thiếu nhóm
// nào (vừa bị xóa) thì trả lỗi nhập cropGroups.
func lockCropGroups(ctx context.Context, tx pgx.Tx, codes []string) error {
	if len(codes) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `SELECT code FROM crop_group WHERE code = ANY($1) FOR SHARE`, codes)
	if err != nil {
		return fmt.Errorf("catalog: khóa nhóm cây: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return fmt.Errorf("catalog: khóa nhóm cây: %w", err)
	}
	if len(found) != len(codes) {
		return invalidField("cropGroups", "Nhóm cây không hợp lệ")
	}
	return nil
}

const cropGroupSelect = `
SELECT g.code, g.name, g.builtin,
       (SELECT count(*) FROM crop c WHERE c.crop_group = g.code)::int,
       (SELECT count(*) FROM machine_type m WHERE g.code = ANY(m.crop_groups))::int
FROM crop_group g`

func scanCropGroup(row pgx.Row) (api.CropGroupItem, error) {
	var g api.CropGroupItem
	err := row.Scan(&g.Code, &g.Name, &g.Builtin, &g.CropCount, &g.MachineTypeCount)
	return g, err
}

func (r *repository) listCropGroups(ctx context.Context) ([]api.CropGroupItem, error) {
	rows, err := r.pool.Query(ctx, cropGroupSelect+` ORDER BY g.seq`)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc nhóm cây: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.CropGroupItem, error) { return scanCropGroup(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc nhóm cây: %w", err)
	}
	if out == nil {
		out = []api.CropGroupItem{}
	}
	return out, nil
}

// getCropGroup đọc nhóm và khóa dòng trong transaction; không có trả NOT_FOUND.
func getCropGroup(ctx context.Context, tx pgx.Tx, code string) (api.CropGroupItem, error) {
	g, err := scanCropGroup(tx.QueryRow(ctx, cropGroupSelect+` WHERE g.code = $1 FOR UPDATE OF g`, code))
	if errors.Is(err, pgx.ErrNoRows) {
		return g, errNotFound
	}
	if err != nil {
		return g, fmt.Errorf("catalog: đọc nhóm cây: %w", err)
	}
	return g, nil
}

// createCropGroup thêm nhóm cuối danh sách; mã là UUIDv7 dạng chuỗi.
func (r *repository) createCropGroup(ctx context.Context, actor uuid.UUID, name string, now time.Time) (api.CropGroupItem, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return api.CropGroupItem{}, fmt.Errorf("catalog: tạo id: %w", err)
	}
	g := api.CropGroupItem{Code: id.String(), Name: name}
	err = r.inTx(ctx, func(tx pgx.Tx) error {
		// Khóa bảng để hai Admin thêm cùng lúc không trùng thứ tự.
		if _, err := tx.Exec(ctx, `LOCK TABLE crop_group IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return fmt.Errorf("catalog: khóa nhóm cây: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO crop_group (code, name, builtin, seq, created_by, created_at, updated_by, updated_at)
SELECT $1, $2, false, COALESCE(max(seq), 0) + 1, $3, $4, $3, $4 FROM crop_group`, g.Code, name, actor, now); err != nil {
			return fmt.Errorf("catalog: tạo nhóm cây: %w", err)
		}
		return auditKey(ctx, tx, actor, "crop_group.create", "crop_group", g.Code, nil, g, now)
	})
	return g, err
}

func (r *repository) renameCropGroup(ctx context.Context, actor uuid.UUID, code, name string, now time.Time) (api.CropGroupItem, error) {
	var out api.CropGroupItem
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getCropGroup(ctx, tx, code)
		if err != nil {
			return err
		}
		out = before
		if before.Name == name {
			return nil
		}
		if _, err := tx.Exec(ctx, `UPDATE crop_group SET name = $2, updated_by = $3, updated_at = $4 WHERE code = $1`,
			code, name, actor, now); err != nil {
			return fmt.Errorf("catalog: đổi tên nhóm cây: %w", err)
		}
		out.Name = name
		return auditKey(ctx, tx, actor, "crop_group.update", "crop_group", code, before, out, now)
	})
	return out, err
}

// deleteCropGroup xóa nhóm Admin thêm còn trống; nhóm gốc hoặc nhóm đang có cây, loại máy trả CONFLICT.
func (r *repository) deleteCropGroup(ctx context.Context, actor uuid.UUID, code string, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getCropGroup(ctx, tx, code)
		if err != nil {
			return err
		}
		if before.Builtin || before.CropCount > 0 || before.MachineTypeCount > 0 {
			return errConflict
		}
		// Đếm lại sau khi đã khóa nhóm: câu đọc trên có thể đã chờ khóa và đếm theo ảnh dữ liệu cũ.
		var used bool
		if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM crop WHERE crop_group = $1) OR EXISTS (SELECT 1 FROM machine_type WHERE $1 = ANY(crop_groups))`,
			code).Scan(&used); err != nil {
			return fmt.Errorf("catalog: kiểm nhóm cây đang dùng: %w", err)
		}
		if used {
			return errConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM crop_group WHERE code = $1`, code); err != nil {
			if foreignKeyViolation(err, "crop_crop_group_fkey") {
				return errConflict // vừa có cây trồng thêm vào nhóm
			}
			return fmt.Errorf("catalog: xóa nhóm cây: %w", err)
		}
		return auditKey(ctx, tx, actor, "crop_group.delete", "crop_group", code, before, nil, now)
	})
}
