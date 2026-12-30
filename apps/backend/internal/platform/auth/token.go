// Package auth là phần đăng nhập dùng chung: băm mật khẩu, ký và kiểm access token, refresh token,
// middleware bắt buộc đăng nhập. Nghiệp vụ đăng nhập nằm ở module internal/modules/auth.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/google/uuid"
)

// Principal là người dùng đã đăng nhập, đọc từ access token.
type Principal struct {
	UserID          uuid.UUID
	IsPlatformAdmin bool
	// MustChangePassword: đang dùng mật khẩu tạm, chỉ được đổi mật khẩu hoặc đăng xuất.
	MustChangePassword bool
	// SessionID là phiên (refresh_session) đã cấp token; uuid.Nil với token cấp trước khi có claim sid.
	SessionID uuid.UUID
}

// ErrInvalidToken là access token sai chữ ký, hết hạn hoặc sai dạng.
var ErrInvalidToken = errors.New("auth: access token không hợp lệ")

// accessClaims: sub là id người dùng, adm là Admin nền tảng (giữ tên claim của bản NestJS), pwc là phải đổi mật khẩu,
// sid là phiên đã cấp token.
type accessClaims struct {
	jwt.Claims
	Admin          bool   `json:"adm"`
	PasswordChange bool   `json:"pwc,omitempty"`
	SessionID      string `json:"sid,omitempty"`
}

// Tokens ký, kiểm access token (JWT HS256) và sinh refresh token ngẫu nhiên.
type Tokens struct {
	key        []byte
	signer     jose.Signer
	accessTTL  time.Duration
	refreshTTL time.Duration
	now        func() time.Time
}

// NewTokens tạo bộ ký token. secret ít nhất 32 byte (config kiểm lúc khởi động).
func NewTokens(secret []byte, accessTTL, refreshTTL time.Duration) (*Tokens, error) {
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: secret}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return nil, fmt.Errorf("auth: tạo bộ ký: %w", err)
	}
	return &Tokens{key: secret, signer: signer, accessTTL: accessTTL, refreshTTL: refreshTTL, now: time.Now}, nil
}

// WithClock trả bản sao dùng đồng hồ khác (cho test).
func (t *Tokens) WithClock(now func() time.Time) *Tokens {
	c := *t
	c.now = now
	return &c
}

// AccessTTL là thời hạn access token.
func (t *Tokens) AccessTTL() time.Duration { return t.accessTTL }

// SignAccess ký access token cho người dùng.
func (t *Tokens) SignAccess(p Principal) (string, error) {
	now := t.now()
	claims := accessClaims{
		Claims: jwt.Claims{
			Subject:  p.UserID.String(),
			IssuedAt: jwt.NewNumericDate(now),
			Expiry:   jwt.NewNumericDate(now.Add(t.accessTTL)),
		},
		Admin:          p.IsPlatformAdmin,
		PasswordChange: p.MustChangePassword,
	}
	if p.SessionID != uuid.Nil {
		claims.SessionID = p.SessionID.String()
	}
	s, err := jwt.Signed(t.signer).Claims(claims).Serialize()
	if err != nil {
		return "", fmt.Errorf("auth: ký access token: %w", err)
	}
	return s, nil
}

// VerifyAccess kiểm chữ ký (chỉ nhận HS256) và hạn của access token.
func (t *Tokens) VerifyAccess(token string) (Principal, error) {
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.HS256})
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var claims accessClaims
	if err := parsed.Claims(t.key, &claims); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if err := claims.ValidateWithLeeway(jwt.Expected{Time: t.now()}, 0); err != nil || claims.Expiry == nil {
		return Principal{}, ErrInvalidToken
	}
	id, err := uuid.Parse(claims.Subject)
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	sid := uuid.Nil
	if claims.SessionID != "" {
		if sid, err = uuid.Parse(claims.SessionID); err != nil {
			return Principal{}, ErrInvalidToken
		}
	}
	return Principal{
		UserID: id, IsPlatformAdmin: claims.Admin, MustChangePassword: claims.PasswordChange, SessionID: sid,
	}, nil
}

// RefreshToken là refresh token mới: Token trả cho client, Hash lưu DB.
type RefreshToken struct {
	Token     string
	Hash      string
	ExpiresAt time.Time
}

// NewRefresh sinh refresh token ngẫu nhiên 256 bit.
func (t *Tokens) NewRefresh() (RefreshToken, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return RefreshToken{}, fmt.Errorf("auth: sinh refresh token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return RefreshToken{Token: token, Hash: HashRefresh(token), ExpiresAt: t.now().Add(t.refreshTTL)}, nil
}

// HashRefresh băm refresh token (SHA-256 hex) để tra trong DB; token đủ ngẫu nhiên nên không cần salt.
func HashRefresh(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
