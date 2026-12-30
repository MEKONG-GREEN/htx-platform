//go:build integration

// Test nhánh lỗi của module Công việc (FN-25): kiểm form, gắn kế hoạch và bước (G7-05), sai trạng thái (BR-01), quyền
// người nhận, ảnh kết quả (BR-02) khi kho lỗi, thông báo lỗi không chặn việc chính, job nhắc việc chạy định kỳ (G7-10).
package task_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/notification"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/task"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/access"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/auth"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpserver"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/idempotency"
)

var errFake = errors.New("lỗi giả")

type fakePlans struct {
	plans []api.PlanOption
	err   error
}

func (f fakePlans) MaterialPlans(context.Context, uuid.UUID, bool) ([]api.PlanOption, error) {
	return f.plans, f.err
}

type failingNotifier struct{ calls int }

func (f *failingNotifier) Create(context.Context, uuid.UUID, notification.Draft) (api.Notification, error) {
	f.calls++
	return api.Notification{}, errFake
}

// brokenStore là kho ảnh trả lỗi theo từng thao tác.
type brokenStore struct {
	put, get, exists error
}

func (b brokenStore) PresignPut(context.Context, string, time.Duration) (string, error) {
	return "https://kho.test/put", b.put
}

func (b brokenStore) PresignGet(context.Context, string, time.Duration) (string, error) {
	return "https://kho.test/get", b.get
}

func (b brokenStore) Exists(context.Context, string) (bool, error) { return false, b.exists }

// rewire dựng lại router và service trên cùng DB, đồng hồ, khóa ký token với phụ thuộc khác (kế hoạch, kho, thông báo).
func (e *env) rewire(d task.Deps) {
	e.t.Helper()
	clock := e.clock
	d.Pool, d.Now = e.pool, func() time.Time { return *clock }
	if d.Logger == nil {
		d.Logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	tokens, err := auth.NewTokens([]byte("khoa-ky-token-cho-test-du-32-ky-tu!!"), 15*time.Minute, 24*time.Hour)
	if err != nil {
		e.t.Fatal(err)
	}
	r := httpserver.NewRouter(httpserver.Options{Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})
	guard, idem := access.NewGuard(e.pool), idempotency.NewStore(e.pool).Require()
	th := task.New(d)
	th.Register(r, auth.RequireUser(tokens), task.Guards{
		View: guard.Require(shared.ModuleTask, shared.LevelView), Edit: guard.Require(shared.ModuleTask, shared.LevelEdit),
		MemberView: guard.RequireModuleMember(shared.ModuleTask, shared.LevelView),
		MemberEdit: guard.RequireModuleMember(shared.ModuleTask, shared.LevelEdit), Idempotency: idem,
	})
	e.router, e.svc = r, th.Service()
}

func taskPath(id uuid.UUID, action string) string {
	p := "/v1/tasks/" + id.String()
	if action != "" {
		p += "/" + action
	}
	return p
}

// G7-05: lựa chọn kế hoạch có nhãn "cây giống · mùa năm" và các bước; gắn việc với kế hoạch đã đóng hoặc bước không
// thuộc kế hoạch bị chặn; lỗi đọc kế hoạch trả lỗi máy chủ.
func TestPlanOptionsAndValidation(t *testing.T) {
	e := setup(t)
	planID, stepID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.rewire(task.Deps{Plans: fakePlans{plans: []api.PlanOption{{Id: planID, CropName: "Lúa", VarietyName: "ST25",
		SeasonKind: api.SeasonKindWinterSpring, SeasonYear: 2026,
		Steps: []api.PlanStepOption{{Id: stepID, Position: 2, Name: "Bón thúc"}}}}}, Storage: e.store})

	var opts api.TaskOptions
	e.ok(get("/v1/tasks/options", e.mA, htxA), http.StatusOK, &opts)
	if len(opts.Plans) != 1 || opts.Plans[0].Label != "Lúa ST25 · Đông Xuân 2026" || len(opts.Plans[0].Steps) != 1 ||
		opts.Plans[0].Steps[0].Id != stepID || opts.Plans[0].Steps[0].Position != 2 {
		t.Fatalf("lựa chọn kế hoạch = %+v", opts.Plans)
	}

	other := uuid.Must(uuid.NewV7())
	cases := []struct {
		name           string
		plan, step     *uuid.UUID
		field, message string
	}{
		{"bước không có kế hoạch", nil, &stepID, "planId", "Chọn kế hoạch của bước quy trình"},
		{"kế hoạch đã đóng", &other, nil, "planId", "Kế hoạch đã đóng hoặc không còn, chọn lại"},
		{"bước không thuộc kế hoạch", &planID, &other, "stepId", "Chọn bước quy trình của kế hoạch"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
			in.PlanId, in.StepId = tc.plan, tc.step
			if got := e.invalid(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in)); got[tc.field] != tc.message {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	// Kế hoạch và bước hợp lệ: chỉ còn lỗi tên việc.
	in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
	in.Title, in.PlanId, in.StepId = "", &planID, &stepID
	got := e.invalid(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in))
	if len(got) != 1 || got["title"] == "" {
		t.Fatalf("kế hoạch hợp lệ vẫn báo lỗi: %v", got)
	}

	e.rewire(task.Deps{Plans: fakePlans{err: errFake}, Storage: e.store})
	e.fail(get("/v1/tasks/options", e.mA, htxA), http.StatusInternalServerError, shared.CodeInternalError)
	in = e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
	in.PlanId = &planID
	e.fail(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in), http.StatusInternalServerError, shared.CodeInternalError)
}

// GiaoViecLoi: giới hạn độ dài, hạn, mức độ, loại kết quả; thiếu id; id trùng là xung đột.
func TestCreateFieldValidation(t *testing.T) {
	e := setup(t)
	cases := []struct {
		name, field string
		edit        func(in *api.TaskInput)
	}{
		{"tên quá dài", "title", func(in *api.TaskInput) { in.Title = strings.Repeat("a", 201) }},
		{"yêu cầu quá dài", "requirement", func(in *api.TaskInput) { in.Requirement = ptr(strings.Repeat("b", 501)) }},
		{"thiếu hạn", "dueOn", func(in *api.TaskInput) { in.DueOn.Time = time.Time{} }},
		{"mức độ sai", "priority", func(in *api.TaskInput) { in.Priority = "rat_gap" }},
		{"loại kết quả sai", "resultKind", func(in *api.TaskInput) { in.ResultKind = "video" }},
		{"thiếu id", "id", func(in *api.TaskInput) { in.Id = uuid.Nil }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
			tc.edit(&in)
			if got := e.invalid(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in)); got[tc.field] == "" {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
	e.create(e.mA, in)
	// Cùng id việc, khác Idempotency-Key: xung đột, không tạo việc thứ hai.
	e.fail(write(http.MethodPost, "/v1/tasks", e.mA, htxA, in), http.StatusConflict, shared.CodeConflict)
	if n := e.notes(workerA, api.NotificationTypeTaskAssigned); n != 1 {
		t.Fatalf("thông báo việc mới = %d", n)
	}
}

// Sửa việc: id không khớp, không có việc, tiến độ sai, việc đã Chờ duyệt (BR-01); giữ hạn cũ đã qua vẫn lưu được.
func TestUpdateErrors(t *testing.T) {
	e := setup(t)
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	upd := func() api.TaskInput {
		in := e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone)
		in.Id = tk.Id
		return in
	}
	mismatch := upd()
	mismatch.Id = uuid.Must(uuid.NewV7())
	if got := e.invalid(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, mismatch)); got["id"] == "" {
		t.Fatalf("id không khớp = %v", got)
	}
	missing := upd()
	missing.Id = uuid.Nil
	e.fail(write(http.MethodPut, taskPath(uuid.Must(uuid.NewV7()), ""), e.mA, htxA, missing), http.StatusNotFound, shared.CodeNotFound)
	bad := upd()
	bad.Progress = ptr(api.TaskProgress("nua_chung"))
	if got := e.invalid(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, bad)); got["progress"] == "" {
		t.Fatalf("tiến độ sai = %v", got)
	}
	// Hạn cũ đã qua: giữ nguyên thì lưu được, đổi sang ngày đã qua khác thì bị chặn.
	*e.clock = time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	var edited api.Task
	e.ok(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, upd()), http.StatusOK, &edited)
	if !edited.Overdue {
		t.Fatalf("việc quá hạn = %+v", edited)
	}
	past := upd()
	past.DueOn = d("2026-12-10")
	if got := e.invalid(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, past)); got["dueOn"] == "" {
		t.Fatalf("đổi hạn đã qua = %v", got)
	}
	e.act(e.wA, taskPath(tk.Id, "submit"), api.TaskResultInput{})
	e.fail(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, upd()), http.StatusConflict, shared.CodeTaskStatus)
}

// Hủy, duyệt: quyền người giao, sai trạng thái, quyết định và lý do không hợp lệ.
func TestCancelReviewErrors(t *testing.T) {
	e := setup(t)
	byManager := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	review := func(token string, id uuid.UUID, in api.TaskReviewInput) req {
		return write(http.MethodPost, taskPath(id, "review"), token, htxA, in)
	}
	e.fail(write(http.MethodPost, taskPath(uuid.Must(uuid.NewV7()), "cancel"), e.mA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, taskPath(byManager.Id, "cancel"), e.sA, htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	// Chưa Chờ duyệt thì không duyệt được.
	e.fail(review(e.mA, byManager.Id, api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove}), http.StatusConflict, shared.CodeTaskStatus)
	if got := e.invalid(review(e.mA, byManager.Id, api.TaskReviewInput{Decision: "bo_qua"})); got["decision"] == "" {
		t.Fatalf("quyết định sai = %v", got)
	}
	long := api.TaskReviewInput{Decision: api.TaskReviewDecisionRework, Reason: ptr(strings.Repeat("x", 501))}
	if got := e.invalid(review(e.mA, byManager.Id, long)); got["reason"] != "Lý do tối đa 500 ký tự" {
		t.Fatalf("lý do quá dài = %v", got)
	}
	e.act(e.wA, taskPath(byManager.Id, "submit"), api.TaskResultInput{})
	// Cán bộ HTX quyền Nhập không duyệt việc người khác giao.
	e.fail(review(e.sA, byManager.Id, api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove}), http.StatusForbidden, shared.CodeForbidden)
	e.fail(review(e.mA, uuid.Must(uuid.NewV7()), api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove}), http.StatusNotFound, shared.CodeNotFound)
	e.act(e.mA, taskPath(byManager.Id, "review"), api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove})
	// Đã duyệt: không hủy, không duyệt lại.
	e.fail(write(http.MethodPost, taskPath(byManager.Id, "cancel"), e.mA, htxA, nil), http.StatusConflict, shared.CodeTaskStatus)
	e.fail(review(e.mA, byManager.Id, api.TaskReviewInput{Decision: api.TaskReviewDecisionApprove}), http.StatusConflict, shared.CodeTaskStatus)

	// Hủy hai lần: lần hai sai trạng thái, người nhận chỉ được báo một lần.
	other := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	e.act(e.mA, taskPath(other.Id, "cancel"), nil)
	e.fail(write(http.MethodPost, taskPath(other.Id, "cancel"), e.mA, htxA, nil), http.StatusConflict, shared.CodeTaskStatus)
	if n := e.notes(workerA, api.NotificationTypeTaskCancelled); n != 1 {
		t.Fatalf("thông báo hủy = %d", n)
	}
}

// Người nhận: Đã nhận gửi lại không đổi gì; người có quyền module nhưng không phải người nhận bị chặn; gửi kết quả
// kiểm số liệu, ghi chú, loại Ghi số liệu; đã gửi thì không gửi lại.
func TestRecipientErrors(t *testing.T) {
	e := setup(t)
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNumber))
	e.act(e.wA, taskPath(tk.Id, "receive"), nil)
	again := e.act(e.wA, taskPath(tk.Id, "receive"), nil)
	received := 0
	for _, ev := range again.Events {
		if ev.Kind == api.TaskEventKindReceived {
			received++
		}
	}
	if again.Status != api.TaskStatusReceived || received != 1 {
		t.Fatalf("Đã nhận lần hai = %s, %d sự kiện", again.Status, received)
	}
	e.fail(write(http.MethodPost, taskPath(tk.Id, "receive"), e.sA, htxA, nil), http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, taskPath(tk.Id, "submit"), e.sA, htxA, api.TaskResultInput{Value: ptr("1")}), http.StatusForbidden, shared.CodeForbidden)
	e.fail(write(http.MethodPost, taskPath(uuid.Must(uuid.NewV7()), "receive"), e.wA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)

	cases := []struct {
		name, field string
		in          api.TaskResultInput
	}{
		{"số liệu quá dài", "value", api.TaskResultInput{Value: ptr(strings.Repeat("1", 201))}},
		{"ghi chú quá dài", "note", api.TaskResultInput{Note: ptr(strings.Repeat("n", 501))}},
		{"thiếu số liệu", "value", api.TaskResultInput{Note: ptr("Đã đo")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := e.invalid(write(http.MethodPost, taskPath(tk.Id, "submit"), e.wA, htxA, tc.in)); got[tc.field] == "" {
				t.Fatalf("lỗi form = %v", got)
			}
		})
	}
	sent := e.act(e.wA, taskPath(tk.Id, "submit"), api.TaskResultInput{Value: ptr("12 con/m²")})
	if sent.ResultValue == nil || *sent.ResultValue != "12 con/m²" {
		t.Fatalf("kết quả = %+v", sent)
	}
	e.fail(write(http.MethodPost, taskPath(tk.Id, "submit"), e.wA, htxA, api.TaskResultInput{Value: ptr("1")}), http.StatusConflict, shared.CodeTaskStatus)
	e.fail(write(http.MethodPost, taskPath(tk.Id, "receive"), e.wA, htxA, nil), http.StatusConflict, shared.CodeTaskStatus)
}

// BR-02: ảnh kết quả tối đa 5; khai báo lại cùng id không tạo thêm; id ảnh của việc khác là xung đột; người không liên
// quan không thấy ảnh; ảnh chưa lên kho thì không đánh dấu đã tải.
func TestPhotoErrors(t *testing.T) {
	e := setup(t)
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindPhoto))
	other := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindPhoto))
	addPhoto := func(taskID, photoID uuid.UUID) req {
		return write(http.MethodPost, taskPath(taskID, "photos"), e.wA, htxA, api.PhotoInput{Id: photoID})
	}
	if got := e.invalid(addPhoto(tk.Id, uuid.Nil)); got["id"] != "Thiếu id ảnh" {
		t.Fatalf("thiếu id ảnh = %v", got)
	}
	first := uuid.Must(uuid.NewV7())
	e.ok(addPhoto(tk.Id, first), http.StatusCreated, nil)
	e.ok(addPhoto(tk.Id, first), http.StatusCreated, nil) // gửi lại từ outbox
	e.fail(addPhoto(other.Id, first), http.StatusConflict, shared.CodeConflict)
	for range 4 {
		e.ok(addPhoto(tk.Id, uuid.Must(uuid.NewV7())), http.StatusCreated, nil)
	}
	if got := e.invalid(addPhoto(tk.Id, uuid.Must(uuid.NewV7()))); got["id"] != "Mỗi việc tối đa 5 ảnh" {
		t.Fatalf("ảnh thứ 6 = %v", got)
	}
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM task_photo WHERE task_id = $1`, tk.Id).Scan(&n); err != nil || n != 5 {
		t.Fatalf("số ảnh = %d, %v", n, err)
	}

	photoPath := func(id uuid.UUID, action string) string { return "/v1/task-photos/" + id.String() + "/" + action }
	e.fail(write(http.MethodPost, photoPath(uuid.Must(uuid.NewV7()), "upload-url"), e.wA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)
	// mateA không có quyền module và không phải người nhận: như không có ảnh.
	e.fail(write(http.MethodPost, photoPath(first, "upload-url"), e.tA, htxA, nil), http.StatusNotFound, shared.CodeNotFound)
	e.fail(write(http.MethodPost, photoPath(first, "uploaded"), e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
	if got := e.invalid(write(http.MethodPost, photoPath(first, "uploaded"), e.wA, htxA, nil)); got["id"] != "Ảnh chưa lên kho, vui lòng tải lại" {
		t.Fatalf("ảnh chưa lên kho = %v", got)
	}
	e.store.mu.Lock()
	e.store.objs["htx/"+htxA.String()+"/task/"+tk.Id.String()+"/"+first.String()+".jpg"] = true
	e.store.mu.Unlock()
	var ph api.TaskPhoto
	e.ok(write(http.MethodPost, photoPath(first, "uploaded"), e.wA, htxA, nil), http.StatusOK, &ph)
	// Đánh dấu lần hai trả ngay ảnh đã tải, không đổi thời điểm.
	e.ok(write(http.MethodPost, photoPath(first, "uploaded"), e.wA, htxA, nil), http.StatusOK, &ph)
	if !ph.Uploaded || ph.Url == nil {
		t.Fatalf("ảnh = %+v", ph)
	}

	// Ảnh đã lên kho: xin link tải lại (app mất phản hồi, gửi lại) vẫn được, ảnh giữ trạng thái đã lên kho. Link chỉ
	// ghi vào khóa tạm nên không thay được ảnh đang dùng (storage.PresignPut).
	var up api.TaskPhotoUpload
	e.ok(write(http.MethodPost, photoPath(first, "upload-url"), e.wA, htxA, nil), http.StatusOK, &up)
	if !up.Photo.Uploaded {
		t.Fatalf("xin link lại sau khi đã lên kho: %+v", up)
	}

	e.act(e.wA, taskPath(tk.Id, "submit"), api.TaskResultInput{})
	e.fail(addPhoto(tk.Id, uuid.Must(uuid.NewV7())), http.StatusConflict, shared.CodeTaskStatus)
}

// Kho ảnh chưa cấu hình hoặc lỗi: PHOTO_STORAGE_UNAVAILABLE, không lộ lỗi thô; khai báo ảnh vẫn được.
func TestPhotoStorageUnavailable(t *testing.T) {
	e := setup(t)
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindPhoto))
	photoID := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, taskPath(tk.Id, "photos"), e.wA, htxA, api.PhotoInput{Id: photoID}), http.StatusCreated, nil)
	upURL := func() req {
		return write(http.MethodPost, "/v1/task-photos/"+photoID.String()+"/upload-url", e.wA, htxA, nil)
	}
	uploaded := func() req {
		return write(http.MethodPost, "/v1/task-photos/"+photoID.String()+"/uploaded", e.wA, htxA, nil)
	}
	cases := []struct {
		name  string
		store task.Storage
		reqs  []func() req
	}{
		{"chưa cấu hình kho", nil, []func() req{upURL, uploaded}},
		{"lỗi ký URL tải lên", brokenStore{put: errFake}, []func() req{upURL}},
		{"lỗi kiểm ảnh trên kho", brokenStore{exists: errFake}, []func() req{uploaded}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.rewire(task.Deps{Plans: fakePlans{}, Storage: tc.store})
			for _, q := range tc.reqs {
				e.fail(q(), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
			}
		})
	}
	// Ảnh đã lên kho nhưng ký URL xem lỗi: xem việc báo kho ảnh lỗi; không có kho thì trả ảnh không URL.
	if _, err := e.pool.Exec(context.Background(), `UPDATE task_photo SET uploaded_at = now() WHERE id = $1`, photoID); err != nil {
		t.Fatal(err)
	}
	e.rewire(task.Deps{Plans: fakePlans{}, Storage: brokenStore{get: errFake}})
	e.fail(get(taskPath(tk.Id, ""), e.wA, htxA), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
	e.rewire(task.Deps{Plans: fakePlans{}})
	var view api.Task
	e.ok(get(taskPath(tk.Id, ""), e.wA, htxA), http.StatusOK, &view)
	if len(view.Photos) != 1 || !view.Photos[0].Uploaded || view.Photos[0].Url != nil {
		t.Fatalf("ảnh khi chưa có kho = %+v", view.Photos)
	}
}

// Thông báo lỗi hoặc chưa cấu hình không chặn việc chính (việc đã lưu); lỗi chỉ ghi log.
func TestNotifyFailureDoesNotBlock(t *testing.T) {
	e := setup(t)
	bad := &failingNotifier{}
	e.rewire(task.Deps{Plans: fakePlans{}, Storage: e.store, Notify: bad})
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	if tk.Status != api.TaskStatusNew || bad.calls != 1 {
		t.Fatalf("việc = %+v, gọi thông báo %d lần", tk, bad.calls)
	}
	e.rewire(task.Deps{Plans: fakePlans{}, Storage: e.store})
	cancelled := e.act(e.mA, taskPath(tk.Id, "cancel"), nil)
	if cancelled.Status != api.TaskStatusCancelled || e.notes(workerA, api.NotificationTypeTaskCancelled) != 0 {
		t.Fatalf("hủy khi không có thông báo = %+v", cancelled)
	}
	if task.New(task.Deps{Pool: e.pool}).Service() == nil {
		t.Fatal("New với Now, Logger mặc định")
	}
}

// Route đọc: tab không hợp lệ, id sai dạng là không tìm thấy, tìm theo tên; "Việc của bạn" đếm việc quá hạn riêng.
func TestReadRoutes(t *testing.T) {
	e := setup(t)
	e.create(e.mA, e.input(ptr(workerA), "2026-12-08", api.TaskResultKindNone))
	e.create(e.mA, e.input(ptr(workerA), "2026-12-20", api.TaskResultKindNone))
	if got := e.invalid(get("/v1/tasks?tab=khong_co", e.mA, htxA)); got["tab"] == "" {
		t.Fatalf("tab sai = %v", got)
	}
	e.fail(get("/v1/tasks/khong-phai-uuid", e.mA, htxA), http.StatusNotFound, shared.CodeNotFound)
	var list api.TaskList
	e.ok(get("/v1/tasks?q=c%C3%A1n%20b%E1%BB%99%20l%C3%A0m", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 2 {
		t.Fatalf("tìm theo người nhận = %+v", list)
	}
	e.ok(get("/v1/tasks?q=khongco", e.mA, htxA), http.StatusOK, &list)
	if len(list.Items) != 0 || list.Counts.Active != 0 {
		t.Fatalf("tìm không thấy = %+v", list)
	}
	*e.clock = time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	var mine api.TaskList
	e.ok(get("/v1/tasks/mine", e.wA, htxA), http.StatusOK, &mine)
	if len(mine.Items) != 2 || mine.Counts.Overdue != 1 || mine.Counts.Active != 1 {
		t.Fatalf("việc của bạn = %+v", mine)
	}
}

// G7-10: trước 07:00 chưa nhắc trước hạn; từ 07:00 nhắc một lần. Đổi hạn thì được nhắc lại theo hạn mới.
func TestRemindFromSeven(t *testing.T) {
	e := setup(t)
	*e.clock = time.Date(2026, 12, 7, 23, 30, 0, 0, time.UTC) // 06:30 ngày 08/12 giờ VN
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindNone))
	ctx := context.Background()
	if err := e.svc.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.notes(workerA, api.NotificationTypeTaskDue); n != 0 {
		t.Fatalf("nhắc trước 07:00 = %d", n)
	}
	*e.clock = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC) // 07:00
	for range 2 {
		if err := e.svc.Reminders(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := e.notes(workerA, api.NotificationTypeTaskDue); n != 1 {
		t.Fatalf("nhắc từ 07:00 = %d", n)
	}
	// Đổi hạn sang ngày khác rồi lại về ngày mai: mốc nhắc được xóa, nhắc lại một lần.
	upd := e.input(ptr(workerA), "2026-12-15", api.TaskResultKindNone)
	upd.Id = tk.Id
	e.ok(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, upd), http.StatusOK, nil)
	upd.DueOn = d("2026-12-09")
	e.ok(write(http.MethodPut, taskPath(tk.Id, ""), e.mA, htxA, upd), http.StatusOK, nil)
	if err := e.svc.Reminders(ctx); err != nil {
		t.Fatal(err)
	}
	if n := e.notes(workerA, api.NotificationTypeTaskDue); n != 2 {
		t.Fatalf("nhắc sau đổi hạn = %d", n)
	}
	// Lỗi đọc DB được trả ra.
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := e.svc.Reminders(cancelled); err == nil {
		t.Fatal("Reminders với ctx đã hủy: muốn lỗi")
	}
}

// remindStub đếm số lần chạy; lần thứ stopAt hủy ctx.
type remindStub struct {
	task.Service
	calls, stopAt int
	cancel        context.CancelFunc
}

func (r *remindStub) Reminders(context.Context) error {
	r.calls++
	if r.calls == r.stopAt {
		r.cancel()
	}
	return errFake
}

// RunReminders chạy ngay, lặp theo chu kỳ, báo lỗi qua onErr; ctx hủy thì dừng và không báo lỗi do hủy.
func TestRunReminders(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	stub := &remindStub{stopAt: 3, cancel: cancel}
	var errs []error
	done := make(chan struct{})
	go func() {
		defer close(done)
		task.RunReminders(ctx, stub, time.Millisecond, func(err error) { errs = append(errs, err) })
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("RunReminders không dừng khi ctx hủy")
	}
	if stub.calls != 3 || len(errs) != 2 || !errors.Is(errs[0], errFake) {
		t.Fatalf("chạy %d lần, lỗi %v", stub.calls, errs)
	}
}

// Chỉ người khai báo ảnh được tải tệp: quyền Xem hay Nhập module Công việc xem được ảnh của người khác, không ghi được.
func TestPhotoUploadOnlyByOwner(t *testing.T) {
	e := setup(t)
	if _, err := e.pool.Exec(context.Background(), `
INSERT INTO user_permission (membership_id, module, level)
SELECT id, 'task', 'view' FROM membership WHERE htx_id = $1 AND user_id = $2`, htxA, mateA); err != nil {
		t.Fatal(err)
	}
	tk := e.create(e.mA, e.input(ptr(workerA), "2026-12-09", api.TaskResultKindPhoto))
	id := uuid.Must(uuid.NewV7())
	e.ok(write(http.MethodPost, taskPath(tk.Id, "photos"), e.wA, htxA, api.PhotoInput{Id: id}), http.StatusCreated, nil)
	var seen api.Task
	e.ok(get("/v1/tasks/"+tk.Id.String(), e.tA, htxA), http.StatusOK, &seen)
	if len(seen.Photos) != 1 || seen.Photos[0].Id != id {
		t.Fatalf("người xem thấy ảnh = %+v", seen.Photos)
	}
	for name, token := range map[string]string{"quyền Xem": e.tA, "quyền Nhập": e.sA, "Quản lý": e.mA} {
		for _, action := range []string{"upload-url", "uploaded"} {
			t.Log(name, action)
			e.fail(write(http.MethodPost, "/v1/task-photos/"+id.String()+"/"+action, token, htxA, nil), http.StatusForbidden, shared.CodeForbidden)
		}
	}
	e.ok(write(http.MethodPost, "/v1/task-photos/"+id.String()+"/upload-url", e.wA, htxA, nil), http.StatusOK, nil)
}
