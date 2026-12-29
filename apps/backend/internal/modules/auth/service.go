package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
)

// Quy tắc đăng nhập theo BRD v1.8 (FN-09, FN-10).
const (
	MaxFailedLogins = 5
	LockDuration    = 15 * time.Minute
	OTPTTL          = 5 * time.Minute
	OTPResendAfter  = 60 * time.Second
	// OTPMaxPerHour chặn dùng chức năng để gửi email hàng loạt tới một người.
	OTPMaxPerHour = 5
	// OTPMaxAttempts: sai quá số lần này thì OTP hết hiệu lực, phải xin mã mới.
	OTPMaxAttempts = 5
	ResetTokenTTL  = 10 * time.Minute
	// TempPasswordWindow: đổi mật khẩu lần đầu không cần nhập lại mật khẩu tạm chỉ khi vừa đăng nhập trong khoảng này
	// và token thuộc phiên của mật khẩu tạm (tempSession); không thì phải nhập mật khẩu hiện tại (access token bị lộ
	// không đủ để đặt mật khẩu mới).
	TempPasswordWindow = 30 * time.Minute
	// Giới hạn theo tài khoản (SĐT hoặc email chuẩn hóa), cộng thêm giới hạn theo IP của httpserver (H6).
	LoginPerAccountPerMinute = 5
	ForgotPasswordPerAccount = 3
	ForgotPasswordWindow     = 10 * time.Minute
	// maxConcurrentHashes giới hạn số lần băm Argon2id (~19 MiB mỗi lần) chạy cùng lúc: ~150 MiB tối đa thay vì
	// tăng theo số request (H6). Chờ quá hashWaitTimeout thì trả RATE_LIMITED.
	maxConcurrentHashes = 8
	hashWaitTimeout     = 10 * time.Second
	// RefreshReuseGrace: refresh token vừa bị thay trong khoảng này mà gửi lại thì coi là hai request làm mới song song
	// của cùng một máy (vd nhiều request web cùng lúc khi access token hết hạn), chỉ từ chối, không thu hồi phiên.
	RefreshReuseGrace = 15 * time.Second
	defaultDevice     = "unknown"
	sendMailTimeout   = 30 * time.Second
)

// Service là nghiệp vụ đăng nhập.
type Service interface {
	Login(ctx context.Context, req api.LoginRequest) (api.LoginResponse, error)
	Refresh(ctx context.Context, refreshToken string) (api.LoginResponse, error)
	Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error
	Memberships(ctx context.Context, userID uuid.UUID) ([]api.Membership, error)
	ChangePassword(ctx context.Context, caller platformauth.Principal, req api.ChangePasswordRequest) (api.LoginResponse, error)
	ForgotPassword(ctx context.Context, login string) error
	VerifyOTP(ctx context.Context, login, otp string) (api.VerifyOtpResponse, error)
	ResetPassword(ctx context.Context, resetToken, newPassword string) error
	Settings(ctx context.Context) (api.AuthSettings, error)
	SetOtpEnabled(ctx context.Context, adminID uuid.UUID, req api.SetOtpEnabledRequest) (api.AuthSettings, error)
	// SetLastRole ghi vai trò vừa chọn ở ChonVaiTro (FN-11 B1); HTX không phải của người dùng trả FORBIDDEN.
	SetLastRole(ctx context.Context, userID, htxID uuid.UUID) (api.Membership, error)
	// MemberAccess trả vai trò và trạng thái đủ 10 module của người dùng ở một HTX (trang chủ FN-28); người dùng
	// không thuộc HTX đang hoạt động đó thì FORBIDDEN.
	MemberAccess(ctx context.Context, userID, htxID uuid.UUID) (MemberAccess, error)
}

// MemberAccess là vai trò, chức vụ và quyền thực tế theo module của một người dùng ở một HTX.
type MemberAccess struct {
	FullName string
	HtxName  string
	Role     api.Role
	Position *api.Position
	Modules  []api.ModuleAccess
}

type service struct {
	repo   *repository
	tokens *platformauth.Tokens
	mailer mail.Sender
	logger *slog.Logger
	// otpKey là khóa HMAC băm OTP: OTP chỉ có 10^6 giá trị nên hash không khóa dò được từ bản sao DB.
	otpKey []byte
	// dummyHash để so mật khẩu khi SĐT không tồn tại, thời gian trả lời không lộ SĐT có tài khoản hay không.
	dummyHash string
	now       func() time.Time
	// verify so mật khẩu với hash (test thay để đếm số lần băm).
	verify func(phc, password string) (bool, error)
	// hashSlots là semaphore giới hạn số lần băm mật khẩu chạy cùng lúc.
	hashSlots chan struct{}
	// dispatch chạy việc gửi email sau khi trả lời (test thay bằng chạy ngay).
	dispatch func(func())
}

func newService(repo *repository, tokens *platformauth.Tokens, mailer mail.Sender, logger *slog.Logger, otpKey []byte) (*service, error) {
	dummy, err := platformauth.HashPassword("mat-khau-gia-de-so-thoi-gian-1")
	if err != nil {
		return nil, err
	}
	return &service{
		repo: repo, tokens: tokens, mailer: mailer, logger: logger, otpKey: otpKey, dummyHash: dummy,
		now: time.Now, verify: platformauth.VerifyPassword, hashSlots: make(chan struct{}, maxConcurrentHashes),
		dispatch: func(f func()) { go f() },
	}, nil
}

func validation(fields ...api.FieldError) error {
	return apperr.New(shared.CodeValidationFailed).WithDetails(fields)
}

func (s *service) Login(ctx context.Context, req api.LoginRequest) (api.LoginResponse, error) {
	var bad []api.FieldError
	phone := normalizePhone(req.Phone)
	if !platformauth.ValidPhone(phone) {
		bad = append(bad, api.FieldError{Path: "phone", Message: "Số điện thoại phải đủ 10 số"})
	}
	if req.Password == "" {
		bad = append(bad, api.FieldError{Path: "password", Message: "Chưa nhập mật khẩu"})
	}
	bad = append(bad, checkDeviceID(req.DeviceId)...)
	if len(bad) > 0 {
		return api.LoginResponse{}, validation(bad...)
	}

	u, err := s.repo.userByPhone(ctx, phone)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if u == nil || !u.Active {
		// Vẫn băm để thời gian trả lời không lộ SĐT có tài khoản hay không; kết quả không dùng.
		if _, err := s.verifyPassword(ctx, s.dummyHash, req.Password); err != nil {
			return api.LoginResponse{}, err
		}
		return api.LoginResponse{}, apperr.New(shared.CodeInvalidCredentials)
	}
	if u, err = s.checkPassword(ctx, u.ID, req.Password); err != nil {
		return api.LoginResponse{}, err
	}
	now := s.now()
	if err := s.repo.recordLogin(ctx, u.ID, now); err != nil {
		return api.LoginResponse{}, err
	}
	return s.issueTokens(ctx, u, deviceOrDefault(req.DeviceId), &now, now)
}

// checkPassword kiểm mật khẩu, đếm lần sai và khóa 15 phút sau 5 lần (FN-09). Đúng thì xóa đếm và trả user.
// Kiểm khóa → băm so → ghi lần sai chạy trong một transaction giữ khóa dòng user, nên N lần thử song song chỉ băm
// tối đa MaxFailedLogins lần trước khi khóa; lần thử khi đang khóa bị từ chối mà không băm (H6).
// Lấy lượt băm trước khi mở transaction (M9): lượt đăng nhập đang chờ lượt băm không giữ kết nối DB và khóa dòng.
// Giờ hiện tại đọc sau khi đã khóa dòng user, để thời gian chờ khóa không làm lệch mốc khóa 15 phút.
func (s *service) checkPassword(ctx context.Context, userID uuid.UUID, password string) (*userRecord, error) {
	release, err := s.acquireHashSlot(ctx)
	if err != nil {
		return nil, err
	}
	defer release()
	var u *userRecord
	var verdict error
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		var err error
		if u, err = userForLogin(ctx, tx, userID); err != nil {
			return err
		}
		verdict, err = s.judgePassword(ctx, tx, u, password, s.now())
		return err
	})
	if err != nil {
		return nil, err
	}
	if verdict != nil {
		return nil, verdict
	}
	return u, nil
}

// judgePassword trả verdict là lỗi nghiệp vụ cho client (sai, đang khóa) và err là lỗi hệ thống. Lần sai vẫn
// được commit nên verdict không phải err. Người gọi đã giữ lượt băm (checkPassword).
func (s *service) judgePassword(ctx context.Context, tx pgx.Tx, u *userRecord, password string, now time.Time) (verdict, err error) {
	if u == nil || !u.Active {
		return apperr.New(shared.CodeInvalidCredentials), nil
	}
	if u.LockedUntil != nil && u.LockedUntil.After(now) {
		return apperr.New(shared.CodeAccountLocked), nil
	}
	ok, err := s.verify(u.PasswordHash, password)
	if err != nil {
		return nil, fmt.Errorf("auth: so mật khẩu: %w", err)
	}
	if !ok {
		locked, remaining, err := recordFailedLogin(ctx, tx, u.ID, MaxFailedLogins, now.Add(LockDuration), now)
		if err != nil {
			return nil, err
		}
		if locked {
			return apperr.New(shared.CodeAccountLocked), nil
		}
		// FN-09 AC-02: báo số lần thử còn lại.
		return apperr.New(shared.CodeInvalidCredentials).WithDetails(map[string]int{"remainingAttempts": remaining}), nil
	}
	if u.FailedLoginCount > 0 || u.LockedUntil != nil {
		return nil, resetFailedLogins(ctx, tx, u.ID, now)
	}
	return nil, nil
}

var errHashBusy = errors.New("auth: chờ lượt băm mật khẩu quá lâu")

// acquireHashSlot chờ một lượt băm mật khẩu; máy quá tải (chờ quá hashWaitTimeout) hoặc client hủy thì trả
// RATE_LIMITED. Gọi release sau khi băm xong.
func (s *service) acquireHashSlot(ctx context.Context) (release func(), err error) {
	wait, cancel := context.WithTimeout(ctx, hashWaitTimeout)
	defer cancel()
	select {
	case s.hashSlots <- struct{}{}:
		return func() { <-s.hashSlots }, nil
	case <-wait.Done():
		cause := errHashBusy
		if ctx.Err() != nil {
			cause = ctx.Err()
		}
		return nil, apperr.New(shared.CodeRateLimited).Wrap(cause)
	}
}

// verifyPassword so mật khẩu với hash, trong giới hạn số lần băm cùng lúc.
func (s *service) verifyPassword(ctx context.Context, phc, password string) (bool, error) {
	release, err := s.acquireHashSlot(ctx)
	if err != nil {
		return false, err
	}
	defer release()
	ok, err := s.verify(phc, password)
	if err != nil {
		return false, fmt.Errorf("auth: so mật khẩu: %w", err)
	}
	return ok, nil
}

// hashPassword băm mật khẩu mới, trong giới hạn số lần băm cùng lúc.
func (s *service) hashPassword(ctx context.Context, password string) (string, error) {
	release, err := s.acquireHashSlot(ctx)
	if err != nil {
		return "", err
	}
	defer release()
	return platformauth.HashPassword(password)
}

func deviceOrDefault(id *string) string {
	if id == nil {
		return defaultDevice
	}
	return *id
}

// issueTokens tạo phiên mới và cấp token. passwordLoginAt là mốc đăng nhập bằng mật khẩu của phiên (đăng nhập: now;
// làm mới: mốc của phiên cũ; nil: phiên không do đăng nhập bằng mật khẩu tạo ra).
func (s *service) issueTokens(ctx context.Context, u *userRecord, deviceID string, passwordLoginAt *time.Time, now time.Time) (api.LoginResponse, error) {
	refresh, err := s.tokens.NewRefresh()
	if err != nil {
		return api.LoginResponse{}, err
	}
	sid, err := uuid.NewV7()
	if err != nil {
		return api.LoginResponse{}, fmt.Errorf("auth: sinh id phiên: %w", err)
	}
	if err := s.repo.createSession(ctx, sessionRecord{
		ID: sid, UserID: u.ID, DeviceID: deviceID, TokenHash: refresh.Hash, ExpiresAt: refresh.ExpiresAt,
		PasswordLoginAt: passwordLoginAt,
	}); err != nil {
		return api.LoginResponse{}, err
	}
	access, err := s.tokens.SignAccess(platformauth.Principal{
		UserID: u.ID, IsPlatformAdmin: u.IsPlatformAdmin, MustChangePassword: u.MustChangePassword,
		SessionID: sid,
	})
	if err != nil {
		return api.LoginResponse{}, err
	}
	memberships, err := s.Memberships(ctx, u.ID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	return api.LoginResponse{
		AccessToken:  access,
		RefreshToken: refresh.Token,
		ExpiresIn:    int(s.tokens.AccessTTL() / time.Second),
		User: api.AuthUser{
			Id: u.ID, FullName: u.FullName, Phone: u.Phone, Email: (*openapi_types.Email)(u.Email),
			IsPlatformAdmin: u.IsPlatformAdmin, MustChangePassword: u.MustChangePassword,
		},
		Memberships: memberships,
	}, nil
}

// Refresh xoay vòng refresh token. Dùng lại token đã thu hồi (nghi bị lộ) thì thu hồi mọi phiên của máy đó.
func (s *service) Refresh(ctx context.Context, refreshToken string) (api.LoginResponse, error) {
	if refreshToken == "" {
		return api.LoginResponse{}, validation(api.FieldError{Path: "refreshToken", Message: "Thiếu refresh token"})
	}
	now := s.now()
	userID, deviceID, passwordLoginAt, ok, reused, err := s.repo.rotateSession(ctx, platformauth.HashRefresh(refreshToken), now, RefreshReuseGrace)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if reused {
		if err := s.repo.revokeDeviceSessions(ctx, userID, deviceID, now); err != nil {
			return api.LoginResponse{}, err
		}
		s.logger.WarnContext(ctx, "dùng lại refresh token đã bị thay, thu hồi mọi phiên của máy", "user_id", userID)
	}
	if !ok {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	u, err := s.repo.userByID(ctx, userID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if u == nil || !u.Active {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	return s.issueTokens(ctx, u, deviceID, passwordLoginAt, now)
}

func (s *service) Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error {
	if refreshToken == "" {
		return validation(api.FieldError{Path: "refreshToken", Message: "Thiếu refresh token"})
	}
	return s.repo.revokeOwnSession(ctx, userID, platformauth.HashRefresh(refreshToken), s.now())
}

// Memberships trả HTX của người dùng với quyền thực tế: bỏ module HTX tắt, Quản lý HTX có Nhập mọi module đã bật.
func (s *service) Memberships(ctx context.Context, userID uuid.UUID) ([]api.Membership, error) {
	rows, err := s.repo.memberships(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]api.Membership, 0, len(rows))
	for _, m := range rows {
		role := shared.Role(m.Role)
		perms := map[string]api.PermissionLevel{}
		for _, a := range moduleAccess(m) {
			if a.Level != api.PermissionLevel(shared.LevelNone) {
				perms[string(a.Module)] = a.Level
			}
		}
		out = append(out, api.Membership{
			HtxId: m.HtxID, HtxName: m.HtxName, Role: api.Role(role), Position: (*api.Position)(m.Position), Permissions: perms,
			HouseholdCount: m.HouseholdCount, LastSelectedAt: m.LastSelectedAt,
		})
	}
	return out, nil
}

// moduleAccess trả đủ 10 module theo thứ tự ModuleKey: HTX đã bật chưa, quyền thực tế (FN-28 BR-01).
func moduleAccess(m membershipRecord) []api.ModuleAccess {
	enabled := make(map[string]bool, len(m.EnabledModules))
	for _, mod := range m.EnabledModules {
		enabled[mod] = true
	}
	granted := make(map[string]shared.PermissionLevel, len(m.PermModules))
	for i, mod := range m.PermModules {
		granted[mod] = shared.PermissionLevel(m.PermLevels[i])
	}
	out := make([]api.ModuleAccess, 0, len(shared.Modules()))
	for _, mod := range shared.Modules() {
		on := enabled[string(mod)]
		out = append(out, api.ModuleAccess{
			Module:  api.ModuleKey(mod),
			Enabled: on,
			Level:   api.PermissionLevel(access.EffectiveLevel(shared.Role(m.Role), on, granted[string(mod)])),
		})
	}
	return out
}

func (s *service) member(ctx context.Context, userID, htxID uuid.UUID) (membershipRecord, error) {
	rows, err := s.repo.memberships(ctx, userID)
	if err != nil {
		return membershipRecord{}, err
	}
	for _, m := range rows {
		if m.HtxID == htxID {
			return m, nil
		}
	}
	return membershipRecord{}, apperr.New(shared.CodeForbidden)
}

func (s *service) MemberAccess(ctx context.Context, userID, htxID uuid.UUID) (MemberAccess, error) {
	m, err := s.member(ctx, userID, htxID)
	if err != nil {
		return MemberAccess{}, err
	}
	return MemberAccess{
		FullName: m.FullName, HtxName: m.HtxName, Role: api.Role(m.Role), Position: (*api.Position)(m.Position),
		Modules: moduleAccess(m),
	}, nil
}

func (s *service) SetLastRole(ctx context.Context, userID, htxID uuid.UUID) (api.Membership, error) {
	ok, err := s.repo.setLastSelected(ctx, userID, htxID, s.now())
	if err != nil {
		return api.Membership{}, err
	}
	if !ok {
		return api.Membership{}, apperr.New(shared.CodeForbidden)
	}
	ms, err := s.Memberships(ctx, userID)
	if err != nil {
		return api.Membership{}, err
	}
	for _, m := range ms {
		if m.HtxId == htxID {
			return m, nil
		}
	}
	return api.Membership{}, apperr.New(shared.CodeForbidden)
}

// ChangePassword đặt mật khẩu mới khi đã đăng nhập (gồm lần đầu dùng mật khẩu tạm); máy khác phải đăng nhập lại.
func (s *service) ChangePassword(ctx context.Context, caller platformauth.Principal, req api.ChangePasswordRequest) (api.LoginResponse, error) {
	current := ""
	if req.CurrentPassword != nil {
		current = *req.CurrentPassword
	}
	now := s.now()
	u, err := s.repo.userByID(ctx, caller.UserID)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if u == nil || !u.Active {
		return api.LoginResponse{}, apperr.New(shared.CodeUnauthenticated)
	}
	temp := false
	if current == "" {
		if temp, err = s.tempSession(ctx, u, caller, now); err != nil {
			return api.LoginResponse{}, err
		}
	}

	var bad []api.FieldError
	if current == "" && !temp {
		bad = append(bad, missingCurrent())
	}
	bad = append(bad, checkNewPassword("newPassword", req.NewPassword)...)
	if current != "" && req.NewPassword == current {
		bad = append(bad, sameAsCurrent())
	}
	bad = append(bad, checkDeviceID(req.DeviceId)...)
	if len(bad) > 0 {
		return api.LoginResponse{}, validation(bad...)
	}

	if temp {
		same, err := s.verifyPassword(ctx, u.PasswordHash, req.NewPassword)
		if err != nil {
			return api.LoginResponse{}, fmt.Errorf("auth: so mật khẩu của người dùng %s: %w", u.ID, err)
		}
		if same {
			return api.LoginResponse{}, validation(sameAsCurrent())
		}
	} else if _, err := s.checkPassword(ctx, u.ID, current); err != nil {
		return api.LoginResponse{}, err
	}
	hash, err := s.hashPassword(ctx, req.NewPassword)
	if err != nil {
		return api.LoginResponse{}, err
	}
	if temp {
		// Kiểm lại trong transaction: Admin có thể vừa đặt lại mật khẩu trong lúc băm.
		changed, err := s.repo.changeTempPassword(ctx, u.ID, caller.SessionID, hash, now)
		if err != nil {
			return api.LoginResponse{}, err
		}
		if !changed {
			return api.LoginResponse{}, validation(missingCurrent())
		}
	} else if err := s.repo.changePassword(ctx, u.ID, hash, now); err != nil {
		return api.LoginResponse{}, err
	}
	u.MustChangePassword = false
	return s.issueTokens(ctx, u, deviceOrDefault(req.DeviceId), nil, now)
}

// tempSession: người gọi vừa đăng nhập bằng mật khẩu tạm đang có hiệu lực nên không phải nhập lại. Token phải do phiên
// đăng nhập bằng mật khẩu trong TempPasswordWindow cấp (kể cả qua các lần làm mới), phiên đó chưa bị thu hồi: token cấp
// trước khi Admin đặt lại mật khẩu không đủ, và phiên cũ làm mới token sau khi Admin bắt đổi mật khẩu cũng không đủ dù
// tài khoản vừa có lần đăng nhập khác.
func (s *service) tempSession(ctx context.Context, u *userRecord, caller platformauth.Principal, now time.Time) (bool, error) {
	if !u.MustChangePassword || !caller.MustChangePassword {
		return false, nil
	}
	return tempSessionLive(ctx, s.repo.pool, u.ID, caller.SessionID, now)
}

func missingCurrent() api.FieldError {
	return api.FieldError{Path: "currentPassword", Message: "Chưa nhập mật khẩu hiện tại"}
}

func sameAsCurrent() api.FieldError {
	return api.FieldError{Path: "newPassword", Message: "Mật khẩu mới phải khác mật khẩu hiện tại"}
}

func (s *service) findByLogin(ctx context.Context, id loginID) (*userRecord, error) {
	if id.email != "" {
		return s.repo.userByEmail(ctx, id.email)
	}
	return s.repo.userByPhone(ctx, id.phone)
}

// ForgotPassword gửi OTP qua email (FN-10). Không cho biết tài khoản có tồn tại hay có email hay không.
func (s *service) ForgotPassword(ctx context.Context, login string) error {
	id, ok := parseLogin(login)
	if !ok {
		return validation(api.FieldError{Path: "login", Message: "Nhập số điện thoại 10 số hoặc email"})
	}
	// FN-08 BR-05: công tắc OTP Tắt thì không gửi OTP, người dùng liên hệ Admin.
	otpEnabled, err := s.repo.otpEnabled(ctx)
	if err != nil {
		return err
	}
	if !otpEnabled {
		return apperr.New(shared.CodeOtpDisabled)
	}
	if !s.mailer.Enabled() {
		return apperr.New(shared.CodeEmailUnavailable)
	}
	u, err := s.findByLogin(ctx, id)
	if err != nil {
		return err
	}
	if u == nil || !u.Active || u.Email == nil {
		return nil
	}

	now := s.now()
	otp, err := newOTP()
	if err != nil {
		return err
	}
	rid, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("auth: sinh id OTP: %w", err)
	}
	created, err := s.repo.createPasswordReset(ctx, passwordReset{
		ID: rid, UserID: u.ID, OTPHash: s.otpHash(rid, otp), OTPExpiresAt: now.Add(OTPTTL),
	}, OTPResendAfter, OTPMaxPerHour, now)
	if err != nil || !created {
		return err
	}

	// Gửi sau khi transaction đã commit, ngoài request: thời gian trả lời không lộ tài khoản có tồn tại hay không.
	// TODO(ADR 0007 bước 4): chuyển sang job outbox khi có worker.
	msg := otpEmail(*u.Email, u.FullName, otp)
	userID := u.ID
	bg := context.WithoutCancel(ctx)
	s.dispatch(func() {
		ctx, cancel := context.WithTimeout(bg, sendMailTimeout)
		defer cancel()
		if err := s.mailer.Send(ctx, msg); err != nil {
			s.logger.ErrorContext(ctx, "gửi email OTP thất bại", "user_id", userID, "err", err)
		}
	})
	return nil
}

func (s *service) VerifyOTP(ctx context.Context, login, otp string) (api.VerifyOtpResponse, error) {
	id, ok := parseLogin(login)
	if !ok {
		return api.VerifyOtpResponse{}, validation(api.FieldError{Path: "login", Message: "Nhập số điện thoại 10 số hoặc email"})
	}
	if !otpRe.MatchString(otp) {
		return api.VerifyOtpResponse{}, validation(api.FieldError{Path: "otp", Message: "Mã xác nhận gồm 6 số"})
	}
	u, err := s.findByLogin(ctx, id)
	if err != nil {
		return api.VerifyOtpResponse{}, err
	}
	if u == nil || !u.Active {
		return api.VerifyOtpResponse{}, apperr.New(shared.CodeOtpInvalid)
	}
	now := s.now()
	reset, err := s.tokens.NewRefresh()
	if err != nil {
		return api.VerifyOtpResponse{}, err
	}
	ok, err = s.repo.verifyOTP(ctx, u.ID, func(rid uuid.UUID, hash string) bool {
		return hmac.Equal([]byte(s.otpHash(rid, otp)), []byte(hash))
	}, OTPMaxAttempts, reset.Hash, now.Add(ResetTokenTTL), now)
	if err != nil {
		return api.VerifyOtpResponse{}, err
	}
	if !ok {
		return api.VerifyOtpResponse{}, apperr.New(shared.CodeOtpInvalid)
	}
	return api.VerifyOtpResponse{ResetToken: reset.Token, ExpiresIn: int(ResetTokenTTL / time.Second)}, nil
}

func (s *service) ResetPassword(ctx context.Context, resetToken, newPassword string) error {
	bad := checkNewPassword("newPassword", newPassword)
	if resetToken == "" {
		bad = append(bad, api.FieldError{Path: "resetToken", Message: "Thiếu mã đặt lại mật khẩu"})
	}
	if len(bad) > 0 {
		return validation(bad...)
	}
	hash, err := s.hashPassword(ctx, newPassword)
	if err != nil {
		return err
	}
	ok, err := s.repo.resetPassword(ctx, platformauth.HashRefresh(resetToken), hash, s.now())
	if err != nil {
		return err
	}
	if !ok {
		return apperr.New(shared.CodeOtpInvalid)
	}
	return nil
}

func (s *service) Settings(ctx context.Context) (api.AuthSettings, error) {
	on, err := s.repo.otpEnabled(ctx)
	return api.AuthSettings{OtpEnabled: on}, err
}

// SetOtpEnabled đổi công tắc OTP; chỉ Admin đang hoạt động (đọc từ DB, không tin token), ghi audit_log kèm lý do.
func (s *service) SetOtpEnabled(ctx context.Context, adminID uuid.UUID, req api.SetOtpEnabledRequest) (api.AuthSettings, error) {
	reason := strings.TrimSpace(req.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 500 {
		return api.AuthSettings{}, validation(api.FieldError{Path: "reason", Message: "Nhập lý do (tối đa 500 ký tự)"})
	}
	requireChange := req.RequirePasswordChange != nil && *req.RequirePasswordChange
	ok, err := s.repo.setOtpEnabled(ctx, adminID, req.Enabled, requireChange, reason, s.now())
	if err != nil {
		return api.AuthSettings{}, err
	}
	if !ok {
		return api.AuthSettings{}, apperr.New(shared.CodeForbidden)
	}
	return api.AuthSettings{OtpEnabled: req.Enabled}, nil
}

// otpHash = HMAC-SHA256(khóa, id lần gửi | OTP): mỗi lần gửi một hash khác nhau.
func (s *service) otpHash(resetID uuid.UUID, otp string) string {
	m := hmac.New(sha256.New, s.otpKey)
	m.Write(resetID[:])
	m.Write([]byte(otp))
	return hex.EncodeToString(m.Sum(nil))
}

// newOTP sinh 6 số ngẫu nhiên đều (crypto/rand).
func newOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", fmt.Errorf("auth: sinh OTP: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func otpEmail(to, fullName, otp string) mail.Message {
	return mail.Message{
		To:      to,
		Subject: "Mã xác nhận đặt lại mật khẩu App HTX",
		Body: "Chào " + fullName + ",\n\n" +
			"Mã xác nhận đặt lại mật khẩu App HTX của bạn là: " + otp + "\n" +
			"Mã có hiệu lực 5 phút và chỉ dùng một lần.\n\n" +
			"Nếu bạn không yêu cầu đặt lại mật khẩu, hãy bỏ qua email này; mật khẩu của bạn không thay đổi.\n",
	}
}
