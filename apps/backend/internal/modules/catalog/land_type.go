package catalog

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Q-07 (chốt 08/12/2026): loại đất là danh mục dùng chung do Admin quản lý; HTX chọn khi khai diện tích theo loại
// và thửa (FN-12 B3, B4). Ẩn thay cho xóa: diện tích, thửa đã khai giữ nguyên.

const maxLandTypeName = 100

func checkLandType(in api.LandTypeInput) (string, error) {
	name := cleanName(in.Name)
	var fe fieldErrors
	switch {
	case name == "":
		fe.add("name", "Nhập tên loại đất")
	case len([]rune(name)) > maxLandTypeName:
		fe.add("name", fmt.Sprintf("Tên loại đất tối đa %d ký tự", maxLandTypeName))
	}
	return name, fe.err()
}

func duplicateLandType(err error, name string) error {
	if uniqueViolation(err, "land_type_name_key") {
		return invalidField("name", fmt.Sprintf("Loại đất %s đã có", name))
	}
	return err
}

func (s *service) ListLandTypes(ctx context.Context, visibleOnly bool) (api.LandTypeList, error) {
	items, err := s.repo.listLandTypes(ctx, visibleOnly)
	if err != nil {
		return api.LandTypeList{}, err
	}
	return api.LandTypeList{Items: items}, nil
}

func (s *service) CreateLandType(ctx context.Context, actor uuid.UUID, in api.LandTypeInput) (api.LandType, error) {
	name, err := checkLandType(in)
	if err != nil {
		return api.LandType{}, err
	}
	out, err := s.repo.saveLandType(ctx, actor, nil, name, s.now())
	return out, duplicateLandType(err, name)
}

func (s *service) UpdateLandType(ctx context.Context, actor, id uuid.UUID, in api.LandTypeInput) (api.LandType, error) {
	name, err := checkLandType(in)
	if err != nil {
		return api.LandType{}, err
	}
	out, err := s.repo.saveLandType(ctx, actor, &id, name, s.now())
	return out, duplicateLandType(err, name)
}

func (s *service) SetLandTypeHidden(ctx context.Context, actor, id uuid.UUID, hidden bool) (api.LandType, error) {
	return setHidden(ctx, s.repo, actor, id, hidden, s.now(), hideLandType)
}

// --- repository ---

var hideLandType = hideSpec[api.LandType]{update: `UPDATE land_type` + hideUpdate, entity: "land_type", get: getLandType}

func getLandType(ctx context.Context, q pgx.Tx, id uuid.UUID) (api.LandType, error) {
	var l api.LandType
	err := q.QueryRow(ctx, `SELECT id, name, hidden, updated_at FROM land_type WHERE id = $1`, id).
		Scan(&l.Id, &l.Name, &l.Hidden, &l.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, errNotFound
	}
	if err != nil {
		return l, fmt.Errorf("catalog: đọc loại đất: %w", err)
	}
	return l, nil
}

func (r *repository) listLandTypes(ctx context.Context, visibleOnly bool) ([]api.LandType, error) {
	rows, err := r.pool.Query(ctx, `
SELECT id, name, hidden, updated_at FROM land_type WHERE NOT $1 OR NOT hidden ORDER BY created_at, name`, visibleOnly)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc loại đất: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.LandType, error) {
		var l api.LandType
		err := row.Scan(&l.Id, &l.Name, &l.Hidden, &l.UpdatedAt)
		return l, err
	})
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc loại đất: %w", err)
	}
	if out == nil {
		out = []api.LandType{}
	}
	return out, nil
}

func (r *repository) saveLandType(ctx context.Context, actor uuid.UUID, id *uuid.UUID, name string, now time.Time) (api.LandType, error) {
	var out api.LandType
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var before *api.LandType
		var lid uuid.UUID
		if id == nil {
			newID, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			lid = newID
			if _, err := tx.Exec(ctx, `
INSERT INTO land_type (id, name, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, $4, $3, $4)`,
				lid, name, actor, now); err != nil {
				return fmt.Errorf("catalog: tạo loại đất: %w", err)
			}
		} else {
			lid = *id
			l, err := getLandType(ctx, tx, lid)
			if err != nil {
				return err
			}
			before = &l
			if _, err := tx.Exec(ctx, `UPDATE land_type SET name = $2, updated_by = $3, updated_at = $4 WHERE id = $1`,
				lid, name, actor, now); err != nil {
				return fmt.Errorf("catalog: sửa loại đất: %w", err)
			}
		}
		var err error
		if out, err = getLandType(ctx, tx, lid); err != nil {
			return err
		}
		if before == nil {
			return audit(ctx, tx, actor, "land_type.create", "land_type", lid, nil, out, now)
		}
		return audit(ctx, tx, actor, "land_type.update", "land_type", lid, *before, out, now)
	})
	return out, err
}

// --- handler ---

func (h *Handler) listLandTypes(public bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		res, err := h.svc.ListLandTypes(c.Request.Context(), public)
		respond(c, http.StatusOK, res, err)
	}
}

func (h *Handler) createLandType(c *gin.Context) {
	write(http.StatusCreated, false, func(c *gin.Context, user, _ uuid.UUID, in api.LandTypeInput) (api.LandType, error) {
		return h.svc.CreateLandType(c.Request.Context(), user, in)
	})(c)
}

func (h *Handler) updateLandType(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.LandTypeInput) (api.LandType, error) {
		return h.svc.UpdateLandType(c.Request.Context(), user, id, in)
	})(c)
}

func (h *Handler) landTypeVisibility(c *gin.Context) {
	write(http.StatusOK, true, func(c *gin.Context, user, id uuid.UUID, in api.Visibility) (api.LandType, error) {
		return h.svc.SetLandTypeHidden(c.Request.Context(), user, id, in.Hidden)
	})(c)
}
