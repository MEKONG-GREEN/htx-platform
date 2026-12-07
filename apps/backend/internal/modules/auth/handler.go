package auth

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
)

// fieldMessage trả câu báo lỗi theo trường, giống LoginRequestSchema của packages/shared.
func fieldMessage(path string) string {
	switch path {
	case "phone":
		return "Số điện thoại phải đủ 10 số"
	case "password":
		return "Chưa nhập mật khẩu"
	case "deviceId":
		return "Mã thiết bị dài 1–100 ký tự"
	case "refreshToken":
		return "Thiếu refresh token"
	}
	return "Nội dung gửi lên không phải JSON hợp lệ"
}

func field(path string) access.FieldError {
	return access.FieldError{Path: path, Message: fieldMessage(path)}
}

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc    Service
	tokens *authn.Tokens
}

// NewHandler tạo handler.
func NewHandler(svc Service, tokens *authn.Tokens) *Handler {
	return &Handler{svc: svc, tokens: tokens}
}

// Register đăng ký route của module.
func (h *Handler) Register(r gin.IRouter) {
	g := r.Group("/v1/auth")
	g.POST("/login", h.login)
	g.POST("/refresh", h.refresh)
	user := authn.RequireUser(h.tokens, nil)
	g.POST("/logout", user, h.logout)
	g.GET("/memberships", user, h.memberships)
}

func invalid(fields ...access.FieldError) error {
	return apperr.New(shared.CodeValidationFailed).WithDetails(fields)
}

// decode đọc body JSON; body sai dạng hoặc quá giới hạn trả VALIDATION_FAILED.
func decode(c *gin.Context, v any) error {
	if err := json.NewDecoder(c.Request.Body).Decode(v); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return apperr.New(shared.CodeValidationFailed).Wrap(err)
		}
		return invalid(field("body"))
	}
	return nil
}

func (h *Handler) login(c *gin.Context) {
	var body api.LoginRequest
	if err := decode(c, &body); err != nil {
		_ = c.Error(err)
		return
	}
	var fields []access.FieldError
	phone, ok := authn.NormalizePhone(body.Phone)
	if !ok {
		fields = append(fields, field("phone"))
	}
	if body.Password == "" {
		fields = append(fields, field("password"))
	}
	device := ""
	if body.DeviceId != nil {
		device = *body.DeviceId
		if device == "" || len(device) > 100 {
			fields = append(fields, field("deviceId"))
		}
	}
	if len(fields) > 0 {
		_ = c.Error(invalid(fields...))
		return
	}
	res, err := h.svc.Login(c.Request.Context(), LoginInput{Phone: phone, Password: body.Password, DeviceID: device})
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) readRefresh(c *gin.Context) (string, bool) {
	var body api.RefreshRequest
	if err := decode(c, &body); err != nil {
		_ = c.Error(err)
		return "", false
	}
	if body.RefreshToken == "" {
		_ = c.Error(invalid(field("refreshToken")))
		return "", false
	}
	return body.RefreshToken, true
}

func (h *Handler) refresh(c *gin.Context) {
	token, ok := h.readRefresh(c)
	if !ok {
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), token)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *Handler) logout(c *gin.Context) {
	user, _ := authn.CurrentUser(c)
	token, ok := h.readRefresh(c)
	if !ok {
		return
	}
	if err := h.svc.Logout(c.Request.Context(), user.UserID, token); err != nil {
		_ = c.Error(err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) memberships(c *gin.Context) {
	user, _ := authn.CurrentUser(c)
	res, err := h.svc.Memberships(c.Request.Context(), user.UserID)
	if err != nil {
		_ = c.Error(err)
		return
	}
	c.JSON(http.StatusOK, res)
}
