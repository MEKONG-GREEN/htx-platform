package sales

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Handler là HTTP của module (hợp đồng: api/openapi.yaml, tag sales và public).
type Handler struct {
	svc Service
}

// Service trả nghiệp vụ cho module khác (QR).
func (h *Handler) Service() Service { return h.svc }

// Guards là middleware phân quyền và chống gửi trùng.
type Guards struct {
	// View, Edit: access.Guard.Require(shared.ModuleSales, view|edit).
	View, Edit gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// Register đăng ký route của HTX.
func (h *Handler) Register(r gin.IRouter, requireUser gin.HandlerFunc, g Guards) {
	v := r.Group("/v1/sales", requireUser, g.View)
	v.GET("/partners", h.partners)
	v.GET("/product-options", h.productOptions)
	v.GET("/contracts", h.contracts)
	v.GET("/contracts/:id", h.contract)
	v.GET("/collections", h.collections)
	v.GET("/collection-options", h.collectionOptions)
	v.GET("/collections/:id", h.collection)
	v.GET("/weigh-candidates", h.weighCandidates)
	v.GET("/weigh-batches/:id", h.batch)
	v.GET("/prices", h.prices)

	e := r.Group("/v1/sales", requireUser, g.Edit, g.Idempotency)
	e.POST("/contracts", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.ContractInput) (api.Contract, error) {
		return h.svc.CreateContract(c.Request.Context(), htxID, a, in)
	}))
	e.PUT("/contracts/:id", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.ContractInput) (api.Contract, error) {
		return h.svc.UpdateContract(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/contracts/:id/sign", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.SellerSignInput) (api.Contract, error) {
		return h.svc.SignContract(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/contracts/:id/resend", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.Contract, error) {
		return h.svc.ResendLink(c.Request.Context(), htxID, a, id)
	}))
	e.POST("/contracts/:id/complete", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, _ api.ReasonInput) (api.Contract, error) {
		return h.svc.CompleteContract(c.Request.Context(), htxID, a, id)
	}))
	e.POST("/contracts/:id/payments", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PaymentInput) (api.Contract, error) {
		return h.svc.AddContractPayment(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/contracts/:id/cancel", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.CancelInput) (api.Contract, error) {
		return h.svc.CancelContract(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/collections", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.CollectionInput) (api.CollectionTicket, error) {
		return h.svc.CreateCollection(c.Request.Context(), htxID, a, in)
	}))
	e.POST("/collections/:id/steps/:no", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.StepConfirmInput) (api.CollectionTicket, error) {
		no, err := strconv.Atoi(c.Param("no"))
		if err != nil {
			return api.CollectionTicket{}, apperr.New(shared.CodeNotFound)
		}
		return h.svc.ConfirmStep(c.Request.Context(), htxID, a, id, no, in)
	}))
	e.POST("/weigh-batches", write(http.StatusCreated, false, func(c *gin.Context, htxID uuid.UUID, a Actor, _ uuid.UUID, in api.WeighBatchInput) (api.WeighBatch, error) {
		return h.svc.CreateBatch(c.Request.Context(), htxID, a, in)
	}))
	e.POST("/weigh-batches/:id/samples", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.WeighSampleInput) (api.WeighBatch, error) {
		return h.svc.AddSample(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/weigh-batches/:id/photos", write(http.StatusCreated, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.PhotoInput) (api.WeighPhoto, error) {
		return h.svc.AddBatchPhoto(c.Request.Context(), htxID, a, id, in)
	}))
	e.POST("/weigh-batches/:id/review", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, a Actor, id uuid.UUID, in api.WeighReviewInput) (api.WeighBatch, error) {
		return h.svc.ReviewBatch(c.Request.Context(), htxID, a, id, in)
	}))

	// Tải ảnh: không cần Idempotency-Key (gọi lại an toàn), như ảnh nhật ký, ảnh hóa đơn.
	p := r.Group("/v1/sales", requireUser, g.Edit)
	for _, k := range []struct {
		path string
		kind PhotoKind
	}{{"sample-photos", PhotoSample}, {"batch-photos", PhotoBatch}} {
		kind := k.kind
		p.POST("/"+k.path+"/:id/upload-url", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.WeighPhotoUpload, error) {
			return h.svc.PhotoUploadURL(c.Request.Context(), htxID, kind, id)
		}))
		p.POST("/"+k.path+"/:id/uploaded", write(http.StatusOK, true, func(c *gin.Context, htxID uuid.UUID, _ Actor, id uuid.UUID, _ api.ReasonInput) (api.WeighPhoto, error) {
			return h.svc.PhotoUploaded(c.Request.Context(), htxID, kind, id)
		}))
	}
}

// RegisterPublic đăng ký trang bên mua (không đăng nhập, FN-21 AC-02).
func (h *Handler) RegisterPublic(r gin.IRouter) {
	g := r.Group("/v1/public/contract-links/:token")
	g.GET("", func(c *gin.Context) {
		out, err := h.svc.PublicContract(c.Request.Context(), c.Param("token"))
		httpx.Respond(c, http.StatusOK, out, err)
	})
	g.POST("/otp", func(c *gin.Context) {
		var in api.ReasonInput
		if !httpx.Bind(c, &in) {
			return
		}
		out, err := h.svc.PublicSendOtp(c.Request.Context(), c.Param("token"))
		httpx.Respond(c, http.StatusOK, out, err)
	})
	g.POST("/sign", func(c *gin.Context) {
		var in api.BuyerSignInput
		if !httpx.Bind(c, &in) {
			return
		}
		out, err := h.svc.PublicSign(c.Request.Context(), c.Param("token"), in)
		httpx.Respond(c, http.StatusOK, out, err)
	})
	g.POST("/confirm-cancel", func(c *gin.Context) {
		var in api.BuyerOtpInput
		if !httpx.Bind(c, &in) {
			return
		}
		out, err := h.svc.PublicConfirmCancel(c.Request.Context(), c.Param("token"), in)
		httpx.Respond(c, http.StatusOK, out, err)
	})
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

func (h *Handler) partners(c *gin.Context) {
	var (
		kind *api.PartnerKind
		q    *string
	)
	read(c, false, func(p *httpx.Query) { kind, q = httpx.Enum[api.PartnerKind](p, "kind"), p.Str("q") },
		func(htxID, _ uuid.UUID) (api.PartnerList, error) {
			return h.svc.Partners(c.Request.Context(), htxID, kind, q)
		})
}

func (h *Handler) productOptions(c *gin.Context) {
	var exclude *uuid.UUID
	read(c, false, func(p *httpx.Query) { exclude = p.UUID("excludeContractId") },
		func(htxID, _ uuid.UUID) (api.ContractProductOptionList, error) {
			return h.svc.ProductOptions(c.Request.Context(), htxID, exclude)
		})
}

func (h *Handler) contracts(c *gin.Context) {
	var (
		f   ListFilter
		tab *api.ContractTab
	)
	read(c, false, func(p *httpx.Query) {
		f.Q, tab = p.Str("q"), httpx.Enum[api.ContractTab](p, "tab")
		f.Page, f.PageSize = p.Page()
	}, func(htxID, _ uuid.UUID) (api.ContractList, error) {
		return h.svc.Contracts(c.Request.Context(), htxID, f, tab)
	})
}

func (h *Handler) contract(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.Contract, error) { return h.svc.Contract(c.Request.Context(), htxID, id) })
}

func (h *Handler) collections(c *gin.Context) {
	var (
		f   ListFilter
		tab *api.CollectionStatus
	)
	read(c, false, func(p *httpx.Query) {
		f.Q, tab = p.Str("q"), httpx.Enum[api.CollectionStatus](p, "tab")
		f.Page, f.PageSize = p.Page()
	}, func(htxID, _ uuid.UUID) (api.CollectionList, error) {
		return h.svc.Collections(c.Request.Context(), htxID, f, tab)
	})
}

func (h *Handler) collectionOptions(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.CollectionOptions, error) {
		return h.svc.CollectionOptions(c.Request.Context(), htxID)
	})
}

func (h *Handler) collection(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.CollectionTicket, error) {
		return h.svc.Collection(c.Request.Context(), htxID, id)
	})
}

func (h *Handler) weighCandidates(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.CollectionList, error) {
		return h.svc.WeighCandidates(c.Request.Context(), htxID)
	})
}

func (h *Handler) batch(c *gin.Context) {
	read(c, true, nil, func(htxID, id uuid.UUID) (api.WeighBatch, error) { return h.svc.Batch(c.Request.Context(), htxID, id) })
}

func (h *Handler) prices(c *gin.Context) {
	read(c, false, nil, func(htxID, _ uuid.UUID) (api.PriceBoard, error) { return h.svc.Prices(c.Request.Context(), htxID) })
}
