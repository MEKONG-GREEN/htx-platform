package auth_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
)

var secret = []byte("khoa-ky-token-cho-test-du-32-ky-tu!!")

func TestPasswordHashRoundTrip(t *testing.T) {
	h, err := auth.HashPassword("MatKhau123")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("hash không phải PHC argon2id: %s", h)
	}
	if ok, err := auth.VerifyPassword(h, "MatKhau123"); !ok || err != nil {
		t.Errorf("mật khẩu đúng: %v %v", ok, err)
	}
	if ok, err := auth.VerifyPassword(h, "MatKhau124"); ok || err != nil {
		t.Errorf("mật khẩu sai: %v %v", ok, err)
	}
	h2, _ := auth.HashPassword("MatKhau123")
	if h == h2 {
		t.Error("hai lần băm phải khác salt")
	}
}

func TestVerifyPasswordRejectsBadHashes(t *testing.T) {
	for _, h := range []string{
		"",
		"$2b$10$abcdefghijklmnopqrstuv",
		"$argon2id$v=19$m=999999999,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=18$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$***$aGFzaA",
	} {
		if _, err := auth.VerifyPassword(h, "x"); err == nil {
			t.Errorf("%q phải báo ErrBadHash", h)
		}
	}
}

func newTokens(t *testing.T, now time.Time) *auth.Tokens {
	t.Helper()
	tk, err := auth.NewTokens(secret, 15*time.Minute, 30*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return tk.WithClock(func() time.Time { return now })
}

func TestAccessTokenRoundTripAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 7, 8, 0, 0, 0, time.UTC)
	p := auth.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true, MustChangePassword: true, SessionID: uuid.Must(uuid.NewV7())}
	tok, err := newTokens(t, now).SignAccess(p)
	if err != nil {
		t.Fatal(err)
	}
	got, err := newTokens(t, now.Add(14*time.Minute)).VerifyAccess(tok)
	if err != nil || got != p {
		t.Fatalf("VerifyAccess = %+v, %v", got, err)
	}
	if _, err := newTokens(t, now.Add(16*time.Minute)).VerifyAccess(tok); err == nil {
		t.Error("token hết hạn vẫn được nhận")
	}
}

func TestAccessTokenRejectsForgedTokens(t *testing.T) {
	now := time.Now()
	tk := newTokens(t, now)
	claims := jwt.Claims{Subject: uuid.NewString(), Expiry: jwt.NewNumericDate(now.Add(time.Hour))}

	other, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: []byte("khoa-khac-khoa-khac-khoa-khac-32b!!")}, nil)
	wrongKey, _ := jwt.Signed(other).Claims(claims).Serialize()

	hs512, _ := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS512, Key: secret}, nil)
	wrongAlg, _ := jwt.Signed(hs512).Claims(claims).Serialize()

	noExp, _ := jwt.Signed(mustSigner(t)).Claims(jwt.Claims{Subject: uuid.NewString()}).Serialize()
	badSub, _ := jwt.Signed(mustSigner(t)).Claims(jwt.Claims{Subject: "admin", Expiry: claims.Expiry}).Serialize()

	for name, tok := range map[string]string{
		"khóa khác": wrongKey, "thuật toán khác": wrongAlg, "không có hạn": noExp, "sub không phải uuid": badSub, "rác": "abc.def.ghi",
	} {
		if _, err := tk.VerifyAccess(tok); err == nil {
			t.Errorf("%s: token giả được nhận", name)
		}
	}
}

func mustSigner(t *testing.T) jose.Signer {
	t.Helper()
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: secret}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRefreshTokenIsRandomAndHashed(t *testing.T) {
	tk := newTokens(t, time.Now())
	a, _ := tk.NewRefresh()
	b, _ := tk.NewRefresh()
	if a.Token == b.Token || a.Hash == a.Token || auth.HashRefresh(a.Token) != a.Hash || len(a.Token) < 43 {
		t.Errorf("refresh token sai: %+v %+v", a, b)
	}
}

func TestRequireUser(t *testing.T) {
	gin.SetMode(gin.TestMode)
	tk := newTokens(t, time.Now())
	normal, _ := tk.SignAccess(auth.Principal{UserID: uuid.Must(uuid.NewV7())})
	pending, _ := tk.SignAccess(auth.Principal{UserID: uuid.Must(uuid.NewV7()), MustChangePassword: true})

	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	ok := func(c *gin.Context) {
		if _, found := auth.CurrentUser(c); !found {
			c.Status(http.StatusInternalServerError)
			return
		}
		c.Status(http.StatusNoContent)
	}
	r.GET("/strict", auth.RequireUser(tk), ok)
	r.GET("/pending", auth.RequireUserAllowPasswordChange(tk), ok)

	tests := []struct {
		path, header string
		wantStatus   int
		wantCode     string
	}{
		{"/strict", "", http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"/strict", "Basic abc", http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"/strict", "Bearer rac", http.StatusUnauthorized, "UNAUTHENTICATED"},
		{"/strict", "Bearer " + normal, http.StatusNoContent, ""},
		{"/strict", "Bearer " + pending, http.StatusForbidden, "PASSWORD_CHANGE_REQUIRED"},
		{"/pending", "Bearer " + pending, http.StatusNoContent, ""},
	}
	for _, tt := range tests {
		req := httptest.NewRequest(http.MethodGet, tt.path, nil)
		if tt.header != "" {
			req.Header.Set("Authorization", tt.header)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != tt.wantStatus || !strings.Contains(w.Body.String(), tt.wantCode) {
			t.Errorf("%s %.20q: %d %s, muốn %d %s", tt.path, tt.header, w.Code, w.Body.String(), tt.wantStatus, tt.wantCode)
		}
	}
}
