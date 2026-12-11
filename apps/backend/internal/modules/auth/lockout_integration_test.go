//go:build integration

package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	platformauth "github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/mail"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
const (
	lockoutPhone    = "0900000999"
	lockoutPassword = "MatKhau123"
)

type noMail struct{}

func (noMail) Enabled() bool                            { return false }
func (noMail) Send(context.Context, mail.Message) error { return errors.New("không gửi") }

// H6: 20 lần đăng nhập sai song song vào một tài khoản chỉ được băm kiểm tối đa 5 lần; lần thứ 5 khóa, các lần
// sau trả ACCOUNT_LOCKED mà không băm. Trước khi sửa, mọi request đọc dòng user trước khi lần sai kịp ghi nên đều
// được băm kiểm (dò được 20 mật khẩu thay vì 5).
func TestConcurrentWrongPasswordsVerifiedAtMostMaxFailedLogins(t *testing.T) {
	url := pgtest.NewDatabase(t)
	if _, err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	hash, err := platformauth.HashPassword(lockoutPassword)
	if err != nil {
		t.Fatal(err)
	}
	userID := uuid.Must(uuid.NewV7())
	if _, err := pool.Exec(ctx, `INSERT INTO "user" (id, full_name, phone, password_hash, updated_at)
	    VALUES ($1, 'Người thử khóa', $2, $3, now())`, userID, lockoutPhone, hash); err != nil {
		t.Fatal(err)
	}
	tokens, err := platformauth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	svc, err := newService(&repository{pool: pool}, tokens, noMail{}, slog.New(slog.NewJSONHandler(io.Discard, nil)),
		[]byte("khoa-otp"))
	if err != nil {
		t.Fatal(err)
	}
	var verified atomic.Int32
	svc.verify = func(phc, pw string) (bool, error) {
		if phc == hash {
			verified.Add(1)
		}
		return platformauth.VerifyPassword(phc, pw)
	}

	const n = 20
	codes := make([]shared.ErrorCode, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			_, err := svc.Login(ctx, api.LoginRequest{Phone: lockoutPhone, Password: "sai-" + string(rune('a'+i))})
			var ae *apperr.Error
			if !errors.As(err, &ae) {
				t.Errorf("lần %d: lỗi lạ %v", i, err)
				return
			}
			codes[i] = ae.Code
		})
	}
	wg.Wait()

	if got := verified.Load(); got != MaxFailedLogins {
		t.Errorf("băm kiểm %d mật khẩu, muốn đúng %d (khóa phải chặn trước khi băm)", got, MaxFailedLogins)
	}
	invalid, locked := 0, 0
	for _, c := range codes {
		switch c {
		case shared.CodeInvalidCredentials:
			invalid++
		case shared.CodeAccountLocked:
			locked++
		}
	}
	if invalid != MaxFailedLogins-1 || locked != n-invalid {
		t.Errorf("INVALID_CREDENTIALS %d, ACCOUNT_LOCKED %d; muốn %d và %d", invalid, locked, MaxFailedLogins-1, n-MaxFailedLogins+1)
	}
	var count int
	var lockedUntil *time.Time
	if err := pool.QueryRow(ctx, `SELECT failed_login_count, locked_until FROM "user" WHERE id = $1`, userID).
		Scan(&count, &lockedUntil); err != nil {
		t.Fatal(err)
	}
	if lockedUntil == nil || !lockedUntil.After(time.Now()) || count != 0 {
		t.Errorf("sau khi khóa: locked_until %v, failed_login_count %d (lần thử khi đang khóa không được đếm)", lockedUntil, count)
	}
	// Đang khóa thì mật khẩu đúng cũng bị từ chối, không băm.
	before := verified.Load()
	_, err = svc.Login(ctx, api.LoginRequest{Phone: lockoutPhone, Password: lockoutPassword})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != shared.CodeAccountLocked || verified.Load() != before {
		t.Errorf("mật khẩu đúng khi đang khóa: %v (băm thêm %d)", err, verified.Load()-before)
	}
}
