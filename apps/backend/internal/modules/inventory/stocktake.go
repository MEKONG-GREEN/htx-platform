package inventory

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
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Kiểm kê (FN-17 B2, B3; BR-03, BR-06; AC-01, AC-02; G5-14).

type stocktakeHead struct {
	id        uuid.UUID
	code      string
	countedOn time.Time
	status    api.StocktakeStatus
	savedAt   *time.Time
	savedBy   *string
	createdBy string
}

func stocktakeHeadOf(ctx context.Context, q querier, htxID, id uuid.UUID, forUpdate bool) (stocktakeHead, error) {
	lock := ""
	if forUpdate {
		lock = " FOR UPDATE OF k"
	}
	var (
		h       stocktakeHead
		status  string
		creator *string
	)
	err := q.QueryRow(ctx, `
SELECT k.id, k.code, k.counted_on, k.status, k.saved_at, s.full_name, c.full_name
FROM stocktake k LEFT JOIN "user" s ON s.id = k.saved_by LEFT JOIN "user" c ON c.id = k.created_by
WHERE k.htx_id = $1 AND k.id = $2`+lock, htxID, id).Scan(&h.id, &h.code, &h.countedOn, &status, &h.savedAt, &h.savedBy, &creator)
	if errors.Is(err, pgx.ErrNoRows) {
		return h, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return h, fmt.Errorf("inventory: đọc phiếu kiểm kê: %w", err)
	}
	h.status = api.StocktakeStatus(status)
	if creator != nil {
		h.createdBy = *creator
	}
	return h, nil
}

// syncDraftLines thêm vào phiếu Nháp các vật tư đã từng có trong kho mà phiếu chưa có (G5-14).
func (s *service) syncDraftLines(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID) error {
	bal, err := balances(ctx, tx, htxID, nil)
	if err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `SELECT material_id FROM stocktake_line WHERE htx_id = $1 AND stocktake_id = $2`, htxID, id)
	if err != nil {
		return fmt.Errorf("inventory: đọc dòng kiểm kê: %w", err)
	}
	have, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return fmt.Errorf("inventory: đọc dòng kiểm kê: %w", err)
	}
	exists := map[uuid.UUID]bool{}
	for _, m := range have {
		exists[m] = true
	}
	missing := []uuid.UUID{}
	for m := range bal {
		if !exists[m] {
			missing = append(missing, m)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	mats, err := s.cat.MaterialsByID(ctx, missing)
	if err != nil {
		return err
	}
	for _, m := range missing {
		mat, ok := mats[m]
		if !ok {
			continue
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO stocktake_line (stocktake_id, material_id, htx_id, material_name, unit, system_qty) VALUES ($1, $2, $3, $4, $5, $6::numeric)`,
			id, m, htxID, mat.Name, mat.Unit, bal[m].FloatString(3)); err != nil {
			return fmt.Errorf("inventory: thêm dòng kiểm kê: %w", err)
		}
	}
	return nil
}

// OpenStocktake mở phiếu kiểm kê Nháp; đang có phiếu Nháp thì trả phiếu đó.
func (s *service) OpenStocktake(ctx context.Context, htxID uuid.UUID, actor Actor, in api.StocktakeCreate) (api.Stocktake, error) {
	if in.Id == uuid.Nil {
		return api.Stocktake{}, httpx.InvalidField("id", "Thiếu id phiếu")
	}
	now := s.now()
	var id uuid.UUID
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT id FROM stocktake WHERE htx_id = $1 AND status = 'draft' ORDER BY created_at LIMIT 1`, htxID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			id = in.Id
			var taken bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stocktake WHERE htx_id = $1 AND id = $2)`, htxID, id).Scan(&taken); err != nil {
				return fmt.Errorf("inventory: kiểm phiếu kiểm kê: %w", err)
			}
			if taken {
				return apperr.New(shared.CodeConflict)
			}
			counted := day(in.CountedOn.Time)
			code, err := doccode.Next(ctx, tx, htxID, doccode.Stocktake, counted.Year())
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
INSERT INTO stocktake (id, htx_id, code, counted_on, status, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, 'draft', $5, $6, $5, $6)`, id, htxID, code, counted, actor.ID, now); err != nil {
				return idTaken(fmt.Errorf("inventory: tạo phiếu kiểm kê: %w", err), "stocktake_pkey")
			}
			if err := audit(ctx, tx, htxID, actor.ID, "stocktake.create", "stocktake", id, nil, nil, nil, now); err != nil {
				return err
			}
		} else if err != nil {
			return fmt.Errorf("inventory: đọc phiếu kiểm kê: %w", err)
		}
		return s.syncDraftLines(ctx, tx, htxID, id)
	})
	if err != nil {
		return api.Stocktake{}, err
	}
	return s.Stocktake(ctx, htxID, id)
}

type stocktakeLine struct {
	api.StocktakeLine
	system, actual *big.Rat
}

func stocktakeLines(ctx context.Context, q querier, htxID, id uuid.UUID, live bool) ([]stocktakeLine, error) {
	rows, err := q.Query(ctx, `
SELECT material_id, material_name, unit, system_qty::text, actual_qty::text, reason, note
FROM stocktake_line WHERE htx_id = $1 AND stocktake_id = $2 ORDER BY material_name, material_id`, htxID, id)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc dòng kiểm kê: %w", err)
	}
	lines, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stocktakeLine, error) {
		var (
			l      stocktakeLine
			reason *string
		)
		if err := row.Scan(&l.MaterialId, &l.MaterialName, &l.Unit, &l.SystemQty, &l.ActualQty, &reason, &l.Note); err != nil {
			return l, err
		}
		if reason != nil {
			r := api.StocktakeReason(*reason)
			l.Reason = &r
		}
		l.system = rat(l.SystemQty)
		if l.ActualQty != nil {
			l.actual = rat(*l.ActualQty)
		}
		return l, nil
	})
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc dòng kiểm kê: %w", err)
	}
	if live && len(lines) > 0 {
		// Phiếu Nháp so với tồn hiện tại.
		ids := make([]uuid.UUID, len(lines))
		for i, l := range lines {
			ids[i] = l.MaterialId
		}
		bal, err := balances(ctx, q, htxID, ids)
		if err != nil {
			return nil, err
		}
		for i := range lines {
			lines[i].system = bal[lines[i].MaterialId]
		}
	}
	for i := range lines {
		l := &lines[i]
		l.SystemQty = fmtQty(l.system)
		if l.actual != nil {
			a := fmtQty(l.actual)
			d := fmtQty(new(big.Rat).Sub(l.actual, l.system))
			l.ActualQty, l.Diff = &a, &d
		}
	}
	return lines, nil
}

func (s *service) Stocktake(ctx context.Context, htxID, id uuid.UUID) (api.Stocktake, error) {
	h, err := stocktakeHeadOf(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.Stocktake{}, err
	}
	lines, err := stocktakeLines(ctx, s.repo.pool, htxID, id, h.status == api.StocktakeStatusDraft)
	if err != nil {
		return api.Stocktake{}, err
	}
	out := api.Stocktake{Id: h.id, Code: h.code, CountedOn: date(h.countedOn), Status: h.status, SavedAt: h.savedAt, SavedByName: h.savedBy,
		CreatedByName: h.createdBy, Lines: make([]api.StocktakeLine, 0, len(lines))}
	for _, l := range lines {
		if l.actual != nil {
			out.CountedCount++
			if l.actual.Cmp(l.system) != 0 {
				out.DiffCount++
			}
		}
		out.Lines = append(out.Lines, l.StocktakeLine)
	}
	return out, nil
}

// SaveStocktake là "Lưu tạm" (save = false) hoặc "Lưu số kiểm kê" (save = true): dòng lệch thiếu lý do thì chặn (AC-02);
// mỗi dòng lệch tạo một điều chỉnh để tồn bằng số thực tế (BR-03, AC-01). Phiếu đã lưu không sửa (BR-06).
func (s *service) SaveStocktake(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.StocktakeInput) (api.Stocktake, error) {
	var fe httpx.FieldErrors
	type lineIn struct {
		actual *big.Rat
		reason *string
		note   *string
	}
	inputs := map[uuid.UUID]lineIn{}
	for _, l := range in.Lines {
		var li lineIn
		if l.ActualQty != nil && strings.TrimSpace(*l.ActualQty) != "" {
			q, ok := parseQty(*l.ActualQty)
			if !ok {
				fe.Add("lines."+l.MaterialId.String()+".actualQty", "Số thực tế không hợp lệ")
				continue
			}
			li.actual = q
		}
		if l.Reason != nil {
			if !l.Reason.Valid() {
				fe.Add("lines."+l.MaterialId.String()+".reason", "Chọn lý do")
				continue
			}
			r := string(*l.Reason)
			li.reason = &r
		}
		li.note = httpx.OptionalText(l.Note)
		if li.note != nil && len([]rune(*li.note)) > 500 {
			fe.Add("lines."+l.MaterialId.String()+".note", "Ghi chú tối đa 500 ký tự")
		}
		inputs[l.MaterialId] = li
	}
	if err := fe.Err(); err != nil {
		return api.Stocktake{}, err
	}
	now := s.now()
	counted := day(in.CountedOn.Time)
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		h, err := stocktakeHeadOf(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if h.status == api.StocktakeStatusSaved {
			return apperr.New(shared.CodeStocktakeSaved)
		}
		if err := s.syncDraftLines(ctx, tx, htxID, id); err != nil {
			return err
		}
		for m, li := range inputs {
			var actual *string
			if li.actual != nil {
				a := li.actual.FloatString(3)
				actual = &a
			}
			tag, err := tx.Exec(ctx, `
UPDATE stocktake_line SET actual_qty = $4::numeric, reason = $5, note = $6 WHERE htx_id = $1 AND stocktake_id = $2 AND material_id = $3`,
				htxID, id, m, actual, li.reason, li.note)
			if err != nil {
				return fmt.Errorf("inventory: lưu dòng kiểm kê: %w", err)
			}
			if tag.RowsAffected() == 0 {
				return httpx.InvalidField("lines."+m.String()+".materialId", "Vật tư không có trong phiếu kiểm kê")
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE stocktake SET counted_on = $3, updated_by = $4, updated_at = $5 WHERE htx_id = $1 AND id = $2`,
			htxID, id, counted, actor.ID, now); err != nil {
			return fmt.Errorf("inventory: lưu phiếu kiểm kê: %w", err)
		}
		if !in.Save {
			return audit(ctx, tx, htxID, actor.ID, "stocktake.draft", "stocktake", id, nil, nil, nil, now)
		}
		lines, err := stocktakeLines(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		var missing httpx.FieldErrors
		for _, l := range lines {
			if l.actual != nil && l.actual.Cmp(l.system) != 0 && l.Reason == nil {
				missing.Add("lines."+l.MaterialId.String()+".reason", "Chọn lý do")
			}
		}
		if n := len(missing); n > 0 {
			// AC-02: "Còn N dòng lệch chưa chọn lý do", chặn lưu.
			missing = append(httpx.FieldErrors{{Path: "lines", Message: fmt.Sprintf("Còn %d dòng lệch chưa chọn lý do", n)}}, missing...)
			return missing.Err()
		}
		adjust := 0
		for _, l := range lines {
			if _, err := tx.Exec(ctx, `UPDATE stocktake_line SET system_qty = $4::numeric WHERE htx_id = $1 AND stocktake_id = $2 AND material_id = $3`,
				htxID, id, l.MaterialId, l.system.FloatString(3)); err != nil {
				return fmt.Errorf("inventory: chốt tồn hệ thống: %w", err)
			}
			if l.actual == nil {
				continue
			}
			diff := new(big.Rat).Sub(l.actual, l.system)
			if diff.Sign() == 0 {
				continue
			}
			// BR-03: mỗi dòng lệch một điều chỉnh, tồn mới bằng số thực tế (AC-01).
			if err := move(ctx, tx, htxID, actor.ID, l.MaterialId, diff, "adjustment", id, counted, now); err != nil {
				return err
			}
			adjust++
		}
		if _, err := tx.Exec(ctx, `UPDATE stocktake SET status = 'saved', saved_at = $3, saved_by = $4 WHERE htx_id = $1 AND id = $2`,
			htxID, id, now, actor.ID); err != nil {
			return fmt.Errorf("inventory: lưu số kiểm kê: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "stocktake.save", "stocktake", id, nil, nil, map[string]int{"adjustments": adjust}, now)
	})
	if err != nil {
		return api.Stocktake{}, err
	}
	return s.Stocktake(ctx, htxID, id)
}

// Stocktakes là lịch sử kiểm kê, mới nhất trước (FN-17 luồng phụ).
func (s *service) Stocktakes(ctx context.Context, htxID uuid.UUID) (api.StocktakeList, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT k.id, k.code, k.counted_on, k.status,
       (SELECT count(*) FROM stocktake_line l WHERE l.stocktake_id = k.id AND l.actual_qty IS NOT NULL),
       (SELECT count(*) FROM stocktake_line l WHERE l.stocktake_id = k.id AND l.actual_qty IS NOT NULL AND l.actual_qty <> l.system_qty)
FROM stocktake k WHERE k.htx_id = $1 ORDER BY k.counted_on DESC, k.code DESC LIMIT 100`, htxID)
	if err != nil {
		return api.StocktakeList{}, fmt.Errorf("inventory: đọc kiểm kê: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.StocktakeSummary, error) {
		var (
			it      api.StocktakeSummary
			counted time.Time
			status  string
		)
		err := row.Scan(&it.Id, &it.Code, &counted, &status, &it.CountedCount, &it.DiffCount)
		it.CountedOn, it.Status = date(counted), api.StocktakeStatus(status)
		return it, err
	})
	if err != nil {
		return api.StocktakeList{}, fmt.Errorf("inventory: đọc kiểm kê: %w", err)
	}
	return api.StocktakeList{Items: items}, nil
}
