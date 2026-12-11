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
	"log/slog"
	"regexp"
	"time"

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

// StaleAfter là tuổi giữ chỗ mà sau đó coi như request giữ chỗ đã chết (máy chủ dừng giữa chừng): request sau cùng mã
// lấy lại chỗ và chạy handler. Lớn hơn nhiều thời gian xử lý request ghi bình thường.
const StaleAfter = 5 * time.Minute

// Retention là thời gian giữ bản ghi; bằng hạn refresh token (30 ngày): sau đó máy offline phải đăng nhập lại, không
// còn gửi lại mục cũ được nữa.
const Retention = 30 * 24 * time.Hour

// finishTimeout giới hạn thời gian lưu kết quả hoặc bỏ giữ chỗ sau khi handler xong (không phụ thuộc request đã hủy).
const finishTimeout = 5 * time.Second

// finishDelays là thời gian chờ trước mỗi lần thử lại lưu kết quả hoặc bỏ giữ chỗ khi DB lỗi tạm thời (mất kết nối,
// failover): handler đã ghi xong mà không lưu được response thì chỗ giữ còn treo, quá StaleAfter request gửi lại sẽ
// chạy handler lần nữa (ghi trùng).
var finishDelays = []time.Duration{50 * time.Millisecond, 200 * time.Millisecond, 500 * time.Millisecond}

// maxReserveTries là số lần thử giữ chỗ khi bản ghi vừa bị xóa giữa lúc giữ chỗ và lúc đọc (request trước lỗi).
const maxReserveTries = 3

type record struct {
	userID       uuid.UUID
	method, path string
	// hash là SHA-256 của body request (hex); bản ghi cũ trước khi có cột thì rỗng.
	hash string
	// status nil: đang giữ chỗ (request cùng mã đang chạy handler).
	status *int
	body   []byte
}

// reservation là chỗ đã giữ; at (created_at) phân biệt với lần giữ chỗ khác của cùng mã sau khi lấy lại chỗ quá hạn.
type reservation struct {
	key string
	at  time.Time
}

// Require là middleware gắn sau auth.RequireUser và guard phân quyền. Thiếu hoặc sai mã thì
// IDEMPOTENCY_KEY_REQUIRED. Trước khi chạy handler giữ chỗ mã (INSERT ... ON CONFLICT DO NOTHING) để chỉ một request
// chạy handler: request cùng mã đến khi chỗ còn giữ nhận REQUEST_IN_PROGRESS. Mã đã dùng cho đúng người, đúng method
// và đường dẫn thì trả lại response cũ; dùng cho request khác (người, method, đường dẫn hoặc nội dung khác) thì
// CONFLICT. Chỉ lưu response thành công (2xx); lỗi hoặc panic thì bỏ giữ chỗ để máy gửi lại được.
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
		hash, err := bodyHash(c)
		if err != nil {
			_ = c.Error(apperr.New(shared.CodeValidationFailed).Wrap(err))
			c.Abort()
			return
		}
		want := record{userID: user.UserID, method: c.Request.Method, path: c.Request.URL.Path, hash: hash}
		res, prev, err := s.reserve(c.Request.Context(), key, want)
		if err != nil {
			_ = c.Error(err)
			c.Abort()
			return
		}
		if res == nil {
			replay(c, want, prev)
			return
		}
		s.run(c, *res)
	}
}

// replay trả lời request mà mã đã có bản ghi của request khác hoặc cùng request.
func replay(c *gin.Context, want record, prev *record) {
	switch {
	case prev.userID != want.userID || prev.method != want.method || prev.path != want.path || (prev.hash != "" && prev.hash != want.hash):
		_ = c.Error(apperr.New(shared.CodeConflict))
	case prev.status == nil:
		_ = c.Error(apperr.New(shared.CodeRequestInProgress))
	default:
		c.Data(*prev.status, "application/json; charset=utf-8", prev.body)
	}
	c.Abort()
}

// run chạy handler với chỗ đã giữ: 2xx có ghi thì lưu response, còn lại (lỗi, panic) bỏ giữ chỗ.
func (s *Store) run(c *gin.Context, res reservation) {
	w := &recorder{ResponseWriter: c.Writer}
	c.Writer = w
	saved := false
	defer func() {
		if saved {
			return
		}
		// Lỗi hoặc panic (defer vẫn chạy khi panic, recovery ở ngoài trả INTERNAL_ERROR): bỏ giữ chỗ.
		if err := s.release(c.Request.Context(), res); err != nil {
			_ = c.Error(err)
		}
	}()
	c.Next()
	status := w.Status()
	if len(c.Errors) > 0 || !w.Written() || status < 200 || status > 299 {
		return
	}
	saved = true
	if err := s.save(c.Request.Context(), res, status, w.buf.Bytes()); err != nil {
		// Response đã gửi; không lưu được thì chỗ vẫn giữ (không chạy lại handler) tới khi quá StaleAfter.
		_ = c.Error(err)
	}
}

// reserve giữ chỗ mã cho request want. Giữ được thì trả reservation; mã đã có bản ghi (đang giữ hoặc đã lưu) thì trả
// bản ghi đó. Giữ chỗ quá StaleAfter được lấy lại.
func (s *Store) reserve(ctx context.Context, key string, want record) (*reservation, *record, error) {
	for range maxReserveTries {
		var at time.Time
		err := s.pool.QueryRow(ctx, `
INSERT INTO idempotency_record (key, user_id, method, path, request_hash, created_at)
VALUES ($1, $2, $3, $4, $5, now())
ON CONFLICT (key) DO UPDATE SET user_id = EXCLUDED.user_id, method = EXCLUDED.method, path = EXCLUDED.path,
    request_hash = EXCLUDED.request_hash, created_at = EXCLUDED.created_at
    WHERE idempotency_record.status_code IS NULL AND idempotency_record.created_at < now() - $6::interval
RETURNING created_at`, key, want.userID, want.method, want.path, want.hash, StaleAfter).Scan(&at)
		if err == nil {
			return &reservation{key: key, at: at}, nil, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, fmt.Errorf("idempotency: giữ chỗ mã: %w", err)
		}
		prev, err := s.find(ctx, key)
		if err != nil {
			return nil, nil, err
		}
		if prev != nil {
			return nil, prev, nil
		}
		// Bản ghi vừa bị xóa (request trước bỏ giữ chỗ): thử giữ chỗ lại.
	}
	return nil, nil, fmt.Errorf("idempotency: giữ chỗ mã: quá %d lần thử", maxReserveTries)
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

// save lưu response vào chỗ đã giữ, thử lại khi DB lỗi tạm thời. Chỗ đã bị request khác lấy lại (quá StaleAfter) thì
// không ghi đè.
func (s *Store) save(ctx context.Context, res reservation, status int, body []byte) error {
	if len(bytes.TrimSpace(body)) == 0 {
		body = []byte("null")
	}
	return finish(ctx, func(ctx context.Context) error {
		if _, err := s.pool.Exec(ctx, `
UPDATE idempotency_record SET status_code = $3, response_body = $4
WHERE key = $1 AND created_at = $2 AND status_code IS NULL`, res.key, res.at, status, body); err != nil {
			return fmt.Errorf("idempotency: lưu mã: %w", err)
		}
		return nil
	})
}

// release bỏ chỗ đã giữ (handler lỗi hoặc panic) để máy gửi lại được cùng mã; thử lại khi DB lỗi tạm thời.
func (s *Store) release(ctx context.Context, res reservation) error {
	return finish(ctx, func(ctx context.Context) error {
		if _, err := s.pool.Exec(ctx, `
DELETE FROM idempotency_record WHERE key = $1 AND created_at = $2 AND status_code IS NULL`, res.key, res.at); err != nil {
			return fmt.Errorf("idempotency: bỏ giữ chỗ mã: %w", err)
		}
		return nil
	})
}

// finish chạy fn (lưu kết quả hoặc bỏ giữ chỗ) không phụ thuộc request đã hủy, mỗi lần tối đa finishTimeout; lỗi thì
// thử lại sau finishDelays.
func finish(ctx context.Context, fn func(ctx context.Context) error) error {
	ctx = context.WithoutCancel(ctx)
	var err error
	for attempt := 0; ; attempt++ {
		actx, cancel := context.WithTimeout(ctx, finishTimeout)
		err = fn(actx)
		cancel()
		if err == nil || attempt == len(finishDelays) {
			return err
		}
		time.Sleep(finishDelays[attempt])
	}
}

// Purge xóa bản ghi tạo trước now - olderThan (cả giữ chỗ bỏ dở), trả số bản ghi đã xóa.
func (s *Store) Purge(ctx context.Context, olderThan time.Duration) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM idempotency_record WHERE created_at < now() - $1::interval`, olderThan)
	if err != nil {
		return 0, fmt.Errorf("idempotency: dọn bản ghi cũ: %w", err)
	}
	return tag.RowsAffected(), nil
}

// RunPurge dọn bản ghi cũ hơn retention ngay khi bật rồi mỗi chu kỳ every, tới khi ctx bị hủy (tắt api).
func (s *Store) RunPurge(ctx context.Context, every, retention time.Duration, logger *slog.Logger) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	for {
		n, err := s.Purge(ctx, retention)
		switch {
		case err != nil && ctx.Err() == nil:
			logger.Error("dọn idempotency_record thất bại", "err", err)
		case err == nil:
			logger.Info("đã dọn idempotency_record", "deleted", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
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
