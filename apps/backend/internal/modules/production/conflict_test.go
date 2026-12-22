package production

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

func TestCheckStamp(t *testing.T) {
	base := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	actor, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	name := "Quản lý A"
	tests := []struct {
		name     string
		st       stamp
		conflict bool
	}{
		{"chưa ai sửa (updated_by trống), mốc bằng base", stamp{updatedAt: base}, false},
		{"chưa ai sửa (updated_by trống), sửa sau base", stamp{updatedAt: base.Add(time.Second)}, true},
		{"cùng người gửi sửa sau base", stamp{updatedAt: base.Add(time.Hour), updatedBy: &actor}, false},
		{"người khác sửa đúng mốc base", stamp{updatedAt: base, updatedBy: &other}, false},
		{"người khác sửa trước base", stamp{updatedAt: base.Add(-time.Second), updatedBy: &other}, false},
		{"người khác sửa sau base dưới 1 ms (cùng mốc khi lưu)", stamp{updatedAt: base.Add(500 * time.Microsecond), updatedBy: &other}, false},
		{"người khác sửa sau base 1 ms", stamp{updatedAt: base.Add(time.Millisecond), updatedBy: &other}, true},
		{"người khác xóa sau base", stamp{updatedAt: base.Add(time.Minute), updatedBy: &other, updatedByName: &name, deleted: true}, true},
		{"chính người gửi đã xóa", stamp{updatedAt: base.Add(time.Minute), updatedBy: &actor, deleted: true}, false},
	}
	id := uuid.Must(uuid.NewV7())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkStamp(tt.st, base, actor, api.EditedByOtherEntityHarvestBatch, id)
			if !tt.conflict {
				if err != nil {
					t.Fatalf("checkStamp = %v, muốn nil", err)
				}
				return
			}
			var ae *apperr.Error
			if !errors.As(err, &ae) || ae.Code != shared.CodeEditedByOther {
				t.Fatalf("checkStamp = %v, muốn EDITED_BY_OTHER", err)
			}
			d, ok := ae.Details.(api.EditedByOther)
			if !ok || d.EntityId != id || d.Deleted != tt.st.deleted || !d.UpdatedAt.Equal(tt.st.updatedAt) {
				t.Errorf("details = %+v", ae.Details)
			}
		})
	}
}

func TestBaseFrom(t *testing.T) {
	if _, err := baseFrom(time.Time{}); err == nil {
		t.Error("baseFrom(0) không báo thiếu mốc")
	}
	if _, err := requireBase(nil); err == nil {
		t.Error("requireBase(nil) không báo thiếu mốc")
	}
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	if got, err := requireBase(&at); err != nil || !got.Equal(at) {
		t.Errorf("requireBase = %v, %v", got, err)
	}
}
