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
		{"Quản lý HTX được Nhập mọi module đã bật", access.Facts{HtxActive: true, ModuleEnabled: true, Member: manager, TermsAccepted: true}, shared.LevelEdit, shared.LevelEdit, ""},
		{"FN-12: chưa đồng ý điều khoản thì không nhập liệu", access.Facts{HtxActive: true, ModuleEnabled: true, Member: manager}, shared.LevelEdit, shared.LevelEdit, shared.CodeTermsNotAccepted},
		{"FN-12: chưa đồng ý điều khoản vẫn xem được", access.Facts{HtxActive: true, ModuleEnabled: true, Member: manager}, shared.LevelView, shared.LevelEdit, ""},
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

func TestDecideMember(t *testing.T) {
	manager := &access.Member{Role: shared.RoleManager}
	staff := &access.Member{Role: shared.RoleStaff}
	tests := []struct {
		name         string
		facts        access.Facts
		need         shared.PermissionLevel
		requireTerms bool
		wantCode     shared.ErrorCode
	}{
		{"không thuộc HTX", access.Facts{HtxActive: true}, shared.LevelView, true, shared.CodeForbidden},
		{"Admin không dùng app", access.Facts{HtxActive: true, PlatformAdmin: true}, shared.LevelView, true, shared.CodeForbidden},
		{"HTX ngừng", access.Facts{Member: manager}, shared.LevelView, true, shared.CodeForbidden},
		{"Cán bộ HTX xem được", access.Facts{HtxActive: true, Member: staff}, shared.LevelView, true, ""},
		{"FN-12 AC-03: Cán bộ HTX không sửa", access.Facts{HtxActive: true, Member: staff, TermsAccepted: true}, shared.LevelEdit, true, shared.CodeForbidden},
		{"Quản lý HTX sửa được", access.Facts{HtxActive: true, Member: manager, TermsAccepted: true}, shared.LevelEdit, true, ""},
		{"Quản lý HTX chưa đồng ý điều khoản", access.Facts{HtxActive: true, Member: manager}, shared.LevelEdit, true, shared.CodeTermsNotAccepted},
		{"đồng ý điều khoản không cần đã đồng ý", access.Facts{HtxActive: true, Member: manager}, shared.LevelEdit, false, ""},
		{"Cán bộ HTX không đồng ý điều khoản thay HTX", access.Facts{HtxActive: true, Member: staff}, shared.LevelEdit, false, shared.CodeForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, code, ok := access.DecideMember(tt.facts, tt.need, tt.requireTerms)
			if code != tt.wantCode || ok != (tt.wantCode == "") {
				t.Errorf("DecideMember = %q %v; muốn %q", code, ok, tt.wantCode)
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

func TestDecideModuleMember(t *testing.T) {
	staff := &access.Member{Role: shared.RoleStaff}
	tests := []struct {
		name      string
		facts     access.Facts
		need      shared.PermissionLevel
		wantLevel shared.PermissionLevel
		wantCode  shared.ErrorCode
	}{
		{"không thuộc HTX", access.Facts{HtxActive: true, ModuleEnabled: true, PlatformAdmin: true}, shared.LevelView, shared.LevelNone, shared.CodeForbidden},
		{"module tắt", access.Facts{HtxActive: true, Member: staff}, shared.LevelView, shared.LevelNone, shared.CodeModuleDisabled},
		{"FN-25: cán bộ không có quyền module vẫn qua, quyền none", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff, TermsAccepted: true}, shared.LevelEdit, shared.LevelNone, ""},
		{"ghi cần đồng ý điều khoản", access.Facts{HtxActive: true, ModuleEnabled: true, Member: staff}, shared.LevelEdit, shared.LevelNone, shared.CodeTermsNotAccepted},
		{"Quản lý HTX quyền edit", access.Facts{HtxActive: true, ModuleEnabled: true, Member: &access.Member{Role: shared.RoleManager}}, shared.LevelView, shared.LevelEdit, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			level, code, ok := access.DecideModuleMember(tt.facts, tt.need)
			if level != tt.wantLevel || code != tt.wantCode || ok != (tt.wantCode == "") {
				t.Errorf("= %q, %q, %v; muốn %q, %q", level, code, ok, tt.wantLevel, tt.wantCode)
			}
		})
	}
}
