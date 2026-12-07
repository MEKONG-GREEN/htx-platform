package health

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// NewHandler tạo handler.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

// Register đăng ký route của module.
func (h *Handler) Register(r gin.IRouter) {
	r.GET("/health", h.check)
}

// check luôn trả 200 kèm trạng thái, để biết API còn sống cả khi mất DB; healthcheck của deploy kiểm status.
func (h *Handler) check(c *gin.Context) {
	c.JSON(http.StatusOK, h.svc.Check(c.Request.Context()))
}
