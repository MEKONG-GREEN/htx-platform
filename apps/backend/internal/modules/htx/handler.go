package htx

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// NewHandler tạo handler.
func NewHandler(svc Service) *Handler {
	return &Handler{svc: svc}
}

// Service trả nghiệp vụ để module khác (tài khoản) đọc HTX.
func (h *Handler) Service() Service { return h.svc }

// Register đăng ký route /v1/admin/htx (hợp đồng: api/openapi.yaml, tag admin-htx). requireAdmin chỉ cho Admin
// nền tảng đang hoạt động (đọc DB mỗi request).
func (h *Handler) Register(r gin.IRouter, requireUser, requireAdmin gin.HandlerFunc) {
	a := r.Group("/v1/admin/htx", requireUser, requireAdmin)
	a.GET("", h.list)
	a.POST("", httpx.Write(http.StatusCreated, false, func(c *gin.Context, actor, _ uuid.UUID, in api.HtxInput) (api.HtxDetail, error) {
		return h.svc.Create(c.Request.Context(), actor, in)
	}))
	a.GET("/:id", h.get)
	a.PUT("/:id", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.HtxInput) (api.HtxDetail, error) {
		return h.svc.Update(c.Request.Context(), actor, id, in)
	}))
	a.PUT("/:id/status", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.StatusInput) (api.HtxDetail, error) {
		return h.svc.SetStatus(c.Request.Context(), actor, id, in.Status)
	}))
}

func (h *Handler) list(c *gin.Context) {
	q := httpx.Query{C: c}
	f := Filter{Status: httpx.Enum[api.RecordStatus](&q, "status"), Q: q.Str("q")}
	f.Page, f.PageSize = q.Page()
	if !q.Done() {
		return
	}
	res, err := h.svc.List(c.Request.Context(), f)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) get(c *gin.Context) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	res, err := h.svc.Get(c.Request.Context(), actor, id)
	httpx.Respond(c, http.StatusOK, res, err)
}
