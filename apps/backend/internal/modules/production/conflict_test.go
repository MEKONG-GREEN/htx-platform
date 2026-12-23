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
	otherEdit := &stamp{updatedAt: base.Add(time.Minute), updatedBy: &other, updatedByName: &name}
	tests := []struct {
		name  string
		st    stamp
		other *stamp
		want  *stamp // bản báo trong EDITED_BY_OTHER; nil là không xung đột
	}{
		{"chưa ai sửa (updated_by trống), mốc bằng base", stamp{updatedAt: base}, nil, nil},
		{"chưa ai sửa (updated_by trống), sửa sau base", stamp{updatedAt: base.Add(time.Second)}, nil, &stamp{updatedAt: base.Add(time.Second)}},
		{"cùng người gửi sửa sau base, không ai khác sửa", stamp{updatedAt: base.Add(time.Hour), updatedBy: &actor}, nil, nil},
		// Lỗi đã sửa: người khác sửa sau base, rồi chính người gửi sửa ở máy khác; bản mốc cũ không được ghi đè.
		{"cùng người gửi sửa sau base, người khác sửa xen giữa", stamp{updatedAt: base.Add(time.Hour), updatedBy: &actor}, otherEdit, otherEdit},
		{"người khác sửa đúng mốc base", stamp{updatedAt: base, updatedBy: &other}, nil, nil},
		{"người khác sửa trước base", stamp{updatedAt: base.Add(-time.Second), updatedBy: &other}, nil, nil},
		{"người khác sửa sau base dưới 1 ms (cùng mốc khi lưu)", stamp{updatedAt: base.Add(500 * time.Microsecond), updatedBy: &other}, nil, nil},
		{"người khác sửa sau base 1 ms", stamp{updatedAt: base.Add(time.Millisecond), updatedBy: &other}, nil, &stamp{updatedAt: base.Add(time.Millisecond)}},
		{"người khác xóa sau base", stamp{updatedAt: base.Add(time.Minute), updatedBy: &other, updatedByName: &name, deleted: true}, nil,
			&stamp{updatedAt: base.Add(time.Minute), deleted: true}},
		{"chính người gửi đã xóa", stamp{updatedAt: base.Add(time.Minute), updatedBy: &actor, deleted: true}, nil, nil},
	}
	id := uuid.Must(uuid.NewV7())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkStamp(tt.st, tt.other, base, actor, api.EditedByOtherEntityHarvestBatch, id)
			if tt.want == nil {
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
			if !ok || d.EntityId != id || d.Deleted != tt.want.deleted || !d.UpdatedAt.Equal(tt.want.updatedAt) {
				t.Errorf("details = %+v", ae.Details)
			}
		})
	}
}

func TestNeedsHistory(t *testing.T) {
	base := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	actor, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	tests := []struct {
		name string
		st   stamp
		want bool
	}{
		{"chính người gửi sửa sau base", stamp{updatedAt: base.Add(time.Second), updatedBy: &actor}, true},
		{"chính người gửi sửa đúng mốc base", stamp{updatedAt: base, updatedBy: &actor}, false},
		{"người khác sửa sau base (đã đủ để báo xung đột)", stamp{updatedAt: base.Add(time.Second), updatedBy: &other}, false},
		{"chưa ai sửa", stamp{updatedAt: base.Add(time.Second)}, false},
	}
	for _, tt := range tests {
		if got := needsHistory(tt.st, base, actor); got != tt.want {
			t.Errorf("%s: needsHistory = %v, muốn %v", tt.name, got, tt.want)
		}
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
