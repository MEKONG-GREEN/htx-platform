// Package access là phân quyền 3 lớp cho endpoint nghiệp vụ (docs/ARCHITECTURE.md):
//
//  1. Người dùng thuộc HTX trong header X-Htx-Id (membership đang hoạt động, HTX và tài khoản đang hoạt động).
//  2. HTX đã bật module của endpoint.
//  3. Quyền của người dùng trên module đủ mức (edit bao gồm view).
//
// Thao tác ghi (edit) còn cần HTX đã đồng ý điều khoản: chưa đồng ý thì không vào được các chức năng nhập liệu
// (BRD v1.8 FN-12 ngoại lệ, BR-05).
//
// Phần "Nền tảng" (hồ sơ HTX, thông báo, thời tiết, trang chủ) luôn có, không thuộc module nào: thành viên đang
// hoạt động được xem; chỉ Quản lý HTX được sửa (FN-12 BR-02). Xem DecideMember.
//
// Vai trò theo BRD v1.8: Quản lý HTX có quyền Nhập mọi module HTX đã bật; Cán bộ HTX theo bảng quyền từng module;
// Admin (tài khoản nền tảng) chỉ xem dữ liệu mọi HTX, không sửa.
package access

import (
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// Facts là dữ liệu cần để quyết định, đọc từ DB trong một truy vấn.
type Facts struct {
	// HtxActive: HTX tồn tại và đang hoạt động.
	HtxActive bool
	// ModuleEnabled: HTX đã bật module của endpoint.
	ModuleEnabled bool
	// Member là membership đang hoạt động của người dùng ở HTX này; nil nếu không thuộc HTX.
	Member *Member
	// PlatformAdmin: tài khoản Admin nền tảng đang hoạt động.
	PlatformAdmin bool
	// TermsAccepted: HTX đã đồng ý điều khoản (FN-12 B1).
	TermsAccepted bool
}

// Member là vai trò và quyền đã cấp của người dùng trong HTX.
type Member struct {
	Role shared.Role
	// Granted là quyền Admin cấp trên module; rỗng nghĩa là chưa cấp.
	Granted shared.PermissionLevel
}

// EffectiveLevel trả quyền thực tế trên một module: module tắt thì none, Quản lý HTX thì edit.
func EffectiveLevel(role shared.Role, moduleEnabled bool, granted shared.PermissionLevel) shared.PermissionLevel {
	switch {
	case !moduleEnabled:
		return shared.LevelNone
	case role == shared.RoleManager:
		return shared.LevelEdit
	case granted == shared.LevelView || granted == shared.LevelEdit:
		return granted
	}
	return shared.LevelNone
}

// Satisfies cho biết mức have đủ cho mức need (edit bao gồm view).
func Satisfies(have, need shared.PermissionLevel) bool {
	rank := func(l shared.PermissionLevel) int {
		switch l {
		case shared.LevelView:
			return 1
		case shared.LevelEdit:
			return 2
		}
		return 0
	}
	return rank(need) > 0 && rank(have) >= rank(need)
}

// Decide là quyết định thuần (không đụng DB) để test đủ mọi trường hợp. ok = false thì code là lỗi trả client.
func Decide(f Facts, need shared.PermissionLevel) (level shared.PermissionLevel, code shared.ErrorCode, ok bool) {
	if !f.HtxActive {
		return shared.LevelNone, shared.CodeForbidden, false
	}
	switch {
	case f.Member != nil:
		if !f.ModuleEnabled {
			return shared.LevelNone, shared.CodeModuleDisabled, false
		}
		level = EffectiveLevel(f.Member.Role, true, f.Member.Granted)
	case f.PlatformAdmin:
		if !f.ModuleEnabled {
			return shared.LevelNone, shared.CodeModuleDisabled, false
		}
		level = shared.LevelView
	default:
		return shared.LevelNone, shared.CodeForbidden, false
	}
	if !Satisfies(level, need) {
		return level, shared.CodeForbidden, false
	}
	if need == shared.LevelEdit && !f.TermsAccepted {
		return level, shared.CodeTermsNotAccepted, false
	}
	return level, "", true
}

// DecideModuleMember quyết định cho route của module mà người không có quyền module vẫn dùng một phần (việc giao cho
// mình ở module Công việc: FN-25, mọi Cán bộ HTX nhận việc của mình): thành viên đang hoạt động, HTX bật module; ghi thì
// HTX đã đồng ý điều khoản. level là quyền thực tế trên module (có thể none) để service giới hạn dữ liệu.
func DecideModuleMember(f Facts, need shared.PermissionLevel) (level shared.PermissionLevel, code shared.ErrorCode, ok bool) {
	if !f.HtxActive || f.Member == nil {
		return shared.LevelNone, shared.CodeForbidden, false
	}
	if !f.ModuleEnabled {
		return shared.LevelNone, shared.CodeModuleDisabled, false
	}
	level = EffectiveLevel(f.Member.Role, true, f.Member.Granted)
	if need == shared.LevelEdit && !f.TermsAccepted {
		return level, shared.CodeTermsNotAccepted, false
	}
	return level, "", true
}

// DecideMember quyết định cho phần Nền tảng: thành viên đang hoạt động có quyền xem, Quản lý HTX có quyền sửa.
// requireTerms = false chỉ dùng cho chính thao tác đồng ý điều khoản. Admin nền tảng không dùng app nên không qua.
func DecideMember(f Facts, need shared.PermissionLevel, requireTerms bool) (level shared.PermissionLevel, code shared.ErrorCode, ok bool) {
	if !f.HtxActive || f.Member == nil {
		return shared.LevelNone, shared.CodeForbidden, false
	}
	level = shared.LevelView
	if f.Member.Role == shared.RoleManager {
		level = shared.LevelEdit
	}
	if !Satisfies(level, need) {
		return level, shared.CodeForbidden, false
	}
	if need == shared.LevelEdit && requireTerms && !f.TermsAccepted {
		return level, shared.CodeTermsNotAccepted, false
	}
	return level, "", true
}
