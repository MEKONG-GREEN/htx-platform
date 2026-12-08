package service

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/doccode"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Actor là người thao tác.
type Actor struct {
	ID uuid.UUID
}

// ListFilter là bộ lọc DSDichVu.
type ListFilter struct {
	Q              *string
	Tab            *api.ServiceTab
	Page, PageSize *int
}

// Service là nghiệp vụ dịch vụ. htxID đã qua access.Guard (module service).
type Service interface {
	List(ctx context.Context, htxID uuid.UUID, f ListFilter) (api.ServiceList, error)
	Options(ctx context.Context, htxID uuid.UUID) (api.ServiceOptions, error)
	Get(ctx context.Context, htxID, id uuid.UUID) (api.ServiceTicket, error)
	Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ServiceInput) (api.ServiceTicket, error)
	Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ServiceInput) (api.ServiceTicket, error)
	Cancel(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.ServiceTicket, error)
	AddPayment(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PaymentInput) (api.ServiceTicket, error)
	MachineReport(ctx context.Context, htxID uuid.UUID, year *int) (api.MachineReport, error)
	MachineReportXLSX(ctx context.Context, htxID uuid.UUID, year *int) ([]byte, int, error)

	// StaffDebts cho module kho: dịch vụ thuê máy Ghi nợ còn nợ của cán bộ (BR-03).
	StaffDebts(ctx context.Context, htxID, staffID uuid.UUID) ([]api.DebtItem, error)
}

type service struct {
	repo    *repository
	cat     Catalog
	staff   Staff
	stock   Stock
	seasons Seasons
	notify  Notifier
	now     func() time.Time
}

var _ Service = (*service)(nil)

// kindLabels là tên loại dịch vụ trong thông báo (FN-20 B2, PhieuDichVu); app dùng nhãn trong vi.ts.
var kindLabels = map[api.ServiceKind]string{
	api.ServiceKindMaterial: "Bán vật tư",
	api.ServiceKindPlow:     "Thuê máy cày",
	api.ServiceKindPump:     "Thuê máy bơm",
	api.ServiceKindHarvest:  "Gặt lúa",
}

type values struct {
	kind          api.ServiceKind
	customName    *string
	staff         *api.StaffOption
	team          *api.Team
	recipient     string
	workOn        time.Time
	workDays      *big.Rat
	machineType   *api.MachineTypeOption
	machineSource *api.MachineSource
	material      *api.Material
	qty           *big.Rat
	unitPrice     int64
	amount        int64
	payment       api.PaymentStatus
	note          *string
}

// validate kiểm form PhieuDichVu / SuaDichVu (FN-20 B2, ngoại lệ; G6-01, G6-03).
func (s *service) validate(ctx context.Context, htxID uuid.UUID, in api.ServiceInput) (values, error) {
	var fe httpx.FieldErrors
	v := values{kind: in.Kind, workOn: day(in.WorkOn.Time), payment: in.Payment, note: httpx.OptionalText(in.Note)}
	if !in.Kind.Valid() {
		fe.Add("kind", "Chọn loại dịch vụ")
	}
	if in.Kind == api.ServiceKindCustom {
		v.customName = httpx.OptionalText(in.CustomName)
		switch {
		case v.customName == nil:
			fe.Add("customName", "Nhập tên loại dịch vụ")
		case len([]rune(*v.customName)) > 100:
			fe.Add("customName", "Tên loại dịch vụ tối đa 100 ký tự")
		}
	}
	if v.note != nil && len([]rune(*v.note)) > 500 {
		fe.Add("note", "Ghi chú tối đa 500 ký tự")
	}
	if in.WorkOn.IsZero() {
		fe.Add("workOn", "Chọn ngày làm")
	}
	// Người nhận: một Cán bộ HTX đang làm việc hoặc một tổ (G6-03); bán vật tư chỉ cho cán bộ (phiếu xuất theo cán bộ).
	const recipientMsg = "Chưa chọn cán bộ HTX nhận dịch vụ"
	switch {
	case in.StaffId != nil && in.TeamId != nil, in.StaffId == nil && in.TeamId == nil:
		fe.Add("staffId", recipientMsg)
	case in.StaffId != nil:
		st, err := s.staff.Active(ctx, htxID, *in.StaffId)
		if isCode(err, shared.CodeNotFound) {
			fe.Add("staffId", recipientMsg)
		} else if err != nil {
			return v, err
		} else {
			v.staff, v.recipient = &st, st.FullName
		}
	default:
		if in.Kind == api.ServiceKindMaterial {
			fe.Add("staffId", "Bán vật tư chọn một cán bộ HTX, không chọn tổ")
			break
		}
		teams, err := s.staff.Teams(ctx, htxID)
		if err != nil {
			return v, err
		}
		for i := range teams.Items {
			if teams.Items[i].Id == *in.TeamId {
				v.team, v.recipient = &teams.Items[i], teams.Items[i].Name
			}
		}
		if v.team == nil {
			fe.Add("staffId", recipientMsg)
		}
	}
	if !in.Payment.Valid() {
		fe.Add("payment", "Chọn Đã thu hoặc Ghi nợ")
	} else if v.team != nil && in.Payment != api.PaymentStatusPaid {
		fe.Add("payment", "Dịch vụ cho tổ chỉ chọn Đã thu vì công nợ tính theo từng cán bộ")
	}
	price, ok := parseMoney(in.UnitPrice)
	if !ok {
		fe.Add("unitPrice", "Đơn giá không hợp lệ")
	}
	v.unitPrice = price
	if in.Kind == api.ServiceKindMaterial {
		if in.MaterialId == nil {
			fe.Add("materialId", "Chọn vật tư bán ra")
		} else {
			mats, err := s.cat.MaterialsByID(ctx, []uuid.UUID{*in.MaterialId})
			if err != nil {
				return v, err
			}
			if m, ok := mats[*in.MaterialId]; ok {
				v.material = &m
			} else {
				fe.Add("materialId", "Chọn vật tư bán ra")
			}
		}
		if in.Qty == nil {
			fe.Add("qty", "Số lượng phải lớn hơn 0")
		} else if q, ok := parseQty(*in.Qty); !ok || q.Sign() <= 0 {
			fe.Add("qty", "Số lượng phải lớn hơn 0")
		} else {
			v.qty = q
		}
		if v.qty != nil && ok {
			v.amount = amount(v.qty, price)
		}
	} else if in.Kind.Valid() {
		if in.WorkDays == nil {
			fe.Add("workDays", "Số ngày công phải lớn hơn 0")
		} else if d, ok := parseQty(*in.WorkDays); !ok || d.Sign() <= 0 || !new(big.Rat).Mul(d, big.NewRat(10, 1)).IsInt() {
			fe.Add("workDays", "Số ngày công phải lớn hơn 0, lẻ tới 0,1")
		} else {
			v.workDays = d
		}
		if v.workDays != nil && ok {
			v.amount = amount(v.workDays, price)
		}
		// Loại máy và nguồn máy cho lịch máy, báo cáo máy (G6-01).
		if in.MachineTypeId == nil {
			fe.Add("machineTypeId", "Chọn loại máy")
		} else {
			types, err := s.cat.MachineTypes(ctx)
			if err != nil {
				return v, err
			}
			for i := range types {
				if types[i].Id == *in.MachineTypeId {
					v.machineType = &types[i]
				}
			}
			if v.machineType == nil {
				fe.Add("machineTypeId", "Chọn loại máy")
			}
		}
		if in.MachineSource == nil || (*in.MachineSource != api.MachineSourceOwn && *in.MachineSource != api.MachineSourceRented) {
			fe.Add("machineSource", "Chọn máy của HTX hoặc thuê ngoài")
		} else {
			v.machineSource = in.MachineSource
		}
	}
	return v, fe.Err()
}

// checkSchedule chặn máy Của HTX trùng lịch ngày (BR-02, AC-01; câu lỗi theo SuaDichVu, G6-02).
func checkSchedule(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, v values, exclude *uuid.UUID) error {
	if v.machineType == nil || v.machineSource == nil || *v.machineSource != api.MachineSourceOwn {
		return nil
	}
	busy, err := machineBusy(ctx, tx, htxID, v.machineType.Id, v.workOn, exclude)
	if err != nil {
		return err
	}
	if busy {
		return scheduleErr(v)
	}
	return nil
}

func scheduleErr(v values) error {
	return httpx.InvalidField("workOn", v.machineType.Name+" đã có lịch ngày này. Chọn ngày khác.")
}

// sell lập phiếu xuất "Bán cho cán bộ" của dịch vụ bán vật tư (G6-05); trả id phiếu xuất.
func sell(ctx context.Context, tx pgx.Tx, htxID, actor uuid.UUID, code string, v values, now time.Time) (*uuid.UUID, error) {
	if v.kind != api.ServiceKindMaterial {
		return nil, nil
	}
	if err := inventory.LockStock(ctx, tx, htxID); err != nil {
		return nil, err
	}
	id := uuid.Must(uuid.NewV7())
	note := "Dịch vụ " + code
	if _, err := inventory.SellInTx(ctx, tx, htxID, inventory.Sale{ID: id, IssuedOn: v.workOn, StaffID: v.staff.Id, StaffName: v.staff.FullName,
		Material: *v.material, Qty: v.qty, UnitPrice: v.unitPrice, Payment: v.payment, Note: &note, QtyField: "qty", ActorID: actor,
		ServiceRef: code}, now); err != nil {
		return nil, err
	}
	return &id, nil
}

func (v values) row() map[string]any {
	out := map[string]any{"kind": v.kind, "customName": v.customName, "recipient": v.recipient, "workOn": v.workOn.Format(time.DateOnly),
		"unitPrice": v.unitPrice, "amount": v.amount, "payment": v.payment}
	if v.staff != nil {
		out["staffId"] = v.staff.Id
	}
	if v.team != nil {
		out["teamId"] = v.team.Id
	}
	if v.workDays != nil {
		out["workDays"] = fmtQty(v.workDays)
	}
	if v.machineType != nil {
		out["machineTypeId"], out["machineSource"] = v.machineType.Id, v.machineSource
	}
	if v.material != nil {
		out["materialId"], out["qty"] = v.material.Id, fmtQty(v.qty)
	}
	return out
}

func (v values) args() []any {
	var staffID, teamID, mtID, matID *uuid.UUID
	var mtName, matName, matUnit, source, days, qty *string
	if v.staff != nil {
		staffID = &v.staff.Id
	}
	if v.team != nil {
		teamID = &v.team.Id
	}
	if v.machineType != nil {
		mtID, mtName = &v.machineType.Id, &v.machineType.Name
		src := string(*v.machineSource)
		source = &src
	}
	if v.material != nil {
		matID, matName, matUnit = &v.material.Id, &v.material.Name, &v.material.Unit
	}
	if v.workDays != nil {
		d := v.workDays.FloatString(1)
		days = &d
	}
	if v.qty != nil {
		q := v.qty.FloatString(3)
		qty = &q
	}
	return []any{string(v.kind), v.customName, staffID, teamID, v.recipient, v.workOn, days, mtID, mtName, source, matID, matName, matUnit,
		qty, v.unitPrice, v.amount, string(v.payment), v.note}
}

// uniqueSchedule đổi lỗi trùng chỉ mục lịch máy (hai yêu cầu cùng lúc) thành câu lỗi của form.
func uniqueSchedule(err error, v values) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == "service_ticket_machine_day_key" {
		return scheduleErr(v)
	}
	return err
}

// Create lưu dịch vụ ("Lưu dịch vụ", FN-20 B2).
func (s *service) Create(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ServiceInput) (api.ServiceTicket, error) {
	if in.Id == uuid.Nil {
		return api.ServiceTicket{}, httpx.InvalidField("id", "Thiếu id phiếu")
	}
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.ServiceTicket{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM service_ticket WHERE id = $1)`, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("service: kiểm phiếu: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		if err := checkSchedule(ctx, tx, htxID, v, nil); err != nil {
			return err
		}
		code, err := doccode.Next(ctx, tx, htxID, doccode.Service, v.workOn.Year())
		if err != nil {
			return err
		}
		issueID, err := sell(ctx, tx, htxID, actor.ID, code, v, now)
		if err != nil {
			return err
		}
		args := append([]any{in.Id, htxID, code}, v.args()...)
		args = append(args, issueID, actor.ID, now)
		if _, err := tx.Exec(ctx, `
INSERT INTO service_ticket (id, htx_id, code, kind, custom_name, staff_id, team_id, recipient_name, work_on, work_days, machine_type_id,
  machine_type_name, machine_source, material_id, material_name, material_unit, qty, unit_price, amount, payment, note, issue_id,
  created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::numeric, $11, $12, $13, $14, $15, $16, $17::numeric, $18, $19, $20, $21, $22,
  $23, $24, $23, $24)`, args...); err != nil {
			return uniqueSchedule(fmt.Errorf("service: lưu phiếu: %w", err), v)
		}
		return audit(ctx, tx, htxID, actor.ID, "service.create", in.Id, nil, nil, v.row(), now)
	})
	if err != nil {
		return api.ServiceTicket{}, err
	}
	out, err := s.Get(ctx, htxID, in.Id)
	if err != nil {
		return out, err
	}
	// "Hộ nhận thông báo kèm số tiền" (DichVuXong): cán bộ có tài khoản app.
	s.notifyCharge(ctx, htxID, v, out)
	return out, nil
}

func (s *service) notifyCharge(ctx context.Context, htxID uuid.UUID, v values, t api.ServiceTicket) {
	if s.notify == nil || v.staff == nil {
		return
	}
	users, err := s.staff.UserIDs(ctx, htxID, []uuid.UUID{v.staff.Id})
	if err != nil || users[v.staff.Id] == uuid.Nil {
		return
	}
	name := kindLabels[t.Kind]
	if t.CustomName != nil {
		name = *t.CustomName
	}
	pay := "đã thu"
	if t.Payment == api.PaymentStatusDebt {
		pay = "ghi nợ"
	}
	// Thông báo không chặn việc lưu phiếu; lỗi bỏ qua vì phiếu đã lưu (chưa có outbox, như G2).
	_, _ = s.notify.Create(ctx, htxID, notification.Draft{UserID: users[v.staff.Id], Type: api.NotificationTypeServiceCharge,
		Title: name + " · " + t.Code,
		Body:  "Ngày làm " + t.WorkOn.Format("02/01/2006") + " · " + viMoney(t.Amount) + " đ · " + pay})
}

// viMoney định dạng tiền kiểu Việt Nam: 2400000 → 2.400.000.
func viMoney(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return b.String()
}

type current struct {
	code      string
	kind      api.ServiceKind
	issueID   *uuid.UUID
	payment   api.PaymentStatus
	amount    int64
	cancelled bool
}

func loadCurrent(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID) (current, error) {
	var (
		c    current
		kind string
		pay  string
	)
	err := tx.QueryRow(ctx, `
SELECT code, kind, issue_id, payment, amount, cancelled_at IS NOT NULL FROM service_ticket WHERE htx_id = $1 AND id = $2 FOR UPDATE`,
		htxID, id).Scan(&c.code, &kind, &c.issueID, &pay, &c.amount, &c.cancelled)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return c, fmt.Errorf("service: đọc phiếu: %w", err)
	}
	c.kind, c.payment = api.ServiceKind(kind), api.PaymentStatus(pay)
	if c.cancelled {
		return c, apperr.New(shared.CodeDocumentCancelled)
	}
	return c, nil
}

// paidOf trả số đã ghi thu của dịch vụ Ghi nợ (ở phiếu xuất với bán vật tư).
func paidOf(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID, c current) (int64, error) {
	if c.payment != api.PaymentStatusDebt {
		return 0, nil
	}
	if c.issueID != nil {
		return inventory.IssuePaid(ctx, tx, htxID, *c.issueID)
	}
	return servicePaid(ctx, tx, htxID, id)
}

// Update lưu SuaDichVu. Phiếu Ghi nợ đã ghi thu tiền không sửa được (G6-23): hủy rồi tạo dịch vụ mới.
func (s *service) Update(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ServiceInput) (api.ServiceTicket, error) {
	v, err := s.validate(ctx, htxID, in)
	if err != nil {
		return api.ServiceTicket{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := loadCurrent(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		paid, err := paidOf(ctx, tx, htxID, id, c)
		if err != nil {
			return err
		}
		if paid > 0 {
			return httpx.InvalidField("payment", "Dịch vụ đã ghi thu tiền nên không sửa được. Hủy dịch vụ rồi tạo dịch vụ mới.")
		}
		if err := checkSchedule(ctx, tx, htxID, v, &id); err != nil {
			return err
		}
		// Bán vật tư: hủy phiếu xuất cũ bằng chứng từ đảo rồi lập phiếu mới (không xóa, CLAUDE.md).
		if c.issueID != nil {
			if err := inventory.LockStock(ctx, tx, htxID); err != nil {
				return err
			}
			if err := inventory.CancelSaleInTx(ctx, tx, htxID, actor.ID, *c.issueID, "Sửa dịch vụ "+c.code, now); err != nil {
				return err
			}
		}
		issueID, err := sell(ctx, tx, htxID, actor.ID, c.code, v, now)
		if err != nil {
			return err
		}
		args := append([]any{htxID, id}, v.args()...)
		args = append(args, issueID, actor.ID, now)
		if tag, err := tx.Exec(ctx, `
UPDATE service_ticket SET kind = $3, custom_name = $4, staff_id = $5, team_id = $6, recipient_name = $7, work_on = $8,
  work_days = $9::numeric, machine_type_id = $10, machine_type_name = $11, machine_source = $12, material_id = $13, material_name = $14,
  material_unit = $15, qty = $16::numeric, unit_price = $17, amount = $18, payment = $19, note = $20, issue_id = $21, updated_by = $22,
  updated_at = $23
WHERE htx_id = $1 AND id = $2`, args...); err != nil {
			return uniqueSchedule(fmt.Errorf("service: sửa phiếu: %w", err), v)
		} else if tag.RowsAffected() != 1 {
			return fmt.Errorf("service: sửa phiếu: %d dòng", tag.RowsAffected())
		}
		return audit(ctx, tx, htxID, actor.ID, "service.update", id, nil, nil, v.row(), now)
	})
	if err != nil {
		return api.ServiceTicket{}, err
	}
	return s.Get(ctx, htxID, id)
}

// Cancel "Hủy dịch vụ": trả lịch máy, hoàn tồn qua phiếu xuất đảo (AC-02). Phiếu không xóa.
func (s *service) Cancel(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.CancelInput) (api.ServiceTicket, error) {
	reason := httpx.OptionalText(&in.Reason)
	if reason == nil {
		return api.ServiceTicket{}, httpx.InvalidField("reason", "Nhập lý do hủy")
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		c, err := loadCurrent(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		if c.issueID != nil {
			if err := inventory.LockStock(ctx, tx, htxID); err != nil {
				return err
			}
			if err := inventory.CancelSaleInTx(ctx, tx, htxID, actor.ID, *c.issueID, "Hủy dịch vụ "+c.code+": "+*reason, now); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `
UPDATE service_ticket SET cancelled_at = $3, cancelled_by = $4, cancel_reason = $5 WHERE htx_id = $1 AND id = $2`,
			htxID, id, now, actor.ID, *reason); err != nil {
			return fmt.Errorf("service: hủy phiếu: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "service.cancel", id, reason, nil, nil, now)
	})
	if err != nil {
		return api.ServiceTicket{}, err
	}
	return s.Get(ctx, htxID, id)
}

// AddPayment "Ghi đã thu" cho dịch vụ thuê máy Ghi nợ (BR-03). Bán vật tư thu ở phiếu xuất.
func (s *service) AddPayment(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PaymentInput) (api.ServiceTicket, error) {
	var fe httpx.FieldErrors
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id")
	}
	amt, ok := parseMoney(in.Amount)
	if !ok || amt <= 0 {
		fe.Add("amount", "Số tiền phải lớn hơn 0")
	}
	if err := fe.Err(); err != nil {
		return api.ServiceTicket{}, err
	}
	now := s.now()
	err := s.repo.inTx(ctx, htxID, func(tx pgx.Tx) error {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM service_payment WHERE id = $1)`, in.Id).Scan(&exists); err != nil {
			return fmt.Errorf("service: kiểm khoản thu: %w", err)
		}
		if exists {
			return apperr.New(shared.CodeConflict)
		}
		c, err := loadCurrent(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		if c.payment != api.PaymentStatusDebt || c.issueID != nil {
			return httpx.InvalidField("amount", "Phiếu này không ghi nợ")
		}
		paid, err := servicePaid(ctx, tx, htxID, id)
		if err != nil {
			return err
		}
		if amt > c.amount-paid {
			return httpx.InvalidField("amount", "Số tiền lớn hơn số còn nợ")
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO service_payment (id, htx_id, service_id, amount, paid_on, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			in.Id, htxID, id, amt, day(in.PaidOn.Time), actor.ID, now); err != nil {
			return fmt.Errorf("service: ghi đã thu: %w", err)
		}
		return audit(ctx, tx, htxID, actor.ID, "service.payment", id, nil, nil,
			map[string]any{"paymentId": in.Id, "amount": amt, "paidOn": day(in.PaidOn.Time).Format(time.DateOnly)}, now)
	})
	if err != nil {
		return api.ServiceTicket{}, err
	}
	return s.Get(ctx, htxID, id)
}

func isCode(err error, code shared.ErrorCode) bool {
	var e *apperr.Error
	return errors.As(err, &e) && e.Code == code
}
