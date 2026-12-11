package admindata

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// reviewTables là bảng của từng loại bản ghi (danh sách cố định, không ghép từ dữ liệu người dùng).
var reviewTables = map[api.ReviewEntity]string{
	api.ReviewEntityPlan: "plan", api.ReviewEntityDiaryStep: "diary_step", api.ReviewEntityHarvest: "harvest_batch",
	api.ReviewEntityContract: "sales_contract", api.ReviewEntityReceipt: "stock_receipt", api.ReviewEntityIssue: "stock_issue",
	api.ReviewEntityService: "service_ticket", api.ReviewEntityTask: "task", api.ReviewEntityStaff: "staff_profile",
}

// reviewLinks là màn mobile mở khi bấm thông báo (FN-28).
var reviewLinks = map[api.ReviewEntity]string{
	api.ReviewEntityPlan: "NKVu?planId=", api.ReviewEntityDiaryStep: "NKChiTiet?id=", api.ReviewEntityContract: "SuaDonBan?id=",
	api.ReviewEntityReceipt: "SuaPhieuNhap?id=", api.ReviewEntityIssue: "ChiTietPhieuXuat?id=", api.ReviewEntityService: "SuaDichVu?id=",
	api.ReviewEntityTask: "ChiTietViec?id=", api.ReviewEntityStaff: "ChiTietHo?id=",
}

const reviewNoteMax = 1000

type manager struct {
	id    uuid.UUID
	email *string
}

// RequestReview là "Yêu cầu HTX xem lại" (FN-31 B5, G8-08): lưu yêu cầu, rồi sau khi commit báo cho mọi Quản lý HTX
// đang hoạt động bằng thông báo trong app và email. Không sửa bản ghi của HTX (BR-01).
func (s *service) RequestReview(ctx context.Context, actor uuid.UUID, in api.ReviewRequestInput) (api.ReviewRequest, error) {
	note := httpx.CleanText(in.Note)
	var fe httpx.FieldErrors
	table, ok := reviewTables[in.Entity]
	if !ok {
		fe.Add("entity", "Giá trị không hợp lệ")
	}
	switch {
	case note == "":
		fe.Add("note", "Nhập ghi chú để HTX biết cần xem lại gì")
	case utf8.RuneCountInString(note) > reviewNoteMax:
		fe.Add("note", "Ghi chú tối đa 1.000 ký tự")
	}
	if err := fe.Err(); err != nil {
		return api.ReviewRequest{}, err
	}
	var (
		htxID  uuid.UUID
		planID *uuid.UUID
	)
	sql := `SELECT htx_id, NULL::uuid FROM ` + table + ` WHERE id = $1`
	if in.Entity == api.ReviewEntityHarvest {
		sql = `SELECT htx_id, plan_id FROM harvest_batch WHERE id = $1`
	}
	if err := s.pool.QueryRow(ctx, sql, in.EntityId).Scan(&htxID, &planID); err != nil {
		if isNoRows(err) {
			return api.ReviewRequest{}, apperr.New(shared.CodeNotFound)
		}
		return api.ReviewRequest{}, fmt.Errorf("admindata: đọc bản ghi cần xem lại: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.ReviewRequest{}, fmt.Errorf("admindata: tạo id: %w", err)
	}
	now := s.now()
	out := api.ReviewRequest{Id: id, HtxId: htxID, Entity: in.Entity, EntityId: in.EntityId, Note: note, CreatedAt: now}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
INSERT INTO review_request (id, htx_id, entity, entity_id, note, created_by, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			id, htxID, string(in.Entity), in.EntityId, note, actor, now); err != nil {
			return fmt.Errorf("admindata: lưu yêu cầu xem lại: %w", err)
		}
		if _, err := tx.Exec(ctx, `
INSERT INTO audit_log (htx_id, user_id, action, entity, entity_id, after, created_at)
VALUES ($1, $2, 'review.request', $3, $4, jsonb_build_object('note', $5::text), $6)`,
			htxID, actor, string(in.Entity), in.EntityId.String(), note, now); err != nil {
			return fmt.Errorf("admindata: ghi audit: %w", err)
		}
		return tx.QueryRow(ctx, `SELECT full_name FROM "user" WHERE id = $1`, actor).Scan(&out.CreatedByName)
	})
	if err != nil {
		return out, err
	}
	s.notifyManagers(ctx, htxID, in, planID, note)
	return out, nil
}

// notifyManagers gửi sau khi đã lưu: lỗi chỉ ghi log (không có địa chỉ email, nội dung ghi chú).
func (s *service) notifyManagers(ctx context.Context, htxID uuid.UUID, in api.ReviewRequestInput, planID *uuid.UUID, note string) {
	managers, err := s.managers(ctx, htxID)
	if err != nil {
		s.logger.ErrorContext(ctx, "đọc Quản lý HTX để báo yêu cầu xem lại thất bại", "htx_id", htxID, "err", err)
		return
	}
	link := reviewLinks[in.Entity] + in.EntityId.String()
	if in.Entity == api.ReviewEntityHarvest && planID != nil {
		link = "SuaSanLuong?planId=" + planID.String() + "&id=" + in.EntityId.String()
	}
	const title = "Admin yêu cầu xem lại dữ liệu"
	var msgs []mail.Message
	for _, m := range managers {
		if s.notify != nil {
			if _, err := s.notify.Create(ctx, htxID, notification.Draft{UserID: m.id, Type: api.NotificationTypeAdminReview,
				Title: title, Body: note, Link: link}); err != nil {
				s.logger.ErrorContext(ctx, "tạo thông báo yêu cầu xem lại thất bại", "htx_id", htxID, "err", err)
			}
		}
		if m.email != nil && *m.email != "" {
			msgs = append(msgs, mail.Message{To: *m.email, Subject: title, Body: "Chào anh/chị,\n\n" +
				"Admin Mekong Green đề nghị HTX xem lại một bản ghi trên App HTX.\n\nGhi chú của Admin:\n" + note +
				"\n\nMở App HTX, vào mục Thông báo để xem bản ghi. Admin không sửa dữ liệu của HTX.\n"})
		}
	}
	if len(msgs) == 0 {
		return
	}
	if s.mailer == nil || !s.mailer.Enabled() {
		s.logger.WarnContext(ctx, "chưa cấu hình SMTP: không gửi email yêu cầu xem lại", "htx_id", htxID)
		return
	}
	bg := context.WithoutCancel(ctx)
	s.dispatch(func() {
		for _, m := range msgs {
			c, cancel := context.WithTimeout(bg, 30*time.Second)
			if err := s.mailer.Send(c, m); err != nil {
				s.logger.ErrorContext(c, "gửi email yêu cầu xem lại thất bại", "htx_id", htxID, "err", err)
			}
			cancel()
		}
	})
}

func (s *service) managers(ctx context.Context, htxID uuid.UUID) ([]manager, error) {
	rows, err := s.pool.Query(ctx, `
SELECT u.id, u.email FROM membership m JOIN "user" u ON u.id = m.user_id
WHERE m.htx_id = $1 AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active' ORDER BY u.id`, htxID)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc Quản lý HTX: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (manager, error) {
		var m manager
		err := r.Scan(&m.id, &m.email)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc Quản lý HTX: %w", err)
	}
	return out, nil
}

// reviews là lịch sử yêu cầu xem lại của một bản ghi (G8-08), mới nhất trước.
func (s *service) reviews(ctx context.Context, htxID, entityID uuid.UUID) ([]api.ReviewRequest, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id, r.htx_id, r.entity, r.entity_id, r.note, u.full_name, r.created_at
FROM review_request r JOIN "user" u ON u.id = r.created_by
WHERE r.htx_id = $1 AND r.entity_id = $2 ORDER BY r.created_at DESC`, htxID, entityID)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc yêu cầu xem lại: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.ReviewRequest, error) {
		var v api.ReviewRequest
		err := r.Scan(&v.Id, &v.HtxId, &v.Entity, &v.EntityId, &v.Note, &v.CreatedByName, &v.CreatedAt)
		return v, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc yêu cầu xem lại: %w", err)
	}
	if out == nil {
		out = []api.ReviewRequest{}
	}
	return out, nil
}
