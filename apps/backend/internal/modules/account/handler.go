package account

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

// Register đăng ký route /v1/admin/accounts và lịch sử công tắc OTP (hợp đồng: api/openapi.yaml, tag
// admin-accounts). requireAdmin chỉ cho Admin nền tảng đang hoạt động (đọc DB mỗi request).
func (h *Handler) Register(r gin.IRouter, requireUser, requireAdmin gin.HandlerFunc) {
	a := r.Group("/v1/admin/accounts", requireUser, requireAdmin)
	a.GET("", h.list)
	a.POST("", httpx.Write(http.StatusCreated, false, func(c *gin.Context, actor, _ uuid.UUID, in api.AccountInput) (api.AccountCreated, error) {
		return h.svc.Create(c.Request.Context(), actor, in)
	}))
	a.POST("/reset-password", httpx.Write(http.StatusOK, false, func(c *gin.Context, actor, _ uuid.UUID, in api.ResetPasswordsInput) (api.PasswordResults, error) {
		return h.svc.ResetPasswords(c.Request.Context(), actor, in)
	}))
	a.GET("/:id", h.get)
	a.PUT("/:id", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.AccountUpdate) (api.Account, error) {
		return h.svc.Update(c.Request.Context(), actor, id, in)
	}))
	a.PUT("/:id/status", httpx.Write(http.StatusOK, true, func(c *gin.Context, actor, id uuid.UUID, in api.StatusInput) (api.Account, error) {
		return h.svc.SetStatus(c.Request.Context(), actor, id, in.Status)
	}))
	a.POST("/:id/resend-activation", h.resend)

	r.GET("/v1/admin/settings/otp/history", requireUser, requireAdmin, h.otpHistory)
}

func (h *Handler) list(c *gin.Context) {
	q := httpx.Query{C: c}
	f := Filter{
		HtxID:  q.UUID("htxId"),
		Role:   httpx.Enum[api.AccountRole](&q, "role"),
		Status: httpx.Enum[api.RecordStatus](&q, "status"),
		Q:      q.Str("q"),
	}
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

func (h *Handler) resend(c *gin.Context) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	id, ok := httpx.PathID(c)
	if !ok {
		return
	}
	res, err := h.svc.ResendActivation(c.Request.Context(), actor, id)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (h *Handler) otpHistory(c *gin.Context) {
	res, err := h.svc.OtpHistory(c.Request.Context())
	httpx.Respond(c, http.StatusOK, res, err)
}
