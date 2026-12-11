package staff

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Tổ (FN-13 luồng phụ, G5-05): tên, tổ trưởng, thành viên là Thành viên HTX; một thành viên thuộc nhiều tổ (quyết định 08/12).
// Chỉ Quản lý HTX thêm, sửa.

func (s *service) Teams(ctx context.Context, htxID uuid.UUID) (api.TeamList, error) {
	items, err := s.repo.teams(ctx, s.repo.pool, htxID, nil)
	return api.TeamList{Items: items}, err
}

func (s *service) CreateTeam(ctx context.Context, htxID uuid.UUID, actor Actor, in api.TeamInput) (api.Team, error) {
	if in.Id == nil || *in.Id == uuid.Nil {
		return api.Team{}, httpx.InvalidField("id", "Thiếu id tổ")
	}
	return s.saveTeam(ctx, htxID, actor, *in.Id, true, in)
}

func (s *service) UpdateTeam(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.TeamInput) (api.Team, error) {
	return s.saveTeam(ctx, htxID, actor, id, false, in)
}

func (s *service) saveTeam(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, create bool, in api.TeamInput) (api.Team, error) {
	if !actor.Manager {
		return api.Team{}, apperr.New(shared.CodeForbidden)
	}
	name := httpx.CleanText(in.Name)
	var fe httpx.FieldErrors
	switch n := len([]rune(name)); {
	case n == 0:
		fe.Add("name", "Nhập tên tổ")
	case n > 120:
		fe.Add("name", "Tên tổ tối đa 120 ký tự")
	}
	members := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	if in.LeaderId != nil {
		members, seen[*in.LeaderId] = append(members, *in.LeaderId), true
	}
	for _, m := range in.MemberIds {
		if !seen[m] {
			members, seen[m] = append(members, m), true
		}
	}
	now := s.now()
	var out api.Team
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		if !create {
			if _, err := s.repo.teams(ctx, tx, htxID, &id); err != nil {
				return err
			}
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM team WHERE htx_id = $1 AND id <> $2 AND lower(name) = lower($3)`,
			htxID, id, name).Scan(&n); err != nil {
			return fmt.Errorf("staff: kiểm tên tổ: %w", err)
		}
		if n > 0 {
			fe.Add("name", "Đã có tổ tên này")
		}
		if len(members) > 0 {
			var found int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM staff_profile WHERE htx_id = $1 AND id = ANY($2)`, htxID, members).Scan(&found); err != nil {
				return fmt.Errorf("staff: kiểm thành viên: %w", err)
			}
			if found != len(members) {
				fe.Add("memberIds", "Thành viên không hợp lệ")
			}
		}
		if err := fe.Err(); err != nil {
			return err
		}
		if create {
			if _, err := tx.Exec(ctx, `
INSERT INTO team (id, htx_id, name, leader_id, created_by, created_at, updated_by, updated_at) VALUES ($1, $2, $3, $4, $5, $6, $5, $6)`,
				id, htxID, name, in.LeaderId, actor.ID, now); err != nil {
				return fmt.Errorf("staff: thêm tổ: %w", err)
			}
		} else if _, err := tx.Exec(ctx, `
UPDATE team SET name = $3, leader_id = $4, updated_by = $5, updated_at = $6 WHERE htx_id = $1 AND id = $2`,
			htxID, id, name, in.LeaderId, actor.ID, now); err != nil {
			return fmt.Errorf("staff: sửa tổ: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM team_member WHERE htx_id = $1 AND team_id = $2 AND NOT (staff_id = ANY($3))`, htxID, id, members); err != nil {
			return fmt.Errorf("staff: sửa thành viên: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO team_member (team_id, staff_id, htx_id) SELECT $2, m, $1 FROM unnest($3::uuid[]) AS m ON CONFLICT DO NOTHING`,
			htxID, id, members); err != nil {
			return fmt.Errorf("staff: sửa thành viên: %w", err)
		}
		action := "team.update"
		if create {
			action = "team.create"
		}
		if err := audit(ctx, tx, htxID, actor.ID, action, "team", id, nil, map[string]any{"name": name, "leaderId": in.LeaderId, "memberIds": members}, now); err != nil {
			return err
		}
		items, err := s.repo.teams(ctx, tx, htxID, &id)
		if err != nil {
			return err
		}
		out = items[0]
		return nil
	})
	return out, err
}

// teams đọc tổ của HTX (id nil là mọi tổ); id có mà không thấy thì NOT_FOUND.
func (r *repository) teams(ctx context.Context, q querier, htxID uuid.UUID, id *uuid.UUID) ([]api.Team, error) {
	rows, err := q.Query(ctx, `
SELECT t.id, t.name, t.updated_at, l.id, l.code, l.full_name, l.status
FROM team t LEFT JOIN staff_profile l ON l.id = t.leader_id
WHERE t.htx_id = $1 AND ($2::uuid IS NULL OR t.id = $2) ORDER BY t.name`, htxID, id)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc tổ: %w", err)
	}
	out := []api.Team{}
	index := map[uuid.UUID]int{}
	for rows.Next() {
		var (
			t                  api.Team
			lid                *uuid.UUID
			lcode, lname, lsta *string
		)
		if err := rows.Scan(&t.Id, &t.Name, &t.UpdatedAt, &lid, &lcode, &lname, &lsta); err != nil {
			rows.Close()
			return nil, fmt.Errorf("staff: đọc tổ: %w", err)
		}
		if lid != nil {
			t.Leader = &api.StaffRef{Id: *lid, Code: *lcode, FullName: *lname, Status: api.RecordStatus(*lsta)}
		}
		t.Members = []api.StaffRef{}
		index[t.Id] = len(out)
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("staff: đọc tổ: %w", err)
	}
	if id != nil && len(out) == 0 {
		return nil, apperr.New(shared.CodeNotFound)
	}
	members, err := q.Query(ctx, `
SELECT m.team_id, s.id, s.code, s.full_name, s.status FROM team_member m JOIN staff_profile s ON s.id = m.staff_id
WHERE m.htx_id = $1 AND ($2::uuid IS NULL OR m.team_id = $2) ORDER BY s.full_name, s.code`, htxID, id)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc thành viên tổ: %w", err)
	}
	defer members.Close()
	for members.Next() {
		var (
			team   uuid.UUID
			m      api.StaffRef
			status string
		)
		if err := members.Scan(&team, &m.Id, &m.Code, &m.FullName, &status); err != nil {
			return nil, fmt.Errorf("staff: đọc thành viên tổ: %w", err)
		}
		m.Status = api.RecordStatus(status)
		if i, ok := index[team]; ok {
			out[i].Members = append(out[i].Members, m)
		}
	}
	if err := members.Err(); err != nil {
		return nil, fmt.Errorf("staff: đọc thành viên tổ: %w", err)
	}
	return out, nil
}

func (r *repository) teamsOf(ctx context.Context, htxID, staffID uuid.UUID) ([]api.TeamRef, error) {
	rows, err := r.pool.Query(ctx, `
SELECT t.id, t.name FROM team t JOIN team_member m ON m.team_id = t.id
WHERE t.htx_id = $1 AND m.staff_id = $2 ORDER BY t.name`, htxID, staffID)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc tổ của thành viên: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.TeamRef, error) {
		var t api.TeamRef
		err := row.Scan(&t.Id, &t.Name)
		return t, err
	})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("staff: đọc tổ của thành viên: %w", err)
	}
	if out == nil {
		out = []api.TeamRef{}
	}
	return out, nil
}

// qrLotsOf trả mã QR đang hiệu lực của hợp đồng bán thuộc kế hoạch có thành viên tham gia (ChiTietHo "Lô truy xuất
// có hộ"). Đọc thẳng plan_member, sales_contract, qr_code như production đọc staff_profile để tránh vòng phụ thuộc.
func (r *repository) qrLotsOf(ctx context.Context, htxID, staffID uuid.UUID) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
SELECT q.code FROM qr_code q
JOIN sales_contract c ON c.id = q.contract_id AND c.htx_id = q.htx_id
WHERE q.htx_id = $1 AND q.revoked_at IS NULL
  AND EXISTS (SELECT 1 FROM plan_member m WHERE m.htx_id = $1 AND m.plan_id = c.plan_id AND m.staff_id = $2)
ORDER BY q.created_at DESC, q.code`, htxID, staffID)
	if err != nil {
		return nil, fmt.Errorf("staff: đọc lô truy xuất của thành viên: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("staff: đọc lô truy xuất của thành viên: %w", err)
	}
	if out == nil {
		out = []string{}
	}
	return out, nil
}
