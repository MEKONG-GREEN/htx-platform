//go:build integration

// Test e2e thông báo (BRD v1.8 FN-28 luồng phụ): tab Tất cả / Chưa đọc, "Đọc tất cả", đánh dấu theo id, mỗi người chỉ
// thấy và đánh dấu được thông báo của mình trong HTX đang làm việc; người của HTX khác không đọc, không ghi được.
// Route dựng như cmd/api.
package notification_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA     = uuid.MustParse("0193d000-0000-7000-8000-00000000000a")
	htxB     = uuid.MustParse("0193d000-0000-7000-8000-00000000000b")
	managerA = uuid.MustParse("0193d000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193d000-0000-7000-8000-000000000102")
	managerB = uuid.MustParse("0193d000-0000-7000-8000-000000000201")
)

var start = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type env struct {
	t          *testing.T
	pool       *pgxpool.Pool
	router     http.Handler
	clock      *time.Time
	svc        notification.Service
	mA, sA, mB string
}

func setup(t *testing.T) *env {
	t.Helper()
	gin.SetMode(gin.TestMode)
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
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO htx (id, name, registration_no, address, updated_at) VALUES
	  ($1, 'HTX Thử A', 'DK-A', 'Ấp 1', now()), ($2, 'HTX Thử B', 'DK-B', 'Ấp 2', now())`, htxA, htxB)
	user := func(id uuid.UUID, phone, name string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', false, 'active', now())`, id, name, phone)
	}
	user(managerA, "0900000301", "Quản lý A")
	user(staffA, "0900000302", "Cán bộ A")
	user(managerB, "0900000401", "Quản lý B")
	member := func(u, h uuid.UUID, role string) {
		exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, $4)`, uuid.Must(uuid.NewV7()), u, h, role)
	}
	member(managerA, htxA, "manager")
	member(staffA, htxA, "staff")
	member(managerB, htxB, "manager")
	exec(`INSERT INTO terms_acceptance (id, htx_id, user_id, version, accepted_at)
	      SELECT gen_random_uuid(), h, u, (SELECT version FROM terms_version LIMIT 1), now()
	      FROM (VALUES ($1::uuid, $2::uuid), ($3::uuid, $4::uuid)) AS x(h, u)`, htxA, managerA, htxB, managerB)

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
	clock := start
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard := access.NewGuard(pool)
	h := notification.New(pool, func() time.Time { return clock })
	h.Register(r, auth.RequireUser(tokens), guard.RequireMember(shared.LevelView), idempotency.NewStore(pool).Require())
	return &env{t: t, pool: pool, router: r, clock: &clock, svc: h.Service(), mA: sign(managerA), sA: sign(staffA), mB: sign(managerB)}
}

func (e *env) send(method, path, token string, h uuid.UUID, key string, body any) (int, []byte) {
	var rd io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			panic(err)
		}
		rd = bytes.NewReader(buf)
	}
	r := httptest.NewRequest(method, path, rd)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Htx-Id", h.String())
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

func (e *env) list(token string, h uuid.UUID, unread bool) api.NotificationList {
	e.t.Helper()
	path := "/v1/notifications"
	if unread {
		path += "?unread=true"
	}
	code, body := e.send(http.MethodGet, path, token, h, "", nil)
	if code != http.StatusOK {
		e.t.Fatalf("GET %s: %d %s", path, code, body)
	}
	var out api.NotificationList
	if err := json.Unmarshal(body, &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) markRead(token string, h uuid.UUID, in api.MarkReadInput) (int, []byte) {
	return e.send(http.MethodPost, "/v1/notifications/read", token, h, uuid.Must(uuid.NewV7()).String(), in)
}

func (e *env) create(h, user uuid.UUID, title, link string) api.Notification {
	e.t.Helper()
	n, err := e.svc.Create(context.Background(), h, notification.Draft{UserID: user, Type: api.NotificationTypeTaskAssigned,
		Title: title, Body: "  Hạn 09/12/2026  ", Link: link})
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func errCode(t *testing.T, body []byte) shared.ErrorCode {
	t.Helper()
	var b struct {
		Code shared.ErrorCode `json:"code"`
	}
	if err := json.Unmarshal(body, &b); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return b.Code
}

func ptr[T any](v T) *T { return &v }

// Create kiểm loại và tiêu đề; cắt khoảng trắng; link trống là không mở màn nào.
func TestCreateValidation(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	cases := []struct {
		name  string
		draft notification.Draft
	}{
		{"loại không hợp lệ", notification.Draft{UserID: staffA, Type: "khong_co", Title: "Việc mới"}},
		{"thiếu tiêu đề", notification.Draft{UserID: staffA, Type: api.NotificationTypeTaskAssigned, Title: "   "}},
		{"người nhận không tồn tại", notification.Draft{UserID: uuid.Must(uuid.NewV7()), Type: api.NotificationTypeTaskAssigned, Title: "Việc"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := e.svc.Create(ctx, htxA, tc.draft); err == nil {
				t.Fatal("muốn lỗi")
			}
		})
	}
	n := e.create(htxA, staffA, "  Việc mới: thăm đồng  ", "")
	if n.Title != "Việc mới: thăm đồng" || n.Body != "Hạn 09/12/2026" || n.Link != nil || !n.CreatedAt.Equal(start) {
		t.Fatalf("thông báo = %+v", n)
	}
	withLink := e.create(htxA, staffA, "Việc 2", "ChiTietViec?id=1")
	if withLink.Link == nil || *withLink.Link != "ChiTietViec?id=1" {
		t.Fatalf("link = %v", withLink.Link)
	}
	if c, err := e.svc.UnreadCount(ctx, htxA, staffA); err != nil || c != 2 {
		t.Fatalf("chưa đọc = %d, %v", c, err)
	}
}

// Tab Tất cả / Chưa đọc, đánh dấu theo id, "Đọc tất cả"; đánh dấu lại không đổi gì (gửi lại an toàn).
func TestListAndMarkRead(t *testing.T) {
	e := setup(t)
	if got := e.list(e.sA, htxA, false); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Fatalf("rỗng = %+v", got)
	}
	first := e.create(htxA, staffA, "Việc 1", "")
	*e.clock = start.Add(time.Minute)
	second := e.create(htxA, staffA, "Việc 2", "")
	*e.clock = start.Add(2 * time.Minute)
	third := e.create(htxA, staffA, "Việc 3", "")
	e.create(htxA, managerA, "Của quản lý", "")

	all := e.list(e.sA, htxA, false)
	if len(all.Items) != 3 || all.UnreadCount != 3 || all.Items[0].Id != third.Id || all.Items[2].Id != first.Id {
		t.Fatalf("tất cả = %+v", all)
	}
	code, body := e.markRead(e.sA, htxA, api.MarkReadInput{Ids: &[]uuid.UUID{second.Id}})
	if code != http.StatusOK {
		t.Fatalf("đánh dấu: %d %s", code, body)
	}
	var cnt api.UnreadCount
	if err := json.Unmarshal(body, &cnt); err != nil || cnt.UnreadCount != 2 {
		t.Fatalf("chưa đọc = %s, %v", body, err)
	}
	unread := e.list(e.sA, htxA, true)
	if len(unread.Items) != 2 || unread.UnreadCount != 2 {
		t.Fatalf("chưa đọc = %+v", unread)
	}
	for _, n := range unread.Items {
		if n.Id == second.Id || n.ReadAt != nil {
			t.Fatalf("thông báo đã đọc vẫn ở tab Chưa đọc: %+v", n)
		}
	}
	all = e.list(e.sA, htxA, false)
	for _, n := range all.Items {
		if n.Id == second.Id && (n.ReadAt == nil || !n.ReadAt.Equal(start.Add(2*time.Minute))) {
			t.Fatalf("thời điểm đọc = %v", n.ReadAt)
		}
	}
	// Đánh dấu lại cùng id: không đổi thời điểm đọc, số chưa đọc giữ nguyên.
	*e.clock = start.Add(time.Hour)
	if code, body := e.markRead(e.sA, htxA, api.MarkReadInput{Ids: &[]uuid.UUID{second.Id}}); code != http.StatusOK {
		t.Fatalf("đánh dấu lại: %d %s", code, body)
	}
	for _, n := range e.list(e.sA, htxA, false).Items {
		if n.Id == second.Id && !n.ReadAt.Equal(start.Add(2*time.Minute)) {
			t.Fatalf("đánh dấu lại đổi thời điểm đọc: %v", n.ReadAt)
		}
	}
	// Đọc tất cả chỉ đụng thông báo của mình.
	if code, body := e.markRead(e.sA, htxA, api.MarkReadInput{All: ptr(true)}); code != http.StatusOK {
		t.Fatalf("đọc tất cả: %d %s", code, body)
	}
	if got := e.list(e.sA, htxA, true); len(got.Items) != 0 || got.UnreadCount != 0 {
		t.Fatalf("sau đọc tất cả = %+v", got)
	}
	if got := e.list(e.mA, htxA, false); len(got.Items) != 1 || got.UnreadCount != 1 {
		t.Fatalf("thông báo quản lý bị đánh dấu: %+v", got)
	}
}

// Đánh dấu đã đọc: phải chọn thông báo, tối đa MaxList id mỗi lần, bắt buộc Idempotency-Key.
func TestMarkReadValidation(t *testing.T) {
	e := setup(t)
	many := make([]uuid.UUID, notification.MaxList+1)
	for i := range many {
		many[i] = uuid.Must(uuid.NewV7())
	}
	cases := []struct {
		name string
		in   api.MarkReadInput
	}{
		{"không chọn gì", api.MarkReadInput{}},
		{"all false, ids rỗng", api.MarkReadInput{All: ptr(false), Ids: &[]uuid.UUID{}}},
		{"quá nhiều id", api.MarkReadInput{Ids: &many}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, body := e.markRead(e.sA, htxA, tc.in)
			if code != http.StatusBadRequest || errCode(t, body) != shared.CodeValidationFailed {
				t.Fatalf("%d %s", code, body)
			}
		})
	}
	code, body := e.send(http.MethodPost, "/v1/notifications/read", e.sA, htxA, "", api.MarkReadInput{All: ptr(true)})
	if code != http.StatusBadRequest || errCode(t, body) != shared.CodeIdempotencyKeyRequired {
		t.Fatalf("thiếu Idempotency-Key: %d %s", code, body)
	}
}

// Người của HTX khác không đọc, không ghi được thông báo của HTX A; id của người khác bị bỏ qua.
func TestOtherHtxIsolation(t *testing.T) {
	e := setup(t)
	mine := e.create(htxA, staffA, "Việc của cán bộ A", "")
	// Quản lý B gọi vào HTX A: không phải thành viên.
	code, body := e.send(http.MethodGet, "/v1/notifications", e.mB, htxA, "", nil)
	if code != http.StatusForbidden || errCode(t, body) != shared.CodeForbidden {
		t.Fatalf("đọc HTX khác: %d %s", code, body)
	}
	code, body = e.markRead(e.mB, htxA, api.MarkReadInput{All: ptr(true)})
	if code != http.StatusForbidden || errCode(t, body) != shared.CodeForbidden {
		t.Fatalf("ghi HTX khác: %d %s", code, body)
	}
	// Ở HTX của mình, quản lý B không thấy và không đánh dấu được thông báo của cán bộ A.
	if got := e.list(e.mB, htxB, false); len(got.Items) != 0 {
		t.Fatalf("HTX B thấy thông báo HTX A: %+v", got)
	}
	if code, body := e.markRead(e.mB, htxB, api.MarkReadInput{Ids: &[]uuid.UUID{mine.Id}}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	// Quản lý A cùng HTX cũng không đánh dấu được thông báo của cán bộ A.
	if code, body := e.markRead(e.mA, htxA, api.MarkReadInput{Ids: &[]uuid.UUID{mine.Id}}); code != http.StatusOK {
		t.Fatalf("%d %s", code, body)
	}
	if got := e.list(e.sA, htxA, true); len(got.Items) != 1 || got.Items[0].Id != mine.Id {
		t.Fatalf("thông báo bị người khác đánh dấu: %+v", got)
	}
	// Thông báo cùng người nhưng ở HTX khác không lẫn vào nhau.
	ctx := context.Background()
	if c, err := e.svc.UnreadCount(ctx, htxB, staffA); err != nil || c != 0 {
		t.Fatalf("chưa đọc ở HTX B = %d, %v", c, err)
	}
}

// Lỗi Postgres được bọc và trả ra, không nuốt.
func TestRepositoryErrors(t *testing.T) {
	e := setup(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.svc.List(ctx, htxA, staffA, false); err == nil {
		t.Fatal("List: muốn lỗi")
	}
	if _, err := e.svc.UnreadCount(ctx, htxA, staffA); err == nil {
		t.Fatal("UnreadCount: muốn lỗi")
	}
	if _, err := e.svc.MarkRead(ctx, htxA, staffA, api.MarkReadInput{All: ptr(true)}); err == nil {
		t.Fatal("MarkRead: muốn lỗi")
	}
	if _, err := e.svc.Create(ctx, htxA, notification.Draft{UserID: staffA, Type: api.NotificationTypeTaskAssigned, Title: "Việc"}); err == nil {
		t.Fatal("Create: muốn lỗi")
	}
	if notification.New(e.pool, nil).Service() == nil {
		t.Fatal("New(nil now)")
	}
}
