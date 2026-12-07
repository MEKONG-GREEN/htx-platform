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
		facts, err := g.repo.loadFacts(c.Request.Context(), htxID, user.UserID, module)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		level, code, ok := Decide(facts, need)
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
