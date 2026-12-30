package service

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// ticketCols đọc một phiếu. Đã thu: Đã thu là cả số tiền; Ghi nợ bán vật tư lấy ở phiếu xuất (G6-05), thuê máy lấy ở
// service_payment.
const ticketCols = `
SELECT t.id, t.code, t.kind, t.custom_name, t.staff_id, t.team_id, t.recipient_name,
       (SELECT count(*) FROM team_member m WHERE m.htx_id = t.htx_id AND m.team_id = t.team_id),
       t.work_on, t.work_days::text, t.machine_type_id, t.machine_type_name, t.machine_source, t.material_id, t.material_name,
       t.material_unit, t.qty::text, t.unit_price, t.amount, t.payment,
       CASE WHEN t.payment = 'paid' THEN t.amount
            WHEN t.issue_id IS NOT NULL THEN (SELECT COALESCE(sum(p.amount), 0) FROM debt_payment p WHERE p.htx_id = t.htx_id AND p.issue_id = t.issue_id)
            ELSE (SELECT COALESCE(sum(p.amount), 0) FROM service_payment p WHERE p.htx_id = t.htx_id AND p.service_id = t.id) END,
       t.issue_id, i.code, t.note, t.cancelled_at IS NOT NULL, t.cancel_reason, t.created_at, COALESCE(u.full_name, '')
FROM service_ticket t
LEFT JOIN stock_issue i ON i.htx_id = t.htx_id AND i.id = t.issue_id
LEFT JOIN "user" u ON u.id = t.created_by`

func scanTicket(row pgx.Row, today time.Time) (api.ServiceTicket, error) {
	var (
		t                 api.ServiceTicket
		kind, payment     string
		workOn            time.Time
		days, qty, source *string
		members           int
		price, amt, paid  int64
	)
	err := row.Scan(&t.Id, &t.Code, &kind, &t.CustomName, &t.StaffId, &t.TeamId, &t.RecipientName, &members, &workOn, &days,
		&t.MachineTypeId, &t.MachineTypeName, &source, &t.MaterialId, &t.MaterialName, &t.MaterialUnit, &qty, &price, &amt, &payment, &paid,
		&t.IssueId, &t.IssueCode, &t.Note, &t.Cancelled, &t.CancelReason, &t.CreatedAt, &t.CreatedByName)
	if err != nil {
		return t, err
	}
	t.Kind, t.Payment, t.WorkOn = api.ServiceKind(kind), api.PaymentStatus(payment), date(workOn)
	t.UnitPrice, t.Amount, t.Paid = money(price), money(amt), money(paid)
	if t.TeamId != nil {
		t.TeamMemberCount = &members
	}
	if days != nil {
		d := fmtQty(rat(*days))
		t.WorkDays = &d
	}
	if qty != nil {
		q := fmtQty(rat(*qty))
		t.Qty = &q
	}
	if source != nil {
		src := api.MachineSource(*source)
		t.MachineSource = &src
	}
	if t.Payment == api.PaymentStatusDebt && !t.Cancelled {
		r := money(amt - paid)
		t.Remaining = &r
	}
	t.Status = status(t.Kind, workOn, days, t.Cancelled, today)
	return t, nil
}

// status là nhãn DSDichVu (G6-04): Đang làm khi chưa qua ngày làm cuối (ngày làm + số ngày công − 1), Xong, Đã hủy.
func status(kind api.ServiceKind, workOn time.Time, days *string, cancelled bool, today time.Time) api.ServiceStatus {
	if cancelled {
		return api.ServiceStatusCancelled
	}
	end := day(workOn)
	if kind != api.ServiceKindMaterial && days != nil {
		d := rat(*days)
		n := new(big.Int).Quo(new(big.Int).Add(d.Num(), new(big.Int).Sub(d.Denom(), big.NewInt(1))), d.Denom()).Int64()
		if n > 1 {
			end = end.AddDate(0, 0, int(n-1))
		}
	}
	if today.After(end) || (kind == api.ServiceKindMaterial && !today.Before(end)) {
		return api.ServiceStatusDone
	}
	return api.ServiceStatusRunning
}

func (s *service) Get(ctx context.Context, htxID, id uuid.UUID) (api.ServiceTicket, error) {
	t, err := scanTicket(s.repo.pool.QueryRow(ctx, ticketCols+` WHERE t.htx_id = $1 AND t.id = $2`, htxID, id), vnToday(s.now()))
	if errors.Is(err, pgx.ErrNoRows) {
		return t, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return t, fmt.Errorf("service: đọc phiếu: %w", err)
	}
	return t, nil
}

// List là DSDichVu (FN-20 B1): vụ đang chạy (G6-20), tìm theo số phiếu, người nhận, tên dịch vụ, vật tư, loại máy.
func (s *service) List(ctx context.Context, htxID uuid.UUID, f ListFilter) (api.ServiceList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.ServiceList{Items: []api.ServiceTicket{}, Page: page, PageSize: size, WorkDays: "0", Amount: "0"}
	season, err := s.seasons.CurrentSeason(ctx, htxID)
	if err != nil {
		return out, err
	}
	out.Season = season
	var from, to *time.Time
	if season != nil {
		from, to = &season.StartsOn.Time, &season.EndsOn.Time
	}
	const scope = `
WHERE t.htx_id = $1 AND ($2::date IS NULL OR t.work_on BETWEEN $2 AND $3)
  AND ($4 = '' OR search_fold(t.code) LIKE search_fold($4) OR search_fold(t.recipient_name) LIKE search_fold($4) OR search_fold(t.custom_name) LIKE search_fold($4) OR search_fold(t.material_name) LIKE search_fold($4)
       OR search_fold(t.machine_type_name) LIKE search_fold($4))`
	args := []any{htxID, from, to, httpx.LikePattern(f.Q)}
	var days string
	var amt int64
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE t.kind = 'material'), count(*) FILTER (WHERE t.kind IN ('plow', 'pump', 'harvest')),
       count(*) FILTER (WHERE t.kind = 'custom'),
       COALESCE(sum(t.work_days) FILTER (WHERE t.cancelled_at IS NULL), 0)::text,
       COALESCE(sum(t.amount) FILTER (WHERE t.cancelled_at IS NULL), 0)
FROM service_ticket t`+scope, args...).Scan(&out.Counts.All, &out.Counts.Material, &out.Counts.Machine, &out.Counts.Other, &days, &amt); err != nil {
		return out, fmt.Errorf("service: đếm phiếu: %w", err)
	}
	out.WorkDays, out.Amount = fmtQty(rat(days)), money(amt)
	tab := ""
	if f.Tab != nil {
		tab = string(*f.Tab)
	}
	where := scope + `
  AND ($5 = '' OR ($5 = 'material' AND t.kind = 'material') OR ($5 = 'machine' AND t.kind IN ('plow', 'pump', 'harvest'))
       OR ($5 = 'other' AND t.kind = 'custom'))`
	args = append(args, tab)
	if err := s.repo.pool.QueryRow(ctx, `SELECT count(*) FROM service_ticket t`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("service: đếm phiếu: %w", err)
	}
	rows, err := s.repo.pool.Query(ctx, ticketCols+where+` ORDER BY t.work_on DESC, t.code DESC LIMIT $6 OFFSET $7`,
		append(args, size, (page-1)*size)...)
	if err != nil {
		return out, fmt.Errorf("service: đọc phiếu: %w", err)
	}
	today := vnToday(s.now())
	out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.ServiceTicket, error) { return scanTicket(row, today) })
	if err != nil {
		return out, fmt.Errorf("service: đọc phiếu: %w", err)
	}
	return out, nil
}

// Options là danh sách chọn của form: cán bộ đang làm việc, tổ, loại máy, vật tư còn tồn.
func (s *service) Options(ctx context.Context, htxID uuid.UUID) (api.ServiceOptions, error) {
	out := api.ServiceOptions{Teams: []api.ServiceTeamOption{}, Materials: []api.StockItem{}}
	st, err := s.staff.Options(ctx, htxID)
	if err != nil {
		return out, err
	}
	out.Staff = st.Items
	teams, err := s.staff.Teams(ctx, htxID)
	if err != nil {
		return out, err
	}
	for _, t := range teams.Items {
		out.Teams = append(out.Teams, api.ServiceTeamOption{Id: t.Id, Name: t.Name, MemberCount: len(t.Members)})
	}
	if out.MachineTypes, err = s.cat.MachineTypes(ctx); err != nil {
		return out, err
	}
	ov, err := s.stock.Overview(ctx, htxID)
	if err != nil {
		return out, err
	}
	out.WarehouseName = ov.WarehouseName
	for _, it := range ov.Items {
		if rat(it.Qty).Sign() > 0 {
			out.Materials = append(out.Materials, it)
		}
	}
	return out, nil
}

// StaffDebts là dịch vụ thuê máy Ghi nợ còn nợ của cán bộ, chưa hủy (BR-03).
func (s *service) StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT t.id, t.code, t.work_on, t.amount,
       (SELECT COALESCE(sum(p.amount), 0) FROM service_payment p WHERE p.htx_id = t.htx_id AND p.service_id = t.id)
FROM service_ticket t
WHERE t.htx_id = $1 AND t.staff_id = $2 AND t.payment = 'debt' AND t.issue_id IS NULL AND t.cancelled_at IS NULL
ORDER BY t.work_on DESC, t.code DESC`, htxID, staffID)
	if err != nil {
		return nil, fmt.Errorf("service: đọc công nợ: %w", err)
	}
	defer rows.Close()
	out := []api.DebtItem{}
	for rows.Next() {
		var (
			d           api.DebtItem
			on          time.Time
			total, paid int64
		)
		if err := rows.Scan(&d.Id, &d.Code, &on, &total, &paid); err != nil {
			return nil, fmt.Errorf("service: đọc công nợ: %w", err)
		}
		if total-paid <= 0 {
			continue
		}
		d.Kind, d.IssuedOn, d.Total, d.Paid, d.Remaining = api.DebtKindService, date(on), money(total), money(paid), money(total-paid)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("service: đọc công nợ: %w", err)
	}
	return out, nil
}
