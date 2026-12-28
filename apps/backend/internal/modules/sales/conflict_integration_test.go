//go:build integration

// Hai người cùng ghi một bước phiếu thu gom hoặc một cuộn mẫu (BRD "Làm việc khi mất mạng"): giữ bản nhận trước, người
// gửi sau biết ai ghi, lúc nào.
package sales_test

import (
	"encoding/json"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// editedByOther gửi q, muốn 409 EDITED_BY_OTHER, trả details.
func (e *env) editedByOther(q req) api.EditedByOther {
	e.t.Helper()
	r := e.send(q)
	var b struct {
		Code    shared.ErrorCode  `json:"code"`
		Details api.EditedByOther `json:"details"`
	}
	if err := json.Unmarshal(r.body, &b); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
	if r.code != http.StatusConflict || b.Code != shared.CodeEditedByOther {
		e.t.Fatalf("%s %s: %d %s, muốn 409 EDITED_BY_OTHER: %s", q.method, q.path, r.code, b.Code, r.body)
	}
	return b.Details
}

func (e *env) stepBy(token string, ticket uuid.UUID, no string, in api.StepConfirmInput) req {
	return write(http.MethodPost, "/v1/sales/collections/"+ticket.String()+"/steps/"+no, token, htxA, in)
}

func weigh(token string, htx, batch uuid.UUID, roll int, kg string) req {
	id := uuid.Must(uuid.NewV7())
	return write(http.MethodPost, "/v1/sales/weigh-batches/"+batch.String()+"/samples", token, htx,
		api.WeighSampleInput{Id: id, RollNo: roll, WeightKg: kg, Tight: true, Photo: &api.PhotoInput{Id: id}})
}

func (e *env) returnBatch(id uuid.UUID) {
	e.t.Helper()
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultReturned, Note: ptr("Cân lại")}), http.StatusOK, nil)
}

func (e *env) batch(id uuid.UUID) api.WeighBatch {
	e.t.Helper()
	var b api.WeighBatch
	e.ok(get("/v1/sales/weigh-batches/"+id.String(), e.sA, htxA), http.StatusOK, &b)
	return b
}

// weightOf là số kg đang lưu của cuộn roll, rỗng khi chưa cân.
func weightOf(b api.WeighBatch, roll int) string {
	for _, s := range b.Samples {
		if s.RollNo == roll {
			return s.WeightKg
		}
	}
	return ""
}

func TestCollectionStepConfirmedByOther(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	first := e.stepBy(e.mA, tk.Id, "1", api.StepConfirmInput{DoneOn: d("2026-12-07")})
	e.ok(first, http.StatusOK, nil)

	*e.clock = now.Add(time.Hour)
	late := e.stepBy(e.sA, tk.Id, "1", api.StepConfirmInput{DoneOn: d("2026-12-08")})
	got := e.editedByOther(late)
	if got.Entity != api.EditedByOtherEntityCollectionStep || got.EntityId != tk.Id || got.StepNo == nil || *got.StepNo != 1 ||
		got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(now) || got.Deleted {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	// Gửi lại đúng Idempotency-Key của lần đã lưu: kết quả cũ, không phải xung đột.
	e.ok(first, http.StatusOK, nil)
	var after api.CollectionTicket
	e.ok(get("/v1/sales/collections/"+tk.Id.String(), e.sA, htxA), http.StatusOK, &after)
	if after.Steps[0].DoneOn.Format(time.DateOnly) != "2026-12-07" || *after.Steps[0].DoneByName != "Quản lý A" {
		t.Errorf("bản máy chủ bị đổi: %+v", after.Steps[0])
	}
	// HTX khác không dò được phiếu qua lỗi xung đột.
	e.fail(write(http.MethodPost, "/v1/sales/collections/"+tk.Id.String()+"/steps/1", e.mB, htxB, api.StepConfirmInput{DoneOn: d("2026-12-08")}),
		http.StatusNotFound, shared.CodeNotFound)
}

// Nhập kho: hai người gửi cùng lúc với số cuộn khác nhau thì đúng một người ghi được; cùng một người gửi số khác thì
// báo lỗi ở ô số cuộn, không bỏ số mới mà không báo.
func TestStockStepKeepsFirst(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	for i := 1; i <= 3; i++ {
		e.sample(b.Id, i, "20", true)
	}
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+b.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultPassed}), http.StatusOK, nil)

	in := func(n int) api.StepConfirmInput {
		return api.StepConfirmInput{DoneOn: d("2026-12-08"), ReceivedRolls: &n}
	}
	reqs := []req{e.stepBy(e.sA, tk.Id, "6", in(590)), e.stepBy(e.mA, tk.Id, "6", in(580))}
	res := make([]resp, len(reqs))
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res[i] = e.send(reqs[i])
		}()
	}
	wg.Wait()
	winner := 0
	if res[1].code == http.StatusOK {
		winner = 1
	}
	if res[winner].code != http.StatusOK || res[1-winner].code != http.StatusConflict {
		t.Fatalf("hai người nhập kho cùng lúc: %d %s, %d %s", res[0].code, res[0].body, res[1].code, res[1].body)
	}
	e.editedByOther(reqs[1-winner])
	want, token := []int{590, 580}[winner], []string{e.sA, e.mA}[winner]
	if n := e.count(`SELECT received_rolls FROM collection_ticket WHERE id = $1`, tk.Id); n != want {
		t.Errorf("số cuộn nhập kho: %d, muốn %d", n, want)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'collection.step' AND entity_id = $1 AND after->>'step' = '6'`, tk.Id); n != 1 {
		t.Errorf("audit_log nhập kho: %d", n)
	}
	e.ok(e.stepBy(token, tk.Id, "6", in(want)), http.StatusOK, nil)
	if e.invalid(e.stepBy(token, tk.Id, "6", in(want+1)))["receivedRolls"] == "" {
		t.Error("nhập lại số cuộn khác mà không báo")
	}
}

func TestWeighSampleByOther(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)

	first := weigh(e.mA, htxA, b.Id, 10, "20")
	e.ok(first, http.StatusCreated, nil)
	*e.clock = now.Add(time.Hour)
	got := e.editedByOther(weigh(e.sA, htxA, b.Id, 10, "14"))
	if got.Entity != api.EditedByOtherEntityWeighSample || got.EntityId != e.batch(b.Id).Samples[0].Id || got.RollNo == nil || *got.RollNo != 10 ||
		got.UpdatedByName == nil || *got.UpdatedByName != "Quản lý A" || !got.UpdatedAt.Equal(now) {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	e.ok(first, http.StatusCreated, nil) // cùng Idempotency-Key
	if w := weightOf(e.batch(b.Id), 10); w != "20" {
		t.Errorf("cuộn 10 bị ghi đè: %s", w)
	}
	// Chính người cân tự cân lại khi lô còn Nháp: thay.
	e.ok(weigh(e.mA, htxA, b.Id, 10, "21"), http.StatusCreated, nil)
	if w := weightOf(e.batch(b.Id), 10); w != "21" {
		t.Errorf("tự cân lại: %s", w)
	}
	e.fail(weigh(e.mB, htxB, b.Id, 10, "20"), http.StatusNotFound, shared.CodeNotFound)

	// Lô đã đủ cuộn: cuộn người khác đã cân thì báo ai cân, cuộn khác thì báo lô đã đủ.
	e.ok(weigh(e.mA, htxA, b.Id, 20, "20"), http.StatusCreated, nil)
	e.ok(weigh(e.mA, htxA, b.Id, 30, "20"), http.StatusCreated, nil)
	e.editedByOther(weigh(e.sA, htxA, b.Id, 20, "20"))
	e.fail(weigh(e.sA, htxA, b.Id, 40, "20"), http.StatusConflict, shared.CodeWeighBatchFull)

	// Trả lại để sửa: người khác cân lại được cuộn đã cân trước lúc trả lại.
	*e.clock = now.Add(2 * time.Hour)
	e.returnBatch(b.Id)
	*e.clock = now.Add(3 * time.Hour)
	e.ok(weigh(e.sA, htxA, b.Id, 10, "19"), http.StatusCreated, nil)
	if w := weightOf(e.batch(b.Id), 10); w != "19" {
		t.Errorf("cân lại sau khi trả lại: %s", w)
	}
	// Cuộn vừa cân lại (sau lần trả lại) thì người kia không ghi đè được nữa.
	e.editedByOther(weigh(e.mA, htxA, b.Id, 10, "22"))
	// Lô đã lại đủ cuộn: cuộn người kia cân từ trước lần trả lại không phải xung đột, chỉ là lô không nhận thêm.
	e.fail(weigh(e.sA, htxA, b.Id, 20, "19"), http.StatusConflict, shared.CodeWeighBatchFull)
}

// Hai người cân cùng một cuộn cùng lúc: đúng một kết quả được giữ.
func TestWeighSameRollTogether(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	reqs := []req{weigh(e.sA, htxA, b.Id, 10, "20"), weigh(e.mA, htxA, b.Id, 10, "21")}
	codes := make([]int, len(reqs))
	var wg sync.WaitGroup
	for i := range reqs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.send(reqs[i]).code
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusCreated+http.StatusConflict {
		t.Fatalf("mã trả về: %v", codes)
	}
	want := "20"
	if codes[1] == http.StatusCreated {
		want = "21"
	}
	if got := e.batch(b.Id); len(got.Samples) != 1 || got.Samples[0].WeightKg != want {
		t.Errorf("cuộn đang giữ: %+v, muốn %s", got.Samples, want)
	}
}

// Cuộn cân lúc mất mạng trước khi lô bị trả lại, gửi lên sau đó: không phải cân lại theo yêu cầu của Quản lý, nên không
// thay số cân đang giữ và không đẩy lô sang Chờ duyệt.
func TestWeighBeforeReturnIsRejected(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	e.ok(weigh(e.mA, htxA, b.Id, 10, "20"), http.StatusCreated, nil)
	e.ok(weigh(e.mA, htxA, b.Id, 20, "20"), http.StatusCreated, nil)
	e.ok(weigh(e.sA, htxA, b.Id, 30, "20"), http.StatusCreated, nil)
	returned := now.Add(2 * time.Hour)
	*e.clock = returned
	e.returnBatch(b.Id)
	*e.clock = now.Add(3 * time.Hour)

	takenAt := func(roll int, kg string, at time.Time) req {
		id := uuid.Must(uuid.NewV7())
		return write(http.MethodPost, "/v1/sales/weigh-batches/"+b.Id.String()+"/samples", e.sA, htxA,
			api.WeighSampleInput{Id: id, RollNo: roll, WeightKg: kg, Tight: true, Photo: &api.PhotoInput{Id: id, TakenAt: &at}})
	}
	before := returned.Add(-time.Minute)
	if got := e.editedByOther(takenAt(10, "14", before)); got.RollNo == nil || *got.RollNo != 10 {
		t.Errorf("chi tiết xung đột: %+v", got)
	}
	// Cuộn của chính mình, hay cuộn chưa ai cân: báo cân trước lúc trả lại.
	for _, roll := range []int{30, 40} {
		if e.invalid(takenAt(roll, "14", before))["rollNo"] == "" {
			t.Errorf("cuộn %d cân trước lúc trả lại mà không báo", roll)
		}
	}
	if got := e.batch(b.Id); got.Status != api.WeighBatchStatusDraft || len(got.Samples) != 3 || weightOf(got, 10) != "20" || weightOf(got, 30) != "20" {
		t.Errorf("lô bị đổi: %+v", got)
	}
	e.ok(takenAt(10, "19", returned.Add(time.Minute)), http.StatusCreated, nil)
	if got := e.batch(b.Id); got.Status != api.WeighBatchStatusWaitingReview || weightOf(got, 10) != "19" {
		t.Errorf("cân lại sau khi trả lại: %+v", got)
	}
}

// Đồng hồ điện thoại chạy lệch: phân biệt lần cân cũ và cân lại bằng mốc của lô mà app đang hiện, không bằng giờ chụp.
func TestReweighIgnoresPhoneClock(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	for _, roll := range []int{10, 20, 30} {
		e.ok(weigh(e.sA, htxA, b.Id, roll, "20"), http.StatusCreated, nil)
	}
	seenBefore := e.batch(b.Id).UpdatedAt
	returned := now.Add(2 * time.Hour)
	*e.clock = returned
	e.returnBatch(b.Id)
	*e.clock = now.Add(3 * time.Hour)
	seenAfter := e.batch(b.Id).UpdatedAt

	send := func(kg string, base, taken time.Time) req {
		id := uuid.Must(uuid.NewV7())
		return write(http.MethodPost, "/v1/sales/weigh-batches/"+b.Id.String()+"/samples", e.sA, htxA, api.WeighSampleInput{
			Id: id, RollNo: 10, WeightKg: kg, Tight: true, BaseUpdatedAt: &base, Photo: &api.PhotoInput{Id: id, TakenAt: &taken}})
	}
	// Điện thoại chạy nhanh: lần cân cũ có giờ chụp sau lúc trả lại, vẫn không nhận.
	if e.invalid(send("14", seenBefore, returned.Add(time.Hour)))["rollNo"] == "" {
		t.Error("nhận lần cân cũ của điện thoại chạy nhanh")
	}
	// Điện thoại chạy chậm: cân lại thật có giờ chụp trước lúc trả lại, vẫn nhận.
	e.ok(send("19", seenAfter, returned.Add(-time.Hour)), http.StatusCreated, nil)
	if got := e.batch(b.Id); weightOf(got, 10) != "19" {
		t.Errorf("cân lại: %+v", got)
	}
}
