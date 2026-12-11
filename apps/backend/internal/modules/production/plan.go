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

// totalArea trả tổng diện tích canh tác HTX đã khai (FN-12, bản hiện hành); chưa khai là "0".
func (s *service) totalArea(ctx context.Context, htxID uuid.UUID) (string, error) {
	p, err := s.htx.Profile(ctx, htxID, false)
	if err != nil {
		return "", err
	}
	return p.TotalAreaHa, nil
}

// landFree là đất còn trống (BR-02): tổng diện tích đã khai trừ các kế hoạch chồng thời gian.
func (s *service) landFree(ctx context.Context, q querier, htxID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (api.LandFree, error) {
	total, err := s.totalArea(ctx, htxID)
	if err != nil {
		return api.LandFree{}, err
	}
	declared := rat(total)
	used, err := s.repo.usedArea(ctx, q, htxID, from, to, exclude)
	if err != nil {
		return api.LandFree{}, err
	}
	free := new(big.Rat).Sub(declared, rat(used))
	return api.LandFree{DeclaredHa: fmtQty(declared), UsedHa: fmtQty(rat(used)), FreeHa: fmtQty(free)}, nil
}

func (s *service) LandFree(ctx context.Context, htxID, seasonID uuid.UUID, from, to time.Time, exclude *uuid.UUID) (api.LandFree, error) {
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
	return s.landFree(ctx, s.repo.pool, htxID, of, ot, exclude)
}

func (s *service) MemberOptions(ctx context.Context, htxID uuid.UUID) (api.PlanMemberOptionList, error) {
	items, err := s.repo.activeMembers(ctx, s.repo.pool, htxID)
	return api.PlanMemberOptionList{Items: items}, err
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

func stepCount(d api.ProcessDetail) int {
	n := 0
	for _, st := range d.Stages {
		n += len(st.Steps)
	}
	return n
}

// optionSubject đọc loài và giống để chọn quy trình: giống cây (kế hoạch cây trồng) hoặc giống vật nuôi.
func (s *service) optionSubject(ctx context.Context, varietyID, breedID *uuid.UUID) (api.PlanKind, uuid.UUID, uuid.UUID, error) {
	switch {
	case varietyID != nil && breedID == nil:
		v, ok, err := s.variety(ctx, *varietyID)
		if err != nil {
			return "", uuid.Nil, uuid.Nil, err
		}
		if !ok {
			return "", uuid.Nil, uuid.Nil, httpx.InvalidField("varietyId", "Chọn giống")
		}
		return api.PlanKindCrop, v.CropId, v.Id, nil
	case breedID != nil && varietyID == nil:
		b, ok, err := s.breed(ctx, *breedID)
		if err != nil {
			return "", uuid.Nil, uuid.Nil, err
		}
		if !ok {
			return "", uuid.Nil, uuid.Nil, httpx.InvalidField("livestockBreedId", "Chọn giống")
		}
		return api.PlanKindLivestock, b.LivestockId, b.Id, nil
	}
	return "", uuid.Nil, uuid.Nil, httpx.InvalidField("varietyId", "Chọn giống cây hoặc giống vật nuôi")
}

func (s *service) ProcessOptions(ctx context.Context, varietyID, breedID *uuid.UUID) (api.PlanProcessOptionList, error) {
	kind, subjectID, breed, err := s.optionSubject(ctx, varietyID, breedID)
	if err != nil {
		return api.PlanProcessOptionList{}, err
	}
	list, err := s.subjectProcesses(ctx, kind, subjectID, breed)
	if err != nil {
		return api.PlanProcessOptionList{}, err
	}
	out := api.PlanProcessOptionList{Items: []api.PlanProcessOption{}}
	for _, p := range list {
		d, err := s.cat.GetProcess(ctx, p.Id, true)
		if err != nil {
			return out, err
		}
		own, ownName := processBreed(kind, p)
		o := api.PlanProcessOption{
			Id: p.Id, Code: p.Code, Name: p.Name, Version: d.Version, VarietyId: own, VarietyName: ownName,
			StageCount: len(d.Stages), StepCount: stepCount(d), PublishedAt: publishedAt(d), Suggested: own != nil,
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
	kind               api.PlanKind
	cropID, varietyID  *uuid.UUID // kế hoạch cây trồng
	livestockID        *uuid.UUID // kế hoạch vật nuôi
	breedID            *uuid.UUID
	cropName           string // tên cây hoặc tên vật nuôi
	cropGroup          string // rỗng với vật nuôi
	varietyName        string // tên giống cây hoặc giống vật nuôi
	yieldUnit          api.YieldUnit
	harvestMode        api.HarvestMode
	process            api.ProcessDetail
	members            []api.PlanMemberInput
	area               *big.Rat // tổng diện tích thành viên; 0 với vật nuôi
	heads              int      // tổng số con thành viên (vật nuôi)
	starts, ends       time.Time
	occFrom, occTo     time.Time
	expected           *big.Rat
	copiedFrom         *uuid.UUID
}

// checkPlan kiểm kế hoạch (FN-14 B2–B4, luồng ngoại lệ). cur là kế hoạch đang sửa: giống, quy trình đang dùng
// của kế hoạch giữ được dù Admin đã ẩn.
func (s *service) checkPlan(ctx context.Context, htxID uuid.UUID, in api.PlanInput, cur *planRow) (planValues, error) {
	var fe httpx.FieldErrors
	v := planValues{starts: day(in.StartsOn.Time), ends: day(in.EndsOn.Time), copiedFrom: in.CopiedFromId}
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

	if err := s.checkSubject(ctx, &fe, &v, in, cur); err != nil {
		return v, err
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
	if err := s.checkMembers(ctx, &fe, &v, htxID, in.Members, cur); err != nil {
		return v, err
	}
	return v, fe.Err()
}

func (s *service) checkProcess(ctx context.Context, fe *httpx.FieldErrors, v *planValues, processID uuid.UUID, cur *planRow) error {
	subjectID, breedID, has := v.subject()
	if processID == uuid.Nil || !has {
		if processID == uuid.Nil {
			fe.Add("processId", "Chưa chọn quy trình")
		}
		return nil
	}
	list, err := s.subjectProcesses(ctx, v.kind, subjectID, breedID)
	if err != nil {
		return err
	}
	ok := slices.ContainsFunc(list, func(p api.ProcessSummary) bool { return p.Id == processID })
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

// checkMembers kiểm thành viên tham gia (đổi 09/12, bỏ thửa): Thành viên HTX đang tham gia của HTX, không trùng, diện
// tích lớn hơn 0; diện tích kế hoạch là tổng. cur là kế hoạch đang sửa: thành viên đã có trong kế hoạch giữ được dù
// nay đã ngừng tham gia; chỉ thành viên thêm mới phải đang tham gia.
func (s *service) checkMembers(ctx context.Context, fe *httpx.FieldErrors, v *planValues, htxID uuid.UUID,
	in []api.PlanMemberInput, cur *planRow) error {
	if len(in) == 0 {
		fe.Add("members", "Chọn ít nhất một thành viên tham gia")
		return nil
	}
	list, err := s.repo.activeMembers(ctx, s.repo.pool, htxID)
	if err != nil {
		return err
	}
	active := make(map[uuid.UUID]bool, len(list))
	for _, m := range list {
		active[m.Id] = true
	}
	if cur != nil {
		existing, err := s.repo.planMembers(ctx, s.repo.pool, htxID, []uuid.UUID{cur.Id})
		if err != nil {
			return err
		}
		for _, m := range existing[cur.Id] {
			active[m.StaffId] = true
		}
	}
	v.area = new(big.Rat)
	seen := map[uuid.UUID]bool{}
	for i, m := range in {
		path := fmt.Sprintf("members[%d]", i)
		if !active[m.StaffId] || seen[m.StaffId] {
			fe.Add(path+".staffId", "Chọn thành viên HTX đang tham gia")
			continue
		}
		seen[m.StaffId] = true
		if x, ok := memberAmount(fe, v, path, m); ok {
			v.members = append(v.members, x)
		}
	}
	checkHeadTotal(fe, *v)
	return nil
}

// checkLand kiểm trong transaction đã khóa HTX: đất còn trống (BR-02, AC-01).
func (s *service) checkLand(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, v planValues, exclude *uuid.UUID) (api.LandFree, error) {
	free, err := s.landFree(ctx, tx, htxID, v.occFrom, v.occTo, exclude)
	if err != nil {
		return free, err
	}
	var fe httpx.FieldErrors
	if v.area.Cmp(rat(free.FreeHa)) > 0 {
		left := rat(free.FreeHa)
		if left.Sign() < 0 {
			left = new(big.Rat)
		}
		fe.Add("members", fmt.Sprintf("Diện tích vượt đất còn trống (%s ha). Giảm diện tích hoặc sửa khai báo HTX.",
			viNum(fmtQty(left))))
	}
	return free, fe.Err()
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
		// Id đã dùng (gửi lại với Idempotency-Key khác): báo trùng, không kiểm đất (kế hoạch cũ đang chiếm đất).
		if exists, err := s.repo.planExists(ctx, tx, htxID, *in.Id); err != nil {
			return err
		} else if exists {
			return apperr.New(shared.CodeConflict)
		}
		// Kế hoạch vật nuôi không chiếm đất: không kiểm đất còn trống, không chụp diện tích.
		snap := map[string]string{}
		if v.kind == api.PlanKindCrop {
			free, err := s.checkLand(ctx, tx, htxID, v, nil)
			if err != nil {
				return err
			}
			snap = map[string]string{"declaredHa": free.DeclaredHa, "usedHa": free.UsedHa, "freeHa": free.FreeHa, "areaHa": fmtQty(v.area)}
		}
		if err := s.repo.insertPlan(ctx, tx, htxID, actor.ID, *in.Id, v, snap, now); err != nil {
			return err
		}
		if err := s.repo.replaceMembers(ctx, tx, htxID, *in.Id, v.members); err != nil {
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
	return s.detail(ctx, htxID, p)
}

// detail dựng PlanDetail kèm thành viên tham gia.
func (s *service) detail(ctx context.Context, htxID uuid.UUID, p planRow) (api.PlanDetail, error) {
	members, err := s.repo.planMembers(ctx, s.repo.pool, htxID, []uuid.UUID{p.Id})
	if err != nil {
		return api.PlanDetail{}, err
	}
	free, err := s.landFree(ctx, s.repo.pool, htxID, p.occupiedFrom, p.occupiedTo, nil)
	if err != nil {
		return api.PlanDetail{}, err
	}
	out := api.PlanDetail{
		Plan: p.PlanSummary, Members: members[p.Id], LandFree: free, HasDiary: hasDiary(p),
		HarvestFinished: p.harvestFinishedAt != nil, ClosedAt: p.closedAt, SkippedSteps: p.skippedSteps,
	}
	if out.Members == nil {
		out.Members = []api.PlanMember{}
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
		members, err := s.repo.planMembers(ctx, s.repo.pool, htxID, []uuid.UUID{id})
		if err != nil {
			return api.PlanDetail{}, err
		}
		if err := onlyDatesChanged(cur, members[id], in); err != nil {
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
		if v.kind == api.PlanKindCrop {
			if _, err := s.checkLand(ctx, tx, htxID, v, &id); err != nil {
				return err
			}
		}
		if err := s.repo.updatePlan(ctx, tx, htxID, actor.ID, id, v, now); err != nil {
			return err
		}
		if err := s.repo.replaceMembers(ctx, tx, htxID, id, v.members); err != nil {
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
		} else if err := s.repo.recomputeDueDates(ctx, tx, htxID, id); err != nil {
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
func onlyDatesChanged(cur planRow, members []api.PlanMember, in api.PlanInput) error {
	const msg = "Kế hoạch đã có nhật ký thì chỉ sửa được thời gian"
	var fe httpx.FieldErrors
	if kindOf(in) != cur.Kind {
		fe.Add("kind", msg)
	}
	if !eqID(in.VarietyId, cur.VarietyId) {
		fe.Add("varietyId", msg)
	}
	if !eqID(in.LivestockBreedId, cur.LivestockBreedId) {
		fe.Add("livestockBreedId", msg)
	}
	if in.ProcessId != cur.ProcessId {
		fe.Add("processId", msg)
	}
	if e, ok := parsePositive(in.ExpectedYield); !ok || e.Cmp(rat(cur.ExpectedYield)) != 0 {
		fe.Add("expectedYield", msg)
	}
	if !sameMembers(cur.Kind, members, in.Members) {
		fe.Add("members", msg)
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
