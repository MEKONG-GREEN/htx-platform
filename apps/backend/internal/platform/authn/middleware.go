package authn

import (
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

const principalKey = "authn.principal"

// RequireUser bắt buộc header Authorization: Bearer <access token> hợp lệ; thiếu hoặc sai trả UNAUTHENTICATED.
// now cho phép test cố định thời gian; truyền nil để dùng time.Now.
func RequireUser(tokens *Tokens, now func() time.Time) gin.HandlerFunc {
	if now == nil {
		now = time.Now
	}
	return func(c *gin.Context) {
		scheme, token, found := strings.Cut(c.GetHeader("Authorization"), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") || token == "" {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		p, err := tokens.VerifyAccess(strings.TrimSpace(token), now())
		if err != nil {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// CurrentUser trả người dùng do RequireUser đặt vào context; ok = false khi route không qua RequireUser.
func CurrentUser(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}
