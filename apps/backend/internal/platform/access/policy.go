// Package access là phân quyền 3 lớp theo HTX: người dùng thuộc HTX → HTX bật module → quyền Xem/Nhập đủ mức.
//
// Route nghiệp vụ gắn `guard.Require(module, level)` sau authn.RequireUser; handler lấy HTX đang làm việc bằng
// access.HtxID(c) rồi truyền xuống repository (tham số đầu sau ctx).
package access

import (
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

var levelRank = map[shared.PermissionLevel]int{shared.LevelNone: 0, shared.LevelView: 1, shared.LevelEdit: 2}

// Satisfies cho biết quyền granted có đủ mức required không; edit bao gồm view.
func Satisfies(granted, required shared.PermissionLevel) bool {
	return levelRank[granted] >= levelRank[required]
}

// EffectiveLevel là quyền thực tế: quyền được cấp, nhưng về none khi HTX tắt module hoặc chưa cấp.
func EffectiveLevel(moduleEnabled bool, granted shared.PermissionLevel) shared.PermissionLevel {
	if !moduleEnabled {
		return shared.LevelNone
	}
	if _, ok := levelRank[granted]; !ok {
		return shared.LevelNone
	}
	return granted
}

// Facts là dữ liệu cần để quyết định quyền của một người trên một module của một HTX.
type Facts struct {
	// IsMember: người dùng có membership còn hoạt động ở HTX còn hoạt động.
	IsMember      bool
	Role          shared.Role
	ModuleEnabled bool
	// Granted là quyền được cấp trên module (chỉ dùng với Cán bộ HTX); rỗng nghĩa là chưa cấp.
	Granted shared.PermissionLevel
}

// RoleLevel là quyền thực tế theo vai trò (ADR 0008): Quản lý HTX có edit mọi module HTX đã bật, không lưu
// user_permission; Cán bộ HTX theo quyền được cấp. Module HTX tắt thì về none.
func RoleLevel(role shared.Role, moduleEnabled bool, granted shared.PermissionLevel) shared.PermissionLevel {
	if role == shared.RoleManager {
		granted = shared.LevelEdit
	}
	return EffectiveLevel(moduleEnabled, granted)
}

// Decide là hàm thuần, không đụng DB: trả quyền thực tế, hoặc mã lỗi khi không đủ quyền.
func Decide(f Facts, required shared.PermissionLevel) (shared.PermissionLevel, shared.ErrorCode, bool) {
	if !f.IsMember {
		return shared.LevelNone, shared.CodeForbidden, false
	}
	if !f.ModuleEnabled {
		return shared.LevelNone, shared.CodeModuleDisabled, false
	}
	level := RoleLevel(f.Role, true, f.Granted)
	if !Satisfies(level, required) {
		return level, shared.CodeForbidden, false
	}
	return level, "", true
}
