package access

import (
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

// HtxHeader là header mang id HTX đang làm việc.
const HtxHeader = "X-Htx-Id"

const (
	htxIDKey = "access.htx_id"
	levelKey = "access.level"
	roleKey  = "access.role"
)

// Guard kiểm phân quyền 3 lớp.
type Guard struct {
	repo *repository
}

// NewGuard tạo guard từ pool DB.
func NewGuard(pool *pgxpool.Pool) *Guard {
	return &Guard{repo: &repository{pool: pool}}
}

// Require là middleware cho route nghiệp vụ: gắn sau auth.RequireUser, khai module và mức quyền; route ghi dùng
// edit. Qua được thì handler đọc HTX bằng HtxID(c), mọi truy vấn lọc theo id đó.
func (g *Guard) Require(module shared.ModuleKey, need shared.PermissionLevel) gin.HandlerFunc {
	if need != shared.LevelView && need != shared.LevelEdit {
		panic("access.Require: mức quyền phải là view hoặc edit")
	}
	return g.check(func(c *gin.Context, htxID, userID uuid.UUID) (shared.PermissionLevel, shared.ErrorCode, bool, error) {
		facts, err := g.repo.loadFacts(c.Request.Context(), htxID, userID, module)
		if err != nil {
			return "", "", false, err
		}
		if facts.Member != nil {
			c.Set(roleKey, facts.Member.Role)
		}
		level, code, ok := Decide(facts, need)
		return level, code, ok, nil
	})
}

// RequireModuleMember là middleware cho route module mà thành viên không có quyền module vẫn dùng phần của mình
// (DecideModuleMember); handler đọc quyền thực tế bằng Level(c) để giới hạn dữ liệu. need chỉ quyết định có cần đồng ý
// điều khoản (edit) hay không.
func (g *Guard) RequireModuleMember(module shared.ModuleKey, need shared.PermissionLevel) gin.HandlerFunc {
	if need != shared.LevelView && need != shared.LevelEdit {
		panic("access.RequireModuleMember: mức quyền phải là view hoặc edit")
	}
	return g.check(func(c *gin.Context, htxID, userID uuid.UUID) (shared.PermissionLevel, shared.ErrorCode, bool, error) {
		facts, err := g.repo.loadFacts(c.Request.Context(), htxID, userID, module)
		if err != nil {
			return "", "", false, err
		}
		if facts.Member != nil {
			c.Set(roleKey, facts.Member.Role)
		}
		level, code, ok := DecideModuleMember(facts, need)
		return level, code, ok, nil
	})
}

// RequireMember là middleware cho route phần Nền tảng (hồ sơ HTX, thông báo, thời tiết, trang chủ): view cho mọi
// thành viên đang hoạt động của HTX, edit chỉ cho Quản lý HTX và HTX đã đồng ý điều khoản (DecideMember).
func (g *Guard) RequireMember(need shared.PermissionLevel) gin.HandlerFunc {
	return g.member(need, true)
}

// RequireManagerBeforeTerms chỉ dùng cho route đồng ý điều khoản: Quản lý HTX, chưa cần đồng ý điều khoản.
func (g *Guard) RequireManagerBeforeTerms() gin.HandlerFunc {
	return g.member(shared.LevelEdit, false)
}

func (g *Guard) member(need shared.PermissionLevel, requireTerms bool) gin.HandlerFunc {
	if need != shared.LevelView && need != shared.LevelEdit {
		panic("access.RequireMember: mức quyền phải là view hoặc edit")
	}
	return g.check(func(c *gin.Context, htxID, userID uuid.UUID) (shared.PermissionLevel, shared.ErrorCode, bool, error) {
		facts, err := g.repo.loadMemberFacts(c.Request.Context(), htxID, userID)
		if err != nil {
			return "", "", false, err
		}
		level, code, ok := DecideMember(facts, need, requireTerms)
		return level, code, ok, nil
	})
}

type decider func(c *gin.Context, htxID, userID uuid.UUID) (shared.PermissionLevel, shared.ErrorCode, bool, error)

// check đọc người dùng và HTX trong header, gọi decide; qua được thì gắn HTX và mức quyền vào context.
func (g *Guard) check(decide decider) gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := auth.CurrentUser(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		htxID, err := uuid.Parse(c.GetHeader(HtxHeader))
		if err != nil {
			_ = c.Error(apperr.New(shared.CodeValidationFailed).WithDetails([]api.FieldError{
				{Path: HtxHeader, Message: "Thiếu hoặc sai id HTX"},
			}))
			c.Abort()
			return
		}
		level, code, ok, err := decide(c, htxID, user.UserID)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if !ok {
			_ = c.Error(apperr.New(code))
			c.Abort()
			return
		}
		c.Set(htxIDKey, htxID)
		c.Set(levelKey, level)
		c.Next()
	}
}

// HtxID trả HTX đã qua kiểm quyền. ok = false nghĩa là route quên gắn Require.
func HtxID(c *gin.Context) (uuid.UUID, bool) {
	v, ok := c.Get(htxIDKey)
	if !ok {
		return uuid.Nil, false
	}
	id, ok := v.(uuid.UUID)
	return id, ok
}

// Level trả quyền thực tế của người dùng trên module của route (để handler ẩn/hiện thao tác sửa).
func Level(c *gin.Context) shared.PermissionLevel {
	if l, ok := c.Get(levelKey); ok {
		if lv, ok := l.(shared.PermissionLevel); ok {
			return lv
		}
	}
	return shared.LevelNone
}

// IsManager cho biết người dùng là Quản lý HTX của HTX đã qua Require (chốt vụ, phiếu điều chỉnh: FN-14 BR-07).
func IsManager(c *gin.Context) bool {
	if v, ok := c.Get(roleKey); ok {
		if r, ok := v.(shared.Role); ok {
			return r == shared.RoleManager
		}
	}
	return false
}

// RequirePlatformAdmin là middleware cho route quản trị nền tảng (danh mục dùng chung, ADR 0010): gắn sau
// auth.RequireUser. Chỉ tài khoản Admin đang hoạt động qua được; cờ Admin và trạng thái đọc từ DB, không tin token,
// để khóa tài khoản có hiệu lực ngay.
func (g *Guard) RequirePlatformAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := auth.CurrentUser(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		admin, err := g.repo.isActivePlatformAdmin(c.Request.Context(), user.UserID)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if !admin {
			_ = c.Error(apperr.New(shared.CodeForbidden))
			c.Abort()
			return
		}
		c.Next()
	}
}
