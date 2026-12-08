package production

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FN-14 Kế hoạch sản xuất.

// viNum viết số theo kiểu Việt Nam trong câu báo lỗi ("86.5" → "86,5").
func viNum(s string) string { return strings.ReplaceAll(s, ".", ",") }

// seasons đọc mùa vụ Admin tạo của một năm (nil là mọi năm).
func (s *service) seasons(ctx context.Context, year *int) ([]api.Season, error) {
	l, err := s.cat.ListSeasons(ctx, year)
	if err != nil {
		return nil, err
	}
	return l.Items, nil
}

func (s *service) season(ctx context.Context, id uuid.UUID) (api.Season, error) {
	all, err := s.seasons(ctx, nil)
	if err != nil {
		return api.Season{}, err
	}
	for _, x := range all {
		if x.Id == id {
			return x, nil
		}
	}
	return api.Season{}, notFound()
}

// frame là khung vụ của HTX (Bước 1, G4-03); chưa chọn thì là khung chuẩn Admin.
func frame(se api.Season, frames map[uuid.UUID][2]time.Time) (time.Time, time.Time) {
	if f, ok := frames[se.Id]; ok {
		return f[0], f[1]
	}
	return day(se.StartsOn.Time), day(se.EndsOn.Time)
}

// occupancy là khoảng kế hoạch chiếm đất (BR-02): lịch gieo trồng; mùa "Cả năm" chiếm cả khung vụ.
func occupancy(kind api.SeasonKind, frameFrom, frameTo, starts, ends time.Time) (time.Time, time.Time) {
	if kind == api.SeasonKindWholeYear {
		return frameFrom, frameTo
	}
	return starts, ends
}

// landAreas trả diện tích loại đất HTX đã khai (FN-12, bản hiện hành), tên loại đất và tổng diện tích.
func (s *service) landAreas(ctx context.Context, htxID uuid.UUID) (map[uuid.UUID]api.LandArea, string, error) {
	p, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return nil, "", err
	}
	out := make(map[uuid.UUID]api.LandArea, len(p.LandAreas))
	for _, a := range p.LandAreas {
		out[a.LandTypeId] = a
	}
	return out, p.TotalAreaHa, nil
}

func (s *service) landFree(ctx context.Context, q querier, htxID, landType uuid.UUID, landTypeName string, from, to time.Time, exclude *uuid.UUID) (api.LandFree, error) {
	areas, _, err := s.landAreas(ctx, htxID)
	if err != nil {
		return api.LandFree{}, err
	}
	declared := new(big.Rat)
	if a, ok := areas[landType]; ok {
		declared = rat(a.AreaHa)
		landTypeName = a.LandTypeName
	}
	used, err := s.repo.usedArea(ctx, q, htxID, landType, from, to, exclude)
	if err != nil {
		return api.LandFree{}, err
	}
	free := new(big.Rat).Sub(declared, rat(used))
	return api.LandFree{
		LandTypeId: landType, LandTypeName: landTypeName,
		DeclaredHa: fmtQty(declared), UsedHa: fmtQty(rat(used)), FreeHa: fmtQty(free),
	}, nil
}

func (s *service) LandFree(ctx context.Context, htxID, seasonID, landTypeID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (api.LandFree, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.LandFree{}, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.LandFree{}, err
	}
	ff, ft := frame(se, frames)
	of, ot := occupancy(se.Kind, ff, ft, day(from), day(to))
	return s.landFree(ctx, s.repo.pool, htxID, landTypeID, "", of, ot, exclude)
}

func (s *service) ParcelOptions(ctx context.Context, htxID, seasonID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (api.PlanParcelOptionList, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.PlanParcelOptionList{}, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.PlanParcelOptionList{}, err
	}
	ff, ft := frame(se, frames)
	of, ot := occupancy(se.Kind, ff, ft, day(from), day(to))
	active := api.RecordStatusActive
	parcels, err := s.htx.ListParcels(ctx, htxID, &active)
	if err != nil {
		return api.PlanParcelOptionList{}, err
	}
	busy, err := s.repo.busyParcels(ctx, s.repo.pool, htxID, of, ot, exclude, false)
	if err != nil {
		return api.PlanParcelOptionList{}, err
	}
	out := api.PlanParcelOptionList{Items: make([]api.PlanParcelOption, 0, len(parcels.Items))}
	for _, p := range parcels.Items {
		o := api.PlanParcelOption{Id: p.Id, Code: p.Code, Name: p.Name, LandTypeId: p.LandTypeId, LandTypeName: p.LandTypeName, AreaHa: p.AreaHa}
		if b, ok := busy[p.Id]; ok {
			o.BusyWith = &b
		}
		out.Items = append(out.Items, o)
	}
	return out, nil
}

// variety tìm giống đang dùng trong danh mục.
func (s *service) variety(ctx context.Context, id uuid.UUID) (api.Variety, bool, error) {
	l, err := s.cat.ListVarieties(ctx, catalog.VarietyFilter{VisibleOnly: true})
	if err != nil {
		return api.Variety{}, false, err
	}
	for _, v := range l.Items {
		if v.Id == id {
			return v, true, nil
		}
	}
	return api.Variety{}, false, nil
}

// activeProcesses trả quy trình Đang dùng của cây (FN-14 B4, tiền điều kiện FN-05).
func (s *service) activeProcesses(ctx context.Context, cropID uuid.UUID) ([]api.ProcessSummary, error) {
	l, err := s.cat.ListProcesses(ctx, catalog.ProcessFilter{Public: true, CropID: &cropID})
	if err != nil {
		return nil, err
	}
	return l.Items, nil
}

func stepCount(d api.ProcessDetail) int {
	n := 0
	for _, st := range d.Stages {
		n += len(st.Steps)
	}
	return n
}

func (s *service) ProcessOptions(ctx context.Context, varietyID uuid.UUID) (api.PlanProcessOptionList, error) {
	v, ok, err := s.variety(ctx, varietyID)
	if err != nil {
		return api.PlanProcessOptionList{}, err
	}
	if !ok {
		return api.PlanProcessOptionList{}, httpx.InvalidField("varietyId", "Chọn giống")
	}
	list, err := s.activeProcesses(ctx, v.CropId)
	if err != nil {
		return api.PlanProcessOptionList{}, err
	}
	out := api.PlanProcessOptionList{Items: []api.PlanProcessOption{}}
	for _, p := range list {
		if p.VarietyId != nil && *p.VarietyId != varietyID {
			continue // quy trình riêng của giống khác
		}
		d, err := s.cat.GetProcess(ctx, p.Id, true)
		if err != nil {
			return out, err
		}
		o := api.PlanProcessOption{
			Id: p.Id, Code: p.Code, Version: d.Version, VarietyId: p.VarietyId, VarietyName: p.VarietyName,
			StageCount: len(d.Stages), StepCount: stepCount(d), PublishedAt: publishedAt(d), Suggested: p.VarietyId != nil,
		}
		names := []string{}
		for _, st := range d.Stages {
			for _, step := range st.Steps {
				names = append(names, step.Name)
			}
		}
		o.StepNames = &names
		out.Items = append(out.Items, o)
	}
	// Gợi ý theo giống lên đầu (KHBuoc3 "Gợi ý theo giống").
	slices.SortStableFunc(out.Items, func(a, b api.PlanProcessOption) int {
		switch {
		case a.Suggested == b.Suggested:
			return strings.Compare(a.Code, b.Code)
		case a.Suggested:
			return -1
		}
		return 1
	})
	return out, nil
}

func publishedAt(d api.ProcessDetail) time.Time {
	for _, v := range d.Versions {
		if v.Version == d.Version && v.PublishedAt != nil {
			return *v.PublishedAt
		}
	}
	return d.UpdatedAt
}

func (s *service) ProcessOption(ctx context.Context, id uuid.UUID) (api.ProcessDetail, error) {
	d, err := s.cat.GetProcess(ctx, id, true)
	if err != nil {
		return d, err
	}
	if d.Status != api.ProcessStatusActive {
		return api.ProcessDetail{}, notFound()
	}
	return d, nil
}

// planValues là PlanInput đã kiểm.
type planValues struct {
	season             api.Season
	frameFrom, frameTo time.Time
	cropID             uuid.UUID
	cropName           string
	cropGroup          string
	varietyID          uuid.UUID
	varietyName        string
	yieldUnit          api.YieldUnit
	harvestMode        api.HarvestMode
	process            api.ProcessDetail
	landType           uuid.UUID
	landTypeName       string
	parcels            []api.PlanParcelInput
	area               *big.Rat
	starts, ends       time.Time
	occFrom, occTo     time.Time
	expected           *big.Rat
	intercrop          bool
	copiedFrom         *uuid.UUID
}

// checkPlan kiểm kế hoạch (FN-14 B2–B4, luồng ngoại lệ). cur là kế hoạch đang sửa: giống, quy trình đang dùng
// của kế hoạch giữ được dù Admin đã ẩn.
func (s *service) checkPlan(ctx context.Context, htxID uuid.UUID, in api.PlanInput, cur *planRow) (planValues, error) {
	var fe httpx.FieldErrors
	v := planValues{starts: day(in.StartsOn.Time), ends: day(in.EndsOn.Time), intercrop: in.Intercrop, copiedFrom: in.CopiedFromId}
	se, err := s.season(ctx, in.SeasonId)
	if isCode(err, shared.CodeNotFound) {
		fe.Add("seasonId", "Chọn mùa vụ")
	} else if err != nil {
		return v, err
	}
	v.season = se
	if cur == nil && se.ClosedAt != nil {
		fe.Add("seasonId", "Mùa vụ đã đóng, không lập thêm kế hoạch")
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return v, err
	}
	v.frameFrom, v.frameTo = frame(se, frames)

	switch va, ok, err := s.variety(ctx, in.VarietyId); {
	case err != nil:
		return v, err
	case ok:
		v.cropID, v.cropName, v.cropGroup = va.CropId, va.CropName, string(va.CropGroup)
		v.varietyID, v.varietyName, v.yieldUnit, v.harvestMode = va.Id, va.Name, va.YieldUnit, va.HarvestMode
	case cur != nil && cur.VarietyId == in.VarietyId:
		v.cropID, v.cropName, v.cropGroup = cur.CropId, cur.CropName, cur.CropGroup
		v.varietyID, v.varietyName, v.yieldUnit, v.harvestMode = cur.VarietyId, cur.VarietyName, cur.YieldUnit, cur.HarvestMode
	default:
		fe.Add("varietyId", "Chọn giống")
	}

	if err := s.checkProcess(ctx, &fe, &v, in.ProcessId, cur); err != nil {
		return v, err
	}
	if !v.ends.After(v.starts) {
		fe.Add("endsOn", "Ngày kết thúc phải sau ngày bắt đầu")
	}
	v.occFrom, v.occTo = occupancy(se.Kind, v.frameFrom, v.frameTo, v.starts, v.ends)
	if e, ok := parsePositive(in.ExpectedYield); ok {
		v.expected = e
	} else {
		fe.Add("expectedYield", "Nhập sản lượng dự kiến lớn hơn 0")
	}
	if err := s.checkParcels(ctx, &fe, &v, htxID, in.Parcels); err != nil {
		return v, err
	}
	return v, fe.Err()
}

func (s *service) checkProcess(ctx context.Context, fe *httpx.FieldErrors, v *planValues, processID uuid.UUID, cur *planRow) error {
	if processID == uuid.Nil || v.cropID == uuid.Nil {
		if processID == uuid.Nil {
			fe.Add("processId", "Chưa chọn quy trình")
		}
		return nil
	}
	list, err := s.activeProcesses(ctx, v.cropID)
	if err != nil {
		return err
	}
	ok := slices.ContainsFunc(list, func(p api.ProcessSummary) bool {
		return p.Id == processID && (p.VarietyId == nil || *p.VarietyId == v.varietyID)
	})
	if !ok && (cur == nil || cur.ProcessId != processID) {
		fe.Add("processId", "Chưa chọn quy trình")
		return nil
	}
	d, err := s.cat.GetProcess(ctx, processID, true)
	if isCode(err, shared.CodeNotFound) {
		fe.Add("processId", "Chưa chọn quy trình")
		return nil
	}
	if err != nil {
		return err
	}
	if stepCount(d) == 0 {
		fe.Add("processId", "Quy trình chưa có bước nào")
	}
	v.process = d
	return nil
}

// checkParcels kiểm thửa (G4-01): thửa đang dùng của HTX, không trùng, diện tích trồng không vượt diện tích thửa,
// cùng một loại đất (G4-02: loại đất của kế hoạch lấy từ thửa).
func (s *service) checkParcels(ctx context.Context, fe *httpx.FieldErrors, v *planValues, htxID uuid.UUID, in []api.PlanParcelInput) error {
	if len(in) == 0 {
		fe.Add("parcels", "Chọn ít nhất một thửa")
		return nil
	}
	active := api.RecordStatusActive
	list, err := s.htx.ListParcels(ctx, htxID, &active)
	if err != nil {
		return err
	}
	byID := make(map[uuid.UUID]api.Parcel, len(list.Items))
	for _, p := range list.Items {
		byID[p.Id] = p
	}
	v.area = new(big.Rat)
	seen := map[uuid.UUID]bool{}
	for i, pp := range in {
		path := fmt.Sprintf("parcels[%d]", i)
		p, ok := byID[pp.ParcelId]
		if !ok || seen[pp.ParcelId] {
			fe.Add(path+".parcelId", "Chọn thửa")
			continue
		}
		seen[pp.ParcelId] = true
		if v.landType == uuid.Nil {
			v.landType, v.landTypeName = p.LandTypeId, p.LandTypeName
		} else if p.LandTypeId != v.landType {
			fe.Add(path+".parcelId", "Các thửa trong một kế hoạch phải cùng loại đất")
			continue
		}
		a, ok := parsePositive(pp.AreaHa)
		if !ok {
			fe.Add(path+".areaHa", "Nhập diện tích lớn hơn 0")
			continue
		}
		if a.Cmp(rat(p.AreaHa)) > 0 {
			fe.Add(path+".areaHa", fmt.Sprintf("Diện tích trồng không vượt diện tích thửa (%s ha)", viNum(p.AreaHa)))
			continue
		}
		v.area.Add(v.area, a)
		v.parcels = append(v.parcels, api.PlanParcelInput{ParcelId: pp.ParcelId, AreaHa: fmtQty(a)})
	}
	return nil
}

// checkLand kiểm trong transaction đã khóa HTX: đất còn trống (BR-02, AC-01) và thửa chồng thời gian (BR-03, AC-05).
func (s *service) checkLand(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, v planValues, exclude *uuid.UUID) (api.LandFree, error) {
	free, err := s.landFree(ctx, tx, htxID, v.landType, v.landTypeName, v.occFrom, v.occTo, exclude)
	if err != nil {
		return free, err
	}
	var fe httpx.FieldErrors
	if !v.intercrop && v.area.Cmp(rat(free.FreeHa)) > 0 {
		left := rat(free.FreeHa)
		if left.Sign() < 0 {
			left = new(big.Rat)
		}
		fe.Add("parcels", fmt.Sprintf("Diện tích vượt đất %s còn trống (%s ha). Giảm diện tích hoặc sửa khai báo HTX.",
			strings.ToLower(free.LandTypeName), viNum(fmtQty(left))))
	}
	if !v.intercrop {
		busy, err := s.repo.busyParcels(ctx, tx, htxID, v.occFrom, v.occTo, exclude, true)
		if err != nil {
			return free, err
		}
		for i, pp := range v.parcels {
			if label, ok := busy[pp.ParcelId]; ok {
				fe.Add(fmt.Sprintf("parcels[%d].parcelId", i),
					fmt.Sprintf("Thửa đã thuộc kế hoạch %s cùng thời gian. Chọn thửa khác hoặc đánh dấu Xen canh.", label))
			}
		}
	}
	return free, fe.Err()
}

type snapshot struct {
	LandTypeID uuid.UUID `json:"landTypeId"`
	DeclaredHa string    `json:"declaredHa"`
	UsedHa     string    `json:"usedHa"`
	FreeHa     string    `json:"freeHa"`
	AreaHa     string    `json:"areaHa"`
}

func (s *service) CreatePlan(ctx context.Context, htxID uuid.UUID, actor Actor, in api.PlanInput) (api.PlanDetail, error) {
	if in.Id == nil || *in.Id == uuid.Nil {
		return api.PlanDetail{}, httpx.InvalidField("id", "Thiếu id kế hoạch")
	}
	v, err := s.checkPlan(ctx, htxID, in, nil)
	if err != nil {
		return api.PlanDetail{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockHtx(ctx, tx, htxID); err != nil {
			return err
		}
		free, err := s.checkLand(ctx, tx, htxID, v, nil)
		if err != nil {
			return err
		}
		snap := snapshot{LandTypeID: v.landType, DeclaredHa: free.DeclaredHa, UsedHa: free.UsedHa, FreeHa: free.FreeHa, AreaHa: fmtQty(v.area)}
		if err := s.repo.insertPlan(ctx, tx, htxID, actor.ID, *in.Id, v, snap, now); err != nil {
			return err
		}
		if err := s.repo.replaceParcels(ctx, tx, htxID, *in.Id, v.parcels); err != nil {
			return err
		}
		if err := s.repo.generateSteps(ctx, tx, htxID, *in.Id, v.process, v.starts, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "plan.create", "plan", *in.Id, nil, in, now)
	})
	if err != nil {
		return api.PlanDetail{}, err
	}
	return s.GetPlan(ctx, htxID, *in.Id)
}

func (s *service) GetPlan(ctx context.Context, htxID, id uuid.UUID) (api.PlanDetail, error) {
	today := vnToday(s.now())
	p, err := s.repo.plan(ctx, s.repo.pool, htxID, id, today, false)
	if err != nil {
		return api.PlanDetail{}, err
	}
	return s.detail(ctx, htxID, p, nil)
}

// detail dựng PlanDetail; parcels nil thì đọc danh sách thửa của HTX.
func (s *service) detail(ctx context.Context, htxID uuid.UUID, p planRow, parcels map[uuid.UUID]api.Parcel) (api.PlanDetail, error) {
	if parcels == nil {
		var err error
		if parcels, err = s.parcelMap(ctx, htxID); err != nil {
			return api.PlanDetail{}, err
		}
	}
	pp, err := s.repo.planParcels(ctx, s.repo.pool, htxID, p.Id)
	if err != nil {
		return api.PlanDetail{}, err
	}
	free, err := s.landFree(ctx, s.repo.pool, htxID, p.LandTypeId, p.LandTypeName, p.occupiedFrom, p.occupiedTo, nil)
	if err != nil {
		return api.PlanDetail{}, err
	}
	out := api.PlanDetail{
		Plan: p.PlanSummary, Parcels: make([]api.PlanParcel, 0, len(pp)), LandFree: free, HasDiary: hasDiary(p),
		HarvestFinished: p.harvestFinishedAt != nil, ClosedAt: p.closedAt, SkippedSteps: p.skippedSteps,
	}
	for _, x := range pp {
		par := parcels[x.ParcelId]
		out.Parcels = append(out.Parcels, api.PlanParcel{ParcelId: x.ParcelId, Code: par.Code, Name: par.Name, AreaHa: x.AreaHa})
	}
	next, err := s.repo.nextStep(ctx, s.repo.pool, htxID, p.Id)
	if err != nil {
		return api.PlanDetail{}, err
	}
	out.NextStep = next
	return out, nil
}

func (s *service) UpdatePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.PlanInput) (api.PlanDetail, error) {
	today := vnToday(s.now())
	cur, err := s.repo.plan(ctx, s.repo.pool, htxID, id, today, false)
	if err != nil {
		return api.PlanDetail{}, err
	}
	if cur.Status == api.PlanStatusClosed {
		return api.PlanDetail{}, apperr.New(shared.CodePlanClosed)
	}
	if hasDiary(cur) {
		// AC-03: đã có nhật ký thì chỉ sửa thời gian; giữ nguyên mọi trường khác của kế hoạch.
		parcels, err := s.repo.planParcels(ctx, s.repo.pool, htxID, id)
		if err != nil {
			return api.PlanDetail{}, err
		}
		if err := onlyDatesChanged(cur, parcels, in); err != nil {
			return api.PlanDetail{}, err
		}
	}
	v, err := s.checkPlan(ctx, htxID, in, &cur)
	if err != nil {
		return api.PlanDetail{}, err
	}
	if v.season.Id != cur.SeasonId {
		return api.PlanDetail{}, httpx.InvalidField("seasonId", "Không đổi mùa vụ của kế hoạch; bỏ kế hoạch rồi lập lại")
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockHtx(ctx, tx, htxID); err != nil {
			return err
		}
		locked, err := s.repo.plan(ctx, tx, htxID, id, today, true)
		if err != nil {
			return err
		}
		if locked.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		if hasDiary(locked) != hasDiary(cur) {
			return apperr.New(shared.CodeConflict)
		}
		if _, err := s.checkLand(ctx, tx, htxID, v, &id); err != nil {
			return err
		}
		if err := s.repo.updatePlan(ctx, tx, htxID, actor.ID, id, v, now); err != nil {
			return err
		}
		if err := s.repo.replaceParcels(ctx, tx, htxID, id, v.parcels); err != nil {
			return err
		}
		if !hasDiary(cur) && (cur.ProcessId != v.process.Id || cur.ProcessVersion != v.process.Version) {
			// Chưa có nhật ký: đổi quy trình thì sinh lại các bước theo bản mới (BR-05).
			if err := s.repo.deleteSteps(ctx, tx, htxID, id); err != nil {
				return err
			}
			if err := s.repo.generateSteps(ctx, tx, htxID, id, v.process, v.starts, now); err != nil {
				return err
			}
		} else if err := s.repo.shiftDueDates(ctx, tx, htxID, id, v.starts); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "plan.update", "plan", id, cur.PlanSummary, in, now)
	})
	if err != nil {
		return api.PlanDetail{}, err
	}
	return s.GetPlan(ctx, htxID, id)
}

// onlyDatesChanged báo lỗi ở trường khác thời gian khi kế hoạch đã có nhật ký (FN-14 luồng ngoại lệ, AC-03).
func onlyDatesChanged(cur planRow, parcels []api.PlanParcelInput, in api.PlanInput) error {
	const msg = "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian"
	var fe httpx.FieldErrors
	if in.VarietyId != cur.VarietyId {
		fe.Add("varietyId", msg)
	}
	if in.ProcessId != cur.ProcessId {
		fe.Add("processId", msg)
	}
	if in.Intercrop != cur.Intercrop {
		fe.Add("intercrop", msg)
	}
	if e, ok := parsePositive(in.ExpectedYield); !ok || e.Cmp(rat(cur.ExpectedYield)) != 0 {
		fe.Add("expectedYield", msg)
	}
	same := len(parcels) == len(in.Parcels)
	if same {
		want := map[uuid.UUID]string{}
		for _, p := range parcels {
			want[p.ParcelId] = p.AreaHa
		}
		for _, p := range in.Parcels {
			a, ok := parsePositive(p.AreaHa)
			w, found := want[p.ParcelId]
			if !ok || !found || a.Cmp(rat(w)) != 0 {
				same = false
			}
		}
	}
	if !same {
		fe.Add("parcels", msg)
	}
	return fe.Err()
}

func (s *service) RemovePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.Removed, error) {
	today, now := vnToday(s.now()), s.now()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		p, err := s.repo.plan(ctx, tx, htxID, id, today, true)
		if err != nil {
			return err
		}
		if p.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		if hasDiary(p) {
			return httpx.InvalidField("id", "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian, không bỏ khỏi kế hoạch được")
		}
		if err := audit(ctx, tx, htxID, actor.ID, "plan.remove", "plan", id, p.PlanSummary, nil, now); err != nil {
			return err
		}
		return s.repo.deletePlan(ctx, tx, htxID, id)
	})
	if err != nil {
		return api.Removed{}, err
	}
	return api.Removed{Id: id}, nil
}

// ClosePlan là "Chốt vụ" (BR-06, BR-07): chỉ Quản lý HTX; ghi số bước đến hạn chưa xác nhận.
func (s *service) ClosePlan(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID) (api.PlanDetail, error) {
	if !actor.Manager {
		return api.PlanDetail{}, apperr.New(shared.CodeForbidden)
	}
	today, now := vnToday(s.now()), s.now()
	err := s.repo.inTx(ctx, func(tx pgx.Tx) error {
		p, err := s.repo.plan(ctx, tx, htxID, id, today, true)
		if err != nil {
			return err
		}
		if p.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		if err := s.requireStocktake(ctx, tx, htxID, p.SeasonId, today); err != nil {
			return err
		}
		if err := s.repo.closePlan(ctx, tx, htxID, actor.ID, id, p.DueCount, now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "plan.close", "plan", id, nil, map[string]int{"skippedSteps": p.DueCount}, now)
	})
	if err != nil {
		return api.PlanDetail{}, err
	}
	return s.GetPlan(ctx, htxID, id)
}

func (s *service) SendFeedback(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ProcessFeedbackInput) (api.Removed, error) {
	content := strings.TrimSpace(in.Content)
	var fe httpx.FieldErrors
	if content == "" {
		fe.Add("content", "Nhập nội dung góp ý")
	} else if len([]rune(content)) > 2000 {
		fe.Add("content", "Góp ý tối đa 2000 ký tự")
	}
	d, err := s.cat.GetProcess(ctx, in.ProcessId, true)
	if isCode(err, shared.CodeNotFound) {
		fe.Add("processId", "Chọn quy trình")
	} else if err != nil {
		return api.Removed{}, err
	} else if !slices.ContainsFunc(d.Versions, func(v api.ProcessVersionInfo) bool { return v.Version == in.Version && v.Published }) {
		fe.Add("version", "Bản quy trình không hợp lệ")
	}
	if err := fe.Err(); err != nil {
		return api.Removed{}, err
	}
	id := uuid.Must(uuid.NewV7())
	if in.Id != nil && *in.Id != uuid.Nil {
		id = *in.Id
	}
	if err := s.repo.insertFeedback(ctx, htxID, actor.ID, id, in.ProcessId, in.Version, content, s.now()); err != nil {
		return api.Removed{}, err
	}
	return api.Removed{Id: id}, nil
}
