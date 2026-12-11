// Package home là dữ liệu đầu trang chủ app (BRD v1.8 FN-28): HTX, vai trò, 10 module (đã bật, quyền thực tế) để
// dựng lưới module (BR-01) và màn KhongCoQuyen, trạng thái điều khoản và khai báo hồ sơ (FN-12), số thông báo
// chưa đọc. Module này không có bảng riêng: chỉ ghép dữ liệu qua Service của auth, htx và notification.
package home

import (
	"context"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
)

// Members đọc quyền của thành viên (auth.Service).
type Members interface {
	MemberAccess(ctx context.Context, userID, htxID uuid.UUID) (auth.MemberAccess, error)
}

// Profiles đọc trạng thái hồ sơ HTX (htx.Service).
type Profiles interface {
	ProfileStatus(ctx context.Context, htxID uuid.UUID) (htx.ProfileStatus, error)
}

// Unread đếm thông báo chưa đọc (notification.Service).
type Unread interface {
	UnreadCount(ctx context.Context, htxID, userID uuid.UUID) (int, error)
}

// Service là nghiệp vụ trang chủ.
type Service interface {
	Home(ctx context.Context, htxID, userID uuid.UUID) (api.HomeInfo, error)
}

type service struct {
	members  Members
	profiles Profiles
	unread   Unread
}

// Handler nhận request HTTP và gọi Service.
type Handler struct {
	svc Service
}

// New dựng module.
func New(members Members, profiles Profiles, unread Unread) *Handler {
	return &Handler{svc: &service{members: members, profiles: profiles, unread: unread}}
}

// Register đăng ký GET /v1/me/home. member là access.Guard.RequireMember(view).
func (h *Handler) Register(r gin.IRouter, requireUser, member gin.HandlerFunc) {
	r.GET("/v1/me/home", requireUser, member, h.home)
}

func (h *Handler) home(c *gin.Context) {
	actor, ok := httpx.Actor(c)
	if !ok {
		return
	}
	htxID, ok := access.HtxID(c)
	if !ok {
		_ = c.Error(apperr.New(shared.CodeInternalError))
		return
	}
	res, err := h.svc.Home(c.Request.Context(), htxID, actor)
	httpx.Respond(c, http.StatusOK, res, err)
}

func (s *service) Home(ctx context.Context, htxID, userID uuid.UUID) (api.HomeInfo, error) {
	m, err := s.members.MemberAccess(ctx, userID, htxID)
	if err != nil {
		return api.HomeInfo{}, err
	}
	st, err := s.profiles.ProfileStatus(ctx, htxID)
	if err != nil {
		return api.HomeInfo{}, err
	}
	n, err := s.unread.UnreadCount(ctx, htxID, userID)
	if err != nil {
		return api.HomeInfo{}, err
	}
	return api.HomeInfo{
		HtxId: htxID, HtxName: m.HtxName, FullName: m.FullName, Role: m.Role, Position: m.Position,
		Modules: m.Modules, TermsAccepted: st.TermsAccepted, Declared: st.Declared, UnreadNotifications: n,
	}, nil
}
