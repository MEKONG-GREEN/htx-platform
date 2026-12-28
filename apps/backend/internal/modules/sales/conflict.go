package sales

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Hai người cùng ghi một bước phiếu thu gom hoặc một cuộn mẫu (BRD yêu cầu phi chức năng "Làm việc khi mất mạng"): máy
// chủ giữ bản nhận trước, người gửi sau nhận EDITED_BY_OTHER kèm ai ghi, lúc nào. Các hàm ở đây chạy trong transaction
// đã khóa (repository.inTx).

// written là lần ghi đang giữ trên máy chủ.
type written struct {
	at     time.Time
	by     *uuid.UUID
	byName *string
}

func (w written) isBy(actor uuid.UUID) bool { return w.by != nil && *w.by == actor }

// stepDone báo bước no của phiếu đã xong. Người khác xác nhận: EDITED_BY_OTHER. Chính người gửi xác nhận lại: coi là
// xong, trừ khi số cuộn nhập kho khác số đã ghi (không bỏ số mới mà không báo).
func (s *service) stepDone(ctx context.Context, tx pgx.Tx, htxID, ticketID, actor uuid.UUID, no int, rolls *int) (bool, error) {
	var (
		w        written
		received *int
	)
	err := tx.QueryRow(ctx, `
SELECT s.done_at, s.done_by, u.full_name, t.received_rolls
FROM collection_step s JOIN collection_ticket t ON t.id = s.ticket_id LEFT JOIN "user" u ON u.id = s.done_by
WHERE s.htx_id = $1 AND s.ticket_id = $2 AND s.step_no = $3`, htxID, ticketID, no).Scan(&w.at, &w.by, &w.byName, &received)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("sales: đọc bước: %w", err)
	}
	if !w.isBy(actor) {
		return true, apperr.New(shared.CodeEditedByOther).WithDetails(api.EditedByOther{
			Entity: api.EditedByOtherEntityCollectionStep, EntityId: ticketID, UpdatedAt: w.at, UpdatedByName: w.byName, StepNo: &no,
		})
	}
	if no == stepStock && received != nil && rolls != nil && *received != *rolls {
		return true, httpx.InvalidField("receivedRolls", fmt.Sprintf("Bạn đã nhập kho phiếu này với %d cuộn", *received))
	}
	return true, nil
}

// rollTaken trả EDITED_BY_OTHER khi cuộn rollNo của lô đã được người khác cân. Chính người gửi cân lại thì nil. Lô được
// trả lại để sửa (returnedAt) thì ai cũng cân lại được cuộn đã cân trước lúc trả lại.
func (s *service) rollTaken(ctx context.Context, tx pgx.Tx, htxID, batchID, actor uuid.UUID, rollNo int, returnedAt *time.Time) error {
	var (
		w  written
		id uuid.UUID
	)
	err := tx.QueryRow(ctx, `
SELECT s.id, s.created_at, s.created_by, u.full_name FROM weigh_sample s LEFT JOIN "user" u ON u.id = s.created_by
WHERE s.htx_id = $1 AND s.batch_id = $2 AND s.roll_no = $3`, htxID, batchID, rollNo).Scan(&id, &w.at, &w.by, &w.byName)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sales: đọc cuộn đã cân: %w", err)
	}
	if w.isBy(actor) || (returnedAt != nil && !w.at.After(*returnedAt)) {
		return nil
	}
	return apperr.New(shared.CodeEditedByOther).WithDetails(api.EditedByOther{
		Entity: api.EditedByOtherEntityWeighSample, EntityId: id, UpdatedAt: w.at, UpdatedByName: w.byName, RollNo: &rollNo,
	})
}

// weighedBeforeReturn báo cuộn gửi tới được cân khi máy chưa biết lô bị trả lại (gửi muộn vì mất mạng). So bằng mốc
// updatedAt của lô mà app đang hiện, cùng đồng hồ máy chủ. App bản cũ không gửi mốc đó thì so giờ chụp ảnh, có thể sai khi
// điện thoại chạy lệch giờ; không có cả hai thì không phân biệt được, coi như cân lại.
func weighedBeforeReturn(returnedAt *time.Time, in api.WeighSampleInput) bool {
	switch {
	case returnedAt == nil:
		return false
	case in.BaseUpdatedAt != nil:
		return in.BaseUpdatedAt.Before(*returnedAt)
	default:
		return in.Photo.TakenAt != nil && in.Photo.TakenAt.Before(*returnedAt)
	}
}

// checkReweigh kiểm cuộn gửi tới lô Nháp có được ghi không (rollTaken). Lần cân cũ của lô đã bị trả lại
// (weighedBeforeReturn) thì không phải cân lại: không nhận.
func (s *service) checkReweigh(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, b batchRow, actor uuid.UUID, in api.WeighSampleInput) error {
	late := weighedBeforeReturn(b.ReviewedAt, in)
	if !late {
		return s.rollTaken(ctx, tx, htxID, b.Id, actor, in.RollNo, b.ReviewedAt)
	}
	if err := s.rollTaken(ctx, tx, htxID, b.Id, actor, in.RollNo, nil); err != nil {
		return err
	}
	return httpx.InvalidField("rollNo", fmt.Sprintf("Cuộn số %d cân khi máy chưa biết lô bị trả lại. Vui lòng mở lại lô rồi cân lại.", in.RollNo))
}

// closedToSamples là lỗi khi lô không còn Nháp: cuộn đó người khác đã cân thì báo ai cân, lô vừa đủ cuộn thì báo đủ,
// lô đã duyệt thì báo dữ liệu đã đổi.
func (s *service) closedToSamples(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, b batchRow, actor uuid.UUID, rollNo int) error {
	waiting := b.Status == api.WeighBatchStatusWaitingReview
	var returnedAt *time.Time
	if waiting {
		returnedAt = b.ReviewedAt // lô Chờ duyệt mà có giờ duyệt thì đó là lần trả lại trước; lô đã duyệt thì không phải
	}
	if err := s.rollTaken(ctx, tx, htxID, b.Id, actor, rollNo, returnedAt); err != nil {
		return err
	}
	if waiting {
		return apperr.New(shared.CodeWeighBatchFull)
	}
	return apperr.New(shared.CodeConflict)
}
