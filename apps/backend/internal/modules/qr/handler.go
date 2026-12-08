package qr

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

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag qr và public).
type Handler struct {
	svc *service
}

// Service trả nghiệp vụ cho module khác (hợp đồng bán: đã có QR).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleQr, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route của HTX.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/qr", requireUser, g.View)
	v.GET("/contracts", func(c *gin.Context) {
		htxID, ok := access.HtxID(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeInternalError))
			return
		}
		q := &httpx.Query{C: c}
		search := q.Str("q")
		if !q.Done() {
			return
		}
		out, err := h.svc.List(c.Request.Context(), htxID, search)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	v.GET("/contracts/:id", func(c *gin.Context) {
		htxID, ok := access.HtxID(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeInternalError))
			return
		}
		id, ok := httpx.PathID(c)
		if !ok {
			return
		}
		out, err := h.svc.Label(c.Request.Context(), htxID, id)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	e := r.Group("/v1/qr", requireUser, g.Edit, g.Idempotency)
	e.POST("/contracts/:id", httpx.Write(http.StatusCreated, true, func(c *gin.Context, actor, id uuid.UUID, _ api.ReasonInput) (api.QrLabel, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			return api.QrLabel{}, apperr.New(shared.CodeInternalError)
		}
		return h.svc.Create(c.Request.Context(), htxID, actor, id)
	}))
}

// RegisterPublic đăng ký trang truy xuất công khai (không đăng nhập, AC-02).
func (h *Handler) RegisterPublic(r gin.IRouter) {
	r.GET("/v1/public/trace/:code", func(c *gin.Context) {
		out, err := h.svc.Trace(c.Request.Context(), c.Param("code"))
		httpx.Respond(c, http.StatusOK, out, err)
	})
}
