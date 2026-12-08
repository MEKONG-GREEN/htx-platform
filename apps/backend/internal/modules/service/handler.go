package service

import (
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag service).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác (công nợ ở kho vật tư).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleService, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/services", requireUser, g.View)
	v.GET("", h.list)
	v.GET("/options", h.options)
	v.GET("/machine-report", h.report)
	v.GET("/machine-report/export", h.export)
	v.GET("/:id", h.get)

	e := r.Group("/v1/services", requireUser, g.Edit, g.Idempotency)
	e.POST("", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.ServiceInput) (api.ServiceTicket, error) {
		return h.svc.Create(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.ServiceInput) (api.ServiceTicket, error) {
		return h.svc.Update(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/:id/cancel", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.CancelInput) (api.ServiceTicket, error) {
		return h.svc.Cancel(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/:id/payments", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PaymentInput) (api.ServiceTicket, error) {
		return h.svc.AddPayment(c.Request.Context(), htxID, a, id, in)
	}))
}

func write[In, Out any](status int, withID bool, fn func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return httpx.Write(status, withID, func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error) {
		htxID, ok := access.HtxID(c)
		if !ok {
			var zero Out
			return zero, apperr.New(shared.CodeInternalError)
		}
		return fn(c, htxID, Actor{ID: actor}, id, in)
	})
}

// read gom phần chung của route đọc: HTX, :id (khi cần) và tham số query.
func read[Out any](c *gin.Context, withID bool, parse func(q *httpx.Query), fn func(htxID, id uuid.UUID) (Out, error)) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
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
	out, err := fn(htxID, id)
	httpx.Respond(c, http.StatusOK, out, err)
}

func (h *Handler) list(c *gin.Context) {
	var f ListFilter
	read(c, false, func(q *httpx.Query) {
		f.Q, f.Tab = q.Str("q"), httpx.Enum[api.ServiceTab](q, "tab")
		f.Page, f.PageSize = q.Page()
	}, func(htxID, _ uuid.UUID) (api.ServiceList, error) {
		return h.svc.List(c.Request.Context(), htxID, f)
	})
}

func (h *Handler) options(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.ServiceOptions, error) {
		return h.svc.Options(c.Request.Context(), htxID)
	})
}

func (h *Handler) get(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.ServiceTicket, error) {
		return h.svc.Get(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) report(c *gin.Context) {
	var year *int
	read(c, false, func(q *httpx.Query) { year = q.Int("year", 2000, 2100) }, func(htxID, _ uuid.UUID) (api.MachineReport, error) {
		return h.svc.MachineReport(c.Request.Context(), htxID, year)
	})
}

const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"

func (h *Handler) export(c *gin.Context) {
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	q := &httpx.Query{C: c}
	year := q.Int("year", 2000, 2100)
	if !q.Done() {
		return
	}
	file, y, err := h.svc.MachineReportXLSX(c.Request.Context(), htxID, year)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="bao-cao-may-moc-%d.xlsx"`, y))
	c.Data(http.StatusOK, xlsxType, file)
}
