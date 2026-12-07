package access_test

import (
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
)

func TestDecide(t *testing.T) {
	tests := []struct {
		name     string
		facts    access.Facts
		required shared.PermissionLevel
		wantOK   bool
		wantCode shared.ErrorCode
	}{
		{"không thuộc HTX", access.Facts{}, shared.LevelView, false, shared.CodeForbidden},
		{"HTX tắt module", access.Facts{IsMember: true, Granted: shared.LevelEdit}, shared.LevelView, false, shared.CodeModuleDisabled},
		{"chưa cấp quyền", access.Facts{IsMember: true, ModuleEnabled: true}, shared.LevelView, false, shared.CodeForbidden},
		{"xem nhưng cần nhập", access.Facts{IsMember: true, ModuleEnabled: true, Granted: shared.LevelView}, shared.LevelEdit, false, shared.CodeForbidden},
		{"quyền none", access.Facts{IsMember: true, ModuleEnabled: true, Granted: shared.LevelNone}, shared.LevelView, false, shared.CodeForbidden},
		{"nhập bao gồm xem", access.Facts{IsMember: true, ModuleEnabled: true, Granted: shared.LevelEdit}, shared.LevelView, true, ""},
		{"xem đủ xem", access.Facts{IsMember: true, ModuleEnabled: true, Granted: shared.LevelView}, shared.LevelView, true, ""},
		{"Quản lý HTX nhập mọi module bật", access.Facts{IsMember: true, Role: shared.RoleManager, ModuleEnabled: true}, shared.LevelEdit, true, ""},
		{"Quản lý HTX, module tắt", access.Facts{IsMember: true, Role: shared.RoleManager}, shared.LevelView, false, shared.CodeModuleDisabled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, code, ok := access.Decide(tt.facts, tt.required)
			if ok != tt.wantOK || code != tt.wantCode {
				t.Errorf("Decide = %v %q; muốn %v %q", ok, code, tt.wantOK, tt.wantCode)
			}
		})
	}
}

func TestEffectiveLevel(t *testing.T) {
	if access.EffectiveLevel(false, shared.LevelEdit) != shared.LevelNone {
		t.Error("module tắt phải về none")
	}
	if access.EffectiveLevel(true, "") != shared.LevelNone || access.EffectiveLevel(true, "lạ") != shared.LevelNone {
		t.Error("chưa cấp hoặc giá trị lạ phải về none")
	}
	if access.EffectiveLevel(true, shared.LevelView) != shared.LevelView {
		t.Error("giữ quyền được cấp")
	}
}
