// Package idempotency chống gửi trùng cho endpoint nhận dữ liệu từ mobile (CLAUDE.md, docs/conventions.md): mỗi
// request ghi kèm header Idempotency-Key tạo trên máy; gửi lại cùng mã (mạng chập chờn, outbox chạy lại) thì nhận
// lại đúng response lần đầu, không ghi hai lần.
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
)

// Header là tên header mang mã chống gửi trùng.
const Header = "Idempotency-Key"

// keyRe khớp mô tả tham số IdempotencyKey trong api/openapi.yaml: 8–100 ký tự chữ, số, gạch ngang.
var keyRe = regexp.MustCompile(`^[A-Za-z0-9-]{8,100}$`)

// Store lưu response đã trả theo mã.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore tạo Store trên bảng idempotency_record.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// maxBody là cỡ body tối đa đọc để băm (request JSON từ mobile nhỏ hơn nhiều).
const maxBody = 1 << 20

type record struct {
	userID       uuid.UUID
	method, path string
	// hash là SHA-256 của body request (hex); bản ghi cũ trước khi có cột thì rỗng.
	hash   string
	status int
	body   []byte
}

// Require là middleware gắn sau auth.RequireUser và guard phân quyền. Thiếu hoặc sai mã thì
// IDEMPOTENCY_KEY_REQUIRED. Mã đã dùng cho đúng người, đúng method và đường dẫn thì trả lại response cũ; dùng cho
// request khác (người, method, đường dẫn hoặc nội dung khác) thì CONFLICT. Chỉ lưu response thành công (2xx): lỗi thì máy gửi lại được.
func (s *Store) Require() gin.HandlerFunc {
	return func(c *gin.Context) {
		user, ok := auth.CurrentUser(c)
		if !ok {
			_ = c.Error(apperr.New(shared.CodeUnauthenticated))
			c.Abort()
			return
		}
		key := c.GetHeader(Header)
		if !keyRe.MatchString(key) {
			_ = c.Error(apperr.New(shared.CodeIdempotencyKeyRequired))
			c.Abort()
			return
		}
		ctx := c.Request.Context()
		path := c.Request.URL.Path
		hash, err := bodyHash(c)
		if err != nil {
			_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
			c.Abort()
			return
		}
		prev, err := s.find(ctx, key)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if prev != nil {
			if prev.userID != user.UserID || prev.method != c.Request.Method || prev.path != path || (prev.hash != "" && prev.hash != hash) {
				_ = c.Error(apperr.New(shared.CodeConflict))
				c.Abort()
				return
			}
			c.Data(prev.status, "application/json; charset=utf-8", prev.body)
			c.Abort()
			return
		}

		w := &recorder{ResponseWriter: c.Writer}
		c.Writer = w
		c.Next()
		status := w.Status()
		if len(c.Errors) > 0 || !w.Written() || status < 200 || status > 299 {
			return
		}
		if err := s.save(ctx, key, record{userID: user.UserID, method: c.Request.Method, path: path, hash: hash, status: status, body: w.buf.Bytes()}); err != nil {
			// Response đã gửi; không lưu được chỉ làm mất khả năng trả lại, ghi lỗi để log.
			_ = c.Error(err)
		}
	}
}

func (s *Store) find(ctx context.Context, key string) (*record, error) {
	var r record
	err := s.pool.QueryRow(ctx, `
SELECT user_id, method, path, COALESCE(request_hash, ''), status_code, response_body FROM idempotency_record WHERE key = $1`, key).
		Scan(&r.userID, &r.method, &r.path, &r.hash, &r.status, &r.body)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("idempotency: đọc mã: %w", err)
	}
	return &r, nil
}

func (s *Store) save(ctx context.Context, key string, r record) error {
	body := r.body
	if len(bytes.TrimSpace(body)) == 0 {
		body = []byte("null")
	}
	if _, err := s.pool.Exec(ctx, `
INSERT INTO idempotency_record (key, user_id, method, path, request_hash, status_code, response_body)
VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT (key) DO NOTHING`, key, r.userID, r.method, r.path, r.hash, r.status, body); err != nil {
		return fmt.Errorf("idempotency: lưu mã: %w", err)
	}
	return nil
}

// bodyHash đọc body request, băm SHA-256 rồi trả body lại cho handler.
func bodyHash(c *gin.Context) (string, error) {
	if c.Request.Body == nil {
		return hex.EncodeToString(sha256.New().Sum(nil)), nil
	}
	b, err := io.ReadAll(io.LimitReader(c.Request.Body, maxBody+1))
	if err != nil {
		return "", fmt.Errorf("idempotency: đọc body: %w", err)
	}
	if len(b) > maxBody {
		return "", errors.New("idempotency: body quá lớn")
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(b))
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

// recorder chép body response để lưu.
type recorder struct {
	gin.ResponseWriter
	buf bytes.Buffer
}

func (w *recorder) Write(b []byte) (int, error) {
	w.buf.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w *recorder) WriteString(s string) (int, error) {
	w.buf.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}
