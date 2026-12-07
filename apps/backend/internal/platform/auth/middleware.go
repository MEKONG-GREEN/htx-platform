package auth

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

const principalKey = "auth.principal"

// RequireUser bắt buộc header `Authorization: Bearer <access token>` hợp lệ; thiếu hoặc sai trả UNAUTHENTICATED.
// Người dùng đang dùng mật khẩu tạm nhận PASSWORD_CHANGE_REQUIRED (FN-09 AC-03).
func RequireUser(tokens *Tokens) gin.HandlerFunc {
	return requireUser(tokens, false)
}

// RequireUserAllowPasswordChange như RequireUser nhưng cho cả người dùng đang dùng mật khẩu tạm;
// chỉ gắn cho đổi mật khẩu và đăng xuất.
func RequireUserAllowPasswordChange(tokens *Tokens) gin.HandlerFunc {
	return requireUser(tokens, true)
}

func requireUser(tokens *Tokens, allowPasswordChange bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, ok := strings.Cut(c.GetHeader("Authorization"), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
			abort(c, shared.CodeUnauthenticated)
			return
		}
		p, err := tokens.VerifyAccess(token)
		if err != nil {
			abort(c, shared.CodeUnauthenticated)
			return
		}
		if p.MustChangePassword && !allowPasswordChange {
			abort(c, shared.CodePasswordChangeRequired)
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

func abort(c *gin.Context, code shared.ErrorCode) {
	_ = c.Error(apperr.New(code))
	c.Abort()
}

// CurrentUser trả người dùng mà RequireUser đã xác thực. ok = false nghĩa là route quên gắn RequireUser.
func CurrentUser(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}
