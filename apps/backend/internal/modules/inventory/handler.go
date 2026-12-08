package inventory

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

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag inventory).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác (sổ sách, báo cáo ở giai đoạn sau).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleInventory, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/inventory", requireUser, g.View)
	v.GET("", h.overview)
	v.GET("/suppliers", h.suppliers)
	v.GET("/staff-options", h.staffOptions)
	v.GET("/plan-options", h.planOptions)
	v.GET("/consumption", h.consumption)
	v.GET("/receipts", h.receipts)
	v.GET("/receipts/:id", h.receipt)
	v.GET("/issues", h.issues)
	v.GET("/issues/:id", h.issue)
	v.GET("/debts", h.debts)
	v.GET("/stocktakes", h.stocktakes)
	v.GET("/stocktakes/:id", h.stocktake)

	e := r.Group("/v1/inventory", requireUser, g.Edit, g.Idempotency)
	e.PUT("/minimums/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.MinStockInput) (api.StockItem, error) {
		return h.svc.SetMinimum(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/receipts", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.ReceiptInput) (api.Receipt, error) {
		return h.svc.CreateReceipt(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/receipts/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.ReceiptInput) (api.Receipt, error) {
		return h.svc.UpdateReceipt(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/receipts/:id/cancel", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.CancelInput) (api.Receipt, error) {
		return h.svc.CancelReceipt(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/receipts/:id/photos", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PhotoInput) (api.ReceiptPhoto, error) {
		return h.svc.AddReceiptPhoto(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/issues", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.IssueInput) (api.Issue, error) {
		return h.svc.CreateIssue(c.Request.Context(), htxID, a, in)
	}))
	e.POST("/issues/:id/cancel", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.CancelInput) (api.Issue, error) {
		return h.svc.CancelIssue(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/issues/:id/payments", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PaymentInput) (api.Issue, error) {
		return h.svc.AddPayment(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/stocktakes", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.StocktakeCreate) (api.Stocktake, error) {
		return h.svc.OpenStocktake(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/stocktakes/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.StocktakeInput) (api.Stocktake, error) {
		return h.svc.SaveStocktake(c.Request.Context(), htxID, a, id, in)
	}))

	// Tải ảnh hóa đơn lên kho: gọi lại được nhiều lần, không cần Idempotency-Key.
	up := r.Group("/v1/inventory/receipt-photos", requireUser, g.Edit)
	up.POST("/:id/upload-url", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.ReceiptPhotoUpload, error) {
		return h.svc.ReceiptPhotoUploadURL(c.Request.Context(), htxID, id)
	}))
	up.POST("/:id/uploaded", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.ReceiptPhoto, error) {
		return h.svc.ReceiptPhotoUploaded(c.Request.Context(), htxID, id)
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

func (h *Handler) overview(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.InventoryOverview, error) {
		return h.svc.Overview(c.Request.Context(), htxID)
	})
}

func (h *Handler) suppliers(c *gin.Context) {
	var s *string
	read(c, false, func(q *httpx.Query) { s = q.Str("q") }, func(htxID, _ uuid.UUID) (api.PartnerList, error) {
		return h.svc.Suppliers(c.Request.Context(), htxID, s)
	})
}

func (h *Handler) staffOptions(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.StaffOptionList, error) {
		return h.svc.StaffOptions(c.Request.Context(), htxID)
	})
}

func (h *Handler) planOptions(c *gin.Context) {
	all := false
	read(c, false, func(q *httpx.Query) {
		if v := q.Str("includeClosed"); v != nil {
			all = *v == "true"
		}
	}, func(htxID, _ uuid.UUID) (api.PlanOptionList, error) {
		return h.svc.PlanOptions(c.Request.Context(), htxID, all)
	})
}

func (h *Handler) consumption(c *gin.Context) {
	var plan *uuid.UUID
	read(c, false, func(q *httpx.Query) {
		plan = q.UUID("planId")
		q.Need("planId", plan != nil || q.Str("planId") != nil)
	}, func(htxID, _ uuid.UUID) (api.Consumption, error) {
		return h.svc.Consumption(c.Request.Context(), htxID, *plan)
	})
}

func listFilter(q *httpx.Query) ListFilter {
	f := ListFilter{Q: q.Str("q")}
	f.Page, f.PageSize = q.Page()
	return f
}

func (h *Handler) receipts(c *gin.Context) {
	var (
		f   ListFilter
		tab *api.ReceiptTab
	)
	read(c, false, func(q *httpx.Query) { f, tab = listFilter(q), httpx.Enum[api.ReceiptTab](q, "source") },
		func(htxID, _ uuid.UUID) (api.ReceiptList, error) {
			return h.svc.Receipts(c.Request.Context(), htxID, f, tab)
		})
}

func (h *Handler) receipt(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.Receipt, error) {
		return h.svc.Receipt(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) issues(c *gin.Context) {
	var (
		f       ListFilter
		purpose *api.IssuePurpose
	)
	read(c, false, func(q *httpx.Query) { f, purpose = listFilter(q), httpx.Enum[api.IssuePurpose](q, "purpose") },
		func(htxID, _ uuid.UUID) (api.IssueList, error) {
			return h.svc.Issues(c.Request.Context(), htxID, f, purpose)
		})
}

func (h *Handler) issue(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.Issue, error) {
		return h.svc.Issue(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) debts(c *gin.Context) {
	var staff *uuid.UUID
	read(c, false, func(q *httpx.Query) {
		staff = q.UUID("staffId")
		q.Need("staffId", staff != nil || q.Str("staffId") != nil)
	}, func(htxID, _ uuid.UUID) (api.StaffDebt, error) {
		return h.svc.StaffDebt(c.Request.Context(), htxID, *staff)
	})
}

func (h *Handler) stocktakes(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.StocktakeList, error) {
		return h.svc.Stocktakes(c.Request.Context(), htxID)
	})
}

func (h *Handler) stocktake(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.Stocktake, error) {
		return h.svc.Stocktake(c.Request.Context(), htxID, id)
	})
}
