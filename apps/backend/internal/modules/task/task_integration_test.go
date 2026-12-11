//go:build integration

// Test e2e G7 FN-25 (BRD v1.8): giao việc cho Cán bộ HTX có tài khoản hoặc tổ (BR-03, G7-02), hạn từ hôm nay (AC-02),
// người nhận thấy việc và thông báo ngay (AC-01), Đã nhận, gửi kết quả có ảnh (BR-02), duyệt, làm lại có lý do (G7-08),
// chip Tiến độ (G7-04), hủy, tab và nhãn Quá hạn (BR-01, G7-03), job nhắc trước hạn và quá hạn (G7-10), quyền và cách
// ly dữ liệu giữa các HTX. Route dựng như cmd/api.
package task_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/inventory"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/production"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/task"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/db"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/pgtest"
)

// Dữ liệu giả, không phải người thật.
var (
	htxA     = uuid.MustParse("0193c000-0000-7000-8000-00000000000a")
	htxB     = uuid.MustParse("0193c000-0000-7000-8000-00000000000b")
	managerA = uuid.MustParse("0193c000-0000-7000-8000-000000000101")
	staffA   = uuid.MustParse("0193c000-0000-7000-8000-000000000102") // Cán bộ HTX quyền Nhập Công việc (người giao)
	workerA  = uuid.MustParse("0193c000-0000-7000-8000-000000000103") // Cán bộ HTX không có quyền module Công việc
	mateA    = uuid.MustParse("0193c000-0000-7000-8000-000000000104") // thành viên tổ, không có quyền module
	managerB = uuid.MustParse("0193c000-0000-7000-8000-000000000201")
)

// start: 10:00 ngày 08/12/2026 giờ Việt Nam.
var start = time.Date(2026, 12, 8, 3, 0, 0, 0, time.UTC)

type fakeStore struct {
	mu   sync.Mutex
	objs map[string]bool
}

func (f *fakeStore) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://kho.test/put/" + key, nil
}

func (f *fakeStore) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	return "https://kho.test/get/" + key, nil
}

func (f *fakeStore) Exists(_ context.Context, key string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.objs[key], nil
}

type env struct {
	t                  *testing.T
	pool               *pgxpool.Pool
	router             http.Handler
	clock              *time.Time
	svc                task.Service
	store              *fakeStore
	mA, sA, wA, tA, mB string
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
	exec(`INSERT INTO htx_module (htx_id, module, enabled, updated_at)
	      SELECT h, m, true, now() FROM unnest(enum_range(NULL::module_key)) AS m, unnest($1::uuid[]) AS h`,
		[]uuid.UUID{htxA, htxB})
	user := func(id uuid.UUID, phone, name string) {
		exec(`INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
		      VALUES ($1, $2, $3, 'x', false, 'active', now())`, id, name, phone)
	}
	user(managerA, "0900000101", "Quản lý A")
	user(staffA, "0900000102", "Cán bộ Giao")
	user(workerA, "0900000103", "Cán bộ Làm")
	user(mateA, "0900000104", "Cán bộ Tổ")
	user(managerB, "0900000201", "Quản lý B")
	member := func(u, h uuid.UUID, role string) uuid.UUID {
		id := uuid.Must(uuid.NewV7())
		exec(`INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, $4)`, id, u, h, role)
		exec(`DELETE FROM user_permission WHERE membership_id = $1`, id)
		return id
	}
	member(managerA, htxA, "manager")
	giverM := member(staffA, htxA, "staff")
	member(workerA, htxA, "staff")
	member(mateA, htxA, "staff")
	member(managerB, htxB, "manager")
	exec(`INSERT INTO user_permission (membership_id, module, level) VALUES ($1, 'task', 'edit')`, giverM)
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
	nowFn := func() time.Time { return clock }
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard, idem := access.NewGuard(pool), idempotency.NewStore(pool).Require()
	requireUser := auth.RequireUser(tokens)
	cat := catalog.New(pool, nowFn)
	h := htx.New(pool, nowFn)
	prod := production.New(production.Deps{Pool: pool, Catalog: cat.Service(), Htx: h.Service(), Now: nowFn,
		Stocktakes: inventory.StocktakeChecker(pool)})
	notes := notification.New(pool, nowFn)
	store := &fakeStore{objs: map[string]bool{}}
	th := task.New(task.Deps{Pool: pool, Plans: prod.Service(), Notify: notes.Service(), Storage: store, Now: nowFn,
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	th.Register(r, requireUser, task.Guards{
		View: guard.Require(shared.ModuleTask, shared.LevelView), Edit: guard.Require(shared.ModuleTask, shared.LevelEdit),
		MemberView: guard.RequireModuleMember(shared.ModuleTask, shared.LevelView),
		MemberEdit: guard.RequireModuleMember(shared.ModuleTask, shared.LevelEdit), Idempotency: idem,
	})
	e := &env{t: t, pool: pool, router: r, clock: &clock, svc: th.Service(), store: store,
		mA: sign(managerA), sA: sign(staffA), wA: sign(workerA), tA: sign(mateA), mB: sign(managerB)}
	return e
}

type req struct {
	method, path, token string
	htx                 *uuid.UUID
	key                 string
	body                any
}

func (e *env) send(q req) (int, []byte) {
	var rd io.Reader
	if q.body != nil {
		buf, err := json.Marshal(q.body)
		if err != nil {
			panic(err)
		}
		rd = bytes.NewReader(buf)
	} else if q.method == http.MethodPost || q.method == http.MethodPut {
		rd = strings.NewReader("{}")
	}
	r := httptest.NewRequest(q.method, q.path, rd)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+q.token)
	if q.htx != nil {
		r.Header.Set("X-Htx-Id", q.htx.String())
	}
	if q.key != "" {
		r.Header.Set("Idempotency-Key", q.key)
	}
	w := httptest.NewRecorder()
	e.router.ServeHTTP(w, r)
	return w.Code, w.Body.Bytes()
}

func (e *env) ok(q req, status int, out any) {
	e.t.Helper()
	code, body := e.send(q)
	if (status == 0 && (code < 200 || code > 299)) || (status != 0 && code != status) {
		e.t.Fatalf("%s %s: status %d, muốn %d: %s", q.method, q.path, code, status, body)
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			e.t.Fatalf("body %q: %v", body, err)
		}
	}
}

type errBody struct {
	Code    shared.ErrorCode `json:"code"`
	Details []api.FieldError `json:"details"`
}

func (e *env) fail(q req, status int, code shared.ErrorCode) map[string]string {
	e.t.Helper()
	got, body := e.send(q)
	var b errBody
	if err := json.Unmarshal(body, &b); err != nil {
		e.t.Fatalf("body %q: %v", body, err)
	}
	if got != status || b.Code != code {
		e.t.Fatalf("%s %s: %d %s, muốn %d %s: %s", q.method, q.path, got, b.Code, status, code, body)
	}
	out := map[string]string{}
	for _, d := range b.Details {
		out[d.Path] = d.Message
	}
	return out
}

func (e *env) invalid(q req) map[string]string {
	e.t.Helper()
	return e.fail(q, http.StatusBadRequest, shared.CodeValidationFailed)
}

func write(method, path, token string, h uuid.UUID, body any) req {
	return req{method: method, path: path, token: token, htx: &h, key: uuid.Must(uuid.NewV7()).String(), body: body}
}

func get(path, token string, h uuid.UUID) req {
	return req{method: http.MethodGet, path: path, token: token, htx: &h}
}

func d(s string) openapi_types.Date {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return openapi_types.Date{Time: t}
}

func ptr[T any](v T) *T { return &v }

func (e *env) input(assignee *uuid.UUID, due string, kind api.TaskResultKind) api.TaskInput {
	return api.TaskInput{Id: uuid.Must(uuid.NewV7()), Title: "Thăm đồng ấp 3, chụp sâu cuốn lá", AssigneeId: assignee, DueOn: d(due),
		Priority: api.TaskPriorityNormal, ResultKind: kind}
}

func (e *env) create(token string, in api.TaskInput) api.Task {
	e.t.Helper()
	var out api.Task
	e.ok(write(http.MethodPost, "/v1/tasks", token, htxA, in), http.StatusCreated, &out)
	return out
}

func (e *env) act(token, path string, body any) api.Task {
	e.t.Helper()
	var out api.Task
	e.ok(write(http.MethodPost, path, token, htxA, body), http.StatusOK, &out)
	return out
}

// notes đếm thông báo theo người nhận và loại.
func (e *env) notes(user uuid.UUID, typ api.NotificationType) int {
	e.t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM notification WHERE htx_id = $1 AND user_id = $2 AND type = $3`,
		htxA, user, string(typ)).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// FN-25 B2, ngoại lệ, AC-02: câu lỗi theo GiaoViecLoi; chỉ giao cho tài khoản Cán bộ HTX đang hoạt động của HTX
// (G7-01 đổi 09/12); lựa chọn của form chỉ có Cán bộ HTX, không có Quản lý HTX, tổ hay thành viên.
func TestAssignValidation(t *testing.T) {
	e := setup(t)
	in := e.input(nil, "2026-12-07", api.TaskResultKindPhoto)
	in.Title = " "
	got := e.invalid(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in))
	if got["assigneeId"] != "Chưa chọn người nhận việc" || got["dueOn"] != "Hạn đã qua. Chọn từ hôm nay (08/12)." || got["title"] != "Nhập tên việc" {
		t.Fatalf("lỗi form = %v", got)
	}
	for _, who := range []uuid.UUID{managerA, managerB, uuid.Must(uuid.NewV7())} {
		if got := e.invalid(write(http.MethodPost, "/v1/tasks", e.mA, htxA, e.input(&who, "2026-12-09", api.TaskResultKindNone)))["assigneeId"]; got != "Chọn một Cán bộ HTX đang hoạt động của HTX" {
			t.Fatalf("người nhận không phải Cán bộ HTX của HTX = %q", got)
		}
	}
	// Hạn hôm nay được.
	e.create(e.mA, e.input(ptr(workerA), "2026-12-08", api.TaskResultKindNone))

	var opts api.TaskOptions
	e.ok(get("/v1/tasks/options", e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Assignees) != 3 || opts.Assignees[0].FullName != "Cán bộ Giao" || opts.Assignees[1].Id != workerA {
		t.Fatalf("lựa chọn = %+v", opts)
	}
}

// FN-25 AC-01, B4, B5, BR-01, BR-02, G7-07, G7-08: người nhận thấy việc và thông báo ngay; Đã nhận; gửi kết quả cần ảnh;
// làm lại có lý do; duyệt; dòng thời gian.
func TestTaskLifecycle(t *testing.T) {
	e := setup(t)
	in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindPhoto)
	in.Priority, in.Requirement = api.TaskPriorityUrgent, ptr("Chụp sâu cuốn lá, ước mật độ")
	created := e.create(e.mA, in)
	if created.Status != api.TaskStatusNew || created.RecipientName != "Cán bộ Làm" || created.CreatedByName != "Quản lý A" {
		t.Fatalf("việc mới = %+v", created)
	}
	// AC-01: người nhận (không có quyền module Công việc) thấy việc ở "Việc của bạn" và có thông báo ngay.
	var mine api.TaskList
	e.ok(get("/v1/tasks/mine", e.wA, htxA), http.StatusOK, &mine)
	if len(mine.Items) != 1 || mine.Items[0].Id != in.Id || mine.Counts.Active != 1 {
		t.Fatalf("việc của bạn = %+v", mine)
	}
	if e.notes(workerA, api.NotificationTypeTaskAssigned) != 1 || e.notes(managerA, api.NotificationTypeTaskAssigned) != 0 {
		t.Fatal("thông báo việc mới")
	}
	// Không có quyền module: không xem danh sách HTX, không giao việc; người không liên quan không xem được việc.
	e.fail(get("/v1/tasks", e.wA, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, "/v1/tasks", e.wA, htxA, e.input(ptr(mateA), "2026-12-09", api.TaskResultKindNone)), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get("/v1/tasks/"+in.Id.String(), e.tA, htxA), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/receive", e.tA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)

	var view api.Task
	e.ok(get("/v1/tasks/"+in.Id.String(), e.wA, htxA), http.StatusOK, &view)
	if !view.Actions.Receive || !view.Actions.Submit || view.Actions.Edit || view.Actions.Review || view.Requirement == nil {
		t.Fatalf("thao tác người nhận = %+v", view.Actions)
	}
	received := e.act(e.wA, "/v1/tasks/"+in.Id.String()+"/receive", nil)
	if received.Status != api.TaskStatusReceived {
		t.Fatalf("đã nhận = %s", received.Status)
	}
	// BR-02: việc Chụp ảnh chưa có ảnh thì không gửi được.
	if got := e.invalid(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/submit", e.wA, htxA, api.TaskResultInput{}))["photos"]; got == "" {
		t.Fatal("gửi kết quả không ảnh")
	}
	photoID := uuid.Must(uuid.NewV7())
	var photo api.TaskPhoto
	e.ok(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/photos", e.wA, htxA, api.PhotoInput{Id: photoID}), http.StatusCreated, &photo)
	var up api.TaskPhotoUpload
	e.ok(write(http.MethodPost, "/v1/task-photos/"+photoID.String()+"/upload-url", e.wA, htxA, nil), http.StatusOK, &up)
	key := strings.TrimPrefix(up.UploadUrl, "https://kho.test/put/")
	if !strings.HasPrefix(key, "htx/"+htxA.String()+"/task/") {
		t.Fatalf("khóa ảnh = %q", key)
	}
	e.store.mu.Lock()
	e.store.objs[key] = true
	e.store.mu.Unlock()
	e.ok(write(http.MethodPost, "/v1/task-photos/"+photoID.String()+"/uploaded", e.wA, htxA, nil), http.StatusOK, &photo)
	if !photo.Uploaded || photo.Url == nil {
		t.Fatalf("ảnh = %+v", photo)
	}
	sent := e.act(e.wA, "/v1/tasks/"+in.Id.String()+"/submit", api.TaskResultInput{Value: ptr("12 con/m²"), Note: ptr("Chưa cần phun")})
	if sent.Status != api.TaskStatusSubmitted || sent.SubmittedByName == nil || *sent.SubmittedByName != "Cán bộ Làm" || sent.Actions.Submit {
		t.Fatalf("gửi kết quả = %+v", sent)
	}
	if e.notes(managerA, api.NotificationTypeTaskSubmitted) != 1 {
		t.Fatal("người giao chưa nhận thông báo kết quả")
	}
	// Người nhận không duyệt được; làm lại cần lý do.
	e.fail(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/review", e.wA, htxA, api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove}), http.StatusForbidden, shared.CodeForbidden)
	if got := e.invalid(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/review", e.mA, htxA, api.TaskReviewInput{Decision: api.TaskReviewDecisionRework}))["reason"]; got == "" {
		t.Fatal("làm lại không lý do")
	}
	again := e.act(e.mA, "/v1/tasks/"+in.Id.String()+"/review", api.TaskReviewInput{Decision: api.TaskReviewDecisionRework, Reason: ptr("Chụp thêm ruộng số 2")})
	if again.Status != api.TaskStatusInProgress || again.ReworkReason == nil || e.notes(workerA, api.NotificationTypeTaskReviewed) != 1 {
		t.Fatalf("làm lại = %+v", again)
	}
	e.act(e.wA, "/v1/tasks/"+in.Id.String()+"/submit", api.TaskResultInput{})
	done := e.act(e.mA, "/v1/tasks/"+in.Id.String()+"/review", api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove})
	if done.Status != api.TaskStatusApproved || done.Actions.Edit || done.Actions.Review {
		t.Fatalf("duyệt = %+v", done)
	}
	kinds := make([]api.TaskEventKind, 0, len(done.Events))
	for _, ev := range done.Events {
		kinds = append(kinds, ev.Kind)
	}
	want := []api.TaskEventKind{api.TaskEventKindAssigned, api.TaskEventKindReceived, api.TaskEventKindSubmitted, api.TaskEventKindRework,
		api.TaskEventKindSubmitted, api.TaskEventKindApproved}
	if len(kinds) != len(want) {
		t.Fatalf("dòng thời gian = %v", kinds)
	}
	for i := range want {
		if kinds[i] != want[i] {
			t.Fatalf("dòng thời gian = %v", kinds)
		}
	}
	// Đã duyệt: không gửi thêm ảnh, không sửa.
	e.fail(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/photos", e.wA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusConflict, shared.CodeTaskStatus)
	e.fail(write(http.MethodPut, "/v1/tasks/"+in.Id.String(), e.mA, htxA, in), http.StatusConflict, shared.CodeTaskStatus)
	var list api.TaskList
	e.ok(get("/v1/tasks?tab=done", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Counts.Done != 1 || list.Counts.Active != 0 {
		t.Fatalf("tab Xong = %+v", list)
	}
}

// Ma trận quyền IX.2, G7-04: Cán bộ HTX quyền Nhập giao việc, duyệt việc mình giao, không sửa việc người khác giao;
// chip Tiến độ "Xong" là Đã duyệt; hủy thì người nhận được báo.
func TestEditCancelProgress(t *testing.T) {
	e := setup(t)
	mine := e.create(e.sA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	other := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	foreign := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
	foreign.Id = other.Id
	e.fail(write(http.MethodPut, "/v1/tasks/"+other.Id.String(), e.sA, htxA, foreign), http.StatusForbidden, shared.CodeForbidden)
	// Đổi người nhận: người mới nhận thông báo.
	upd := e.input(ptr(mateA), "2026-12-11", api.TaskResultKindNone)
	upd.Id, upd.Progress = mine.Id, ptr(api.TaskProgressInProgress)
	var edited api.Task
	e.ok(write(http.MethodPut, "/v1/tasks/"+mine.Id.String(), e.sA, htxA, upd), http.StatusOK, &edited)
	if edited.Status != api.TaskStatusInProgress || edited.RecipientName != "Cán bộ Tổ" || e.notes(mateA, api.NotificationTypeTaskAssigned) != 1 {
		t.Fatalf("sửa việc = %+v", edited)
	}
	upd.Progress = ptr(api.TaskProgressDone)
	e.ok(write(http.MethodPut, "/v1/tasks/"+mine.Id.String(), e.sA, htxA, upd), http.StatusOK, &edited)
	if edited.Status != api.TaskStatusApproved {
		t.Fatalf("Tiến độ Xong = %s", edited.Status)
	}
	cancelled := e.act(e.mA, "/v1/tasks/"+other.Id.String()+"/cancel", nil)
	if cancelled.Status != api.TaskStatusCancelled || e.notes(workerA, api.NotificationTypeTaskCancelled) != 1 {
		t.Fatalf("hủy = %+v", cancelled)
	}
	e.fail(write(http.MethodPost, "/v1/tasks/"+other.Id.String()+"/receive", e.wA, htxA, nil), http.StatusConflict, shared.CodeTaskStatus)
}

// BR-01, G7-03, G7-10: nhãn Quá hạn và tab; nhắc trước hạn 1 ngày từ 07:00, báo quá hạn một lần cho người nhận và người
// giao; chạy lại không gửi trùng.
func TestOverdueAndReminders(t *testing.T) {
	e := setup(t)
	tomorrow := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	e.create(e.mA, e.input(ptr(workerA), "2026-12-20", api.TaskResultKindNone))
	ctx := context.Background()
	if err := e.svc.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.notes(workerA, api.NotificationTypeTaskDue); n != 1 {
		t.Fatalf("nhắc trước hạn = %d", n)
	}
	*e.clock = time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC) // 08:00 ngày 10/12 giờ VN
	var list api.TaskList
	e.ok(get("/v1/tasks?tab=overdue", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != tomorrow.Id || !list.Items[0].Overdue || list.Counts.Overdue != 1 || list.Counts.Active != 1 {
		t.Fatalf("tab Quá hạn = %+v", list)
	}
	for range 2 {
		if err := e.svc.Reminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if e.notes(workerA, api.NotificationTypeTaskOverdue) != 1 || e.notes(managerA, api.NotificationTypeTaskOverdue) != 1 {
		t.Fatal("báo quá hạn")
	}
	// Đã gửi kết quả thì không còn Quá hạn.
	e.act(e.wA, "/v1/tasks/"+tomorrow.Id.String()+"/submit", api.TaskResultInput{})
	e.ok(get("/v1/tasks?tab=overdue", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 0 {
		t.Fatalf("Chờ duyệt vẫn Quá hạn: %+v", list)
	}
}

// Người của HTX khác không đọc, không ghi được việc của HTX A.
func TestOtherHtxIsolation(t *testing.T) {
	e := setup(t)
	in := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	e.fail(get("/v1/tasks/"+in.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
	e.fail(get("/v1/tasks/"+in.Id.String(), e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(get("/v1/tasks", e.mB, htxA), http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, "/v1/tasks/"+in.Id.String()+"/cancel", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, "/v1/tasks", e.mB, htxB, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)), http.StatusBadRequest, shared.CodeValidationFailed)
	var list api.TaskList
	e.ok(get("/v1/tasks", e.mB, htxB), http.StatusOK, &list)
	if len(list.Items) != 0 || list.Counts.Active != 0 {
		t.Fatalf("HTX B thấy việc HTX A: %+v", list)
	}
}

// Id việc đã có ở HTX khác: HTX B tạo việc trùng id nhận 409, việc của HTX A giữ nguyên; cùng HTX vẫn báo trùng.
func TestCreateWithIDFromOtherHtx(t *testing.T) {
	e := setup(t)
	orig := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	workerB := uuid.Must(uuid.NewV7())
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `INSERT INTO "user" (id, full_name, phone, password_hash, is_platform_admin, status, updated_at)
	      VALUES ($1, 'Cán bộ B', '0900000202', 'x', false, 'active', now())`, workerB); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `INSERT INTO membership (id, user_id, htx_id, role) VALUES ($1, $2, $3, 'staff')`,
		uuid.Must(uuid.NewV7()), workerB, htxB); err != nil {
		t.Fatal(err)
	}
	in := e.input(ptr(workerB), "2026-12-10", api.TaskResultKindPhoto)
	in.Id, in.Title = orig.Id, "Việc của HTX B"
	e.fail(write(http.MethodPost, "/v1/tasks", e.mB, htxB, in), http.StatusConflict, shared.CodeConflict)
	var after api.Task
	e.ok(get("/v1/tasks/"+orig.Id.String(), e.mA, htxA), http.StatusOK, &after)
	if after.Title != orig.Title || after.DueOn != orig.DueOn || after.Status != orig.Status {
		t.Errorf("việc HTX A bị đổi: trước %+v, sau %+v", orig, after)
	}
	var n int
	if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM task WHERE htx_id = $1`, htxB).Scan(&n); err != nil || n != 0 {
		t.Errorf("HTX B có %d việc (%v)", n, err)
	}
	same := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
	same.Id = orig.Id
	e.fail(write(http.MethodPost, "/v1/tasks", e.mA, htxA, same), http.StatusConflict, shared.CodeConflict)
}

// Sửa việc giữ nguyên người nhận đã ngừng hoạt động vẫn lưu được; đổi sang người không hoạt động thì bị chặn.
func TestEditKeepsInactiveAssignee(t *testing.T) {
	e := setup(t)
	task := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	if _, err := e.pool.Exec(context.Background(), `UPDATE membership SET status = 'inactive' WHERE user_id = $1 AND htx_id = $2`, workerA, htxA); err != nil {
		t.Fatal(err)
	}
	upd := e.input(ptr(workerA), "2026-12-12", api.TaskResultKindNone)
	upd.Id, upd.Progress = task.Id, ptr(api.TaskProgressInProgress)
	var edited api.Task
	e.ok(write(http.MethodPut, "/v1/tasks/"+task.Id.String(), e.mA, htxA, upd), http.StatusOK, &edited)
	if edited.Status != api.TaskStatusInProgress || edited.RecipientName != "Cán bộ Làm" || edited.DueOn.String() != "2026-12-12" {
		t.Fatalf("sửa việc giữ người nhận đã ngừng = %+v", edited)
	}
	other := e.create(e.mA, e.input(ptr(mateA), "2026-12-09", api.TaskResultKindNone))
	moved := e.input(ptr(workerA), "2026-12-12", api.TaskResultKindNone)
	moved.Id = other.Id
	if got := e.invalid(write(http.MethodPut, "/v1/tasks/"+other.Id.String(), e.mA, htxA, moved))["assigneeId"]; got != "Chọn một Cán bộ HTX đang hoạt động của HTX" {
		t.Errorf("đổi sang người đã ngừng: %q", got)
	}
}
