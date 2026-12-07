package authn

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Tham số Argon2id theo khuyến nghị OWASP (19 MiB, 2 vòng, 1 luồng): đủ chậm để chống dò, không làm máy demo
// dùng chung hết RAM khi nhiều người đăng nhập cùng lúc. Hash cũ với tham số khác vẫn kiểm được vì tham số nằm
// trong chuỗi PHC.
const (
	argonMemoryKiB uint32 = 19 * 1024
	argonTime      uint32 = 2
	argonThreads   uint8  = 1
	argonSaltLen          = 16
	argonKeyLen    uint32 = 32
	// Giới hạn tham số đọc từ chuỗi PHC, để hash hỏng hay bị sửa trong DB không làm API hết RAM, CPU.
	maxMemoryKiB uint32 = 256 * 1024
	maxTime      uint32 = 10
)

// ErrBadHash là chuỗi hash không đúng dạng PHC Argon2id.
var ErrBadHash = errors.New("authn: hash mật khẩu không đúng dạng $argon2id$")

// HashPassword băm mật khẩu bằng Argon2id, trả chuỗi PHC $argon2id$v=19$m=…,t=…,p=…$salt$hash.
func HashPassword(password string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("authn: sinh salt: %w", err)
	}
	key := argon2.IDKey([]byte(password), salt, argonTime, argonMemoryKiB, argonThreads, argonKeyLen)
	b64 := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemoryKiB, argonTime, argonThreads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// VerifyPassword so mật khẩu với chuỗi PHC; so sánh thời gian hằng. Hash sai dạng trả ErrBadHash.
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
	var memory, iterations uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil ||
		memory == 0 || memory > maxMemoryKiB || iterations == 0 || iterations > maxTime || threads == 0 {
		return false, ErrBadHash
	}
	b64 := base64.RawStdEncoding
	salt, err := b64.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, ErrBadHash
	}
	want, err := b64.DecodeString(parts[5])
	// Mọi hash do hệ thống tạo (Go và bản NestJS cũ) đều dài 32 byte.
	if err != nil || len(want) != int(argonKeyLen) {
		return false, ErrBadHash
	}
	got := argon2.IDKey([]byte(password), salt, iterations, memory, threads, argonKeyLen)
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
