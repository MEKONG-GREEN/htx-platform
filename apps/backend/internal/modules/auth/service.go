package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
)

const (
	// maxFailedLogins lần sai liên tiếp thì khóa lockDuration (câu lỗi ACCOUNT_LOCKED trong shared.json nói rõ số này).
	maxFailedLogins = 5
	lockDuration    = 15 * time.Minute
	// defaultDevice dùng khi client không gửi deviceId.
	defaultDevice = "unknown"
)

type userRecord struct {
	ID              uuid.UUID
	FullName        string
	Phone           string
	Email           *string
	PasswordHash    string
	IsPlatformAdmin bool
	// MustChangePassword: đăng nhập bằng mật khẩu tạm; client chuyển sang màn đổi mật khẩu (ticket sau).
	MustChangePassword bool
	Active             bool
	FailedLoginCount   int
	LockedUntil        *time.Time
}

type membershipRecord struct {
	HtxID          uuid.UUID
	HtxName        string
	Role           shared.Role
	Position       *shared.Position
	EnabledModules map[shared.ModuleKey]bool
	Permissions    map[shared.ModuleKey]shared.PermissionLevel
}

type sessionRecord struct {
	ID        uuid.UUID
	UserID    uuid.UUID
	DeviceID  string
	ExpiresAt time.Time
	RevokedAt *time.Time
}

// store là phần dữ liệu service cần; repository cài đặt, test dùng bản giả.
type store interface {
	findUserByPhone(ctx context.Context, phone string) (*userRecord, error)
	findUserByID(ctx context.Context, id uuid.UUID) (*userRecord, error)
	recordFailedLogin(ctx context.Context, userID uuid.UUID, lockUntil time.Time) (bool, error)
	resetFailedLogins(ctx context.Context, userID uuid.UUID) error
	listMemberships(ctx context.Context, userID uuid.UUID) ([]membershipRecord, error)
	createSession(ctx context.Context, s sessionRecord, tokenHash string) error
	findSessionByHash(ctx context.Context, tokenHash string) (*sessionRecord, error)
	revokeSession(ctx context.Context, id uuid.UUID) (bool, error)
	revokeDeviceSessions(ctx context.Context, userID uuid.UUID, deviceID string) error
}

// LoginInput là dữ liệu đăng nhập đã kiểm: Phone đã chuẩn hóa.
type LoginInput struct {
	Phone    string
	Password string
	DeviceID string
}

// Service là nghiệp vụ đăng nhập.
type Service interface {
	Login(ctx context.Context, in LoginInput) (api.LoginResponse, error)
	Refresh(ctx context.Context, refreshToken string) (api.LoginResponse, error)
	Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error
	Memberships(ctx context.Context, userID uuid.UUID) ([]api.Membership, error)
}

type service struct {
	store  store
	tokens *authn.Tokens
	now    func() time.Time
	// dummyHash dùng khi SĐT không có, để thời gian trả lời không lộ SĐT nào có tài khoản.
	dummyHash string
}

// NewService tạo service; now cho phép test cố định thời gian.
func NewService(s store, tokens *authn.Tokens, now func() time.Time) Service {
	dummy, err := authn.HashPassword("không-phải-mật-khẩu-thật")
	if err != nil {
		// crypto/rand không lỗi trên hệ điều hành được hỗ trợ; vẫn chạy được, chỉ mất phần cân bằng thời gian.
		dummy = ""
	}
	return &service{store: s, tokens: tokens, now: now, dummyHash: dummy}
}

func (s *service) Login(ctx context.Context, in LoginInput) (api.LoginResponse, error) {
	now := s.now()
	user, err := s.store.findUserByPhone(ctx, in.Phone)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if user == nil || !user.Active {
		if s.dummyHash != "" {
			_, _ = authn.VerifyPassword(s.dummyHash, in.Password)
		}
		return api.LoginResponse{}, apperr.New(shared.CodeInvalidCredentials)
	}
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return api.LoginResponse{}, apperr.New(shared.CodeAccountLocked)
	}

	ok, err := authn.VerifyPassword(user.PasswordHash, in.Password)
	if err != nil && !errors.Is(err, authn.ErrBadHash) {
		return api.LoginResponse{}, fmt.Errorf("auth: kiểm mật khẩu: %w", err)
	}
	if !ok {
		locked, err := s.store.recordFailedLogin(ctx, user.ID, now.Add(lockDuration))
		if err != nil {
			return api.LoginResponse{}, err
		}
		if locked {
			return api.LoginResponse{}, apperr.New(shared.CodeAccountLocked)
		}
		return api.LoginResponse{}, apperr.New(shared.CodeInvalidCredentials)
	}

	if user.FailedLoginCount > 0 || user.LockedUntil != nil {
		if err := s.store.resetFailedLogins(ctx, user.ID); err != nil {
			return api.LoginResponse{}, err
		}
	}
	device := in.DeviceID
	if device == "" {
		device = defaultDevice
	}
	return s.issue(ctx, user, device, now)
}

// Refresh xoay vòng refresh token. Dùng lại token đã thu hồi là dấu hiệu token bị lộ: thu hồi mọi phiên của máy đó.
func (s *service) Refresh(ctx context.Context, refreshToken string) (api.LoginResponse, error) {
	now := s.now()
	sess, err := s.store.findSessionByHash(ctx, authn.HashRefresh(refreshToken))
	if err != nil {
		return api.LoginResponse{}, err
	}
	if sess == nil {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	if sess.RevokedAt != nil {
		if err := s.store.revokeDeviceSessions(ctx, sess.UserID, sess.DeviceID); err != nil {
			return api.LoginResponse{}, err
		}
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	if !sess.ExpiresAt.After(now) {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	user, err := s.store.findUserByID(ctx, sess.UserID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if user == nil || !user.Active {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	revoked, err := s.store.revokeSession(ctx, sess.ID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if !revoked {
		// Hai request cùng dùng một token: request đến sau coi như dùng lại token.
		if err := s.store.revokeDeviceSessions(ctx, sess.UserID, sess.DeviceID); err != nil {
			return api.LoginResponse{}, err
		}
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	return s.issue(ctx, user, sess.DeviceID, now)
}

// Logout thu hồi refresh token của chính người dùng; token lạ hoặc của người khác thì bỏ qua (vẫn 204).
func (s *service) Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error {
	sess, err := s.store.findSessionByHash(ctx, authn.HashRefresh(refreshToken))
	if err != nil {
		return err
	}
	if sess == nil || sess.UserID != userID || sess.RevokedAt != nil {
		return nil
	}
	_, err = s.store.revokeSession(ctx, sess.ID)
	return err
}

func (s *service) Memberships(ctx context.Context, userID uuid.UUID) ([]api.Membership, error) {
	records, err := s.store.listMemberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Membership, 0, len(records))
	for _, m := range records {
		out = append(out, toMembership(m))
	}
	return out, nil
}

func (s *service) issue(ctx context.Context, user *userRecord, deviceID string, now time.Time) (api.LoginResponse, error) {
	refresh, err := s.tokens.NewRefresh(now)
	if err != nil {
		return api.LoginResponse{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return api.LoginResponse{}, fmt.Errorf("auth: sinh id phiên: %w", err)
	}
	if err := s.store.createSession(ctx, sessionRecord{ID: id, UserID: user.ID, DeviceID: deviceID, ExpiresAt: refresh.ExpiresAt}, refresh.Hash); err != nil {
		return api.LoginResponse{}, err
	}
	access, err := s.tokens.SignAccess(authn.Principal{UserID: user.ID, IsPlatformAdmin: user.IsPlatformAdmin}, now)
	if err != nil {
		return api.LoginResponse{}, err
	}
	memberships, err := s.Memberships(ctx, user.ID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	return api.LoginResponse{
		AccessToken:  access,
		RefreshToken: refresh.Token,
		ExpiresIn:    int(s.tokens.AccessTTL() / time.Second),
		User: api.AuthUser{
			Id:                 openapi_types.UUID(user.ID),
			FullName:           user.FullName,
			Phone:              user.Phone,
			Email:              (*openapi_types.Email)(user.Email),
			IsPlatformAdmin:    user.IsPlatformAdmin,
			MustChangePassword: user.MustChangePassword,
		},
		Memberships: memberships,
	}, nil
}

// toMembership trả quyền thực tế: Quản lý HTX có edit mọi module bật; bỏ module HTX tắt và module không có quyền
// (không có khóa trong permissions).
func toMembership(m membershipRecord) api.Membership {
	perms := make(map[string]api.PermissionLevel)
	for _, mod := range shared.Modules() {
		level := access.RoleLevel(m.Role, m.EnabledModules[mod], m.Permissions[mod])
		if level != shared.LevelNone {
			perms[string(mod)] = api.PermissionLevel(level)
		}
	}
	var position *api.Position
	if m.Position != nil {
		p := api.Position(*m.Position)
		position = &p
	}
	return api.Membership{
		HtxId:       openapi_types.UUID(m.HtxID),
		HtxName:     m.HtxName,
		Role:        api.Role(m.Role),
		Position:    position,
		Permissions: perms,
	}
}
