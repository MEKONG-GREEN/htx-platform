package inventory

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Phiếu xuất kho (FN-19) và công nợ vật tư của Thành viên HTX (FN-13 BR-03, G5-06).

type issueLine struct {
	material   api.Material
	materialID uuid.UUID
	qty        *big.Rat
	price, amt *int64
	position   int
	inputIndex int
}

type issueValues struct {
	issuedOn           time.Time
	purpose            api.IssuePurpose
	planID, stepID     *uuid.UUID
	planName, stepName *string
	staff              api.StaffOption
	reason, note       *string
	payment            *api.PaymentStatus
	total              *int64
	lines              []issueLine
}

// validateIssue kiểm form PhieuXuat (FN-19 B2–B4, ngoại lệ; G5-09, G5-10).
func (s *service) validateIssue(ctx context.Context, htxID uuid.UUID, in api.IssueInput) (issueValues, error) {
	var fe httpx.FieldErrors
	v := issueValues{issuedOn: day(in.IssuedOn.Time), purpose: in.Purpose, note: httpx.OptionalText(in.Note), reason: httpx.OptionalText(in.Reason)}
	if !in.Purpose.Valid() {
		fe.Add("purpose", "Chọn mục đích xuất")
	}
	// Người nhận (cho kế hoạch, khác) hoặc thành viên mua (bán); thành viên ngừng không chọn được ở phiếu mới (FN-13 AC-02).
	staffMsg := "Chọn người nhận hàng"
	if in.Purpose == api.IssuePurposeSale {
		staffMsg = "Chọn thành viên HTX"
	}
	if in.StaffId == nil {
		fe.Add("staffId", staffMsg)
	} else if st, err := s.staff.Active(ctx, htxID, *in.StaffId); isCode(err, shared.CodeNotFound) {
		fe.Add("staffId", staffMsg)
	} else if err != nil {
		return v, err
	} else {
		v.staff = st
	}
	// Xuất cho kế hoạch: vật tư thuộc nhóm dùng được cho loại kế hoạch (vật nuôi, cây trồng).
	var planDomain *api.ProcessDomain
	switch in.Purpose {
	case api.IssuePurposePlan:
		if in.PlanId == nil {
			fe.Add("planId", "Chọn kế hoạch")
			break
		}
		p, err := s.plans.MaterialPlan(ctx, htxID, *in.PlanId)
		if isCode(err, shared.CodeNotFound) {
			fe.Add("planId", "Chọn kế hoạch")
			break
		}
		if err != nil {
			return v, err
		}
		if p.Status == api.PlanStatusClosed {
			fe.Add("planId", "Kế hoạch đã chốt vụ")
			break
		}
		name := p.CropName + " " + p.VarietyName
		v.planID, v.planName = &p.Id, &name
		d := api.ProcessDomain(p.Kind)
		planDomain = &d
		if in.StepId == nil {
			fe.Add("stepId", "Chọn bước quy trình")
			break
		}
		for _, st := range p.Steps {
			if st.Id == *in.StepId {
				id, n := st.Id, st.Name
				v.stepID, v.stepName = &id, &n
			}
		}
		if v.stepID == nil {
			fe.Add("stepId", "Chọn bước quy trình")
		}
	case api.IssuePurposeSale:
		if in.Payment == nil || !in.Payment.Valid() {
			fe.Add("payment", "Chọn Đã thu hoặc Ghi nợ")
		} else {
			v.payment = in.Payment
		}
		var zero int64
		v.total = &zero
	case api.IssuePurposeOther:
		if v.reason == nil {
			fe.Add("reason", "Nhập lý do xuất")
		}
	}
	if v.reason != nil && len([]rune(*v.reason)) > 500 {
		fe.Add("reason", "Lý do tối đa 500 ký tự")
	}
	if len(in.Lines) == 0 {
		fe.Add("lines", "Thêm ít nhất một vật tư")
	}
	ids := make([]uuid.UUID, 0, len(in.Lines))
	for _, l := range in.Lines {
		ids = append(ids, l.MaterialId)
	}
	mats, err := s.materials(ctx, ids, nil)
	if err != nil {
		return v, err
	}
	for i, l := range in.Lines {
		p := fmt.Sprintf("lines.%d.", i)
		line := issueLine{materialID: l.MaterialId, position: i + 1, inputIndex: i}
		m, ok := mats[l.MaterialId]
		switch {
		case !ok:
			fe.Add(p+"materialId", "Chọn vật tư")
		case planDomain != nil && !catalog.MaterialGroupAllowed(*planDomain, m.Group):
			fe.Add(p+"materialId", catalog.MaterialGroupMessage(*planDomain))
		}
		line.material = m
		if q, ok := parseQty(l.Qty); !ok || q.Sign() <= 0 {
			fe.Add(p+"qty", "Số lượng phải lớn hơn 0")
		} else {
			line.qty = q
		}
		if in.Purpose == api.IssuePurposeSale {
			// Bán cho thành viên HTX: thành tiền = số lượng × giá bán (BR-02).
			if l.UnitPrice == nil || strings.TrimSpace(*l.UnitPrice) == "" {
				fe.Add(p+"unitPrice", "Nhập giá bán")
			} else if n, ok := parseMoney(*l.UnitPrice); !ok {
				fe.Add(p+"unitPrice", "Giá bán không hợp lệ")
			} else if line.qty != nil {
				a, ok := amount(line.qty, n)
				if ok {
					*v.total, ok = addAmount(*v.total, a)
				}
				if !ok {
					fe.Add(p+"qty", amountTooLarge)
				}
				line.price, line.amt = &n, &a
			}
		}
		v.lines = append(v.lines, line)
	}
	return v, fe.Err()
}

// checkStock chặn xuất quá tồn (BR-01, AC-01): báo ở mọi dòng của vật tư thiếu.
func checkStock(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, lines []issueLine) error {
	need := map[uuid.UUID]*big.Rat{}
	ids := []uuid.UUID{}
	for _, l := range lines {
		if _, ok := need[l.materialID]; !ok {
			need[l.materialID] = new(big.Rat)
			ids = append(ids, l.materialID)
		}
		need[l.materialID].Add(need[l.materialID], l.qty)
	}
	bal, err := balances(ctx, tx, htxID, ids)
	if err != nil {
		return err
	}
	var fe httpx.FieldErrors
	for _, l := range lines {
		if need[l.materialID].Cmp(bal[l.materialID]) > 0 {
			fe.Add(fmt.Sprintf("lines.%d.qty", l.inputIndex),
				"Kho chỉ còn "+viQty(bal[l.materialID])+" "+l.material.Unit+". Nhập số nhỏ hơn hoặc lập phiếu nhập thêm.")
		}
	}
	return fe.Err()
}

// CreateIssue lưu phiếu xuất ("Xuất kho"): giảm tồn, không xuất âm kho (FN-19).
func (s *service) CreateIssue(ctx context.Context, htxID uuid.UUID, actor Actor, in api.IssueInput) (api.Issue, error) {
	if in.Id == nil || *in.Id == uuid.Nil {
		return api.Issue{}, httpx.InvalidField("id", "Thiếu id phiếu")
	}
	id := *in.Id
	v, err := s.validateIssue(ctx, htxID, in)
	if err != nil {
		return api.Issue{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_issue WHERE htx_id = $1 AND id = $2)`, htxID, id).Scan(&exists); err != nil {
			return fmt.Errorf("inventory: kiểm phiếu xuất: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		if err := checkStock(ctx, tx, htxID, v.lines); err != nil {
			return err
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Issue, v.issuedOn.Year())
		if err != nil {
			return err
		}
		var payment *string
		if v.payment != nil {
			p := string(*v.payment)
			payment = &p
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, plan_id, plan_name, diary_step_id, step_name, staff_id, staff_name,
  reason, payment, total, note, created_by, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)`, id, htxID, code, v.issuedOn, string(v.purpose),
			v.planID, v.planName, v.stepID, v.stepName, v.staff.Id, v.staff.FullName, v.reason, payment, v.total, v.note, actor.ID, now); err != nil {
			return idTaken(fmt.Errorf("inventory: lưu phiếu xuất: %w", err), "stock_issue_pkey")
		}
		b := &pgx.Batch{}
		for _, l := range v.lines {
			b.Queue(`
INSERT INTO stock_issue_line (id, issue_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8::numeric, $9, $10)`, uuid.Must(uuid.NewV7()), id, htxID, l.position, l.materialID,
				l.material.Name, l.material.Unit, l.qty.FloatString(3), l.price, l.amt)
			queueMove(b, htxID, actor.ID, l.materialID, new(big.Rat).Neg(l.qty), "issue", id, v.issuedOn, now)
		}
		if err := sendBatch(ctx, tx, b, "ghi dòng phiếu xuất"); err != nil {
			return err
		}
		lines := make([]map[string]any, 0, len(v.lines))
		for _, l := range v.lines {
			lines = append(lines, map[string]any{"materialId": l.materialID, "qty": fmtQty(l.qty), "unitPrice": l.price})
		}
		return audit(ctx, tx, htxID, actor.ID, "issue.create", "stock_issue", id, nil, nil, map[string]any{
			"issuedOn": v.issuedOn.Format(time.DateOnly), "purpose": v.purpose, "planId": v.planID, "stepId": v.stepID,
			"staffId": v.staff.Id, "payment": v.payment, "total": v.total, "lines": lines}, now)
	})
	if err != nil {
		return api.Issue{}, err
	}
	return s.Issue(ctx, htxID, id)
}

// CancelIssue hủy phiếu xuất: tồn được hoàn lại bằng dòng đảo, không xóa (FN-19 luồng phụ).
func (s *service) CancelIssue(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.Issue, error) {
	reason := httpx.OptionalText(&in.Reason)
	if reason == nil {
		return api.Issue{}, httpx.InvalidField("reason", "Nhập lý do hủy")
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var cancelled bool
		err := tx.QueryRow(ctx, `SELECT cancelled_at IS NOT NULL FROM stock_issue WHERE htx_id = $1 AND id = $2`, htxID, id).Scan(&cancelled)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(shared.CodeNotFound)
		}
		if err != nil {
			return fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
		}
		if cancelled {
			return apperr.New(shared.CodeDocumentCancelled)
		}
		// Phiếu bán do dịch vụ lập (FN-20, G6-05) chỉ hủy, sửa ở phiếu dịch vụ; hủy ở đây làm dịch vụ lệch với kho.
		// Liên kết nằm ở service_ticket.issue_id; module dịch vụ ghi liên kết sau khi khóa kho nên đọc ở đây không bị chen.
		var fromService bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM service_ticket WHERE htx_id = $1 AND issue_id = $2)`, htxID, id).
			Scan(&fromService); err != nil {
			return fmt.Errorf("inventory: kiểm phiếu dịch vụ của phiếu xuất: %w", err)
		}
		if fromService {
			return apperr.New(shared.CodeIssueFromService)
		}
		if _, err := reverse(ctx, tx, htxID, actor.ID, id, vnToday(now), now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
UPDATE stock_issue SET cancelled_at = $3, cancelled_by = $4, cancel_reason = $5 WHERE htx_id = $1 AND id = $2`,
			htxID, id, now, actor.ID, *reason); err != nil {
			return fmt.Errorf("inventory: hủy phiếu xuất: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "issue.cancel", "stock_issue", id, reason, nil, nil, now)
	})
	if err != nil {
		return api.Issue{}, err
	}
	return s.Issue(ctx, htxID, id)
}

// AddPayment "Ghi đã thu" cho phiếu bán Ghi nợ, thu đủ hoặc một phần (G5-06).
func (s *service) AddPayment(ctx context.Context, htxID uuid.UUID, actor Actor, issueID uuid.UUID, in api.PaymentInput) (api.Issue, error) {
	var fe httpx.FieldErrors
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id")
	}
	amt, ok := parseMoney(in.Amount)
	if !ok || amt <= 0 {
		fe.Add("amount", "Số tiền phải lớn hơn 0")
	}
	if err := fe.Err(); err != nil {
		return api.Issue{}, err
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM debt_payment WHERE htx_id = $1 AND id = $2)`, htxID, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("inventory: kiểm khoản thu: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		var (
			purpose     string
			payment     *string
			total, paid *int64
			cancelled   bool
		)
		err := tx.QueryRow(ctx, `
SELECT i.purpose, i.payment, i.total, i.cancelled_at IS NOT NULL,
       (SELECT COALESCE(sum(amount), 0) FROM debt_payment p WHERE p.htx_id = i.htx_id AND p.issue_id = i.id)
FROM stock_issue i WHERE i.htx_id = $1 AND i.id = $2`, htxID, issueID).Scan(&purpose, &payment, &total, &cancelled, &paid)
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.New(shared.CodeNotFound)
		}
		if err != nil {
			return fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
		}
		if cancelled {
			return apperr.New(shared.CodeDocumentCancelled)
		}
		if purpose != string(api.IssuePurposeSale) || payment == nil || *payment != string(api.PaymentStatusDebt) {
			return httpx.InvalidField("amount", "Phiếu này không ghi nợ")
		}
		if amt > *total-*paid {
			return httpx.InvalidField("amount", "Số tiền lớn hơn số còn nợ")
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO debt_payment (id, htx_id, issue_id, amount, paid_on, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			in.Id, htxID, issueID, amt, day(in.PaidOn.Time), actor.ID, now); err != nil {
			return idTaken(fmt.Errorf("inventory: ghi đã thu: %w", err), "debt_payment_pkey")
		}
		return audit(ctx, tx, htxID, actor.ID, "issue.payment", "stock_issue", issueID, nil, nil,
			map[string]any{"paymentId": in.Id, "amount": amt, "paidOn": day(in.PaidOn.Time).Format(time.DateOnly)}, now)
	})
	if err != nil {
		return api.Issue{}, err
	}
	return s.Issue(ctx, htxID, issueID)
}

func (s *service) Issue(ctx context.Context, htxID, id uuid.UUID) (api.Issue, error) {
	var (
		it          api.Issue
		issued      time.Time
		purpose     string
		payment     *string
		total, paid *int64
		cancelled   *time.Time
		creator     *string
	)
	err := s.repo.pool.QueryRow(ctx, `
SELECT i.id, i.code, i.issued_on, i.purpose, i.plan_id, i.plan_name, i.diary_step_id, i.step_name, i.staff_id, i.staff_name,
       i.reason, i.payment, i.total, i.note, i.cancelled_at, i.cancel_reason, u.full_name, i.created_at,
       (SELECT sum(amount) FROM debt_payment p WHERE p.htx_id = i.htx_id AND p.issue_id = i.id)
FROM stock_issue i LEFT JOIN "user" u ON u.id = i.created_by
WHERE i.htx_id = $1 AND i.id = $2`, htxID, id).Scan(&it.Id, &it.Code, &issued, &purpose, &it.PlanId, &it.PlanName, &it.StepId,
		&it.StepName, &it.StaffId, &it.StaffName, &it.Reason, &payment, &total, &it.Note, &cancelled, &it.CancelReason, &creator,
		&it.CreatedAt, &paid)
	if errors.Is(err, pgx.ErrNoRows) {
		return it, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return it, fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
	}
	it.IssuedOn, it.Purpose, it.Cancelled = date(issued), api.IssuePurpose(purpose), cancelled != nil
	if creator != nil {
		it.CreatedByName = *creator
	}
	if payment != nil {
		p := api.PaymentStatus(*payment)
		it.Payment = &p
	}
	if total != nil {
		var got int64
		if paid != nil {
			got = *paid
		}
		if it.Payment != nil && *it.Payment == api.PaymentStatusPaid {
			got = *total
		}
		t, g := money(*total), money(got)
		it.Total, it.Paid = &t, &g
		if it.Payment != nil && *it.Payment == api.PaymentStatusDebt {
			r := money(*total - got)
			it.Remaining = &r
		}
	}
	lines, err := s.issueLines(ctx, htxID, []uuid.UUID{id})
	if err != nil {
		return it, err
	}
	it.Lines = lines[id]
	if it.Lines == nil {
		it.Lines = []api.IssueLine{}
	}
	ids := make([]uuid.UUID, 0, len(it.Lines))
	for _, l := range it.Lines {
		ids = append(ids, l.MaterialId)
	}
	if it.Stock, err = s.stockItems(ctx, s.repo.pool, htxID, ids); err != nil {
		return it, err
	}
	return it, nil
}

func (s *service) issueLines(ctx context.Context, htxID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID][]api.IssueLine, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT issue_id, id, material_id, material_name, unit, qty::text, unit_price, amount
FROM stock_issue_line WHERE htx_id = $1 AND issue_id = ANY($2) ORDER BY issue_id, position`, htxID, ids)
	if err != nil {
		return nil, fmt.Errorf("inventory: đọc dòng phiếu xuất: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]api.IssueLine{}
	for rows.Next() {
		var (
			issue      uuid.UUID
			l          api.IssueLine
			price, amt *int64
		)
		if err := rows.Scan(&issue, &l.Id, &l.MaterialId, &l.MaterialName, &l.Unit, &l.Qty, &price, &amt); err != nil {
			return nil, fmt.Errorf("inventory: đọc dòng phiếu xuất: %w", err)
		}
		l.Qty = fmtQty(rat(l.Qty))
		if price != nil {
			p := money(*price)
			l.UnitPrice = &p
		}
		if amt != nil {
			a := money(*amt)
			l.Amount = &a
		}
		out[issue] = append(out[issue], l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inventory: đọc dòng phiếu xuất: %w", err)
	}
	return out, nil
}

// Issues là DSPhieuXuat: tìm theo số phiếu, kế hoạch, thành viên; tab theo mục đích (FN-19 B1).
func (s *service) Issues(ctx context.Context, htxID uuid.UUID, f ListFilter, purpose *api.IssuePurpose) (api.IssueList, error) {
	page, size := httpx.Paging(f.Page, f.PageSize)
	out := api.IssueList{Items: []api.IssueSummary{}, Page: page, PageSize: size}
	var p *string
	if purpose != nil {
		v := string(*purpose)
		p = &v
	}
	const where = `
WHERE i.htx_id = $1 AND ($2 = '' OR search_fold(i.code) LIKE search_fold($2) OR search_fold(i.plan_name) LIKE search_fold($2) OR search_fold(i.staff_name) LIKE search_fold($2))
  AND ($3::text IS NULL OR i.purpose = $3)`
	args := []any{htxID, httpx.LikePattern(f.Q), p}
	if err := s.repo.pool.QueryRow(ctx, `SELECT count(*) FROM stock_issue i`+where, args...).Scan(&out.Total); err != nil {
		return out, fmt.Errorf("inventory: đếm phiếu xuất: %w", err)
	}
	// Số trên chip tab: theo ô tìm kiếm, không theo tab đang chọn.
	if err := s.repo.pool.QueryRow(ctx, `
SELECT count(*), count(*) FILTER (WHERE i.purpose = 'plan'), count(*) FILTER (WHERE i.purpose = 'sale'),
       count(*) FILTER (WHERE i.purpose = 'other')
FROM stock_issue i WHERE i.htx_id = $1 AND ($2 = '' OR search_fold(i.code) LIKE search_fold($2) OR search_fold(i.plan_name) LIKE search_fold($2) OR search_fold(i.staff_name) LIKE search_fold($2))`,
		htxID, httpx.LikePattern(f.Q)).Scan(&out.Counts.All, &out.Counts.Plan, &out.Counts.Sale, &out.Counts.Other); err != nil {
		return out, fmt.Errorf("inventory: đếm phiếu xuất theo tab: %w", err)
	}
	rows, err := s.repo.pool.Query(ctx, `
SELECT i.id, i.code, i.issued_on, i.purpose, COALESCE(i.plan_name, i.staff_name), i.step_name, i.total, i.payment,
       i.cancelled_at IS NOT NULL
FROM stock_issue i`+where+`
ORDER BY i.issued_on DESC, i.code DESC LIMIT $4 OFFSET $5`, append(args, size, (page-1)*size)...)
	if err != nil {
		return out, fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
	}
	out.Items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (api.IssueSummary, error) {
		var (
			it      api.IssueSummary
			issued  time.Time
			purpose string
			total   *int64
			payment *string
		)
		err := row.Scan(&it.Id, &it.Code, &issued, &purpose, &it.Target, &it.StepName, &total, &payment, &it.Cancelled)
		it.IssuedOn, it.Purpose = date(issued), api.IssuePurpose(purpose)
		if payment != nil {
			ps := api.PaymentStatus(*payment)
			it.Payment = &ps
		}
		if total != nil {
			t := money(*total)
			it.Total = &t
		}
		return it, err
	})
	if err != nil {
		return out, fmt.Errorf("inventory: đọc phiếu xuất: %w", err)
	}
	ids := make([]uuid.UUID, 0, len(out.Items))
	for _, it := range out.Items {
		ids = append(ids, it.Id)
	}
	lines, err := s.issueLines(ctx, htxID, ids)
	if err != nil {
		return out, err
	}
	for i := range out.Items {
		out.Items[i].Lines = lines[out.Items[i].Id]
		if out.Items[i].Lines == nil {
			out.Items[i].Lines = []api.IssueLine{}
		}
	}
	return out, nil
}

// StaffDebt là công nợ của thành viên = phiếu bán Ghi nợ − đã thu (FN-13 BR-03), cộng dịch vụ thuê máy Ghi nợ (FN-20 BR-03);
// phiếu đã hủy không tính.
func (s *service) StaffDebt(ctx context.Context, htxID, staffID uuid.UUID) (api.StaffDebt, error) {
	out := api.StaffDebt{StaffId: staffID, Items: []api.DebtItem{}}
	rows, err := s.repo.pool.Query(ctx, `
SELECT i.id, i.code, i.issued_on, i.total,
       (SELECT COALESCE(sum(amount), 0) FROM debt_payment p WHERE p.htx_id = i.htx_id AND p.issue_id = i.id)
FROM stock_issue i
WHERE i.htx_id = $1 AND i.staff_id = $2 AND i.purpose = 'sale' AND i.payment = 'debt' AND i.cancelled_at IS NULL
ORDER BY i.issued_on DESC, i.code DESC`, htxID, staffID)
	if err != nil {
		return out, fmt.Errorf("inventory: đọc công nợ: %w", err)
	}
	defer rows.Close()
	var remaining int64
	for rows.Next() {
		var (
			d           api.DebtItem
			issued      time.Time
			total, paid int64
		)
		if err := rows.Scan(&d.Id, &d.Code, &issued, &total, &paid); err != nil {
			return out, fmt.Errorf("inventory: đọc công nợ: %w", err)
		}
		if total-paid <= 0 {
			continue
		}
		d.Kind, d.IssuedOn, d.Total, d.Paid, d.Remaining = api.DebtKindIssue, date(issued), money(total), money(paid), money(total-paid)
		remaining += total - paid
		out.Items = append(out.Items, d)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("inventory: đọc công nợ: %w", err)
	}
	rows.Close()
	// Dịch vụ thuê máy Ghi nợ (FN-20 BR-03); bán vật tư qua dịch vụ đã nằm ở phiếu xuất (G6-05).
	if s.services != nil {
		more, err := s.services.StaffDebts(ctx, htxID, staffID)
		if err != nil {
			return out, err
		}
		for _, d := range more {
			r, ok := new(big.Int).SetString(d.Remaining, 10)
			if !ok {
				return out, fmt.Errorf("inventory: công nợ dịch vụ không hợp lệ: %q", d.Remaining)
			}
			remaining += r.Int64()
			out.Items = append(out.Items, d)
		}
		slices.SortStableFunc(out.Items, func(a, b api.DebtItem) int {
			if c := b.IssuedOn.Compare(a.IssuedOn.Time); c != 0 {
				return c
			}
			return strings.Compare(b.Code, a.Code)
		})
	}
	out.Remaining = money(remaining)
	return out, nil
}

func isCode(err error, code shared.ErrorCode) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == code
}
