//go:build integration

package idempotency_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Người dùng giả, không phải người thật (bảng idempotency_record không có khóa ngoại tới user).
var (
	userA = uuid.MustParse("0193c000-0000-7000-8000-000000000001")
	userB = uuid.MustParse("0193c000-0000-7000-8000-000000000002")
)

type env struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router http.Handler
	tokA   string
	tokB   string
	calls  atomic.Int64
	store  *idempotency.Store
	// hold: handler /hold báo đã vào qua entered rồi chờ release (kiểm request đồng thời một cách tất định).
	entered chan struct{}
	release chan struct{}
	panics  atomic.Bool
}

func setup(t *testing.T) *env {
	t.Helper()
	gin.SetMode(gin.TestMode)
	url := pgtest.NewDatabase(t)
	if _, err := db.Migrate(url); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tokens, err := auth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	sign := func(id uuid.UUID) string {
		s, err := tokens.SignAccess(auth.Principal{UserID: id})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	store := idempotency.NewStore(pool)
	e := &env{t: t, pool: pool, tokA: sign(userA), tokB: sign(userB), store: store,
		entered: make(chan struct{}, 1), release: make(chan struct{})}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	g := r.Group("/v1/test", auth.RequireUser(tokens), store.Require())
	// echo trả số lần gọi và body nhận được: kiểm handler chạy bao nhiêu lần và body còn đọc được sau khi băm.
	echo := func(c *gin.Context) {
		n := e.calls.Add(1)
		b, err := io.ReadAll(c.Request.Body)
		if err != nil {
			_ = c.Error(err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"call": n, "body": string(b)})
	}
	g.POST("/echo", echo)
	g.PUT("/echo", echo)
	g.POST("/other", echo)
	g.POST("/fail", func(c *gin.Context) {
		e.calls.Add(1)
		_ = c.Error(apperr.New(shared.CodeValidationFailed))
	})
	g.POST("/bad-request", func(c *gin.Context) {
		e.calls.Add(1)
		c.JSON(http.StatusBadRequest, gin.H{"x": 1})
	})
	g.POST("/empty", func(c *gin.Context) {
		e.calls.Add(1)
		c.Data(http.StatusAccepted, "application/json", nil)
	})
	g.POST("/silent", func(c *gin.Context) {
		e.calls.Add(1)
		c.Status(http.StatusNoContent)
	})
	g.POST("/hold", func(c *gin.Context) {
		n := e.calls.Add(1)
		e.entered <- struct{}{}
		<-e.release
		c.JSON(http.StatusCreated, gin.H{"call": n})
	})
	g.POST("/panic", func(c *gin.Context) {
		n := e.calls.Add(1)
		if e.panics.Load() {
			panic("lỗi giả")
		}
		c.JSON(http.StatusCreated, gin.H{"call": n})
	})
	// Không gắn RequireUser: middleware phải tự chặn.
	r.POST("/v1/test/no-auth", store.Require(), echo)
	e.router = r
	return e
}

type resp struct {
	code int
	body string
}

func (e *env) do(method, path, token, key, body string) resp {
	e.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set(idempotency.Header, key)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, req)
	return resp{code: w.Code, body: w.Body.String()}
}

func errCode(t *testing.T, r resp) shared.ErrorCode {
	t.Helper()
	var b struct {
		Code shared.ErrorCode `json:"code"`
	}
	if err := json.Unmarshal([]byte(r.body), &b); err != nil {
		t.Fatalf("body %q: %v", r.body, err)
	}
	return b.Code
}

func (e *env) records() int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM idempotency_record`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func TestKeyRequiredAndValidated(t *testing.T) {
	e := setup(t)
	for _, tc := range []struct {
		name, key string
	}{
		{"thiếu mã", ""},
		{"quá ngắn", "abc1234"},
		{"ký tự lạ", "abc_12345"},
		{"quá dài", strings.Repeat("a", 101)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, tc.key, `{"a":1}`)
			if r.code != http.StatusBadRequest || errCode(t, r) != shared.CodeIdempotencyKeyRequired {
				t.Fatalf("status %d: %s", r.code, r.body)
			}
		})
	}
	if e.calls.Load() != 0 {
		t.Errorf("handler chạy %d lần, muốn 0", e.calls.Load())
	}
}

func TestRequiresAuthenticatedUser(t *testing.T) {
	e := setup(t)
	r := e.do(http.MethodPost, "/v1/test/no-auth", "", "khoa-12345678", `{}`)
	if r.code != http.StatusUnauthorized || errCode(t, r) != shared.CodeUnauthenticated {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
}

func TestReplayReturnsFirstResponse(t *testing.T) {
	e := setup(t)
	first := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-0000-0001", `{"so_luong":"12.5"}`)
	if first.code != http.StatusCreated || !strings.Contains(first.body, `\"so_luong\":\"12.5\"`) {
		t.Fatalf("lần đầu %d: %s", first.code, first.body)
	}
	again := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-0000-0001", `{"so_luong":"12.5"}`)
	if again.code != first.code {
		t.Errorf("gửi lại status %d, muốn %d", again.code, first.code)
	}
	var a, b map[string]any
	if err := json.Unmarshal([]byte(first.body), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(again.body), &b); err != nil {
		t.Fatal(err)
	}
	if a["call"] != b["call"] || a["body"] != b["body"] {
		t.Errorf("gửi lại phải nhận đúng response cũ: %v ≠ %v", b, a)
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần, muốn 1", e.calls.Load())
	}
}

func TestReuseForDifferentRequestConflicts(t *testing.T) {
	e := setup(t)
	const key = "khoa-0000-0002"
	if r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, key, `{"a":1}`); r.code != http.StatusCreated {
		t.Fatalf("lần đầu %d: %s", r.code, r.body)
	}
	for _, tc := range []struct {
		name, method, path, token, body string
	}{
		{"nội dung khác", http.MethodPost, "/v1/test/echo", e.tokA, `{"a":2}`},
		{"người khác", http.MethodPost, "/v1/test/echo", e.tokB, `{"a":1}`},
		{"method khác", http.MethodPut, "/v1/test/echo", e.tokA, `{"a":1}`},
		{"đường dẫn khác", http.MethodPost, "/v1/test/other", e.tokA, `{"a":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.do(tc.method, tc.path, tc.token, key, tc.body)
			if r.code != http.StatusConflict || errCode(t, r) != shared.CodeConflict {
				t.Fatalf("status %d: %s", r.code, r.body)
			}
		})
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần, muốn 1", e.calls.Load())
	}
}

// Bản ghi lưu trước khi có cột request_hash (NULL) vẫn trả lại response cũ, không so nội dung.
func TestLegacyRecordWithoutHashReplays(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO idempotency_record (key, user_id, method, path, status_code, response_body)
VALUES ('khoa-cu-000001', $1, 'POST', '/v1/test/echo', 201, '{"cu":true}')`, userA); err != nil {
		t.Fatal(err)
	}
	r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-cu-000001", `{"bat":"ky"}`)
	if r.code != http.StatusCreated || r.body != `{"cu": true}` {
		t.Fatalf("status %d: %s", r.code, r.body)
	}
	if e.calls.Load() != 0 {
		t.Errorf("handler chạy %d lần, muốn 0", e.calls.Load())
	}
}

// Chỉ lưu response 2xx có ghi: lỗi thì máy gửi lại được với cùng mã.
func TestOnlySuccessfulResponsesAreStored(t *testing.T) {
	e := setup(t)
	for _, tc := range []struct {
		name, path string
		status     int
	}{
		{"lỗi nghiệp vụ", "/v1/test/fail", http.StatusBadRequest},
		{"4xx không qua c.Error", "/v1/test/bad-request", http.StatusBadRequest},
		{"chỉ đặt status, không ghi", "/v1/test/silent", http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.calls.Store(0)
			key := "khoa-" + strings.ReplaceAll(tc.path, "/", "-")
			for range 2 {
				if r := e.do(http.MethodPost, tc.path, e.tokA, key, `{}`); r.code != tc.status {
					t.Fatalf("status %d, muốn %d: %s", r.code, tc.status, r.body)
				}
			}
			if e.calls.Load() != 2 {
				t.Errorf("handler chạy %d lần, muốn 2 (không lưu nên gửi lại chạy lại)", e.calls.Load())
			}
		})
	}
	if n := e.records(); n != 0 {
		t.Errorf("lưu %d bản ghi, muốn 0", n)
	}
}

// Response 2xx rỗng lưu thành JSON null (cột response_body là JSONB NOT NULL) và gửi lại vẫn trả đúng status.
func TestEmptySuccessBodyStoredAsNull(t *testing.T) {
	e := setup(t)
	for range 2 {
		if r := e.do(http.MethodPost, "/v1/test/empty", e.tokA, "khoa-rong-0001", ""); r.code != http.StatusAccepted {
			t.Fatalf("status %d: %s", r.code, r.body)
		}
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần, muốn 1", e.calls.Load())
	}
	var body string
	if err := e.pool.QueryRow(context.Background(), `SELECT response_body::text FROM idempotency_record WHERE key = 'khoa-rong-0001'`).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if body != "null" {
		t.Errorf("response_body = %q, muốn null", body)
	}
}

func TestBodyTooLarge(t *testing.T) {
	e := setup(t)
	big := `"` + strings.Repeat("a", 1<<20) + `"`
	r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-lon-00001", big)
	if r.code != http.StatusBadRequest || errCode(t, r) != shared.CodeValidationFailed {
		t.Fatalf("status %d", r.code)
	}
	if e.calls.Load() != 0 {
		t.Errorf("handler chạy %d lần, muốn 0", e.calls.Load())
	}
}

// Nhiều request cùng mã gửi đồng thời: handler chỉ chạy một lần; request khác nhận 201 (trả lại) hoặc
// REQUEST_IN_PROGRESS (409) khi request đầu còn đang chạy; chỉ một response được lưu.
func TestConcurrentSameKey(t *testing.T) {
	e := setup(t)
	const n = 8
	var wg sync.WaitGroup
	codes := make([]int, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-dong-thoi", `{"a":1}`).code
		}()
	}
	wg.Wait()
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần cho %d request đồng thời, muốn 1", e.calls.Load(), n)
	}
	for i, c := range codes {
		if c != http.StatusCreated && c != http.StatusConflict {
			t.Errorf("request %d: status %d", i, c)
		}
	}
	if got := e.records(); got != 1 {
		t.Fatalf("lưu %d bản ghi, muốn 1", got)
	}
	r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-dong-thoi", `{"a":1}`)
	if r.code != http.StatusCreated || !strings.Contains(r.body, `"call": 1`) {
		t.Errorf("gửi lại phải trả response đã lưu: %d %s", r.code, r.body)
	}
	if e.calls.Load() != 1 {
		t.Error("gửi lại sau khi đã lưu không được chạy handler")
	}
}

// Request thứ hai đến khi request đầu (cùng mã) còn chạy handler: nhận 409 REQUEST_IN_PROGRESS, handler chạy một lần;
// xong thì gửi lại nhận đúng response đã lưu.
func TestInFlightSameKeyGetsInProgress(t *testing.T) {
	e := setup(t)
	const key = "khoa-dang-chay-01"
	first := make(chan resp, 1)
	go func() { first <- e.do(http.MethodPost, "/v1/test/hold", e.tokA, key, `{"a":1}`) }()
	<-e.entered
	second := e.do(http.MethodPost, "/v1/test/hold", e.tokA, key, `{"a":1}`)
	if second.code != http.StatusConflict || errCode(t, second) != shared.CodeRequestInProgress {
		t.Errorf("request thứ hai: %d %s", second.code, second.body)
	}
	if !strings.Contains(second.body, "Yêu cầu đang được xử lý") {
		t.Errorf("câu lỗi: %s", second.body)
	}
	close(e.release)
	r := <-first
	if r.code != http.StatusCreated {
		t.Fatalf("request đầu: %d %s", r.code, r.body)
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần, muốn 1", e.calls.Load())
	}
	again := e.do(http.MethodPost, "/v1/test/hold", e.tokA, key, `{"a":1}`)
	if again.code != http.StatusCreated || again.body != `{"call": 1}` {
		t.Errorf("gửi lại: %d %s", again.code, again.body)
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần sau khi gửi lại, muốn 1", e.calls.Load())
	}
}

// Request khác (người khác) dùng mã đang giữ chỗ vẫn nhận CONFLICT như với mã đã lưu.
func TestPendingKeyMismatchConflicts(t *testing.T) {
	e := setup(t)
	const key = "khoa-dang-chay-02"
	first := make(chan resp, 1)
	go func() { first <- e.do(http.MethodPost, "/v1/test/hold", e.tokA, key, `{"a":1}`) }()
	<-e.entered
	r := e.do(http.MethodPost, "/v1/test/hold", e.tokB, key, `{"a":1}`)
	close(e.release)
	<-first
	if r.code != http.StatusConflict || errCode(t, r) != shared.CodeConflict {
		t.Errorf("người khác: %d %s", r.code, r.body)
	}
}

// Handler panic: giữ chỗ được bỏ, gửi lại cùng mã chạy lại handler.
func TestPanicReleasesReservation(t *testing.T) {
	e := setup(t)
	e.panics.Store(true)
	if r := e.do(http.MethodPost, "/v1/test/panic", e.tokA, "khoa-panic-0001", `{}`); r.code != http.StatusInternalServerError {
		t.Fatalf("panic: %d %s", r.code, r.body)
	}
	if n := e.records(); n != 0 {
		t.Fatalf("còn %d bản ghi sau panic, muốn 0", n)
	}
	e.panics.Store(false)
	if r := e.do(http.MethodPost, "/v1/test/panic", e.tokA, "khoa-panic-0001", `{}`); r.code != http.StatusCreated {
		t.Fatalf("gửi lại: %d %s", r.code, r.body)
	}
	if e.calls.Load() != 2 {
		t.Errorf("handler chạy %d lần, muốn 2", e.calls.Load())
	}
}

// Giữ chỗ còn mới chặn request (409); giữ chỗ cũ (máy chủ chết giữa chừng) không chặn mãi: request sau chạy handler.
func TestStalePendingIsTakenOver(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `
INSERT INTO idempotency_record (key, user_id, method, path, request_hash, created_at)
VALUES ('khoa-treo-moi-01', $1, 'POST', '/v1/test/echo', NULL, now()),
       ('khoa-treo-cu-001', $1, 'POST', '/v1/test/echo', NULL, now() - interval '10 minutes')`, userA); err != nil {
		t.Fatal(err)
	}
	r := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-treo-moi-01", `{"a":1}`)
	if r.code != http.StatusConflict || errCode(t, r) != shared.CodeRequestInProgress {
		t.Errorf("giữ chỗ mới: %d %s", r.code, r.body)
	}
	r = e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-treo-cu-001", `{"a":1}`)
	if r.code != http.StatusCreated {
		t.Fatalf("giữ chỗ cũ: %d %s", r.code, r.body)
	}
	var status int
	if err := e.pool.QueryRow(ctx, `SELECT status_code FROM idempotency_record WHERE key = 'khoa-treo-cu-001'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusCreated || e.calls.Load() != 1 {
		t.Errorf("status lưu %d, handler chạy %d lần", status, e.calls.Load())
	}
}

// Purge xóa bản ghi cũ hơn thời hạn giữ, giữ bản ghi còn mới.
func TestPurgeDeletesOldRecords(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `
INSERT INTO idempotency_record (key, user_id, method, path, status_code, response_body, created_at)
VALUES ('khoa-xoa-cu-0001', $1, 'POST', '/v1/test/echo', 201, '{}', now() - interval '31 days'),
       ('khoa-xoa-cu-0002', $1, 'POST', '/v1/test/echo', NULL, NULL, now() - interval '40 days'),
       ('khoa-giu-moi-001', $1, 'POST', '/v1/test/echo', 201, '{}', now() - interval '29 days'),
       ('khoa-giu-moi-002', $1, 'POST', '/v1/test/echo', 201, '{}', now())`, userA); err != nil {
		t.Fatal(err)
	}
	n, err := e.store.Purge(ctx, idempotency.Retention)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Errorf("xóa %d bản ghi, muốn 2", n)
	}
	rows, err := e.pool.Query(ctx, `SELECT key FROM idempotency_record ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(keys, ",") != "khoa-giu-moi-001,khoa-giu-moi-002" {
		t.Errorf("còn lại %v", keys)
	}
}

// DB lỗi tạm thời đúng lúc lưu response sau khi handler đã ghi xong: lưu lại được thì gửi lại nhận response cũ (lỗi cũ:
// chỗ giữ treo, gửi lại nhận REQUEST_IN_PROGRESS rồi quá StaleAfter thì handler chạy lần hai, ghi trùng).
func TestSaveRetriesTransientFailure(t *testing.T) {
	e := setup(t)
	// Hai lần UPDATE đầu vào idempotency_record lỗi (sequence không bị rollback cùng lệnh lỗi).
	for _, sql := range []string{
		`CREATE SEQUENCE save_fail_seq`,
		`CREATE FUNCTION save_fail() RETURNS trigger LANGUAGE plpgsql AS $$
		 BEGIN IF nextval('save_fail_seq') <= 2 THEN RAISE EXCEPTION 'mất kết nối giả'; END IF; RETURN NEW; END $$`,
		`CREATE TRIGGER save_fail BEFORE UPDATE ON idempotency_record FOR EACH ROW EXECUTE FUNCTION save_fail()`,
	} {
		if _, err := e.pool.Exec(context.Background(), sql); err != nil {
			t.Fatal(err)
		}
	}
	first := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-luu-loi-01", `{"a":1}`)
	if first.code != http.StatusCreated {
		t.Fatalf("lần đầu %d: %s", first.code, first.body)
	}
	again := e.do(http.MethodPost, "/v1/test/echo", e.tokA, "khoa-luu-loi-01", `{"a":1}`)
	var a, b map[string]any
	if again.code != http.StatusCreated || json.Unmarshal([]byte(first.body), &a) != nil || json.Unmarshal([]byte(again.body), &b) != nil ||
		a["call"] != b["call"] {
		t.Fatalf("gửi lại %d: %s, lần đầu %s", again.code, again.body, first.body)
	}
	if e.calls.Load() != 1 {
		t.Errorf("handler chạy %d lần, muốn 1", e.calls.Load())
	}
}
