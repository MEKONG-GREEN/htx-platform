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

// Giống vật nuôi: chỉ có thời gian nuôi (ngày, cho phép khoảng) và đơn vị xuất chuồng tấn hoặc kg (Diệu chốt 10/12).

// LivestockBreedFilter là bộ lọc giống vật nuôi. VisibleOnly: chỉ giống và vật nuôi đang hiện (route công khai); khi
// đó trả mọi dòng, không phân trang.
type LivestockBreedFilter struct {
	LivestockID *uuid.UUID
	Q           *string
	Page        *int
	PageSize    *int
	VisibleOnly bool
}

// breedValues là dữ liệu giống vật nuôi đã kiểm.
type breedValues struct {
	livestockID            uuid.UUID
	name                   string
	raisingMin, raisingMax *int
	yieldUnit              api.YieldUnit
}

// livestockYieldUnit cho biết đơn vị xuất chuồng hợp lệ: chỉ tấn hoặc kg.
func livestockYieldUnit(u api.YieldUnit) bool {
	return u == api.YieldUnitTon || u == api.YieldUnitKg
}

func (s *service) checkBreed(ctx context.Context, in api.LivestockBreedInput) (breedValues, error) {
	var fe fieldErrors
	v := breedValues{livestockID: in.LivestockId, name: cleanName(in.Name), yieldUnit: in.YieldUnit}
	switch {
	case v.name == "":
		fe.add("name", "Nhập tên giống")
	case len([]rune(v.name)) > maxNameRunes:
		fe.add("name", "Tên giống tối đa 100 ký tự")
	}
	found, err := s.repo.livestockExists(ctx, in.LivestockId)
	if err != nil {
		return v, err
	}
	if !found {
		fe.add("livestockId", "Chọn vật nuôi")
	}
	if !livestockYieldUnit(in.YieldUnit) {
		fe.add("yieldUnit", "Chọn đơn vị xuất chuồng tấn hoặc kg")
	}
	switch {
	case in.RaisingDaysMin == nil && in.RaisingDaysMax == nil:
	case in.RaisingDaysMin == nil || *in.RaisingDaysMin <= 0:
		fe.add("raisingDaysMin", "Thời gian nuôi phải lớn hơn 0 ngày")
	default:
		lo, hi := *in.RaisingDaysMin, *in.RaisingDaysMin
		if in.RaisingDaysMax != nil {
			hi = *in.RaisingDaysMax
		}
		if hi < lo {
			fe.add("raisingDaysMax", fmt.Sprintf("Phải từ %d ngày trở lên", lo))
		}
		v.raisingMin, v.raisingMax = &lo, &hi
	}
	return v, fe.err()
}

func (s *service) CreateLivestockBreed(ctx context.Context, actor uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error) {
	v, err := s.checkBreed(ctx, in)
	if err != nil {
		return api.LivestockBreed{}, err
	}
	out, err := s.repo.saveBreed(ctx, actor, nil, v, s.now())
	return out, duplicateBreed(err, v.name)
}

func (s *service) UpdateLivestockBreed(ctx context.Context, actor, id uuid.UUID, in api.LivestockBreedInput) (api.LivestockBreed, error) {
	v, err := s.checkBreed(ctx, in)
	if err != nil {
		return api.LivestockBreed{}, err
	}
	out, err := s.repo.saveBreed(ctx, actor, &id, v, s.now())
	return out, duplicateBreed(err, v.name)
}

func duplicateBreed(err error, name string) error {
	if uniqueViolation(err, "livestock_breed_livestock_name_key") {
		return invalidField("name", fmt.Sprintf("Giống %s đã có", name))
	}
	return err
}

func (s *service) SetLivestockBreedHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.LivestockBreed, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideBreed)
}

func (s *service) DeleteLivestockBreed(ctx context.Context, actor, id uuid.UUID) error {
	return s.repo.deleteBreed(ctx, actor, id, s.now())
}

func (s *service) ListLivestockBreeds(ctx context.Context, f LivestockBreedFilter) (api.LivestockBreedList, error) {
	pg, size := page(f.Page, f.PageSize)
	if f.VisibleOnly {
		pg, size = 1, 0
	}
	return s.repo.listBreeds(ctx, f, pg, size)
}

// --- repository ---

// breedSelect đọc giống kèm tên vật nuôi và cờ đang dùng (quy trình, kế hoạch).
const breedSelect = `
SELECT b.id, b.livestock_id, l.name, b.name, b.raising_days_min, b.raising_days_max, b.yield_unit, b.hidden,
       EXISTS (SELECT 1 FROM process p WHERE p.livestock_breed_id = b.id)
         OR EXISTS (SELECT 1 FROM plan p WHERE p.livestock_breed_id = b.id), b.updated_at
FROM livestock_breed b JOIN livestock l ON l.id = b.livestock_id`

func scanBreed(row pgx.Row) (api.LivestockBreed, error) {
	var b api.LivestockBreed
	err := row.Scan(&b.Id, &b.LivestockId, &b.LivestockName, &b.Name, &b.RaisingDaysMin, &b.RaisingDaysMax, &b.YieldUnit,
		&b.Hidden, &b.InUse, &b.UpdatedAt)
	return b, err
}

var hideBreed = hideSpec[api.LivestockBreed]{update: `UPDATE livestock_breed` + hideUpdate, entity: "livestock_breed", get: getBreed}

// getBreed đọc giống và khóa dòng trong transaction; không có trả NOT_FOUND.
func getBreed(ctx context.Context, tx pgx.Tx, id uuid.UUID) (api.LivestockBreed, error) {
	b, err := scanBreed(tx.QueryRow(ctx, breedSelect+` WHERE b.id = $1 FOR UPDATE OF b`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return b, errNotFound
	}
	if err != nil {
		return b, fmt.Errorf("catalog: đọc giống vật nuôi: %w", err)
	}
	return b, nil
}

// saveBreed tạo (id nil) hoặc sửa giống vật nuôi, ghi audit_log trong cùng transaction. Đổi vật nuôi của giống chỉ
// khi giống chưa có quy trình (quy trình gắn giống phải thuộc đúng vật nuôi).
func (r *repository) saveBreed(ctx context.Context, actor uuid.UUID, id *uuid.UUID, v breedValues, now time.Time) (api.LivestockBreed, error) {
	var out api.LivestockBreed
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		// Khóa vật nuôi (FOR SHARE) để không bị xóa giữa chừng; bước kiểm trước transaction có thể đã đọc ảnh cũ.
		var lid uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM livestock WHERE id = $1 FOR SHARE`, v.livestockID).Scan(&lid)
		if errors.Is(err, pgx.ErrNoRows) {
			return invalidField("livestockId", "Chọn vật nuôi")
		}
		if err != nil {
			return fmt.Errorf("catalog: khóa vật nuôi của giống: %w", err)
		}
		var before *api.LivestockBreed
		var bid uuid.UUID
		if id == nil {
			if bid, err = uuid.NewV7(); err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO livestock_breed (id, livestock_id, name, raising_days_min, raising_days_max, yield_unit, created_by, created_at,
                             updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $7, $8)`,
				bid, v.livestockID, v.name, v.raisingMin, v.raisingMax, string(v.yieldUnit), actor, now); err != nil {
				return fmt.Errorf("catalog: tạo giống vật nuôi: %w", err)
			}
		} else {
			bid = *id
			b, err := getBreed(ctx, tx, bid)
			if err != nil {
				return err
			}
			if b.LivestockId != v.livestockID {
				inUse, err := breedInUse(ctx, tx, bid)
				if err != nil {
					return err
				}
				if inUse {
					return invalidField("livestockId", "Giống đã có quy trình hoặc kế hoạch, không đổi vật nuôi được")
				}
			}
			before = &b
			if _, err := tx.Exec(ctx, `
UPDATE livestock_breed SET livestock_id = $2, name = $3, raising_days_min = $4, raising_days_max = $5, yield_unit = $6,
                           updated_by = $7, updated_at = $8
WHERE id = $1`, bid, v.livestockID, v.name, v.raisingMin, v.raisingMax, string(v.yieldUnit), actor, now); err != nil {
				return fmt.Errorf("catalog: sửa giống vật nuôi: %w", err)
			}
		}
		if out, err = getBreed(ctx, tx, bid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "livestock_breed.create", "livestock_breed", bid, nil, out, now)
		}
		return audit(ctx, tx, actor, "livestock_breed.update", "livestock_breed", bid, *before, out, now)
	})
	return out, err
}

// deleteBreed xóa giống chưa dùng ở đâu; đang dùng trả CONFLICT (Admin ẩn thay cho xóa).
func (r *repository) deleteBreed(ctx context.Context, actor, id uuid.UUID, now time.Time) error {
	return r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := getBreed(ctx, tx, id)
		if err != nil {
			return err
		}
		inUse, err := breedInUse(ctx, tx, id)
		if err != nil {
			return err
		}
		if before.InUse || inUse {
			return errConflict
		}
		if _, err := tx.Exec(ctx, `DELETE FROM livestock_breed WHERE id = $1`, id); err != nil {
			if foreignKeyViolation(err, "process_livestock_breed_id_fkey") || foreignKeyViolation(err, "plan_livestock_breed_id_fkey") {
				return errConflict // vừa có quy trình hoặc kế hoạch trỏ tới giống
			}
			return fmt.Errorf("catalog: xóa giống vật nuôi: %w", err)
		}
		return audit(ctx, tx, actor, "livestock_breed.delete", "livestock_breed", id, before, nil, now)
	})
}

// breedInUse kiểm giống đã có quy trình hoặc kế hoạch bằng một câu đọc mới (gọi sau khi đã khóa dòng giống).
func breedInUse(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var inUse bool
	if err := tx.QueryRow(ctx, `
SELECT EXISTS (SELECT 1 FROM process WHERE livestock_breed_id = $1)
    OR EXISTS (SELECT 1 FROM plan WHERE livestock_breed_id = $1)`, id).Scan(&inUse); err != nil {
		return false, fmt.Errorf("catalog: kiểm giống vật nuôi đang dùng: %w", err)
	}
	return inUse, nil
}

// breedLivestock trả vật nuôi của giống; không có giống trả false.
func (r *repository) breedLivestock(ctx context.Context, breedID uuid.UUID) (uuid.UUID, bool, error) {
	var lid uuid.UUID
	err := r.pool.QueryRow(ctx, `SELECT livestock_id FROM livestock_breed WHERE id = $1`, breedID).Scan(&lid)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("catalog: đọc giống vật nuôi: %w", err)
	}
	return lid, true, nil
}

func (r *repository) listBreeds(ctx context.Context, f LivestockBreedFilter, pg, size int) (api.LivestockBreedList, error) {
	out := api.LivestockBreedList{Items: []api.LivestockBreed{}, Page: pg, PageSize: size}
	const where = `
WHERE (NOT $1 OR (NOT b.hidden AND NOT l.hidden))
  AND ($2 = '' OR search_fold(b.name) LIKE search_fold($2) OR search_fold(l.name) LIKE search_fold($2))
  AND ($3::uuid IS NULL OR b.livestock_id = $3)`
	args := []any{f.VisibleOnly, likePattern(f.Q), f.LivestockID}
	if err := r.pool.QueryRow(ctx, `
SELECT count(*) FROM livestock_breed b JOIN livestock l ON l.id = b.livestock_id`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("catalog: đếm giống vật nuôi: %w", err)
	}
	limit := size
	if limit == 0 {
		limit, out.PageSize = out.Total, out.Total
	}
	rows, err := r.pool.Query(ctx, breedSelect+where+`
ORDER BY l.name, b.name
LIMIT $4 OFFSET $5`, append(args, limit, (pg-1)*max(size, 1))...)
	if err != nil {
		return out, fmt.Errorf("catalog: đọc giống vật nuôi: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.LivestockBreed, error) { return scanBreed(row) })
	if err != nil {
		return out, fmt.Errorf("catalog: đọc giống vật nuôi: %w", err)
	}
	if items != nil {
		out.Items = items
	}
	return out, nil
}
