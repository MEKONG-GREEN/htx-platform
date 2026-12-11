package linking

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

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag linking và admin-links).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module tài khoản (FN-07 B4).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleLinking, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
	// Admin: access.Guard.RequirePlatformAdmin().
	Admin gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	r.GET("/v1/links", requireUser, g.View, h.list)
	r.GET("/v1/links/options", requireUser, g.Edit, h.options)
	r.GET("/v1/links/:id", requireUser, g.View, h.get)
	r.GET("/v1/links/:id/view", requireUser, g.View, h.view)
	e := r.Group("/v1/links", requireUser, g.Edit, g.Idempotency)
	e.POST("", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.LinkInput) (api.Link, error) {
		return h.svc.Create(c.Request.Context(), htxID, a, in)
	}))
	e.POST("/:id/decision", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error) {
		return h.svc.Decide(c.Request.Context(), htxID, a, id, in)
	}))

	ad := r.Group("/v1/admin/links", requireUser, g.Admin)
	ad.GET("", h.adminList)
	ad.POST("", httpx.Write(http.StatusCreated, false, func(c *gin.Context, actor, _ uuid.UUID, in api.AdminLinkInput) (api.Link, error) {
		return h.svc.AdminCreate(c.Request.Context(), actor, in)
	}))
	ad.GET("/:id", h.adminGet)
	ad.POST("/:id/decision", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.LinkDecisionInput) (api.Link, error) {
		return h.svc.AdminDecide(c.Request.Context(), actor, id, in)
	}))
	ad.POST("/:id/revoke", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.ReasonInput) (api.Link, error) {
		return h.svc.AdminRevoke(c.Request.Context(), actor, id, in)
	}))
	r.GET("/v1/admin/htx/:id/viewable", requireUser, g.Admin, h.viewable)
}

func actor(c *gin.Context, id uuid.UUID) Actor {
	return Actor{ID: id, Manager: access.IsManager(c)}
}

func write[In, Out any](status int, withID bool, fn func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return httpx.Write(status, withID, func(c *gin.Context, user, id uuid.UUID, in In) (Out, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			var zero Out
			return zero, apperr.New(shared.CodeInternalError)
		}
		return fn(c, htxID, actor(c, user), id, in)
	})
}

// read gom phần chung của route đọc phía HTX: HTX, người dùng, :id (khi cần) và tham số query.
func read[Out any](c *gin.Context, withID bool, parse func(q *httpx.Query), fn func(htxID uuid.UUID, a Actor, id uuid.UUID) (Out, error)) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	user, ok := httpx.Actor(c)
	if !ok {
		return
	}
	var id uuid.UUID
	if withID {
		if id, ok = httpx.PathID(c); !ok {
			return
		}
	}
	q := &httpx.Query{C: c}
	if parse != nil {
		parse(q)
	}
	if !q.Done() {
		return
	}
	out, err := fn(htxID, actor(c, user), id)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) list(c *gin.Context) {
	var f Filter
	read(c, false, func(q *httpx.Query) {
		f.Q, f.Tab = q.Str("q"), httpx.Enum[api.LinkTab](q, "tab")
	}, func(htxID uuid.UUID, a Actor, _ uuid.UUID) (api.LinkList, error) {
		return h.svc.List(c.Request.Context(), htxID, a, f)
	})
}

func (h *Handler) options(c *gin.Context) {
	var q *string
	read(c, false, func(qq *httpx.Query) { q = qq.Str("q") }, func(htxID uuid.UUID, _ Actor, _ uuid.UUID) (api.LinkHtxOptionList, error) {
		return h.svc.Options(c.Request.Context(), htxID, q)
	})
}

func (h *Handler) get(c *gin.Context) {
	read(c, true, nil, func(htxID uuid.UUID, a Actor, id uuid.UUID) (api.Link, error) {
		return h.svc.Get(c.Request.Context(), htxID, a, id)
	})
}

func (h *Handler) view(c *gin.Context) {
	var typ *api.LinkDataType
	read(c, true, func(q *httpx.Query) {
		typ = httpx.Enum[api.LinkDataType](q, "type")
		q.Need("type", typ != nil)
	}, func(htxID uuid.UUID, a Actor, id uuid.UUID) (api.LinkView, error) {
		return h.svc.View(c.Request.Context(), htxID, a, id, *typ)
	})
}

func (h *Handler) adminList(c *gin.Context) {
	q := httpx.Query{C: c}
	f := Filter{Q: q.Str("q"), AdminTab: httpx.Enum[api.AdminLinkTab](&q, "tab")}
	f.Page, f.PageSize = q.Page()
	if !q.Done() {
		return
	}
	res, err := h.svc.AdminList(c.Request.Context(), f)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) adminGet(c *gin.Context) {
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	res, err := h.svc.AdminGet(c.Request.Context(), id)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) viewable(c *gin.Context) {
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	res, err := h.svc.Viewable(c.Request.Context(), id)
	httpx.Respond(c, http.StatusOK, res, err)
}
