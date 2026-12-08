package staff

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag staff).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác (kho vật tư).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleStaff, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/staff", requireUser, g.View)
	v.GET("", h.list)
	v.GET("/parcel-options", h.parcelOptions)
	v.GET("/teams", h.teams)
	v.GET("/:id", h.get)

	e := r.Group("/v1/staff", requireUser, g.Edit, g.Idempotency)
	e.POST("", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.StaffInput) (api.StaffProfile, error) {
		return h.svc.Create(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.StaffInput) (api.StaffProfile, error) {
		return h.svc.Update(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/:id/status", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.StatusInput) (api.StaffProfile, error) {
		return h.svc.SetStatus(c.Request.Context(), htxID, a, id, in.Status)
	}))
	e.POST("/teams", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.TeamInput) (api.Team, error) {
		return h.svc.CreateTeam(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/teams/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.TeamInput) (api.Team, error) {
		return h.svc.UpdateTeam(c.Request.Context(), htxID, a, id, in)
	}))
}

func write[In, Out any](status int, withID bool, fn func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return httpx.Write(status, withID, func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			var zero Out
			return zero, apperr.New(shared.CodeInternalError)
		}
		return fn(c, htxID, Actor{ID: actor, Manager: access.IsManager(c)}, id, in)
	})
}

// reqContext trả HTX đã qua guard và người đang đăng nhập; thiếu HTX là route quên gắn guard.
func reqContext(c *gin.Context) (uuid.UUID, Actor, bool) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return uuid.Nil, Actor{}, false
	}
	p, ok := auth.CurrentUser(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeUnauthenticated))
		return uuid.Nil, Actor{}, false
	}
	return htxID, Actor{ID: p.UserID, Manager: access.IsManager(c)}, true
}

func (h *Handler) list(c *gin.Context) {
	htxID, _, ok := reqContext(c)
	if !ok {
		return
	}
	q := &httpx.Query{C: c}
	f := Filter{Q: q.Str("q"), Hamlet: q.Str("hamlet"), Status: httpx.Enum[api.RecordStatus](q, "status")}
	f.Page, f.PageSize = q.Page()
	if !q.Done() {
		return
	}
	out, err := h.svc.List(c.Request.Context(), htxID, f)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) get(c *gin.Context) {
	htxID, a, ok := reqContext(c)
	if !ok {
		return
	}
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	out, err := h.svc.Get(c.Request.Context(), htxID, a, id)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) parcelOptions(c *gin.Context) {
	htxID, _, ok := reqContext(c)
	if !ok {
		return
	}
	out, err := h.svc.ParcelOptions(c.Request.Context(), htxID)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) teams(c *gin.Context) {
	htxID, _, ok := reqContext(c)
	if !ok {
		return
	}
	out, err := h.svc.Teams(c.Request.Context(), htxID)
	httpx.Respond(c, http.StatusOK, out, err)
}
