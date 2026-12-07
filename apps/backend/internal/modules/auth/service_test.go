package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
)

// fakeStore giữ một người dùng trong bộ nhớ.
type fakeStore struct {
	user      *userRecord
	sessions  map[string]*sessionRecord
	resetCall int
}

func (f *fakeStore) findUserByPhone(_ context.Context, phone string) (*userRecord, error) {
	if f.user != nil && f.user.Phone == phone {
		u := *f.user
		return &u, nil
	}
	return nil, nil
}

func (f *fakeStore) findUserByID(_ context.Context, id uuid.UUID) (*userRecord, error) {
	if f.user != nil && f.user.ID == id {
		u := *f.user
		return &u, nil
	}
	return nil, nil
}

func (f *fakeStore) recordFailedLogin(_ context.Context, _ uuid.UUID, lockUntil time.Time) (bool, error) {
	f.user.FailedLoginCount++
	if f.user.FailedLoginCount >= maxFailedLogins {
		f.user.FailedLoginCount = 0
		f.user.LockedUntil = &lockUntil
		return true, nil
	}
	return false, nil
}

func (f *fakeStore) resetFailedLogins(context.Context, uuid.UUID) error {
	f.resetCall++
	f.user.FailedLoginCount = 0
	f.user.LockedUntil = nil
	return nil
}

func (f *fakeStore) listMemberships(context.Context, uuid.UUID) ([]membershipRecord, error) {
	return []membershipRecord{{
		HtxID:          uuid.Nil,
		HtxName:        "HTX mẫu",
		Role:           shared.RoleStaff,
		EnabledModules: map[shared.ModuleKey]bool{shared.ModulePlan: true, shared.ModuleDiary: true},
		Permissions:    map[shared.ModuleKey]shared.PermissionLevel{shared.ModulePlan: shared.LevelEdit, shared.ModuleTask: shared.LevelEdit, shared.ModuleDiary: shared.LevelNone},
	}}, nil
}

func (f *fakeStore) createSession(_ context.Context, s sessionRecord, hash string) error {
	f.sessions[hash] = &s
	return nil
}

func (f *fakeStore) findSessionByHash(_ context.Context, hash string) (*sessionRecord, error) {
	return f.sessions[hash], nil
}

func (f *fakeStore) revokeSession(_ context.Context, id uuid.UUID) (bool, error) {
	for _, s := range f.sessions {
		if s.ID == id && s.RevokedAt == nil {
			now := time.Now()
			s.RevokedAt = &now
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) revokeDeviceSessions(context.Context, uuid.UUID, string) error { return nil }

func newTestService(t *testing.T, now *time.Time) (*fakeStore, Service) {
	t.Helper()
	hash, err := authn.HashPassword("dung")
	if err != nil {
		t.Fatal(err)
	}
	st := &fakeStore{
		user:     &userRecord{ID: uuid.Must(uuid.NewV7()), FullName: "Người thử", Phone: "0900000009", PasswordHash: hash, Active: true},
		sessions: map[string]*sessionRecord{},
	}
	tokens, err := authn.NewTokens([]byte(strings.Repeat("k", 32)), 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return st, NewService(st, tokens, func() time.Time { return *now })
}

func code(err error) shared.ErrorCode {
	var e *apperr.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func TestLoginLocksAndUnlocks(t *testing.T) {
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	st, svc := newTestService(t, &now)
	ctx := context.Background()
	wrong := LoginInput{Phone: "0900000009", Password: "sai"}
	right := LoginInput{Phone: "0900000009", Password: "dung"}

	for i := 1; i < maxFailedLogins; i++ {
		if _, err := svc.Login(ctx, wrong); code(err) != shared.CodeInvalidCredentials {
			t.Fatalf("lần %d: %v", i, err)
		}
	}
	if _, err := svc.Login(ctx, wrong); code(err) != shared.CodeAccountLocked {
		t.Fatalf("lần %d phải khóa: %v", maxFailedLogins, err)
	}
	if _, err := svc.Login(ctx, right); code(err) != shared.CodeAccountLocked {
		t.Fatalf("đang khóa: %v", err)
	}
	now = now.Add(lockDuration + time.Second)
	res, err := svc.Login(ctx, right)
	if err != nil {
		t.Fatalf("hết khóa: %v", err)
	}
	if st.resetCall != 1 || st.user.LockedUntil != nil {
		t.Errorf("phải xóa khóa sau khi đăng nhập đúng: %+v", st.user)
	}
	if res.ExpiresIn != 900 || len(res.Memberships) != 1 {
		t.Errorf("res = %+v", res)
	}
	// Quyền thực tế: task chưa bật, diary none → chỉ còn plan.
	if p := res.Memberships[0].Permissions; len(p) != 1 || p["plan"] != "edit" {
		t.Errorf("permissions = %v", p)
	}
	if s := st.sessions[authn.HashRefresh(res.RefreshToken)]; s == nil || s.DeviceID != defaultDevice {
		t.Errorf("phiên = %+v", s)
	}
}

func TestLoginRejectsInactiveAndUnknownUsers(t *testing.T) {
	now := time.Now()
	st, svc := newTestService(t, &now)
	ctx := context.Background()
	if _, err := svc.Login(ctx, LoginInput{Phone: "0911111111", Password: "dung"}); code(err) != shared.CodeInvalidCredentials {
		t.Errorf("SĐT lạ: %v", err)
	}
	st.user.Active = false
	if _, err := svc.Login(ctx, LoginInput{Phone: "0900000009", Password: "dung"}); code(err) != shared.CodeInvalidCredentials {
		t.Errorf("tài khoản ngừng: %v", err)
	}
}

func TestRefreshRejectsExpired(t *testing.T) {
	now := time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
	_, svc := newTestService(t, &now)
	ctx := context.Background()
	res, err := svc.Login(ctx, LoginInput{Phone: "0900000009", Password: "dung", DeviceID: "web"})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := svc.Refresh(ctx, res.RefreshToken); code(err) != shared.CodeUnauthenticated {
		t.Errorf("token hết hạn: %v", err)
	}
}
