//go:build integration

package catalog_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
)

func (e *env) livestock(name string) api.Livestock {
	e.t.Helper()
	var l api.Livestock
	e.ok(http.MethodPost, "/v1/admin/catalog/livestock", http.StatusCreated, api.LivestockInput{Name: name}, &l)
	return l
}

func (e *env) breed(livestockID uuid.UUID, name string) api.LivestockBreed {
	e.t.Helper()
	var b api.LivestockBreed
	e.ok(http.MethodPost, "/v1/admin/catalog/livestock-breeds", http.StatusCreated, api.LivestockBreedInput{
		LivestockId: livestockID, Name: name, YieldUnit: api.YieldUnitTon,
	}, &b)
	return b
}

// get đọc route bằng token, đòi 200 và đọc body vào out.
func (e *env) get(path, token string, out any) {
	e.t.Helper()
	r := e.do(http.MethodGet, path, token, nil)
	if r.code != http.StatusOK {
		e.t.Fatalf("GET %s: %d %s", path, r.code, r.body)
	}
	if err := json.Unmarshal(r.body, out); err != nil {
		e.t.Fatalf("body %q: %v", r.body, err)
	}
}

// Route ghi vật nuôi, giống vật nuôi chỉ cho Admin nền tảng đang hoạt động; người của HTX (quản lý, cán bộ) và Admin
// đã khóa không đọc/ghi được route Admin, chỉ đọc được danh mục công khai.
func TestLivestockOnlyAdminWrites(t *testing.T) {
	e := setup(t)
	cow := e.livestock("Bò")
	breed := e.breed(cow.Id, "Lai Sind")
	id, bid := cow.Id.String(), breed.Id.String()
	for _, tok := range []string{e.manager, e.staff, e.locked} {
		for _, c := range []struct {
			method, path string
			body         any
		}{
			{http.MethodGet, "/v1/admin/catalog/livestock", nil},
			{http.MethodPost, "/v1/admin/catalog/livestock", api.LivestockInput{Name: "Heo"}},
			{http.MethodPut, "/v1/admin/catalog/livestock/" + id, api.LivestockInput{Name: "Bò thịt"}},
			{http.MethodPut, "/v1/admin/catalog/livestock/" + id + "/visibility", api.Visibility{Hidden: true}},
			{http.MethodDelete, "/v1/admin/catalog/livestock/" + id, nil},
			{http.MethodGet, "/v1/admin/catalog/livestock-breeds", nil},
			{http.MethodPost, "/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{LivestockId: cow.Id, Name: "Brahman", YieldUnit: api.YieldUnitKg}},
			{http.MethodPut, "/v1/admin/catalog/livestock-breeds/" + bid, api.LivestockBreedInput{LivestockId: cow.Id, Name: "X", YieldUnit: api.YieldUnitKg}},
			{http.MethodPut, "/v1/admin/catalog/livestock-breeds/" + bid + "/visibility", api.Visibility{Hidden: true}},
			{http.MethodDelete, "/v1/admin/catalog/livestock-breeds/" + bid, nil},
		} {
			e.fail(c.method, c.path, tok, c.body, http.StatusForbidden, shared.CodeForbidden)
		}
	}
	e.fail(http.MethodGet, "/v1/catalog/livestock", "", nil, http.StatusUnauthorized, shared.CodeUnauthenticated)
	for _, tok := range []string{e.manager, e.staff} {
		var l api.LivestockList
		e.get("/v1/catalog/livestock", tok, &l)
		var b api.LivestockBreedList
		e.get("/v1/catalog/livestock-breeds?livestockId="+id, tok, &b)
		if len(l.Items) != 1 || len(b.Items) != 1 {
			t.Errorf("danh mục công khai: %+v %+v", l, b)
		}
	}
	// Không có gì bị đổi bởi người không phải Admin.
	var got api.LivestockList
	e.ok(http.MethodGet, "/v1/admin/catalog/livestock", http.StatusOK, nil, &got)
	if len(got.Items) != 1 || got.Items[0].Name != "Bò" || got.Items[0].Hidden || got.Items[0].BreedCount != 1 {
		t.Errorf("sau khi bị chặn: %+v", got)
	}
}

func TestLivestockCRUD(t *testing.T) {
	e := setup(t)
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/livestock", api.LivestockInput{Name: "  "})["name"]; got != "Nhập tên vật nuôi" {
		t.Errorf("tên rỗng: %q", got)
	}
	cow := e.livestock(" Bò ")
	pig := e.livestock("Heo")
	if cow.Name != "Bò" || cow.InUse || cow.BreedCount != 0 || e.auditCount("livestock.create") != 2 {
		t.Errorf("vật nuôi mới: %+v", cow)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/livestock", api.LivestockInput{Name: "b ò"})["name"]; got != "Vật nuôi b ò đã có" {
		t.Errorf("trùng tên: %q", got)
	}
	var renamed api.Livestock
	e.ok(http.MethodPut, "/v1/admin/catalog/livestock/"+pig.Id.String(), http.StatusOK, api.LivestockInput{Name: "Heo thịt"}, &renamed)
	if renamed.Name != "Heo thịt" || e.auditCount("livestock.update") != 1 {
		t.Errorf("đổi tên: %+v", renamed)
	}
	e.fail(http.MethodPut, "/v1/admin/catalog/livestock/"+uuid.New().String(), e.admin, api.LivestockInput{Name: "X"}, http.StatusNotFound, shared.CodeNotFound)

	// Giống: kiểm dữ liệu.
	bad := e.invalid(http.MethodPost, "/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{
		LivestockId: uuid.New(), Name: " ", YieldUnit: api.YieldUnitFruit, RaisingDaysMin: ptr(120), RaisingDaysMax: ptr(90),
	})
	if bad["name"] != "Nhập tên giống" || bad["livestockId"] != "Chọn vật nuôi" ||
		bad["yieldUnit"] != "Chọn đơn vị xuất chuồng tấn hoặc kg" || bad["raisingDaysMax"] != "Phải từ 120 ngày trở lên" {
		t.Errorf("giống sai: %v", bad)
	}
	var sind api.LivestockBreed
	e.ok(http.MethodPost, "/v1/admin/catalog/livestock-breeds", http.StatusCreated, api.LivestockBreedInput{
		LivestockId: cow.Id, Name: "Lai  Sind", YieldUnit: api.YieldUnitTon, RaisingDaysMin: ptr(180), RaisingDaysMax: ptr(240),
	}, &sind)
	if sind.Name != "Lai Sind" || sind.LivestockName != "Bò" || *sind.RaisingDaysMin != 180 || *sind.RaisingDaysMax != 240 ||
		sind.InUse || e.auditCount("livestock_breed.create") != 1 {
		t.Errorf("giống mới: %+v", sind)
	}
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/livestock-breeds", api.LivestockBreedInput{
		LivestockId: cow.Id, Name: "laisind", YieldUnit: api.YieldUnitKg,
	})["name"]; got != "Giống laisind đã có" {
		t.Errorf("trùng giống: %q", got)
	}
	// Cùng tên ở vật nuôi khác thì được; chỉ nhập "Từ" thì "Đến" lấy bằng "Từ".
	var pigBreed api.LivestockBreed
	e.ok(http.MethodPost, "/v1/admin/catalog/livestock-breeds", http.StatusCreated, api.LivestockBreedInput{
		LivestockId: pig.Id, Name: "Lai Sind", YieldUnit: api.YieldUnitKg, RaisingDaysMin: ptr(150),
	}, &pigBreed)
	if *pigBreed.RaisingDaysMax != 150 {
		t.Errorf("thời gian nuôi một mốc: %+v", pigBreed)
	}
	var updated api.LivestockBreed
	e.ok(http.MethodPut, "/v1/admin/catalog/livestock-breeds/"+pigBreed.Id.String(), http.StatusOK, api.LivestockBreedInput{
		LivestockId: pig.Id, Name: "Yorkshire", YieldUnit: api.YieldUnitKg,
	}, &updated)
	if updated.Name != "Yorkshire" || updated.RaisingDaysMin != nil || e.auditCount("livestock_breed.update") != 1 {
		t.Errorf("sửa giống: %+v", updated)
	}

	// Danh sách Admin: lọc theo vật nuôi, tìm, phân trang.
	var list api.LivestockBreedList
	e.ok(http.MethodGet, "/v1/admin/catalog/livestock-breeds?livestockId="+cow.Id.String(), http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].Id != sind.Id {
		t.Errorf("lọc theo vật nuôi: %+v", list)
	}
	e.ok(http.MethodGet, "/v1/admin/catalog/livestock-breeds?q=york&pageSize=1", http.StatusOK, nil, &list)
	if list.Total != 1 || list.PageSize != 1 || list.Items[0].Id != pigBreed.Id {
		t.Errorf("tìm giống: %+v", list)
	}

	// Ẩn: danh mục công khai bỏ vật nuôi ẩn và giống của nó.
	var hidden api.Livestock
	e.ok(http.MethodPut, "/v1/admin/catalog/livestock/"+pig.Id.String()+"/visibility", http.StatusOK, api.Visibility{Hidden: true}, &hidden)
	if !hidden.Hidden || e.auditCount("livestock.hide") != 1 {
		t.Errorf("ẩn vật nuôi: %+v", hidden)
	}
	var pub api.LivestockList
	e.get("/v1/catalog/livestock", e.staff, &pub)
	var pubBreeds api.LivestockBreedList
	e.get("/v1/catalog/livestock-breeds", e.staff, &pubBreeds)
	if len(pub.Items) != 1 || pub.Items[0].Id != cow.Id || pubBreeds.Total != 1 || pubBreeds.Items[0].Id != sind.Id {
		t.Errorf("công khai sau khi ẩn: %+v %+v", pub, pubBreeds)
	}
	e.ok(http.MethodPut, "/v1/admin/catalog/livestock-breeds/"+sind.Id.String()+"/visibility", http.StatusOK, api.Visibility{Hidden: true}, nil)
	e.get("/v1/catalog/livestock-breeds", e.staff, &pubBreeds)
	if pubBreeds.Total != 0 || e.auditCount("livestock_breed.hide") != 1 {
		t.Errorf("ẩn giống: %+v", pubBreeds)
	}

	// Xóa: vật nuôi còn giống thì CONFLICT; giống chưa dùng xóa được, rồi vật nuôi trống xóa được.
	e.fail(http.MethodDelete, "/v1/admin/catalog/livestock/"+pig.Id.String(), e.admin, nil, http.StatusConflict, shared.CodeConflict)
	e.ok(http.MethodDelete, "/v1/admin/catalog/livestock-breeds/"+pigBreed.Id.String(), http.StatusNoContent, nil, nil)
	e.ok(http.MethodDelete, "/v1/admin/catalog/livestock/"+pig.Id.String(), http.StatusNoContent, nil, nil)
	if e.auditCount("livestock_breed.delete") != 1 || e.auditCount("livestock.delete") != 1 {
		t.Error("thiếu audit xóa")
	}
	e.fail(http.MethodDelete, "/v1/admin/catalog/livestock/"+pig.Id.String(), e.admin, nil, http.StatusNotFound, shared.CodeNotFound)

	// Giống đã có quy trình: không xóa, không đổi vật nuôi; vật nuôi có quy trình: không xóa.
	goat := e.livestock("Dê")
	e.ok(http.MethodPost, "/v1/admin/catalog/processes", http.StatusCreated, api.CreateProcess{
		Name: "Bò vỗ béo", LivestockId: &cow.Id, LivestockBreedId: &sind.Id,
	}, nil)
	e.fail(http.MethodDelete, "/v1/admin/catalog/livestock-breeds/"+sind.Id.String(), e.admin, nil, http.StatusConflict, shared.CodeConflict)
	if got := e.invalid(http.MethodPut, "/v1/admin/catalog/livestock-breeds/"+sind.Id.String(), api.LivestockBreedInput{
		LivestockId: goat.Id, Name: "Lai Sind", YieldUnit: api.YieldUnitTon,
	})["livestockId"]; got != "Giống đã có quy trình hoặc kế hoạch, không đổi vật nuôi được" {
		t.Errorf("đổi vật nuôi của giống đã dùng: %q", got)
	}
	var cowList api.LivestockList
	e.ok(http.MethodGet, "/v1/admin/catalog/livestock", http.StatusOK, nil, &cowList)
	for _, l := range cowList.Items {
		if l.Id == cow.Id && (!l.InUse || l.BreedCount != 1) {
			t.Errorf("vật nuôi đang dùng: %+v", l)
		}
	}
	e.fail(http.MethodDelete, "/v1/admin/catalog/livestock/"+cow.Id.String(), e.admin, nil, http.StatusConflict, shared.CodeConflict)
	// DB chặn đơn vị xuất chuồng khác tấn/kg.
	if _, err := e.pool.Exec(context.Background(), `UPDATE livestock_breed SET yield_unit = 'fruit'`); err == nil {
		t.Error("DB nhận đơn vị fruit cho giống vật nuôi")
	}
}

// Lĩnh vực của loại máy: máy Chăn nuôi không có nhóm cây; lọc công khai theo lĩnh vực và nhóm cây.
func TestMachineTypeDomain(t *testing.T) {
	e := setup(t)
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{
		Name: "Máy X", FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa, AllCrops: true, CropGroups: []api.CropGroup{},
	})["domain"]; got != "Chọn lĩnh vực Trồng trọt hoặc Chăn nuôi" {
		t.Errorf("thiếu lĩnh vực: %q", got)
	}
	var feeder, harvester, sprayer api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Máy trộn thức ăn", Domain: api.MachineDomainLivestock, FarmingStage: api.FarmingStageCareSpraying,
		WorkUnit: api.WorkUnitMachineHour, AllCrops: true, CropGroups: []api.CropGroup{api.CropGroupRice, "lạ"},
	}, &feeder)
	if feeder.Domain != api.MachineDomainLivestock || feeder.AllCrops || len(feeder.CropGroups) != 0 {
		t.Errorf("máy Chăn nuôi bỏ nhóm cây: %+v", feeder)
	}
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Máy gặt", Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, &harvester)
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Máy phun", Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageCareSpraying, WorkUnit: api.WorkUnitHa,
		AllCrops: true, CropGroups: []api.CropGroup{},
	}, &sprayer)
	if got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{
		Name: "Máy Y", Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{},
	})["cropGroups"]; got != "Chọn ít nhất một nhóm cây hoặc Mọi cây" {
		t.Errorf("máy Trồng trọt thiếu nhóm: %q", got)
	}

	names := func(l api.MachineTypeList) map[string]bool {
		out := map[string]bool{}
		for _, m := range l.Items {
			out[m.Name] = true
		}
		return out
	}
	cases := []struct {
		query string
		want  []string
	}{
		{"", []string{"Máy trộn thức ăn", "Máy gặt", "Máy phun"}},
		{"?domain=livestock", []string{"Máy trộn thức ăn"}},
		{"?domain=livestock&cropGroup=rice", []string{"Máy trộn thức ăn"}},
		{"?domain=crop", []string{"Máy gặt", "Máy phun"}},
		{"?cropGroup=rice", []string{"Máy gặt", "Máy phun"}},
		{"?domain=crop&cropGroup=fruit", []string{"Máy phun"}},
	}
	for _, c := range cases {
		var l api.MachineTypeList
		e.get("/v1/catalog/machine-types"+c.query, e.staff, &l)
		got := names(l)
		if len(got) != len(c.want) {
			t.Errorf("%s: %v, muốn %v", c.query, got, c.want)
		}
		for _, n := range c.want {
			if !got[n] {
				t.Errorf("%s: thiếu %s (%v)", c.query, n, got)
			}
		}
	}
	e.fail(http.MethodGet, "/v1/catalog/machine-types?domain=fish", e.staff, nil, http.StatusBadRequest, shared.CodeValidationFailed)
	var admin api.MachineTypeList
	e.ok(http.MethodGet, "/v1/admin/catalog/machine-types?domain=livestock", http.StatusOK, nil, &admin)
	if admin.Total != 1 || admin.Counts == nil || admin.Counts.Crop != 2 || admin.Counts.Livestock != 1 {
		t.Errorf("Admin lọc lĩnh vực: %+v", admin)
	}
	// Đổi máy Trồng trọt sang Chăn nuôi thì bỏ nhóm cây.
	var moved api.MachineType
	e.ok(http.MethodPut, "/v1/admin/catalog/machine-types/"+harvester.Id.String(), http.StatusOK, api.MachineTypeInput{
		Name: "Máy gặt", Domain: api.MachineDomainLivestock, FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		CropGroups: []api.CropGroup{api.CropGroupRice},
	}, &moved)
	if moved.Domain != api.MachineDomainLivestock || len(moved.CropGroups) != 0 {
		t.Errorf("đổi lĩnh vực: %+v", moved)
	}
	// DB chặn máy Chăn nuôi có nhóm cây.
	if _, err := e.pool.Exec(context.Background(), `UPDATE machine_type SET crop_groups = '{rice}' WHERE id = $1`, feeder.Id); err == nil {
		t.Error("DB nhận máy Chăn nuôi có nhóm cây")
	}
}

// Quy trình vật nuôi: đúng một trong cây trồng / vật nuôi; giống phải thuộc vật nuôi; lọc theo lĩnh vực, vật nuôi.
func TestProcessLivestock(t *testing.T) {
	e := setup(t)
	rice := e.crop("Lúa", api.CropGroupRice)
	cow, pig := e.livestock("Bò"), e.livestock("Heo")
	sind, york := e.breed(cow.Id, "Lai Sind"), e.breed(pig.Id, "Yorkshire")
	path := "/v1/admin/catalog/processes"
	if got := e.invalid(http.MethodPost, path, api.CreateProcess{Name: "QT"})["cropId"]; got != "Chọn cây trồng hoặc vật nuôi" {
		t.Errorf("thiếu đối tượng: %q", got)
	}
	if got := e.invalid(http.MethodPost, path, api.CreateProcess{Name: "QT", CropId: &rice.Id, LivestockId: &cow.Id})["livestockId"]; got != "Quy trình chỉ thuộc cây trồng hoặc vật nuôi" {
		t.Errorf("cả hai đối tượng: %q", got)
	}
	bad := e.invalid(http.MethodPost, path, api.CreateProcess{Name: "QT", LivestockId: &cow.Id, LivestockBreedId: &york.Id, VarietyId: ptr(uuid.New())})
	if bad["livestockBreedId"] != "Giống không thuộc vật nuôi đã chọn" || bad["varietyId"] != "Giống cây chỉ dùng cho quy trình cây trồng" {
		t.Errorf("giống sai: %v", bad)
	}
	if got := e.invalid(http.MethodPost, path, api.CreateProcess{Name: "QT", CropId: &rice.Id, LivestockBreedId: &sind.Id})["livestockBreedId"]; got != "Giống vật nuôi chỉ dùng cho quy trình vật nuôi" {
		t.Errorf("giống vật nuôi với cây: %q", got)
	}
	if got := e.invalid(http.MethodPost, path, api.CreateProcess{Name: "QT", LivestockId: ptr(uuid.New())})["livestockId"]; got != "Chọn vật nuôi" {
		t.Errorf("vật nuôi lạ: %q", got)
	}

	var cowProc api.ProcessDetail
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{
		Name: "Bò vỗ béo", Code: ptr("QT-BO"), AnchorName: ptr("Ngày nhập chuồng"), LivestockId: &cow.Id, LivestockBreedId: &sind.Id,
	}, &cowProc)
	if cowProc.Domain != api.ProcessDomainLivestock || cowProc.CropId != nil || *cowProc.LivestockId != cow.Id ||
		*cowProc.LivestockName != "Bò" || *cowProc.LivestockBreedName != "Lai Sind" || len(cowProc.Stages) != 1 {
		t.Errorf("quy trình vật nuôi: %+v", cowProc)
	}
	var pigProc, riceProc api.ProcessDetail
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Heo chung", Code: ptr("QT-HEO"), LivestockId: &pig.Id}, &pigProc)
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Lúa chung", Code: ptr("QT-LUA"), CropId: &rice.Id}, &riceProc)
	if riceProc.Domain != api.ProcessDomainCrop || *riceProc.CropName != "Lúa" || riceProc.LivestockId != nil {
		t.Errorf("quy trình cây: %+v", riceProc)
	}
	// Quy trình vật nuôi vẫn soạn bước, phát hành như quy trình cây.
	m := e.machine("Máy trộn thức ăn")
	e.ok(http.MethodPut, "/v1/admin/catalog/processes/"+cowProc.Id.String()+"/content", http.StatusOK, api.SaveProcessContent{
		BaseVersion: 1, Stages: []api.ProcessStage{{Name: "Vỗ béo", Steps: []api.ProcessStep{{
			Name: "Cho ăn", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, Guide: "Trộn cám", MachineTypeId: &m.Id,
			Materials: []api.ProcessStepMaterial{},
		}}}},
	}, nil)
	e.ok(http.MethodPost, "/v1/admin/catalog/processes/"+cowProc.Id.String()+"/publish", http.StatusOK, nil, nil)

	var list api.ProcessList
	e.ok(http.MethodGet, path+"?domain=livestock", http.StatusOK, nil, &list)
	if list.Total != 2 || list.Items[0].LivestockName == nil || *list.Items[0].LivestockName != "Bò" {
		t.Errorf("lọc vật nuôi: %+v", list)
	}
	e.ok(http.MethodGet, path+"?domain=crop", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].Id != riceProc.Id {
		t.Errorf("lọc cây trồng: %+v", list)
	}
	e.ok(http.MethodGet, path+"?q=sind", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].Id != cowProc.Id {
		t.Errorf("tìm theo giống vật nuôi: %+v", list)
	}
	var pub api.ProcessList
	e.get("/v1/catalog/processes?livestockId="+cow.Id.String(), e.staff, &pub)
	if len(pub.Items) != 1 || pub.Items[0].Id != cowProc.Id || *pub.Items[0].LivestockBreedId != sind.Id {
		t.Errorf("công khai theo vật nuôi: %+v", pub)
	}
	e.get("/v1/catalog/processes?cropId="+rice.Id.String(), e.staff, &pub)
	if len(pub.Items) != 0 {
		t.Errorf("quy trình lúa chưa phát hành không được hiện: %+v", pub)
	}
	var detail api.ProcessDetail
	e.get("/v1/catalog/processes/"+cowProc.Id.String(), e.manager, &detail)
	if detail.Domain != api.ProcessDomainLivestock || len(detail.Stages[0].Steps) != 1 {
		t.Errorf("chi tiết công khai: %+v", detail)
	}
	// DB chặn quy trình có cả cây và vật nuôi, hoặc giống cây với vật nuôi.
	ctx := context.Background()
	if _, err := e.pool.Exec(ctx, `UPDATE process SET crop_id = $1 WHERE id = $2`, rice.Id, cowProc.Id); err == nil {
		t.Error("DB nhận quy trình có cả cây và vật nuôi")
	}
	if _, err := e.pool.Exec(ctx, `UPDATE process SET livestock_breed_id = $1 WHERE id = $2`, sind.Id, riceProc.Id); err == nil {
		t.Error("DB nhận giống vật nuôi cho quy trình cây")
	}
}

func (e *env) machine(name string) api.MachineType {
	e.t.Helper()
	var m api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: name, Domain: api.MachineDomainLivestock, FarmingStage: api.FarmingStageCareSpraying,
		WorkUnit: api.WorkUnitMachineHour, CropGroups: []api.CropGroup{},
	}, &m)
	return m
}

func (e *env) material(name string, g api.MaterialGroup) api.Material {
	e.t.Helper()
	var m api.Material
	e.ok(http.MethodPost, "/v1/admin/catalog/materials", http.StatusCreated, api.MaterialInput{Name: name, Group: g, Unit: "kg"}, &m)
	return m
}

// Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi; vật nuôi chỉ dùng hai nhóm đó và Nhiên liệu (Diệu chốt 10/12).
func TestProcessMaterialGroupByDomain(t *testing.T) {
	e := setup(t)
	feed, vaccine := e.material("Cám heo", api.MaterialGroupFeed), e.material("Vắc-xin tai xanh", api.MaterialGroupVetMedicine)
	urea, diesel := e.material("Phân Urê", api.MaterialGroupFertilizer), e.material("Dầu diesel", api.MaterialGroupFuel)
	if feed.Group != api.MaterialGroupFeed || vaccine.Group != api.MaterialGroupVetMedicine {
		t.Errorf("nhóm mới: %+v %+v", feed, vaccine)
	}
	var list api.MaterialList
	e.ok(http.MethodGet, "/v1/admin/catalog/materials?group=vet_medicine", http.StatusOK, nil, &list)
	if list.Total != 1 || list.Items[0].Id != vaccine.Id {
		t.Errorf("lọc Vắc-xin/Thuốc: %+v", list)
	}
	pig, rice := e.livestock("Heo"), e.crop("Lúa", api.CropGroupRice)
	var pigProc, riceProc api.ProcessDetail
	path := "/v1/admin/catalog/processes"
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Heo thịt", Code: ptr("QT-HEO"), LivestockId: &pig.Id}, &pigProc)
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Lúa", Code: ptr("QT-LUA"), CropId: &rice.Id}, &riceProc)
	content := func(ids ...uuid.UUID) api.SaveProcessContent {
		mats := make([]api.ProcessStepMaterial, 0, len(ids))
		for _, id := range ids {
			mats = append(mats, api.ProcessStepMaterial{MaterialId: id, QtyPerHa: "1"})
		}
		return api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{Name: "GĐ 1", Steps: []api.ProcessStep{{
			Name: "Bước", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, Guide: "Làm", Materials: mats,
		}}}}}
	}
	m0, m1 := "stages[0].steps[0].materials[0].materialId", "stages[0].steps[0].materials[1].materialId"
	cropMsg, livestockMsg := "Vật tư nhóm Thức ăn, Vắc-xin/Thuốc chỉ dùng cho vật nuôi", "Vật nuôi chỉ dùng vật tư nhóm Thức ăn, Vắc-xin/Thuốc, Nhiên liệu"
	riceContent := path + "/" + riceProc.Id.String() + "/content"
	if got := e.invalid(http.MethodPut, riceContent, content(urea.Id, feed.Id)); got[m1] != cropMsg || got[m0] != "" {
		t.Errorf("quy trình cây nhận Thức ăn: %v", got)
	}
	if got := e.invalid(http.MethodPut, riceContent, content(vaccine.Id)); got[m0] != cropMsg {
		t.Errorf("quy trình cây nhận Vắc-xin/Thuốc: %v", got)
	}
	e.ok(http.MethodPut, riceContent, http.StatusOK, content(urea.Id, diesel.Id), nil)
	pigContent := path + "/" + pigProc.Id.String() + "/content"
	if got := e.invalid(http.MethodPut, pigContent, content(feed.Id, urea.Id)); got[m1] != livestockMsg || got[m0] != "" {
		t.Errorf("quy trình vật nuôi nhận Phân bón: %v", got)
	}
	var saved api.ProcessDetail
	e.ok(http.MethodPut, pigContent, http.StatusOK, content(feed.Id, vaccine.Id, diesel.Id), &saved)
	if n := len(saved.Stages[0].Steps[0].Materials); n != 3 {
		t.Errorf("quy trình vật nuôi lưu %d vật tư", n)
	}
	if _, err := e.pool.Exec(context.Background(), `UPDATE material SET material_group = 'other' WHERE id = $1`, feed.Id); err == nil {
		t.Error("DB nhận nhóm vật tư lạ")
	}
}

// M2: loại máy Chăn nuôi vẫn kiểm khâu và đơn vị công việc (lỗi dữ liệu, không để DB chặn thành lỗi 500).
func TestLivestockMachineTypeChecksStageAndUnit(t *testing.T) {
	e := setup(t)
	got := e.invalid(http.MethodPost, "/v1/admin/catalog/machine-types", api.MachineTypeInput{
		Name: "Máy trộn", Domain: api.MachineDomainLivestock, FarmingStage: "bay_bong", WorkUnit: "con", CropGroups: []api.CropGroup{},
	})
	if got["farmingStage"] != "Chọn khâu canh tác" || got["workUnit"] != "Chọn đơn vị đo công việc" || got["cropGroups"] != "" {
		t.Errorf("máy Chăn nuôi sai khâu, đơn vị: %v", got)
	}
}

// M4: bước quy trình chỉ gợi ý loại máy cùng lĩnh vực với quy trình.
func TestProcessStepMachineDomain(t *testing.T) {
	e := setup(t)
	feeder := e.machine("Máy trộn thức ăn")
	var harvester api.MachineType
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, api.MachineTypeInput{
		Name: "Máy gặt", Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageHarvest, WorkUnit: api.WorkUnitHa,
		AllCrops: true, CropGroups: []api.CropGroup{},
	}, &harvester)
	cow, rice := e.livestock("Bò"), e.crop("Lúa", api.CropGroupRice)
	var cowProc, riceProc api.ProcessDetail
	path := "/v1/admin/catalog/processes"
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Bò thịt", Code: ptr("QT-BO"), LivestockId: &cow.Id}, &cowProc)
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Lúa", Code: ptr("QT-LUA"), CropId: &rice.Id}, &riceProc)
	content := func(machine uuid.UUID) api.SaveProcessContent {
		return api.SaveProcessContent{BaseVersion: 1, Stages: []api.ProcessStage{{Name: "GĐ 1", Steps: []api.ProcessStep{{
			Name: "Bước", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, Guide: "Làm", MachineTypeId: &machine,
			Materials: []api.ProcessStepMaterial{},
		}}}}}
	}
	field := "stages[0].steps[0].machineTypeId"
	cowContent, riceContent := path+"/"+cowProc.Id.String()+"/content", path+"/"+riceProc.Id.String()+"/content"
	if got := e.invalid(http.MethodPut, cowContent, content(harvester.Id))[field]; got != "Quy trình vật nuôi chỉ dùng loại máy Chăn nuôi" {
		t.Errorf("quy trình vật nuôi nhận máy gặt: %q", got)
	}
	if got := e.invalid(http.MethodPut, riceContent, content(feeder.Id))[field]; got != "Quy trình cây trồng chỉ dùng loại máy Trồng trọt" {
		t.Errorf("quy trình cây nhận máy Chăn nuôi: %q", got)
	}
	if got := e.invalid(http.MethodPut, riceContent, content(uuid.New()))[field]; got != "Chọn loại máy trong danh mục" {
		t.Errorf("loại máy lạ: %q", got)
	}
	e.ok(http.MethodPut, cowContent, http.StatusOK, content(feeder.Id), nil)
	e.ok(http.MethodPut, riceContent, http.StatusOK, content(harvester.Id), nil)
}

// M1: vật tư, loại máy đã có trong quy trình không đổi sang lĩnh vực khác (Admin ẩn rồi tạo mục mới); đổi trong cùng
// lĩnh vực, hoặc mục chưa dùng, thì vẫn được.
func TestCatalogDomainChangeBlockedWhenUsed(t *testing.T) {
	e := setup(t)
	urea, spare := e.material("Phân Urê", api.MaterialGroupFertilizer), e.material("Phân lân", api.MaterialGroupFertilizer)
	var harvester api.MachineType
	harvesterIn := api.MachineTypeInput{Name: "Máy gặt", Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageHarvest,
		WorkUnit: api.WorkUnitHa, AllCrops: true, CropGroups: []api.CropGroup{}}
	e.ok(http.MethodPost, "/v1/admin/catalog/machine-types", http.StatusCreated, harvesterIn, &harvester)
	rice := e.crop("Lúa", api.CropGroupRice)
	var proc api.ProcessDetail
	path := "/v1/admin/catalog/processes"
	e.ok(http.MethodPost, path, http.StatusCreated, api.CreateProcess{Name: "Lúa", Code: ptr("QT-LUA"), CropId: &rice.Id}, &proc)
	e.ok(http.MethodPut, path+"/"+proc.Id.String()+"/content", http.StatusOK, api.SaveProcessContent{BaseVersion: 1,
		Stages: []api.ProcessStage{{Name: "GĐ 1", Steps: []api.ProcessStep{{
			Name: "Bón phân", Kind: api.ProcessStepKindOther, DayRef: api.ProcessDayRefStart, Guide: "Làm", MachineTypeId: &harvester.Id,
			Materials: []api.ProcessStepMaterial{{MaterialId: urea.Id, QtyPerHa: "1"}},
		}}}}}, nil)

	matPath := "/v1/admin/catalog/materials/"
	if got := e.invalid(http.MethodPut, matPath+urea.Id.String(), api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupFeed, Unit: "kg"})["group"]; got !=
		"Vật tư đã có dữ liệu sử dụng (quy trình, nhật ký, phiếu kho, phiếu dịch vụ…) nên không đổi sang nhóm của lĩnh vực khác. Hãy ẩn vật tư này rồi tạo vật tư mới" {
		t.Errorf("đổi vật tư đã dùng sang Thức ăn: %q", got)
	}
	var m api.Material
	e.ok(http.MethodPut, matPath+urea.Id.String(), http.StatusOK, api.MaterialInput{Name: "Phân Urê", Group: api.MaterialGroupPesticide, Unit: "kg"}, &m)
	if m.Group != api.MaterialGroupPesticide {
		t.Errorf("đổi nhóm trong cùng lĩnh vực: %+v", m)
	}
	e.ok(http.MethodPut, matPath+spare.Id.String(), http.StatusOK, api.MaterialInput{Name: "Phân lân", Group: api.MaterialGroupFeed, Unit: "kg"}, &m)
	if m.Group != api.MaterialGroupFeed {
		t.Errorf("vật tư chưa dùng đổi lĩnh vực: %+v", m)
	}

	machPath := "/v1/admin/catalog/machine-types/" + harvester.Id.String()
	moved := harvesterIn
	moved.Domain = api.MachineDomainLivestock
	if got := e.invalid(http.MethodPut, machPath, moved)["domain"]; got !=
		"Loại máy đã có dữ liệu sử dụng (quy trình, nhật ký, lượt dùng máy, phiếu dịch vụ…) nên không đổi lĩnh vực được. Hãy ẩn loại máy này rồi tạo loại máy mới" {
		t.Errorf("đổi lĩnh vực loại máy đã dùng: %q", got)
	}
	renamed := harvesterIn
	renamed.Name = "Máy gặt đập"
	var mt api.MachineType
	e.ok(http.MethodPut, machPath, http.StatusOK, renamed, &mt)
	if mt.Name != "Máy gặt đập" || mt.Domain != api.MachineDomainCrop || e.auditCount("machine_type.update") != 1 {
		t.Errorf("sửa loại máy đã dùng trong cùng lĩnh vực: %+v", mt)
	}
}

// fkFreeStmt là một câu SQL ghi bằng withoutFK.
type fkFreeStmt struct {
	sql  string
	args []any
}

// withoutFK chạy các câu lệnh với session_replication_role = replica (bỏ kiểm khóa ngoại, vẫn kiểm CHECK) để ghi dòng
// lịch sử (nhật ký, phiếu xuất, lượt dùng máy) mà không phải dựng cả chuỗi kế hoạch, cán bộ của module khác. Chỉ dùng ở
// test.
func (e *env) withoutFK(stmts ...fkFreeStmt) {
	e.t.Helper()
	ctx := context.Background()
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SET LOCAL session_replication_role = replica`); err != nil {
		e.t.Fatalf("tắt kiểm khóa ngoại: %v", err)
	}
	for _, st := range stmts {
		if _, err := tx.Exec(ctx, st.sql, st.args...); err != nil {
			e.t.Fatalf("%s: %v", st.sql, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
}

// Rà soát M1: vật tư chỉ có trong phiếu nhập, chỉ có trong nhật ký hoặc chỉ có trong phiếu xuất; loại máy chỉ có trong
// lượt dùng máy, đều không đổi sang lĩnh vực khác.
func TestCatalogDomainChangeBlockedByHistoryOnly(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	receiptOnly := e.material("Phân Urê nhập kho", api.MaterialGroupFertilizer)
	diaryOnly := e.material("Phân lân nhật ký", api.MaterialGroupFertilizer)
	issueOnly := e.material("Phân kali xuất kho", api.MaterialGroupFertilizer)
	feeder := e.machine("Máy trộn thức ăn")
	newID := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }

	receipt := newID()
	if _, err := e.pool.Exec(ctx, `
INSERT INTO stock_receipt (id, htx_id, code, received_on, source, total, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, 'PN-THU', '2026-12-01', 'purchase', 100000, $3, now(), $3, now())`, receipt, htxA, adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.pool.Exec(ctx, `
INSERT INTO stock_receipt_line (id, receipt_id, htx_id, position, material_id, material_name, unit, qty, unit_price, amount)
VALUES ($1, $2, $3, 1, $4, 'Phân Urê nhập kho', 'kg', 10, 10000, 100000)`, newID(), receipt, htxA, receiptOnly.Id); err != nil {
		t.Fatal(err)
	}
	issue := newID()
	e.withoutFK(
		fkFreeStmt{`INSERT INTO diary_material (step_id, htx_id, material_id, material_name, unit, qty)
VALUES ($1, $2, $3, 'Phân lân nhật ký', 'kg', 5)`, []any{newID(), htxA, diaryOnly.Id}},
		fkFreeStmt{`INSERT INTO stock_issue (id, htx_id, code, issued_on, purpose, staff_id, staff_name, reason, created_by, created_at)
VALUES ($1, $2, 'PX-THU', '2026-12-02', 'other', $3, 'Cán bộ thử', 'Hỏng', $4, now())`, []any{issue, htxA, newID(), adminID}},
		fkFreeStmt{`INSERT INTO stock_issue_line (id, issue_id, htx_id, position, material_id, material_name, unit, qty)
VALUES ($1, $2, $3, 1, $4, 'Phân kali xuất kho', 'kg', 2)`, []any{newID(), issue, htxA, issueOnly.Id}},
		fkFreeStmt{`INSERT INTO machine_usage (id, htx_id, harvest_batch_id, machine_type_id, machine_type_name, work_unit, machine_count,
                           source, workload)
VALUES ($1, $2, $3, $4, 'Máy trộn thức ăn', 'machine_hour', 1, 'own', 2)`, []any{newID(), htxA, newID(), feeder.Id}},
	)

	const matMsg = "Vật tư đã có dữ liệu sử dụng (quy trình, nhật ký, phiếu kho, phiếu dịch vụ…) nên không đổi sang nhóm của " +
		"lĩnh vực khác. Hãy ẩn vật tư này rồi tạo vật tư mới"
	for _, m := range []api.Material{receiptOnly, diaryOnly, issueOnly} {
		got := e.invalid(http.MethodPut, "/v1/admin/catalog/materials/"+m.Id.String(),
			api.MaterialInput{Name: m.Name, Group: api.MaterialGroupFeed, Unit: "kg"})["group"]
		if got != matMsg {
			t.Errorf("đổi %s sang Thức ăn: %q", m.Name, got)
		}
	}
	got := e.invalid(http.MethodPut, "/v1/admin/catalog/machine-types/"+feeder.Id.String(), api.MachineTypeInput{
		Name: feeder.Name, Domain: api.MachineDomainCrop, FarmingStage: api.FarmingStageCareSpraying,
		WorkUnit: api.WorkUnitMachineHour, AllCrops: true, CropGroups: []api.CropGroup{},
	})["domain"]
	if got != "Loại máy đã có dữ liệu sử dụng (quy trình, nhật ký, lượt dùng máy, phiếu dịch vụ…) nên không đổi lĩnh "+
		"vực được. Hãy ẩn loại máy này rồi tạo loại máy mới" {
		t.Errorf("đổi lĩnh vực loại máy chỉ có lượt dùng máy: %q", got)
	}
	if n := e.auditCount("material.update") + e.auditCount("machine_type.update"); n != 0 {
		t.Errorf("lượt sửa bị chặn vẫn ghi audit: %d", n)
	}
}
