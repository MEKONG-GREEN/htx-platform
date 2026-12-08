package htx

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

// HtxGuards là middleware phần HTX tự khai: phân quyền phần Nền tảng và chống gửi trùng.
type HtxGuards struct {
	// View: thành viên đang hoạt động của HTX (access.Guard.RequireMember(view)).
	View gin.HandlerFunc
	// Edit: Quản lý HTX, HTX đã đồng ý điều khoản (access.Guard.RequireMember(edit)).
	Edit gin.HandlerFunc
	// AcceptTerms: Quản lý HTX, chưa cần đồng ý điều khoản (access.Guard.RequireManagerBeforeTerms()).
	AcceptTerms gin.HandlerFunc
	// Idempotency: bắt buộc header Idempotency-Key cho route ghi từ mobile.
	Idempotency gin.HandlerFunc
}

// RegisterProfile đăng ký route /v1/htx (hợp đồng: api/openapi.yaml, tag htx-profile).
func (h *Handler) RegisterProfile(r gin.IRouter, requireUser gin.HandlerFunc, g HtxGuards) {
	v := r.Group("/v1/htx", requireUser, g.View)
	v.GET("/profile", h.profile)
	v.GET("/terms", h.terms)
	v.GET("/land-areas/history", h.landHistory)
	v.GET("/parcels", h.listParcels)

	r.POST("/v1/htx/terms", requireUser, g.AcceptTerms, g.Idempotency, htxWrite(http.StatusOK, false,
		func(c *gin.Context, htxID, actor, _ uuid.UUID, in api.AcceptTermsInput) (api.Terms, error) {
			return h.svc.AcceptTerms(c.Request.Context(), htxID, actor, in)
		}))

	e := r.Group("/v1/htx", requireUser, g.Edit, g.Idempotency)
	e.PUT("/profile", htxWrite(http.StatusOK, false, func(c *gin.Context, htxID, actor, _ uuid.UUID, in api.HtxProfileInput) (api.HtxProfile, error) {
		return h.svc.SaveProfile(c.Request.Context(), htxID, actor, in)
	}))
	e.POST("/parcels", htxWrite(http.StatusCreated, false, func(c *gin.Context, htxID, actor, _ uuid.UUID, in api.CreateParcel) (api.Parcel, error) {
		return h.svc.CreateParcel(c.Request.Context(), htxID, actor, in)
	}))
	e.PUT("/parcels/:id", htxWrite(http.StatusOK, true, func(c *gin.Context, htxID, actor, id uuid.UUID, in api.ParcelInput) (api.Parcel, error) {
		return h.svc.UpdateParcel(c.Request.Context(), htxID, actor, id, in)
	}))
	e.PUT("/parcels/:id/status", htxWrite(http.StatusOK, true, func(c *gin.Context, htxID, actor, id uuid.UUID, in api.StatusInput) (api.Parcel, error) {
		return h.svc.SetParcelStatus(c.Request.Context(), htxID, actor, id, in.Status)
	}))
}

// currentHtx trả HTX đã qua guard; thiếu là route quên gắn guard (lỗi hệ thống, không cho qua).
func currentHtx(c *gin.Context) (uuid.UUID, bool) {
	id, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
	}
	return id, ok
}

// htxWrite là httpx.Write kèm HTX của guard.
func htxWrite[In, Out any](status int, withID bool, fn func(c *gin.Context, htxID, actor, id uuid.UUID, in In) (Out, error)) gin.HandlerFunc {
	return httpx.Write(status, withID, func(c *gin.Context, actor, id uuid.UUID, in In) (Out, error) {
		htxID, ok := currentHtx(c)
		if !ok {
			var zero Out
			return zero, apperr.New(shared.CodeInternalError)
		}
		return fn(c, htxID, actor, id, in)
	})
}

func (h *Handler) profile(c *gin.Context) {
	htxID, ok := currentHtx(c)
	if !ok {
		return
	}
	res, err := h.svc.Profile(c.Request.Context(), htxID, access.Level(c) == shared.LevelEdit)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) terms(c *gin.Context) {
	htxID, ok := currentHtx(c)
	if !ok {
		return
	}
	res, err := h.svc.Terms(c.Request.Context(), htxID)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) landHistory(c *gin.Context) {
	htxID, ok := currentHtx(c)
	if !ok {
		return
	}
	res, err := h.svc.LandAreaHistory(c.Request.Context(), htxID)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) listParcels(c *gin.Context) {
	htxID, ok := currentHtx(c)
	if !ok {
		return
	}
	q := httpx.Query{C: c}
	status := httpx.Enum[api.RecordStatus](&q, "status")
	if !q.Done() {
		return
	}
	res, err := h.svc.ListParcels(c.Request.Context(), htxID, status)
	httpx.Respond(c, http.StatusOK, res, err)
}
