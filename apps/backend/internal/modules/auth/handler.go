package auth

import (
	"encoding/json"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/ratelimit"
)

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc    Service
	tokens *platformauth.Tokens
	// Giới hạn theo tài khoản; nil là không giới hạn (Deps.AccountRateLimit tắt).
	loginLimiter  *ratelimit.Limiter
	forgotLimiter *ratelimit.Limiter
}

// NewHandler tạo handler.
func NewHandler(svc Service, tokens *platformauth.Tokens) *Handler {
	return &Handler{svc: svc, tokens: tokens}
}

// Register đăng ký route /v1/auth/... (hợp đồng: api/openapi.yaml, tag auth).
func (h *Handler) Register(r gin.IRouter) {
	g := r.Group("/v1/auth")
	g.POST("/login", h.login)
	g.POST("/refresh", h.refresh)
	g.POST("/password/forgot", h.forgotPassword)
	g.POST("/password/verify-otp", h.verifyOTP)
	g.POST("/password/reset", h.resetPassword)
	g.GET("/settings", h.settings)

	// Người dùng đang dùng mật khẩu tạm chỉ gọi được hai route này (FN-09 AC-03).
	pending := g.Group("", platformauth.RequireUserAllowPasswordChange(h.tokens))
	pending.POST("/logout", h.logout)
	pending.POST("/password/change", h.changePassword)

	g.GET("/memberships", platformauth.RequireUser(h.tokens), h.memberships)

	// Quyền Admin kiểm trong service, đọc từ DB.
	r.PUT("/v1/admin/settings/otp", platformauth.RequireUser(h.tokens), h.setOtpEnabled)
}

// bind đọc body JSON; sai dạng thì VALIDATION_FAILED.
func bind(c *gin.Context, v any) bool {
	if err := json.NewDecoder(c.Request.Body).Decode(v); err != nil {
		_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
		return false
	}
	return true
}

// accountKey là khóa giới hạn theo tài khoản: SĐT hoặc email đã chuẩn hóa. Dữ liệu sai trả "" (service sẽ báo
// VALIDATION_FAILED, không băm mật khẩu).
func accountKey(login string) string {
	id, ok := parseLogin(login)
	switch {
	case !ok:
		return ""
	case id.email != "":
		return "email:" + id.email
	default:
		return "phone:" + id.phone
	}
}

// allowAccount trừ một lượt của tài khoản; hết lượt thì trả 429 kèm Retry-After.
func allowAccount(c *gin.Context, l *ratelimit.Limiter, login string) bool {
	key := accountKey(login)
	if l == nil || key == "" {
		return true
	}
	if ok, retry := l.Allow(key); !ok {
		httpserver.TooManyRequests(c, retry)
		return false
	}
	return true
}

func currentUser(c *gin.Context) (platformauth.Principal, bool) {
	p, ok := platformauth.CurrentUser(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeUnauthenticated))
	}
	return p, ok
}

func (h *Handler) login(c *gin.Context) {
	var req api.LoginRequest
	if !bind(c, &req) || !allowAccount(c, h.loginLimiter, req.Phone) {
		return
	}
	res, err := h.svc.Login(c.Request.Context(), req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) refresh(c *gin.Context) {
	var req api.RefreshRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) logout(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var req api.RefreshRequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.Logout(c.Request.Context(), user.UserID, req.RefreshToken); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) memberships(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	res, err := h.svc.Memberships(c.Request.Context(), user.UserID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) changePassword(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var req api.ChangePasswordRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.svc.ChangePassword(c.Request.Context(), user.UserID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) forgotPassword(c *gin.Context) {
	var req api.ForgotPasswordRequest
	if !bind(c, &req) || !allowAccount(c, h.forgotLimiter, req.Login) {
		return
	}
	if err := h.svc.ForgotPassword(c.Request.Context(), req.Login); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusAccepted)
}

func (h *Handler) verifyOTP(c *gin.Context) {
	var req api.VerifyOtpRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.svc.VerifyOTP(c.Request.Context(), req.Login, req.Otp)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) resetPassword(c *gin.Context) {
	var req api.ResetPasswordRequest
	if !bind(c, &req) {
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.ResetToken, req.NewPassword); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) settings(c *gin.Context) {
	res, err := h.svc.Settings(c.Request.Context())
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) setOtpEnabled(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var req api.SetOtpEnabledRequest
	if !bind(c, &req) {
		return
	}
	res, err := h.svc.SetOtpEnabled(c.Request.Context(), user.UserID, req)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// RegisterMe đăng ký PUT /v1/me/last-role (FN-11 B1: ghi vai trò vừa chọn để hiện nhãn "Lần trước").
// idempotency là middleware Idempotency-Key cho route ghi từ mobile.
func (h *Handler) RegisterMe(r gin.IRouter, idempotency gin.HandlerFunc) {
	r.PUT("/v1/me/last-role", platformauth.RequireUser(h.tokens), idempotency, h.setLastRole)
}

func (h *Handler) setLastRole(c *gin.Context) {
	user, ok := currentUser(c)
	if !ok {
		return
	}
	var in api.LastRoleInput
	if !bind(c, &in) {
		return
	}
	res, err := h.svc.SetLastRole(c.Request.Context(), user.UserID, in.HtxId)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// Service trả nghiệp vụ auth để module khác (trang chủ) đọc quyền của thành viên.
func (h *Handler) Service() Service { return h.svc }
