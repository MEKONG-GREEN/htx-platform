package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Tham số Argon2id theo khuyến nghị OWASP (19 MiB, 2 vòng, 1 luồng); lưu trong chuỗi PHC nên đổi sau vẫn
// kiểm được hash cũ.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32
	// Giới hạn tham số đọc từ hash, để một hash lỗi không làm API tốn hàng GB RAM.
	maxArgonMemoryKiB = 256 * 1024
	maxArgonTime      = 10
)

var b64 = base64.RawStdEncoding

// HashPassword băm mật khẩu bằng Argon2id, trả chuỗi PHC `$argon2id$v=19$m=…,t=…,p=…$salt$hash` (ADR 0007).
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: sinh salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// ErrBadHash là chuỗi hash không đúng dạng PHC Argon2id.
var ErrBadHash = errors.New("auth: hash mật khẩu không đúng dạng argon2id PHC")

// VerifyPassword so mật khẩu với chuỗi PHC trong thời gian hằng. Hash sai dạng trả ErrBadHash.
func VerifyPassword(phc, password string) (bool, error) {
	parts := strings.Split(phc, "$")
	// "", "argon2id", "v=19", "m=…,t=…,p=…", salt, hash
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, ErrBadHash
	}
	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, ErrBadHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil ||
		memory == 0 || memory > maxArgonMemoryKiB || time == 0 || time > maxArgonTime || threads == 0 {
		return false, ErrBadHash
	}
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, ErrBadHash
	}
	want, err := b64.DecodeString(parts[5])
	if err != nil {
		return false, ErrBadHash
	}
	n := len(want)
	if n < 16 || n > 64 {
		return false, ErrBadHash
	}
	got := argon2.IDKey([]byte(password), salt, time, memory, threads, uint32(n))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
