package notification

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ để module khác tạo thông báo, đếm chưa đọc.
func (h *Handler) Service() Service { return h.svc }

// Register đăng ký route /v1/notifications (hợp đồng: api/openapi.yaml, tag notification). member là
// access.Guard.RequireMember(view): đánh dấu đã đọc chỉ đổi dữ liệu của chính mình nên mức view là đủ.
func (h *Handler) Register(r gin.IRouter, requireUser, member, idempotency gin.HandlerFunc) {
	g := r.Group("/v1/notifications", requireUser, member)
	g.GET("", h.list)
	g.POST("/read", idempotency, httpx.Write(http.StatusOK, false, func(c *gin.Context, actor, _ uuid.UUID, in api.MarkReadInput) (api.UnreadCount, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			return api.UnreadCount{}, apperr.New(shared.CodeInternalError)
		}
		return h.svc.MarkRead(c.Request.Context(), htxID, actor, in)
	}))
}

func (h *Handler) list(c *gin.Context) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	unread := c.Query("unread") == "true"
	res, err := h.svc.List(c.Request.Context(), htxID, actor, unread)
	httpx.Respond(c, http.StatusOK, res, err)
}
