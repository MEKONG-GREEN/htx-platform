package task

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

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag task).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ (job nhắc hạn ở cmd/api).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleTask, view|edit).
	View, Edit gin.HandlerFunc
	// MemberView, MemberEdit: access.Guard.RequireModuleMember(shared.ModuleTask, view|edit) cho việc của người nhận.
	MemberView, MemberEdit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	r.GET("/v1/tasks", requireUser, g.View, h.list)
	r.GET("/v1/tasks/mine", requireUser, g.MemberView, h.mine)
	r.GET("/v1/tasks/options", requireUser, g.Edit, h.options)
	r.GET("/v1/tasks/:id", requireUser, g.MemberView, h.get)

	e := r.Group("/v1/tasks", requireUser, g.Edit, g.Idempotency)
	e.POST("", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.TaskInput) (api.Task, error) {
		return h.svc.Create(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.TaskInput) (api.Task, error) {
		return h.svc.Update(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/:id/cancel", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.Task, error) {
		return h.svc.Cancel(c.Request.Context(), htxID, a, id)
	}))
	e.POST("/:id/review", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.TaskReviewInput) (api.Task, error) {
		return h.svc.Review(c.Request.Context(), htxID, a, id, in)
	}))

	m := r.Group("/v1/tasks", requireUser, g.MemberEdit, g.Idempotency)
	m.POST("/:id/receive", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.Task, error) {
		return h.svc.Receive(c.Request.Context(), htxID, a, id)
	}))
	m.POST("/:id/photos", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PhotoInput) (api.TaskPhoto, error) {
		return h.svc.AddPhoto(c.Request.Context(), htxID, a, id, in)
	}))
	m.POST("/:id/submit", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.TaskResultInput) (api.Task, error) {
		return h.svc.Submit(c.Request.Context(), htxID, a, id, in)
	}))

	ph := r.Group("/v1/task-photos", requireUser, g.MemberEdit)
	ph.POST("/:id/upload-url", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.TaskPhotoUpload, error) {
		return h.svc.PhotoUploadURL(c.Request.Context(), htxID, a, id)
	}))
	ph.POST("/:id/uploaded", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.TaskPhoto, error) {
		return h.svc.PhotoUploaded(c.Request.Context(), htxID, a, id)
	}))
}

func actor(c *gin.Context, id uuid.UUID) Actor {
	return Actor{ID: id, Manager: access.IsManager(c), Level: access.Level(c)}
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

// read gom phần chung của route đọc: HTX, người dùng, :id (khi cần) và tham số query.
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
		f.Q, f.Tab = q.Str("q"), httpx.Enum[api.TaskTab](q, "tab")
	}, func(htxID uuid.UUID, _ Actor, _ uuid.UUID) (api.TaskList, error) {
		return h.svc.List(c.Request.Context(), htxID, f)
	})
}

func (h *Handler) mine(c *gin.Context) {
	read(c, false, nil, func(htxID uuid.UUID, a Actor, _ uuid.UUID) (api.TaskList, error) {
		return h.svc.Mine(c.Request.Context(), htxID, a)
	})
}

func (h *Handler) options(c *gin.Context) {
	read(c, false, nil, func(htxID uuid.UUID, _ Actor, _ uuid.UUID) (api.TaskOptions, error) {
		return h.svc.Options(c.Request.Context(), htxID)
	})
}

func (h *Handler) get(c *gin.Context) {
	read(c, true, nil, func(htxID uuid.UUID, a Actor, id uuid.UUID) (api.Task, error) {
		return h.svc.Get(c.Request.Context(), htxID, a, id)
	})
}
