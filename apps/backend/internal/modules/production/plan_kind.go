package production

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Kế hoạch cây trồng hoặc vật nuôi (Diệu chốt 10/12, .claude/plans/vat-nuoi.md phần C). Kế hoạch vật nuôi ghi tên vật
// nuôi, tên giống vào crop_name, variety_name; nhóm cây để rỗng; không chiếm đất (diện tích 0); thành viên nhập số con.

// maxHeads là số con tối đa của một thành viên và của cả kế hoạch (cột INTEGER; số con không bị giới hạn theo đất).
const maxHeads = 10_000_000

// kindOf trả loại kế hoạch của PlanInput; bỏ trống là cây trồng (bản mobile trước khi có vật nuôi).
func kindOf(in api.PlanInput) api.PlanKind {
	if in.Kind == nil {
		return api.PlanKindCrop
	}
	return *in.Kind
}

// eqID so hai id có thể trống: cùng trống hoặc cùng giá trị.
func eqID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// breed tìm giống vật nuôi đang dùng (giống và vật nuôi đều đang hiện).
func (s *service) breed(ctx context.Context, id uuid.UUID) (api.LivestockBreed, bool, error) {
	l, err := s.cat.ListLivestockBreeds(ctx, catalog.LivestockBreedFilter{VisibleOnly: true})
	if err != nil {
		return api.LivestockBreed{}, false, err
	}
	for _, b := range l.Items {
		if b.Id == id {
			return b, true, nil
		}
	}
	return api.LivestockBreed{}, false, nil
}

// checkSubject kiểm cây trồng và giống (hoặc vật nuôi và giống) của kế hoạch. Mỗi loại chỉ nhận đúng một mã giống.
func (s *service) checkSubject(ctx context.Context, fe *httpx.FieldErrors, v *planValues, in api.PlanInput, cur *planRow) error {
	v.kind = kindOf(in)
	switch v.kind {
	case api.PlanKindCrop:
		if in.LivestockBreedId != nil {
			fe.Add("livestockBreedId", "Kế hoạch cây trồng không chọn giống vật nuôi")
		}
		return s.cropSubject(ctx, fe, v, in.VarietyId, cur)
	case api.PlanKindLivestock:
		if in.VarietyId != nil {
			fe.Add("varietyId", "Kế hoạch vật nuôi không chọn giống cây")
		}
		return s.livestockSubject(ctx, fe, v, in.LivestockBreedId, cur)
	}
	fe.Add("kind", "Chọn cây trồng hoặc vật nuôi")
	return nil
}

// cropSubject: giống đang dùng trong danh mục; kế hoạch đang sửa giữ được giống của nó dù Admin đã ẩn.
func (s *service) cropSubject(ctx context.Context, fe *httpx.FieldErrors, v *planValues, id *uuid.UUID, cur *planRow) error {
	if id == nil {
		fe.Add("varietyId", "Chọn giống")
		return nil
	}
	va, ok, err := s.variety(ctx, *id)
	switch {
	case err != nil:
		return err
	case ok:
		cropID, varietyID := va.CropId, va.Id
		v.cropID, v.varietyID = &cropID, &varietyID
		v.cropName, v.cropGroup, v.varietyName = va.CropName, string(va.CropGroup), va.Name
		v.yieldUnit, v.harvestMode = va.YieldUnit, va.HarvestMode
	case cur != nil && cur.Kind == api.PlanKindCrop && eqID(cur.VarietyId, id):
		v.cropID, v.varietyID = cur.CropId, cur.VarietyId
		v.cropName, v.cropGroup, v.varietyName = cur.CropName, cur.CropGroup, cur.VarietyName
		v.yieldUnit, v.harvestMode = cur.YieldUnit, cur.HarvestMode
	default:
		fe.Add("varietyId", "Chọn giống")
	}
	return nil
}

// livestockSubject: giống vật nuôi đang dùng (vật nuôi chưa ẩn); đơn vị xuất chuồng theo giống, xuất chuồng nhiều đợt.
func (s *service) livestockSubject(ctx context.Context, fe *httpx.FieldErrors, v *planValues, id *uuid.UUID, cur *planRow) error {
	if id == nil {
		fe.Add("livestockBreedId", "Chọn giống")
		return nil
	}
	b, ok, err := s.breed(ctx, *id)
	switch {
	case err != nil:
		return err
	case ok:
		livestockID, breedID := b.LivestockId, b.Id
		v.livestockID, v.breedID = &livestockID, &breedID
		v.cropName, v.cropGroup, v.varietyName, v.yieldUnit = b.LivestockName, "", b.Name, b.YieldUnit
	case cur != nil && cur.Kind == api.PlanKindLivestock && eqID(cur.LivestockBreedId, id):
		v.livestockID, v.breedID = cur.LivestockId, cur.LivestockBreedId
		v.cropName, v.cropGroup, v.varietyName, v.yieldUnit = cur.CropName, "", cur.VarietyName, cur.YieldUnit
	default:
		fe.Add("livestockBreedId", "Chọn giống")
		return nil
	}
	v.harvestMode = api.HarvestModeMultiple
	return nil
}

// subject trả loài (cây hoặc vật nuôi) và giống của kế hoạch đã kiểm; ok false khi chưa có.
func (v planValues) subject() (uuid.UUID, uuid.UUID, bool) {
	if v.kind == api.PlanKindLivestock {
		if v.livestockID == nil || v.breedID == nil {
			return uuid.Nil, uuid.Nil, false
		}
		return *v.livestockID, *v.breedID, true
	}
	if v.cropID == nil || v.varietyID == nil {
		return uuid.Nil, uuid.Nil, false
	}
	return *v.cropID, *v.varietyID, true
}

// processBreed trả giống riêng của quy trình theo loại kế hoạch (nil là quy trình chung của loài).
func processBreed(kind api.PlanKind, p api.ProcessSummary) (*uuid.UUID, *string) {
	if kind == api.PlanKindLivestock {
		return p.LivestockBreedId, p.LivestockBreedName
	}
	return p.VarietyId, p.VarietyName
}

// subjectProcesses trả quy trình Đang dùng của cây (hoặc vật nuôi), bỏ quy trình riêng của giống khác (FN-14 B4).
func (s *service) subjectProcesses(ctx context.Context, kind api.PlanKind, subjectID, breedID uuid.UUID) ([]api.ProcessSummary, error) {
	f := catalog.ProcessFilter{Public: true}
	if kind == api.PlanKindLivestock {
		f.LivestockID = &subjectID
	} else {
		f.CropID = &subjectID
	}
	l, err := s.cat.ListProcesses(ctx, f)
	if err != nil {
		return nil, err
	}
	out := make([]api.ProcessSummary, 0, len(l.Items))
	for _, p := range l.Items {
		if own, _ := processBreed(kind, p); own != nil && *own != breedID {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// memberAmount kiểm phần của một thành viên: diện tích (cây trồng) hoặc số con (vật nuôi); cộng vào tổng của kế hoạch.
func memberAmount(fe *httpx.FieldErrors, v *planValues, path string, m api.PlanMemberInput) (api.PlanMemberInput, bool) {
	if v.kind == api.PlanKindLivestock {
		ok := true
		if deref(m.AreaHa) != "" {
			fe.Add(path+".areaHa", "Kế hoạch vật nuôi nhập số con, không nhập diện tích")
			ok = false
		}
		switch {
		case m.HeadCount == nil || *m.HeadCount < 1:
			fe.Add(path+".headCount", "Nhập số con lớn hơn 0")
			return m, false
		case *m.HeadCount > maxHeads:
			fe.Add(path+".headCount", fmt.Sprintf("Số con tối đa %d", maxHeads))
			return m, false
		}
		v.heads += *m.HeadCount
		n := *m.HeadCount
		return api.PlanMemberInput{StaffId: m.StaffId, HeadCount: &n}, ok
	}
	if m.HeadCount != nil {
		fe.Add(path+".headCount", "Kế hoạch cây trồng nhập diện tích, không nhập số con")
	}
	a, ok := parsePositive(deref(m.AreaHa))
	if !ok {
		fe.Add(path+".areaHa", "Nhập diện tích lớn hơn 0")
		return m, false
	}
	v.area.Add(v.area, a)
	x := fmtQty(a)
	return api.PlanMemberInput{StaffId: m.StaffId, AreaHa: &x}, m.HeadCount == nil
}

// checkHeadTotal kiểm tổng số con của kế hoạch vật nuôi.
func checkHeadTotal(fe *httpx.FieldErrors, v planValues) {
	if v.kind == api.PlanKindLivestock && v.heads > maxHeads {
		fe.Add("members", fmt.Sprintf("Tổng số con tối đa %d", maxHeads))
	}
}

// sameMembers so thành viên đã lưu với thành viên gửi lên (cùng người, cùng diện tích hoặc số con).
func sameMembers(kind api.PlanKind, members []api.PlanMember, in []api.PlanMemberInput) bool {
	if len(members) != len(in) {
		return false
	}
	want := make(map[uuid.UUID]api.PlanMember, len(members))
	for _, m := range members {
		want[m.StaffId] = m
	}
	for _, m := range in {
		w, found := want[m.StaffId]
		if !found {
			return false
		}
		if kind == api.PlanKindLivestock {
			if m.HeadCount == nil || w.HeadCount == nil || *m.HeadCount != *w.HeadCount {
				return false
			}
			continue
		}
		a, ok := parsePositive(deref(m.AreaHa))
		if !ok || a.Cmp(rat(w.AreaHa)) != 0 {
			return false
		}
	}
	return true
}

// machineFilter là loại máy dùng được cho kế hoạch: máy Chăn nuôi với kế hoạch vật nuôi; máy Trồng trọt theo nhóm cây
// với kế hoạch cây trồng.
func machineFilter(p planRow) catalog.MachineTypeFilter {
	if p.Kind == api.PlanKindLivestock {
		domain := api.MachineDomainLivestock
		return catalog.MachineTypeFilter{Domain: &domain, VisibleOnly: true}
	}
	domain, group := api.MachineDomainCrop, api.CropGroup(p.CropGroup)
	return catalog.MachineTypeFilter{Domain: &domain, CropGroup: &group, VisibleOnly: true}
}

// checkHeadsOut kiểm đợt xuất chuồng: số con bắt buộc, tổng các đợt không vượt số con của kế hoạch; không ghi diện
// tích, độ ẩm. otherHeads là số con các đợt khác.
func checkHeadsOut(fe *httpx.FieldErrors, p planRow, in api.HarvestInput, otherHeads int) *int {
	if deref(in.AreaHa) != "" {
		fe.Add("areaHa", "Xuất chuồng không ghi diện tích")
	}
	if deref(in.MoisturePct) != "" {
		fe.Add("moisturePct", "Độ ẩm chỉ ghi với lúa")
	}
	if in.HeadCount == nil || *in.HeadCount < 1 {
		fe.Add("headCount", "Nhập số con xuất chuồng lớn hơn 0")
		return nil
	}
	planned := 0
	if p.HeadCount != nil {
		planned = *p.HeadCount
	}
	if left := planned - otherHeads; *in.HeadCount > left {
		fe.Add("headCount", fmt.Sprintf("Tổng số con xuất chuồng vượt số con của kế hoạch (còn %d con)", max(left, 0)))
		return nil
	}
	n := *in.HeadCount
	return &n
}
