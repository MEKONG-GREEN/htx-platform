package authn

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

// ErrInvalidToken là access token sai chữ ký, hết hạn hoặc sai dạng.
var ErrInvalidToken = errors.New("authn: access token không hợp lệ")

// Principal là người dùng đã xác thực, lấy từ access token.
type Principal struct {
	UserID          uuid.UUID
	IsPlatformAdmin bool
}

// RefreshToken là refresh token mới cấp: Token trả cho client, DB chỉ lưu Hash.
type RefreshToken struct {
	Token     string
	Hash      string
	ExpiresAt time.Time
}

// Tokens ký và kiểm access token (JWT HS256, claim sub và adm như bản NestJS) và sinh refresh token.
type Tokens struct {
	key        []byte
	signer     jose.Signer
	accessTTL  time.Duration
	refreshTTL time.Duration
}

type accessClaims struct {
	jwt.Claims
	Admin bool `json:"adm"`
}

// NewTokens tạo bộ ký token; secret cần ít nhất 32 byte (config đã kiểm).
func NewTokens(secret []byte, accessTTL, refreshTTL time.Duration) (*Tokens, error) {
	if len(secret) < 32 {
		return nil, errors.New("authn: khóa ký token cần ít nhất 32 byte")
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.HS256, Key: secret}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		return nil, fmt.Errorf("authn: tạo signer: %w", err)
	}
	return &Tokens{key: secret, signer: signer, accessTTL: accessTTL, refreshTTL: refreshTTL}, nil
}

// AccessTTL là thời hạn access token.
func (t *Tokens) AccessTTL() time.Duration { return t.accessTTL }

// SignAccess ký access token cho người dùng, hiệu lực từ now trong AccessTTL.
func (t *Tokens) SignAccess(p Principal, now time.Time) (string, error) {
	claims := accessClaims{
		Claims: jwt.Claims{
			Subject:  p.UserID.String(),
			IssuedAt: jwt.NewNumericDate(now),
			Expiry:   jwt.NewNumericDate(now.Add(t.accessTTL)),
		},
		Admin: p.IsPlatformAdmin,
	}
	s, err := jwt.Signed(t.signer).Claims(claims).Serialize()
	if err != nil {
		return "", fmt.Errorf("authn: ký access token: %w", err)
	}
	return s, nil
}

// VerifyAccess kiểm chữ ký (chỉ nhận HS256) và hạn của access token tại thời điểm now.
func (t *Tokens) VerifyAccess(token string, now time.Time) (Principal, error) {
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.HS256})
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	var c accessClaims
	if err := parsed.Claims(t.key, &c); err != nil {
		return Principal{}, ErrInvalidToken
	}
	if c.Expiry == nil {
		return Principal{}, ErrInvalidToken
	}
	if err := c.ValidateWithLeeway(jwt.Expected{Time: now}, 0); err != nil {
		return Principal{}, ErrInvalidToken
	}
	id, err := uuid.Parse(c.Subject)
	if err != nil {
		return Principal{}, ErrInvalidToken
	}
	return Principal{UserID: id, IsPlatformAdmin: c.Admin}, nil
}

// NewRefresh sinh refresh token ngẫu nhiên 32 byte, hết hạn sau RefreshTTL tính từ now.
func (t *Tokens) NewRefresh(now time.Time) (RefreshToken, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return RefreshToken{}, fmt.Errorf("authn: sinh refresh token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(buf)
	return RefreshToken{Token: token, Hash: HashRefresh(token), ExpiresAt: now.Add(t.refreshTTL)}, nil
}

// HashRefresh trả SHA-256 (hex) của refresh token, giá trị lưu trong refresh_session.token_hash.
func HashRefresh(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
