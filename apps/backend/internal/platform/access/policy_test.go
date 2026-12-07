package access_test

import (
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
)

func TestDecide(t *testing.T) {
	staff := func(l shared.PermissionLevel) *access.Member {
		return &access.Member{Role: shared.RoleStaff, Granted: l}
	}
	manager := &access.Member{Role: shared.RoleManager}
	tests := []struct {
		name      string
		facts     access.Facts
		need      shared.PermissionLevel
		wantLevel shared.PermissionLevel
		wantCode  shared.ErrorCode
	}{
		{"HTX không tồn tại hoặc ngừng", access.Facts{Member: manager, ModuleEnabled: true}, shared.LevelView, shared.LevelNone, shared.CodeForbidden},
		{"không thuộc HTX", access.Facts{HtxActive: true, ModuleEnabled: true}, shared.LevelView, shared.LevelNone, shared.CodeForbidden},
		{"module tắt", access.Facts{HtxActive: true, Member: manager}, shared.LevelView, shared.LevelNone, shared.CodeModuleDisabled},
		{"Quản lý HTX được Nhập mọi module đã bật", access.Facts{HtxActive: true, ModuleEnabled: true, Member: manager}, shared.LevelEdit, shared.LevelEdit, ""},
		{"Cán bộ chưa được cấp quyền", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff("")}, shared.LevelView, shared.LevelNone, shared.CodeForbidden},
		{"Cán bộ quyền none", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff(shared.LevelNone)}, shared.LevelView, shared.LevelNone, shared.CodeForbidden},
		{"Cán bộ Xem không ghi được", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff(shared.LevelView)}, shared.LevelEdit, shared.LevelView, shared.CodeForbidden},
		{"Cán bộ Xem đọc được", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff(shared.LevelView)}, shared.LevelView, shared.LevelView, ""},
		{"Nhập bao gồm Xem", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff(shared.LevelEdit)}, shared.LevelView, shared.LevelEdit, ""},
		{"Admin chỉ xem", access.Facts{HtxActive: true, ModuleEnabled: true, PlatformAdmin: true}, shared.LevelView, shared.LevelView, ""},
		{"Admin không sửa", access.Facts{HtxActive: true, ModuleEnabled: true, PlatformAdmin: true}, shared.LevelEdit, shared.LevelView, shared.CodeForbidden},
		{"Admin: module tắt", access.Facts{HtxActive: true, PlatformAdmin: true}, shared.LevelView, shared.LevelNone, shared.CodeModuleDisabled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level, code, ok := access.Decide(tt.facts, tt.need)
			if level != tt.wantLevel || code != tt.wantCode || ok != (tt.wantCode == "") {
				t.Errorf("Decide = %q %q %v; muốn %q %q", level, code, ok, tt.wantLevel, tt.wantCode)
			}
		})
	}
}

func TestEffectiveLevelDropsDisabledModules(t *testing.T) {
	if l := access.EffectiveLevel(shared.RoleManager, false, shared.LevelEdit); l != shared.LevelNone {
		t.Errorf("module tắt: %q", l)
	}
	if l := access.EffectiveLevel(shared.RoleStaff, true, "rac"); l != shared.LevelNone {
		t.Errorf("mức lạ: %q", l)
	}
}
