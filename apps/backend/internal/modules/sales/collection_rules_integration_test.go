//go:build integration

// Test e2e bổ sung FN-23, FN-24 (BRD v1.8): kiểm form phiếu thu gom, xác nhận bước, phiếu cân, cuộn mẫu, ảnh hiện
// trường và ảnh cuộn mẫu lên kho, biến động giá; cách ly dữ liệu giữa các HTX.
package sales_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

// setObject đánh dấu tệp đã lên kho (app đã PUT theo link có hạn).
func (f *fakeStore) setObject(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objs[key] = true
}

func (f *fakeStore) setGetDown(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.getDown = v
}

func (f *fakeStore) setExistsDown(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.existsDown = v
}

func (e *env) newBatch(tickets ...uuid.UUID) api.WeighBatch {
	e.t.Helper()
	var b api.WeighBatch
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches", e.sA, htxA, api.WeighBatchInput{Id: uuid.Must(uuid.NewV7()), CollectionPoint: "Bến Ấp 3",
		TicketIds: tickets}), http.StatusCreated, &b)
	return b
}

// Ngoại lệ phiếu thu gom và xác nhận bước (B2, B3).
func TestCollectionRules(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	valid := func() api.CollectionInput {
		return api.CollectionInput{Id: uuid.Must(uuid.NewV7()), PlanId: e.plan.Plan.Id, StaffId: e.worker.Id, ExpectedRolls: 10,
			AppointmentOn: d("2026-12-10"), Vehicle: api.CollectionVehicleHtx}
	}
	for _, c := range []struct {
		name, field, want string
		edit              func(in *api.CollectionInput)
	}{
		{"số cuộn bằng 0", "expectedRolls", "Nhập số cuộn dự kiến", func(in *api.CollectionInput) { in.ExpectedRolls = 0 }},
		{"xe không hợp lệ", "vehicle", "Chọn xe thu gom", func(in *api.CollectionInput) { in.Vehicle = "xe-bo" }},
		{"thiếu id", "id", "Thiếu id phiếu", func(in *api.CollectionInput) { in.Id = uuid.Nil }},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := valid()
			c.edit(&in)
			if got := e.invalid(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, in))[c.field]; got != c.want {
				t.Errorf("ô %s: %q, muốn %q", c.field, got, c.want)
			}
		})
	}
	in := valid()
	var tk api.CollectionTicket
	e.ok(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, in), http.StatusCreated, &tk)
	// Cùng id, khác Idempotency-Key: xung đột.
	e.fail(write(http.MethodPost, "/v1/sales/collections", e.sA, htxA, in), http.StatusConflict, shared.CodeConflict)

	// Số bước không hợp lệ: không có; bước Cân mẫu không tự xác nhận.
	for _, no := range []string{"0", "7", "abc"} {
		e.fail(write(http.MethodPost, "/v1/sales/collections/"+tk.Id.String()+"/steps/"+no, e.sA, htxA, api.StepConfirmInput{DoneOn: d("2026-12-08")}),
			http.StatusNotFound, shared.CodeNotFound)
	}
	if got := e.invalid(e.step(tk.Id, 5, api.StepConfirmInput{DoneOn: d("2026-12-08")}))["no"]; got != "Bước Cân mẫu tự Xong khi lô được duyệt Đạt" {
		t.Errorf("bước Cân mẫu: %q", got)
	}
	for _, c := range []struct {
		name, field, want string
		in                api.StepConfirmInput
	}{
		{"thiếu ngày", "doneOn", "Chọn ngày làm", api.StepConfirmInput{}},
		{"ngày sau hôm nay", "doneOn", "Ngày làm không được sau hôm nay", api.StepConfirmInput{DoneOn: d("2026-12-09")}},
		{"thiếu kinh độ", "lat", "Vị trí GPS không hợp lệ", api.StepConfirmInput{DoneOn: d("2026-12-08"), Lat: ptr("10.5")}},
		{"vĩ độ ngoài khoảng", "lat", "Vị trí GPS không hợp lệ", api.StepConfirmInput{DoneOn: d("2026-12-08"), Lat: ptr("91"), Lng: ptr("105")}},
		{"kinh độ không phải số", "lat", "Vị trí GPS không hợp lệ", api.StepConfirmInput{DoneOn: d("2026-12-08"), Lat: ptr("10"), Lng: ptr("đông")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := e.invalid(e.step(tk.Id, 1, c.in))[c.field]; got != c.want {
				t.Errorf("ô %s: %q, muốn %q", c.field, got, c.want)
			}
		})
	}
	// Xác nhận lại bước đã Xong: không đổi người làm, ngày làm.
	e.ok(e.step(tk.Id, 1, api.StepConfirmInput{DoneOn: d("2026-12-07")}), http.StatusOK, &tk)
	e.ok(e.step(tk.Id, 1, api.StepConfirmInput{DoneOn: d("2026-12-08")}), http.StatusOK, &tk)
	if tk.DoneCount != 1 || tk.Steps[0].DoneOn == nil || tk.Steps[0].DoneOn.Format("2006-01-02") != "2026-12-07" || tk.Steps[0].Lat != nil {
		t.Errorf("xác nhận lại bước 1: %+v", tk.Steps[0])
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'collection.step' AND entity_id = $1`, tk.Id); n != 1 {
		t.Errorf("audit_log bước: %d", n)
	}

	// Lô Không đạt: phiếu Kết thúc, không xác nhận thêm bước nào.
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	for i, kg := range []string{"12", "13", "30"} {
		e.sample(b.Id, i+1, kg, false)
	}
	e.ok(write(http.MethodPost, "/v1/sales/weigh-batches/"+b.Id.String()+"/review", e.mA, htxA,
		api.WeighReviewInput{Result: api.WeighReviewInputResultFailed, Note: ptr("Rơm ướt")}), http.StatusOK, nil)
	e.fail(e.step(tk.Id, 2, api.StepConfirmInput{DoneOn: d("2026-12-08")}), http.StatusConflict, shared.CodeConflict)

	// Danh sách theo tab, tìm theo tên thành viên.
	tk2 := e.createTicket(50)
	var list api.CollectionList
	for tab, want := range map[string]int{"waiting_weigh": 1, "waiting_review": 0, "ended": 1, "done": 1} {
		e.ok(get("/v1/sales/collections?tab="+tab, e.sA, htxA), http.StatusOK, &list)
		if len(list.Items) != want || list.Counts.All != 2 {
			t.Errorf("tab %s: %d phiếu, muốn %d (%+v)", tab, len(list.Items), want, list.Counts)
		}
	}
	e.ok(get("/v1/sales/collections?q=Thử&tab=waiting_weigh", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 1 || list.Items[0].Id != tk2.Id || list.Total != 1 {
		t.Errorf("tìm phiếu: %+v", list.Items)
	}
	e.ok(get("/v1/sales/collections?q=không-có", e.sA, htxA), http.StatusOK, &list)
	if len(list.Items) != 0 || list.Counts.All != 0 {
		t.Errorf("tìm không có: %+v", list)
	}
	// Cách ly: HTX B không thấy phiếu của HTX A.
	e.fail(get("/v1/sales/collections/"+tk2.Id.String(), e.mB, htxB), http.StatusNotFound, shared.CodeNotFound)
}

// Ngoại lệ phiếu cân và cuộn mẫu (B4), duyệt lô (B5).
func TestWeighRules(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	waiting := e.createTicket(100) // chưa gom cuộn: chưa cân được
	batchIn := func(edit func(in *api.WeighBatchInput)) api.WeighBatchInput {
		in := api.WeighBatchInput{Id: uuid.Must(uuid.NewV7()), CollectionPoint: "Bến Ấp 3", TicketIds: []uuid.UUID{tk.Id}}
		edit(&in)
		return in
	}
	for _, c := range []struct {
		name, field, want string
		edit              func(in *api.WeighBatchInput)
	}{
		{"thiếu điểm tập kết", "collectionPoint", "Nhập điểm tập kết", func(in *api.WeighBatchInput) { in.CollectionPoint = " " }},
		{"điểm tập kết quá dài", "collectionPoint", "Điểm tập kết tối đa 200 ký tự", func(in *api.WeighBatchInput) { in.CollectionPoint = strings.Repeat("đ", 201) }},
		{"chưa chọn phiếu", "ticketIds", "Chọn phiếu thu gom", func(in *api.WeighBatchInput) { in.TicketIds = nil }},
		{"thiếu id", "id", "Thiếu id phiếu cân", func(in *api.WeighBatchInput) { in.Id = uuid.Nil }},
		{"phiếu chưa gom cuộn", "ticketIds", "Chỉ chọn phiếu đã gom cuộn về điểm tập kết, đang chờ cân",
			func(in *api.WeighBatchInput) { in.TicketIds = []uuid.UUID{waiting.Id} }},
		{"chọn trùng phiếu", "ticketIds", "Chỉ chọn phiếu đã gom cuộn về điểm tập kết, đang chờ cân",
			func(in *api.WeighBatchInput) { in.TicketIds = []uuid.UUID{tk.Id, tk.Id} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := e.invalid(write(http.MethodPost, "/v1/sales/weigh-batches", e.sA, htxA, batchIn(c.edit)))[c.field]; got != c.want {
				t.Errorf("ô %s: %q, muốn %q", c.field, got, c.want)
			}
		})
	}
	b := e.newBatch(tk.Id)
	// Trùng id phiếu cân với phiếu khác đang chờ cân: xung đột.
	e.gathered(waiting.Id)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches", e.sA, htxA, batchIn(func(in *api.WeighBatchInput) {
		in.Id, in.TicketIds = b.Id, []uuid.UUID{waiting.Id}
	})), http.StatusConflict, shared.CodeConflict)

	samplePath := "/v1/sales/weigh-batches/" + b.Id.String() + "/samples"
	sampleIn := func(roll int, kg string) api.WeighSampleInput {
		id := uuid.Must(uuid.NewV7())
		return api.WeighSampleInput{Id: id, RollNo: roll, WeightKg: kg, Tight: true, Photo: &api.PhotoInput{Id: id}}
	}
	for _, c := range []struct {
		name, field, want string
		in                api.WeighSampleInput
	}{
		{"thiếu id", "id", "Thiếu id cuộn mẫu", func() api.WeighSampleInput { in := sampleIn(1, "20"); in.Id = uuid.Nil; return in }()},
		{"khối lượng hai số lẻ", "weightKg", "Nhập khối lượng cân thực tế, lẻ 0,1 kg", sampleIn(1, "20.55")},
		{"khối lượng 0", "weightKg", "Nhập khối lượng cân thực tế, lẻ 0,1 kg", sampleIn(1, "0")},
		{"số cuộn 0", "rollNo", "Số cuộn từ 1 đến 600", sampleIn(0, "20")},
		{"số cuộn vượt tổng", "rollNo", "Số cuộn từ 1 đến 600", sampleIn(601, "20")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := e.invalid(write(http.MethodPost, samplePath, e.sA, htxA, c.in))[c.field]; got != c.want {
				t.Errorf("ô %s: %q, muốn %q", c.field, got, c.want)
			}
		})
	}
	// Gửi lại cùng cuộn mẫu (mất mạng, khác key): không ghi trùng.
	first := sampleIn(10, "20")
	e.ok(write(http.MethodPost, samplePath, e.sA, htxA, first), http.StatusCreated, nil)
	var got api.WeighBatch
	e.ok(write(http.MethodPost, samplePath, e.sA, htxA, first), http.StatusCreated, &got)
	if len(got.Samples) != 1 || got.Samples[0].Id != first.Id {
		t.Fatalf("gửi lại cuộn mẫu: %+v", got.Samples)
	}
	// Id cuộn mẫu đã thuộc lô khác: xung đột.
	other := e.newBatch(waiting.Id)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+other.Id.String()+"/samples", e.sA, htxA, first), http.StatusConflict, shared.CodeConflict)
	e.sample(b.Id, 20, "21", true)
	e.sample(b.Id, 30, "19", true)
	// Lô đã Chờ duyệt: không cân thêm.
	e.fail(write(http.MethodPost, samplePath, e.sA, htxA, sampleIn(40, "20")), http.StatusConflict, shared.CodeWeighBatchFull)

	reviewPath := "/v1/sales/weigh-batches/" + b.Id.String() + "/review"
	if got := e.invalid(write(http.MethodPost, reviewPath, e.mA, htxA, api.WeighReviewInput{Result: "ok"}))["result"]; got != "Chọn kết quả lô" {
		t.Errorf("kết quả không hợp lệ: %q", got)
	}
	if got := e.invalid(write(http.MethodPost, reviewPath, e.mA, htxA, api.WeighReviewInput{Result: api.WeighReviewInputResultPassed,
		Note: ptr(strings.Repeat("y", 1001))}))["note"]; got != "Ý kiến tối đa 1000 ký tự" {
		t.Errorf("ý kiến quá dài: %q", got)
	}
	e.ok(write(http.MethodPost, reviewPath, e.mA, htxA, api.WeighReviewInput{Result: api.WeighReviewInputResultPassed}), http.StatusOK, &got)
	if got.Status != api.WeighBatchStatusPassed || got.ReviewedByName == nil || *got.ReviewedByName != "Quản lý A" || got.PassedCount != 3 {
		t.Fatalf("duyệt Đạt: %+v", got)
	}
	// Đã duyệt: không duyệt lại.
	e.fail(write(http.MethodPost, reviewPath, e.mA, htxA, api.WeighReviewInput{Result: api.WeighReviewInputResultFailed, Note: ptr("x")}),
		http.StatusConflict, shared.CodeConflict)
}

// Ảnh hiện trường của lô (tối đa 5) và ảnh cuộn mẫu: khai báo, lấy link tải, báo đã lên kho; kho lỗi trả 503.
func TestWeighPhotos(t *testing.T) {
	e := setup(t)
	e.harvest("55")
	tk := e.createTicket(600)
	e.gathered(tk.Id)
	b := e.newBatch(tk.Id)
	b = e.sample(b.Id, 1, "20", true)
	sample := b.Samples[0]
	photoPath := "/v1/sales/weigh-batches/" + b.Id.String() + "/photos"

	if got := e.invalid(write(http.MethodPost, photoPath, e.sA, htxA, api.PhotoInput{}))["id"]; got != "Thiếu id ảnh" {
		t.Errorf("thiếu id ảnh: %q", got)
	}
	ids := make([]uuid.UUID, 0, 5)
	for range 5 {
		id := uuid.Must(uuid.NewV7())
		var p api.WeighPhoto
		e.ok(write(http.MethodPost, photoPath, e.sA, htxA, api.PhotoInput{Id: id}), http.StatusCreated, &p)
		if p.Id != id || p.Uploaded || p.Url != nil {
			t.Fatalf("ảnh mới: %+v", p)
		}
		ids = append(ids, id)
	}
	// Ảnh thứ 6 bị chặn; gửi lại ảnh đã khai báo thì không tính thêm.
	if got := e.invalid(write(http.MethodPost, photoPath, e.sA, htxA, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}))["id"]; got != "Mỗi lô tối đa 5 ảnh" {
		t.Errorf("ảnh thứ 6: %q", got)
	}
	e.ok(write(http.MethodPost, photoPath, e.sA, htxA, api.PhotoInput{Id: ids[0]}), http.StatusCreated, nil)
	if n := e.count(`SELECT count(*) FROM weigh_batch_photo WHERE batch_id = $1`, b.Id); n != 5 {
		t.Errorf("số ảnh hiện trường: %d", n)
	}
	// Id ảnh đã thuộc lô khác: xung đột.
	other := e.createTicket(10)
	e.gathered(other.Id)
	b2 := e.newBatch(other.Id)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+b2.Id.String()+"/photos", e.sA, htxA, api.PhotoInput{Id: ids[0]}),
		http.StatusConflict, shared.CodeConflict)
	e.fail(write(http.MethodPost, "/v1/sales/weigh-batches/"+uuid.Must(uuid.NewV7()).String()+"/photos", e.sA, htxA,
		api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusNotFound, shared.CodeNotFound)

	for _, c := range []struct {
		name, kind string
		id         uuid.UUID
		keyPart    string
	}{
		{"ảnh hiện trường", "batch-photos", ids[0], "/site-"},
		{"ảnh cuộn mẫu", "sample-photos", sample.Id, "/sample-"},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := "/v1/sales/" + c.kind + "/" + c.id.String()
			var up api.WeighPhotoUpload
			e.ok(write(http.MethodPost, base+"/upload-url", e.sA, htxA, nil), http.StatusOK, &up)
			if !strings.Contains(up.UploadUrl, c.keyPart+c.id.String()+".jpg") || up.Photo.Uploaded {
				t.Fatalf("link tải: %+v", up)
			}
			key := strings.TrimPrefix(up.UploadUrl, "https://kho.test/put/")
			// Chưa PUT lên kho: báo tải lại.
			if got := e.invalid(write(http.MethodPost, base+"/uploaded", e.sA, htxA, nil))["id"]; got != "Ảnh chưa lên kho, vui lòng tải lại" {
				t.Errorf("chưa lên kho: %q", got)
			}
			// Kho không trả lời: 503, không đánh dấu.
			e.store.setExistsDown(true)
			e.fail(write(http.MethodPost, base+"/uploaded", e.sA, htxA, nil), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
			e.store.setExistsDown(false)
			e.store.setObject(key)
			var p api.WeighPhoto
			e.ok(write(http.MethodPost, base+"/uploaded", e.sA, htxA, nil), http.StatusOK, &p)
			if !p.Uploaded || p.Url == nil || *p.Url != "https://kho.test/get/"+key {
				t.Fatalf("đã lên kho: %+v", p)
			}
			// Gọi lại: an toàn, giữ nguyên.
			e.ok(write(http.MethodPost, base+"/uploaded", e.sA, htxA, nil), http.StatusOK, &p)
			if !p.Uploaded {
				t.Errorf("gọi lại: %+v", p)
			}
			// Xin link lại sau khi đã lên kho (app mất phản hồi, gửi lại): vẫn cấp, ảnh giữ trạng thái đã lên kho. Link
			// chỉ ghi vào khóa tạm nên không thay được ảnh đang dùng (storage.PresignPut).
			e.ok(write(http.MethodPost, base+"/upload-url", e.sA, htxA, nil), http.StatusOK, &up)
			if !up.Photo.Uploaded {
				t.Errorf("xin link lại sau khi đã lên kho: %+v", up)
			}
			// HTX B không lấy link, không đánh dấu được ảnh của HTX A.
			e.fail(write(http.MethodPost, base+"/upload-url", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
			e.fail(write(http.MethodPost, base+"/uploaded", e.mB, htxB, nil), http.StatusNotFound, shared.CodeNotFound)
		})
	}
	e.fail(write(http.MethodPost, "/v1/sales/batch-photos/"+uuid.Must(uuid.NewV7()).String()+"/uploaded", e.sA, htxA, nil),
		http.StatusNotFound, shared.CodeNotFound)

	var got api.WeighBatch
	e.ok(get("/v1/sales/weigh-batches/"+b.Id.String(), e.sA, htxA), http.StatusOK, &got)
	uploaded := 0
	for _, p := range got.Photos {
		if p.Uploaded && p.Url != nil {
			uploaded++
		}
	}
	if len(got.Photos) != 5 || uploaded != 1 || got.Samples[0].Photo.Url == nil {
		t.Errorf("lô có ảnh: %d ảnh, %d đã lên kho, cuộn mẫu %+v", len(got.Photos), uploaded, got.Samples[0].Photo)
	}
	// Kho không ký được link xem: không trả lô thiếu ảnh âm thầm.
	e.store.setGetDown(true)
	e.fail(get("/v1/sales/weigh-batches/"+b.Id.String(), e.sA, htxA), http.StatusServiceUnavailable, shared.CodePhotoStorageUnavailable)
	e.store.setGetDown(false)

	// Cách ly: HTX B không khai báo ảnh vào lô của HTX A.
	e.fail(write(http.MethodPost, photoPath, e.mB, htxB, api.PhotoInput{Id: uuid.Must(uuid.NewV7())}), http.StatusNotFound, shared.CodeNotFound)
}

// FN-24 B2: biến động giảm và không đổi so với lần giá trước.
func TestPriceTrend(t *testing.T) {
	e := setup(t)
	var husk api.Byproduct
	e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/byproducts", token: e.admin,
		body: api.ByproductInput{Name: "Vỏ trấu", SourceGroup: "Lúa", Unit: "kg"}}, http.StatusCreated, &husk)
	price := func(id uuid.UUID, p, on string) {
		e.ok(req{method: http.MethodPost, path: "/v1/admin/catalog/byproduct-prices", token: e.admin, body: api.ByproductPriceInput{
			ByproductId: id, ProvinceCode: "92", DeliveryPoint: api.DeliveryPointField, Price: p, EffectiveOn: d(on),
		}}, http.StatusCreated, nil)
	}
	price(e.straw.Id, "20000", "2026-12-01")
	price(e.straw.Id, "18000", "2026-12-08")
	price(husk.Id, "1500", "2026-12-01")
	price(husk.Id, "1500", "2026-12-05")
	var board api.PriceBoard
	e.ok(get("/v1/sales/prices", e.sA, htxA), http.StatusOK, &board)
	want := map[string]api.PriceTrend{"Rơm cuộn": api.PriceTrendDown, "Vỏ trấu": api.PriceTrendSame}
	for _, it := range board.Items {
		if it.Trend == nil || *it.Trend != want[it.Name] {
			t.Errorf("%s: %+v", it.Name, it)
		}
	}
	if len(board.Items) != 2 || board.ProvinceName == nil || *board.ProvinceName != "Tỉnh Thử" {
		t.Errorf("bảng giá: %+v", board)
	}
}
