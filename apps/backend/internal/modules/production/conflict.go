package production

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

// Chống ghi đè khi làm việc mất mạng (BRD yêu cầu phi chức năng "Làm việc khi mất mạng"): app gửi baseUpdatedAt là
// updatedAt của bản đã tải về. Bản trên máy chủ đã được người khác sửa (hoặc xóa) sau mốc đó thì giữ bản máy chủ, trả
// EDITED_BY_OTHER kèm ai sửa, lúc nào để app báo người dùng xem lại. Chính người gửi sửa sau mốc đó (các thao tác của
// họ xếp hàng lúc mất mạng, gửi lần lượt) không tính là xung đột, trừ khi giữa mốc đó và lần sửa của họ còn có người
// khác sửa (xem lịch sử trong audit_log): gửi bản dựa trên mốc cũ sẽ ghi đè thay đổi của người kia.

// stamp là lần sửa gần nhất của một bản ghi trên máy chủ.
type stamp struct {
	updatedAt     time.Time
	updatedBy     *uuid.UUID
	updatedByName *string
	deleted       bool
}

// baseFrom báo thiếu baseUpdatedAt (app bản cũ chưa gửi): không có mốc thì không biết có ghi đè bản người khác.
func baseFrom(t time.Time) (time.Time, error) {
	if t.IsZero() {
		return time.Time{}, httpx.InvalidField("baseUpdatedAt", "Thiếu mốc sửa của bản đã tải về, vui lòng cập nhật app")
	}
	return t, nil
}

// requireBase là baseFrom cho trường không bắt buộc trong OpenAPI.
func requireBase(base *time.Time) (time.Time, error) {
	if base == nil {
		return baseFrom(time.Time{})
	}
	return baseFrom(*base)
}

// afterBase báo mốc t sau base. So tới mili giây (cột lưu timestamp(3), API trả lại đúng mốc đó).
func afterBase(t, base time.Time) bool {
	return t.Truncate(time.Millisecond).After(base.Truncate(time.Millisecond))
}

// byActor báo lần sửa gần nhất là của chính người gửi.
func byActor(s stamp, actor uuid.UUID) bool {
	return s.updatedBy != nil && *s.updatedBy == actor
}

// needsHistory báo phải xem audit_log: bản ghi đổi sau base nhưng lần sửa gần nhất là của chính người gửi, nên chưa
// biết giữa base và lần đó có người khác sửa không.
func needsHistory(s stamp, base time.Time, actor uuid.UUID) bool {
	return afterBase(s.updatedAt, base) && byActor(s, actor)
}

// checkStamp trả EDITED_BY_OTHER khi bản máy chủ đã được người khác sửa sau base. other là lần sửa gần nhất của người
// khác sau base theo audit_log (otherEdit), chỉ cần khi needsHistory; nil là không có.
func checkStamp(s stamp, other *stamp, base time.Time, actor uuid.UUID, entity api.EditedByOtherEntity, id uuid.UUID) error {
	if !afterBase(s.updatedAt, base) {
		return nil
	}
	if byActor(s, actor) {
		if other == nil {
			return nil
		}
		s = *other
	}
	return apperr.New(shared.CodeEditedByOther).WithDetails(api.EditedByOther{
		Entity: entity, EntityId: id, UpdatedAt: s.updatedAt, UpdatedByName: s.updatedByName, Deleted: s.deleted,
	})
}

// editActions là các thao tác (audit_log.action) làm đổi nội dung bản ghi; thêm ảnh (diary.photo) không tính. Thêm
// thao tác ghi mới cho bước nhật ký hay đợt thu thì thêm vào đây.
var editActions = map[api.EditedByOtherEntity][]string{
	api.EditedByOtherEntityDiaryStep:    {"diary.confirm", "diary.update", "diary.unconfirm"},
	api.EditedByOtherEntityHarvestBatch: {"harvest.create", "harvest.update", "harvest.delete"},
}

// otherEdit đọc lần sửa gần nhất của người khác (không phải actor) sau base trong audit_log; không có thì nil.
func (r *repository) otherEdit(ctx context.Context, q querier, htxID uuid.UUID, entity api.EditedByOtherEntity, id, actor uuid.UUID, base time.Time) (*stamp, error) {
	var (
		st     stamp
		action string
	)
	err := q.QueryRow(ctx, `
SELECT a.created_at, a.user_id, u.full_name, a.action FROM audit_log a LEFT JOIN "user" u ON u.id = a.user_id
WHERE a.htx_id = $1 AND a.entity = $2 AND a.entity_id = $3 AND a.created_at > $4
  AND a.user_id IS DISTINCT FROM $5 AND a.action = ANY($6)
ORDER BY a.created_at DESC, a.id DESC LIMIT 1`,
		htxID, string(entity), id.String(), base.Truncate(time.Millisecond), actor, editActions[entity],
	).Scan(&st.updatedAt, &st.updatedBy, &st.updatedByName, &action)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("production: đọc lịch sử sửa: %w", err)
	}
	st.deleted = action == "harvest.delete"
	return &st, nil
}

// checkEdit là checkStamp, đọc thêm audit_log khi cần (needsHistory).
func (s *service) checkEdit(ctx context.Context, q querier, htxID uuid.UUID, st stamp, base time.Time, actor uuid.UUID, entity api.EditedByOtherEntity, id uuid.UUID) error {
	var other *stamp
	if needsHistory(st, base, actor) {
		o, err := s.repo.otherEdit(ctx, q, htxID, entity, id, actor, base)
		if err != nil {
			return err
		}
		other = o
	}
	return checkStamp(st, other, base, actor, entity, id)
}

// Thứ tự khóa trong transaction sửa bước nhật ký, đợt thu: kế hoạch trước (lockPlan), rồi tới bản ghi (lockStep,
// lockBatch), giống Xác nhận, Ghi và Kết thúc thu hoạch, để hai transaction không chờ nhau (deadlock). Lấy giờ ghi
// (s.now()) sau khi đã khóa bản ghi: chờ khóa xong mới ghi, mốc sửa (updated_at) không bị lùi so với bản vừa thay.

const stepStampSQL = `
SELECT d.updated_at, d.updated_by, u.full_name FROM diary_step d LEFT JOIN "user" u ON u.id = d.updated_by
WHERE d.htx_id = $1 AND d.id = $2`

const batchStampSQL = `
SELECT b.updated_at, b.updated_by, u.full_name, b.deleted_at IS NOT NULL
FROM harvest_batch b LEFT JOIN "user" u ON u.id = b.updated_by
WHERE b.htx_id = $1 AND b.id = $2`

// lockPlan khóa kế hoạch tới hết transaction.
func (s *service) lockPlan(ctx context.Context, tx pgx.Tx, htxID, planID uuid.UUID) error {
	_, err := s.repo.plan(ctx, tx, htxID, planID, vnToday(s.now()), true)
	return err
}

func readStepStamp(ctx context.Context, q querier, sql string, htxID, id uuid.UUID) (stamp, error) {
	var st stamp
	err := q.QueryRow(ctx, sql, htxID, id).Scan(&st.updatedAt, &st.updatedBy, &st.updatedByName)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, notFound()
	}
	if err != nil {
		return st, fmt.Errorf("production: đọc lần sửa bước nhật ký: %w", err)
	}
	return st, nil
}

// guardStep kiểm sớm, ngoài transaction, bước nhật ký chưa bị người khác sửa sau base: bước bị người khác bỏ xác
// nhận thì báo "người khác đã sửa", không báo "chưa xác nhận". lockStep kiểm lại trong transaction.
func (s *service) guardStep(ctx context.Context, htxID, id uuid.UUID, actor Actor, base time.Time) error {
	st, err := readStepStamp(ctx, s.repo.pool, stepStampSQL, htxID, id)
	if err != nil {
		return err
	}
	return s.checkEdit(ctx, s.repo.pool, htxID, st, base, actor.ID, api.EditedByOtherEntityDiaryStep, id)
}

// lockStep khóa bước nhật ký tới hết transaction rồi kiểm chưa bị người khác sửa sau base.
func (s *service) lockStep(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID, actor Actor, base time.Time) error {
	st, err := readStepStamp(ctx, tx, stepStampSQL+` FOR UPDATE OF d`, htxID, id)
	if err != nil {
		return err
	}
	return s.checkEdit(ctx, tx, htxID, st, base, actor.ID, api.EditedByOtherEntityDiaryStep, id)
}

// batchPlan đọc kế hoạch của đợt thu, kể cả đợt đã xóa, để khóa kế hoạch trước đợt thu.
func (r *repository) batchPlan(ctx context.Context, q querier, htxID, id uuid.UUID) (uuid.UUID, error) {
	var planID uuid.UUID
	err := q.QueryRow(ctx, `SELECT plan_id FROM harvest_batch WHERE htx_id = $1 AND id = $2`, htxID, id).Scan(&planID)
	if errors.Is(err, pgx.ErrNoRows) {
		return planID, notFound()
	}
	if err != nil {
		return planID, fmt.Errorf("production: đọc kế hoạch của đợt thu: %w", err)
	}
	return planID, nil
}

// lockBatch khóa đợt thu tới hết transaction rồi kiểm chưa bị người khác sửa hay xóa sau base. Trả lần sửa gần nhất
// để DeleteHarvest biết đợt đã bị chính người gửi xóa (gửi lại lần nữa, hay xóa ở máy khác) thì coi là xong.
func (s *service) lockBatch(ctx context.Context, tx pgx.Tx, htxID, id uuid.UUID, actor Actor, base time.Time) (stamp, error) {
	var st stamp
	err := tx.QueryRow(ctx, batchStampSQL+` FOR UPDATE OF b`, htxID, id).
		Scan(&st.updatedAt, &st.updatedBy, &st.updatedByName, &st.deleted)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, notFound()
	}
	if err != nil {
		return st, fmt.Errorf("production: đọc lần sửa đợt thu: %w", err)
	}
	if st.deleted && byActor(st, actor.ID) {
		// Chính người gửi đã xóa đợt: kết quả họ muốn đã có, không ghi đè ai. DeleteHarvest coi là xong; sửa thì
		// editableBatch báo không tìm thấy.
		return st, nil
	}
	return st, s.checkEdit(ctx, tx, htxID, st, base, actor.ID, api.EditedByOtherEntityHarvestBatch, id)
}

// confirmedByOther trả EDITED_BY_OTHER khi bước đã được người khác xác nhận: người gửi (thường xác nhận lúc mất mạng)
// biết ai đã xác nhận, lúc nào. Bước chưa xác nhận hay do chính người gửi xác nhận thì nil. Bước Thu hoạch tự xong khi
// ghi sản lượng, không phải ai xác nhận.
func (s *service) confirmedByOther(ctx context.Context, q querier, htxID, actor uuid.UUID, st api.DiaryStep) error {
	if st.IsHarvest || st.Status != api.DiaryStepStatusConfirmed || st.ConfirmedAt == nil {
		return nil
	}
	var by *uuid.UUID
	err := q.QueryRow(ctx, `SELECT confirmed_by FROM diary_step WHERE htx_id = $1 AND id = $2`, htxID, st.Id).Scan(&by)
	if err != nil {
		return fmt.Errorf("production: đọc người xác nhận bước: %w", err)
	}
	if by != nil && *by == actor {
		return nil
	}
	return apperr.New(shared.CodeEditedByOther).WithDetails(api.EditedByOther{
		Entity: api.EditedByOtherEntityDiaryStep, EntityId: st.Id, UpdatedAt: *st.ConfirmedAt,
		UpdatedByName: st.ConfirmedByName, StepNo: &st.Position,
	})
}
