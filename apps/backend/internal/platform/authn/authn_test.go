package authn_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/authn"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := authn.HashPassword("Htx@2026")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("không phải chuỗi PHC argon2id: %s", h)
	}
	if ok, err := authn.VerifyPassword(h, "Htx@2026"); err != nil || !ok {
		t.Errorf("đúng mật khẩu: %v %v", ok, err)
	}
	if ok, err := authn.VerifyPassword(h, "htx@2026"); err != nil || ok {
		t.Errorf("sai mật khẩu: %v %v", ok, err)
	}
	h2, _ := authn.HashPassword("Htx@2026")
	if h2 == h {
		t.Error("hai lần băm phải khác salt")
	}
}

func TestVerifyPasswordRejectsBadHash(t *testing.T) {
	for _, h := range []string{
		"",
		"plain",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=16$m=19456,t=2,p=1$c2FsdA$aGFzaA",
		"$argon2id$v=19$m=999999999,t=2,p=1$c29tZXNhbHRzb21lc2FsdA$Xp4zfQTFnq8mBVxThXjFS+Fsp6p6PMudSHdkPYUM2JE",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdA$aGFzaA",
	} {
		if ok, err := authn.VerifyPassword(h, "x"); ok || err == nil {
			t.Errorf("%q: phải báo ErrBadHash, được %v %v", h, ok, err)
		}
	}
}

func TestNormalizePhone(t *testing.T) {
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"0939117871", "0939117871", true},
		{"0939 117 871", "0939117871", true},
		{"+84 939.117-871", "0939117871", true},
		{"123", "123", false},
		{"09391178711", "09391178711", false},
		{"093911787a", "093911787a", false},
	}
	for _, tt := range tests {
		got, ok := authn.NormalizePhone(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("NormalizePhone(%q) = %q, %v; muốn %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func newTokens(t *testing.T, secret string) *authn.Tokens {
	t.Helper()
	tk, err := authn.NewTokens([]byte(secret), 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

var (
	secretA = strings.Repeat("a", 32)
	secretB = strings.Repeat("b", 32)
	now     = time.Date(2026, 12, 7, 1, 0, 0, 0, time.UTC)
)

func TestAccessToken(t *testing.T) {
	tk := newTokens(t, secretA)
	p := authn.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	s, err := tk.SignAccess(p, now)
	if err != nil {
		t.Fatal(err)
	}
	got, err := tk.VerifyAccess(s, now.Add(14*time.Minute))
	if err != nil || got != p {
		t.Fatalf("VerifyAccess = %+v, %v", got, err)
	}
	if _, err := tk.VerifyAccess(s, now.Add(16*time.Minute)); err == nil {
		t.Error("token hết hạn vẫn nhận")
	}
	if _, err := newTokens(t, secretB).VerifyAccess(s, now); err == nil {
		t.Error("token ký bằng khóa khác vẫn nhận")
	}
	// Đổi thuật toán sang none.
	parts := strings.Split(s, ".")
	if _, err := tk.VerifyAccess("eyJhbGciOiJub25lIn0."+parts[1]+".", now); err == nil {
		t.Error("alg none vẫn nhận")
	}
	if _, err := authn.NewTokens([]byte("ngan"), time.Minute, time.Hour); err == nil {
		t.Error("khóa ngắn phải bị từ chối")
	}
}

func TestRefreshToken(t *testing.T) {
	tk := newTokens(t, secretA)
	r1, err := tk.NewRefresh(now)
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := tk.NewRefresh(now)
	if r1.Token == r2.Token || len(r1.Token) < 40 {
		t.Errorf("refresh token yếu hoặc trùng: %q %q", r1.Token, r2.Token)
	}
	if r1.Hash != authn.HashRefresh(r1.Token) || r1.Hash == r1.Token || len(r1.Hash) != 64 {
		t.Errorf("hash sai: %+v", r1)
	}
	if !r1.ExpiresAt.Equal(now.Add(30 * 24 * time.Hour)) {
		t.Errorf("ExpiresAt = %v", r1.ExpiresAt)
	}
}

func TestRequireUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tk := newTokens(t, secretA)
	p := authn.Principal{UserID: uuid.Must(uuid.NewV7())}
	token, _ := tk.SignAccess(p, now)

	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	r.GET("/me", authn.RequireUser(tk, func() time.Time { return now }), func(c *gin.Context) {
		got, ok := authn.CurrentUser(c)
		if !ok {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.String(http.StatusOK, got.UserID.String())
	})

	for name, tt := range map[string]struct {
		header string
		want   int
	}{
		"đúng":       {"Bearer " + token, http.StatusOK},
		"chữ thường": {"bearer " + token, http.StatusOK},
		"thiếu":      {"", http.StatusUnauthorized},
		"sai scheme": {"Basic " + token, http.StatusUnauthorized},
		"token rác":  {"Bearer abc", http.StatusUnauthorized},
		"chỉ Bearer": {"Bearer", http.StatusUnauthorized},
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			if tt.header != "" {
				req.Header.Set("Authorization", tt.header)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tt.want {
				t.Fatalf("status = %d, muốn %d", w.Code, tt.want)
			}
			if tt.want != http.StatusOK && !strings.Contains(w.Body.String(), `"code":"UNAUTHENTICATED"`) {
				t.Errorf("body = %s", w.Body.String())
			}
			if tt.want == http.StatusOK && w.Body.String() != p.UserID.String() {
				t.Errorf("body = %q", w.Body.String())
			}
		})
	}
}
