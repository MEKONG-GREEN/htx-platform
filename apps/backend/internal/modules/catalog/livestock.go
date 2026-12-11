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

// Vật nuôi (Diệu chốt 10/12): bảng riêng, chỉ 2 cấp Vật nuôi → Giống, không có nhóm. Thêm, đổi tên, ẩn/hiện; xóa hẳn
// khi chưa dùng ở đâu.

// maxNameRunes là độ dài tối đa của tên vật nuôi, tên giống.
const maxNameRunes = 100

func (s *service) ListLivestock(ctx context.Context, visibleOnly bool) (api.LivestockList, error) {
	items, err := s.repo.listLivestock(ctx, visibleOnly)
	if err != nil {
		return api.LivestockList{}, err
	}
	return api.LivestockList{Items: items}, nil
}

func (s *service) CreateLivestock(ctx context.Context, actor uuid.UUID, in api.LivestockInput) (api.Livestock, error) {
	name, err := checkLivestock(in)
	if err != nil {
		return api.Livestock{}, err
	}
	l, err := s.repo.saveLivestock(ctx, actor, nil, name, s.now())
	return l, livestockNameTaken(err, name)
}

func (s *service) UpdateLivestock(ctx context.Context, actor, id uuid.UUID, in api.LivestockInput) (api.Livestock, error) {
	name, err := checkLivestock(in)
	if err != nil {
		return api.Livestock{}, err
	}
	l, err := s.repo.saveLivestock(ctx, actor, &id, name, s.now())
	return l, livestockNameTaken(err, name)
}

func (s *service) SetLivestockHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.Livestock, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideLivestock)
}

func (s *service) DeleteLivestock(ctx context.Context, actor, id uuid.UUID) error {
	return s.repo.deleteLivestock(ctx, actor, id, s.now())
}

func checkLivestock(in api.LivestockInput) (string, error) {
	var fe fieldErrors
	name := cleanName(in.Name)
	switch {
	case name == "":
		fe.add("name", "Nhập tên vật nuôi")
	case len([]rune(name)) > maxNameRunes:
		fe.add("name", "Tên vật nuôi tối đa 100 ký tự")
	}
	return name, fe.err()
}

func livestockNameTaken(err error, name string) error {
	if uniqueViolation(err, "livestock_name_key") {
		return invalidField("name", fmt.Sprintf("Vật nuôi %s đã có", name))
	}
	return err
}

// livestockSelect đọc vật nuôi kèm số giống và cờ đang dùng (giống, quy trình, kế hoạch).
const livestockSelect = `
SELECT l.id, l.name, l.hidden,
       (SELECT count(*) FROM livestock_breed b WHERE b.livestock_id = l.id)::int,
       EXISTS (SELECT 1 FROM livestock_breed b WHERE b.livestock_id = l.id)
         OR EXISTS (SELECT 1 FROM process p WHERE p.livestock_id = l.id)
         OR EXISTS (SELECT 1 FROM plan p WHERE p.livestock_id = l.id)
FROM livestock l`

func scanLivestock(row pgx.Row) (api.Livestock, error) {
	var l api.Livestock
	err := row.Scan(&l.Id, &l.Name, &l.Hidden, &l.BreedCount, &l.InUse)
	return l, err
}

func (r *repository) listLivestock(ctx context.Context, visibleOnly bool) ([]api.Livestock, error) {
	rows, err := r.pool.Query(ctx, livestockSelect+`
WHERE NOT ($1 AND l.hidden)
ORDER BY l.name`, visibleOnly)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc vật nuôi: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.Livestock, error) { return scanLivestock(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc vật nuôi: %w", err)
	}
	if out == nil {
		out = []api.Livestock{}
	}
	return out, nil
}

// getLivestock đọc vật nuôi và khóa dòng trong transaction; không có trả NOT_FOUND.
func getLivestock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (api.Livestock, error) {
	l, err := scanLivestock(tx.QueryRow(ctx, livestockSelect+` WHERE l.id = $1 FOR UPDATE OF l`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return l, errNotFound
	}
	if err != nil {
		return l, fmt.Errorf("catalog: đọc vật nuôi: %w", err)
	}
	return l, nil
}

var hideLivestock = hideSpec[api.Livestock]{update: `UPDATE livestock` + hideUpdate, entity: "livestock", get: getLivestock}

// saveLivestock thêm (id nil) hoặc đổi tên vật nuôi, ghi audit_log trong cùng transaction.
func (r *repository) saveLivestock(ctx context.Context, actor uuid.UUID, id *uuid.UUID, name string, now time.Time) (api.Livestock, error) {
	var out api.Livestock
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.Livestock
		var lid uuid.UUID
		if id == nil {
			nid, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			lid = nid
			if _, err := tx.Exec(ctx, `
INSERT INTO livestock (id, name, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, $4, $3, $4)`,
				lid, name, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo vật nuôi: %w", err)
			}
		} else {
			lid = *id
			cur, err := getLivestock(ctx, tx, lid)
			if err != nil {
				return err
			}
			if cur.Name == name {
				out = cur
				return nil
			}
			before = &cur
			if _, err := tx.Exec(ctx, `UPDATE livestock SET name = $2, updated_by = $3, updated_at = $4 WHERE id = $1`,
				lid, name, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa vật nuôi: %w", err)
			}
		}
		var err error
		if out, err = getLivestock(ctx, tx, lid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "livestock.create", "livestock", lid, nil, out, now)
		}
		return audit(ctx, tx, actor, "livestock.update", "livestock", lid, *before, out, now)
	})
	return out, err
}

// deleteLivestock xóa vật nuôi chưa dùng ở đâu; đang dùng trả CONFLICT (Admin ẩn thay cho xóa).
func (r *repository) deleteLivestock(ctx context.Context, actor, id uuid.UUID, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getLivestock(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.InUse {
			return errConflict
		}
		// Kiểm lại sau khi đã khóa: câu getLivestock có thể đã chờ khóa và đọc ảnh cũ.
		inUse, err := livestockInUse(ctx, tx, id)
		if err != nil {
			return err
		}
		if inUse {
			return errConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM livestock WHERE id = $1`, id); err != nil {
			if foreignKeyViolation(err, "livestock_breed_livestock_id_fkey") || foreignKeyViolation(err, "process_livestock_id_fkey") ||
				foreignKeyViolation(err, "plan_livestock_id_fkey") {
				return errConflict // vừa có giống, quy trình hoặc kế hoạch trỏ tới vật nuôi
			}
			return fmt.Errorf("catalog: xóa vật nuôi: %w", err)
		}
		return audit(ctx, tx, actor, "livestock.delete", "livestock", id, before, nil, now)
	})
}

func livestockInUse(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var inUse bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM livestock_breed WHERE livestock_id = $1)
    OR EXISTS (SELECT 1 FROM process WHERE livestock_id = $1)
    OR EXISTS (SELECT 1 FROM plan WHERE livestock_id = $1)`, id).Scan(&inUse); err != nil {
		return false, fmt.Errorf("catalog: kiểm vật nuôi đang dùng: %w", err)
	}
	return inUse, nil
}

// livestockExists cho biết vật nuôi có trong danh mục.
func (r *repository) livestockExists(ctx context.Context, id uuid.UUID) (bool, error) {
	var ok bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM livestock WHERE id = $1)`, id).Scan(&ok); err != nil {
		return false, fmt.Errorf("catalog: đọc vật nuôi: %w", err)
	}
	return ok, nil
}
