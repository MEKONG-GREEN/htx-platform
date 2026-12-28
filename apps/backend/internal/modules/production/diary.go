package production

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/catalog"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/storage"
)

// FN-15 Nhật ký sản xuất.

const (
	maxPhotos = 5 // ảnh tối đa mỗi bước (quyết định 08/12)
	urlTTL    = 15 * time.Minute
)

func (s *service) DiarySeasons(ctx context.Context, htxID uuid.UUID, year *int) (api.DiarySeasonList, error) {
	all, err := s.seasons(ctx, nil)
	if err != nil {
		return api.DiarySeasonList{}, err
	}
	today := vnToday(s.now())
	y, years := pickYear(all, year, today)
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.DiarySeasonList{}, err
	}
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, today, ` AND p.season_year = $3`, y)
	if err != nil {
		return api.DiarySeasonList{}, err
	}
	out := api.DiarySeasonList{Year: y, Years: years, Items: []api.DiarySeason{}}
	for _, se := range all {
		if se.Year != y {
			continue
		}
		d := api.DiarySeason{Season: summarize(se, frames, plans)}
		if d.Season.PlanCount == 0 {
			continue // NKNam chỉ hiện vụ có kế hoạch để ghi nhật ký
		}
		for _, p := range plans {
			if p.SeasonId == se.Id {
				d.ConfirmedCount += p.DoneCount
				d.DueCount += p.DueCount
				d.UpcomingCount += p.StepCount - p.DoneCount - p.DueCount
			}
		}
		out.Items = append(out.Items, d)
	}
	slices.SortStableFunc(out.Items, func(a, b api.DiarySeason) int { return seasonOrder(a.Season.Kind) - seasonOrder(b.Season.Kind) })
	return out, nil
}

func (s *service) DiaryPlans(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanSummaryList, error) {
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, vnToday(s.now()), ` AND p.season_id = $3`, seasonID)
	if err != nil {
		return api.PlanSummaryList{}, err
	}
	out := api.PlanSummaryList{Items: make([]api.PlanSummary, 0, len(plans))}
	for _, p := range plans {
		out.Items = append(out.Items, p.PlanSummary)
	}
	return out, nil
}

func (s *service) Steps(ctx context.Context, htxID, planID uuid.UUID) (api.DiaryStepList, error) {
	p, err := s.repo.plan(ctx, s.repo.pool, htxID, planID, vnToday(s.now()), false)
	if err != nil {
		return api.DiaryStepList{}, err
	}
	steps, err := s.repo.steps(ctx, s.repo.pool, htxID, ` AND d.plan_id = $2`, planID)
	if err != nil {
		return api.DiaryStepList{}, err
	}
	return api.DiaryStepList{Plan: p.PlanSummary, Steps: steps}, nil
}

// workInput là phần chung của xác nhận và sửa bước (FN-15 B4).
type workInput struct {
	area      string
	deviation bool
	note      *string
	materials []api.MaterialUse
	machines  []api.MachineUseInput
}

// checkWork kiểm diện tích, vật tư, máy (BR-04: loại máy theo nhóm cây của kế hoạch), ghi chú khi có thay đổi.
func (s *service) checkWork(ctx context.Context, fe *httpx.FieldErrors, path string, p planRow, in workInput, doneOn time.Time) (work, error) {
	w := work{doneOn: doneOn, deviation: in.deviation, note: httpx.OptionalText(in.note)}
	switch a, ok := parsePositive(in.area); {
	case p.Kind == api.PlanKindLivestock:
		// Kế hoạch vật nuôi không có diện tích: bỏ qua diện tích gửi lên, bước lưu diện tích trống.
	case !ok:
		fe.Add(path+"areaHa", "Nhập diện tích đã làm lớn hơn 0")
	case a.Cmp(rat(p.AreaHa)) > 0:
		fe.Add(path+"areaHa", fmt.Sprintf("Diện tích đã làm không vượt diện tích kế hoạch (%s ha)", viNum(p.AreaHa)))
	default:
		x := fmtQty(a)
		w.area = &x
	}
	if in.deviation && w.note == nil {
		fe.Add(path+"note", "Nhập ghi chú thay đổi")
	}
	if len(in.materials) > 0 {
		list, err := s.cat.ListMaterials(ctx, catalog.MaterialFilter{VisibleOnly: true})
		if err != nil {
			return w, err
		}
		seen := map[uuid.UUID]bool{}
		for i, m := range in.materials {
			mp := fmt.Sprintf("%smaterials[%d].", path, i)
			j := slices.IndexFunc(list.Items, func(x api.Material) bool { return x.Id == m.MaterialId })
			switch {
			case j < 0:
				fe.Add(mp+"materialId", "Chọn vật tư trong danh mục")
				continue
			case seen[m.MaterialId]:
				fe.Add(mp+"materialId", "Vật tư bị trùng")
				continue
			}
			seen[m.MaterialId] = true
			if d := api.ProcessDomain(p.Kind); !catalog.MaterialGroupAllowed(d, list.Items[j].Group) {
				fe.Add(mp+"materialId", catalog.MaterialGroupMessage(d))
				continue
			}
			q, ok := parsePositive(m.Qty)
			if !ok {
				fe.Add(mp+"qty", "Nhập số lượng lớn hơn 0")
				continue
			}
			name, unit := list.Items[j].Name, list.Items[j].Unit
			w.materials = append(w.materials, api.MaterialUse{MaterialId: m.MaterialId, MaterialName: &name, Unit: &unit, Qty: fmtQty(q)})
		}
	}
	ms, err := s.checkMachines(ctx, fe, path, p, in.machines)
	w.machines = ms
	return w, err
}

// checkMachines kiểm máy móc sử dụng (FN-15 B4c, luồng ngoại lệ: có loại máy mà chưa nhập khối lượng → chặn).
// Kế hoạch vật nuôi chỉ nhận loại máy lĩnh vực Chăn nuôi; kế hoạch cây trồng chỉ nhận máy Trồng trọt áp dụng cho
// nhóm cây của kế hoạch.
func (s *service) checkMachines(ctx context.Context, fe *httpx.FieldErrors, path string, p planRow, in []api.MachineUseInput) ([]api.MachineUse, error) {
	if len(in) == 0 {
		return nil, nil
	}
	f, wrong := machineFilter(p), "Chọn loại máy áp dụng cho nhóm cây của kế hoạch"
	if p.Kind == api.PlanKindLivestock {
		wrong = "Chọn loại máy lĩnh vực Chăn nuôi"
	}
	list, err := s.cat.ListMachineTypes(ctx, f)
	if err != nil {
		return nil, err
	}
	out := []api.MachineUse{}
	for i, m := range in {
		mp := fmt.Sprintf("%smachines[%d].", path, i)
		j := slices.IndexFunc(list.Items, func(x api.MachineType) bool { return x.Id == m.MachineTypeId })
		ok := true
		if j < 0 {
			fe.Add(mp+"machineTypeId", wrong)
			ok = false
		}
		if m.MachineCount < 1 {
			fe.Add(mp+"machineCount", "Nhập số máy lớn hơn 0")
			ok = false
		}
		if !slices.Contains([]api.MachineSource{api.MachineSourceOwn, api.MachineSourceRented, api.MachineSourceStaff}, m.Source) {
			fe.Add(mp+"source", "Chọn nguồn máy")
			ok = false
		}
		wl, wok := parsePositive(m.Workload)
		if !wok {
			fe.Add(mp+"workload", "Nhập khối lượng công việc")
			ok = false
		}
		if ok {
			t := list.Items[j]
			out = append(out, api.MachineUse{MachineTypeId: t.Id, MachineTypeName: t.Name, WorkUnit: t.WorkUnit,
				MachineCount: m.MachineCount, Source: m.Source, Workload: fmtQty(wl)})
		}
	}
	return out, nil
}

func checkDoneOn(fe *httpx.FieldErrors, path string, d, today time.Time) {
	if d.After(today) {
		fe.Add(path, "Ngày làm không được sau hôm nay")
	}
}

// Confirm xác nhận một hoặc nhiều bước cùng ngày làm (FN-15 B3–B4, AC-01, AC-02).
func (s *service) Confirm(ctx context.Context, htxID uuid.UUID, actor Actor, in api.ConfirmSteps) (api.ConfirmResult, error) {
	today, now := vnToday(s.now()), s.now()
	doneOn := day(in.DoneOn.Time)
	var fe httpx.FieldErrors
	checkDoneOn(&fe, "doneOn", doneOn, today)
	if len(in.Items) == 0 {
		fe.Add("items", "Chọn ít nhất một bước")
		return api.ConfirmResult{}, fe.Err()
	}
	var planID uuid.UUID
	steps := make([]api.DiaryStep, len(in.Items))
	for i, it := range in.Items {
		st, err := s.repo.step(ctx, s.repo.pool, htxID, it.StepId, false)
		if err != nil {
			return api.ConfirmResult{}, err
		}
		if i == 0 {
			planID = st.PlanId
		} else if st.PlanId != planID {
			return api.ConfirmResult{}, httpx.InvalidField(fmt.Sprintf("items[%d].stepId", i), "Các bước phải cùng một kế hoạch")
		}
		steps[i] = st
	}
	p, err := s.repo.plan(ctx, s.repo.pool, htxID, planID, today, false)
	if err != nil {
		return api.ConfirmResult{}, err
	}
	for _, st := range steps {
		if err := s.confirmedByOther(ctx, s.repo.pool, htxID, actor.ID, st); err != nil {
			return api.ConfirmResult{}, err
		}
	}
	if p.Status == api.PlanStatusClosed {
		return api.ConfirmResult{}, apperr.New(shared.CodePlanClosed)
	}
	works := make([]work, len(in.Items))
	seen := map[uuid.UUID]bool{}
	for i, it := range in.Items {
		path := fmt.Sprintf("items[%d].", i)
		st := steps[i]
		switch {
		case seen[st.Id]:
			fe.Add(path+"stepId", "Bước bị chọn trùng")
		case st.IsHarvest:
			fe.Add(path+"stepId", "Bước Thu hoạch hoàn thành khi ghi sản lượng")
		case st.Status == api.DiaryStepStatusConfirmed:
			fe.Add(path+"stepId", fmt.Sprintf("Bước %d đã xác nhận", st.Position))
		case st.PhotoRequired && st.PhotoCount == 0:
			fe.Add(path+"stepId", fmt.Sprintf("Bước %d cần ảnh ruộng. Bỏ chọn bước %d hoặc mở bước để chụp ảnh.", st.Position, st.Position))
		}
		seen[st.Id] = true
		w, err := s.checkWork(ctx, &fe, path, p, workInput{it.AreaHa, it.Deviation, it.Note, it.Materials, it.Machines}, doneOn)
		if err != nil {
			return api.ConfirmResult{}, err
		}
		works[i] = w
	}
	if err := fe.Err(); err != nil {
		return api.ConfirmResult{}, err
	}
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		locked, err := s.repo.plan(ctx, tx, htxID, planID, today, true)
		if err != nil {
			return err
		}
		if locked.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		for i, st := range steps {
			cur, err := s.repo.step(ctx, tx, htxID, st.Id, true)
			if err != nil {
				return err
			}
			if err := s.confirmedByOther(ctx, tx, htxID, actor.ID, cur); err != nil {
				return err
			}
			if cur.Status != api.DiaryStepStatusPending {
				return httpx.InvalidField(fmt.Sprintf("items[%d].stepId", i), fmt.Sprintf("Bước %d đã xác nhận", st.Position))
			}
			if err := s.repo.saveWork(ctx, tx, htxID, actor.ID, st.Id, works[i], true, false, now); err != nil {
				return err
			}
			if err := audit(ctx, tx, htxID, actor.ID, "diary.confirm", "diary_step", st.Id, nil, in.Items[i], now); err != nil {
				return err
			}
		}
		return s.repo.syncStatus(ctx, tx, htxID, planID)
	})
	if err != nil {
		return api.ConfirmResult{}, err
	}
	out := api.ConfirmResult{Steps: make([]api.DiaryStep, 0, len(steps))}
	for _, st := range steps {
		x, err := s.repo.step(ctx, s.repo.pool, htxID, st.Id, false)
		if err != nil {
			return out, err
		}
		out.Steps = append(out.Steps, x)
	}
	p, err = s.repo.plan(ctx, s.repo.pool, htxID, planID, today, false)
	if err != nil {
		return out, err
	}
	out.Plan = p.PlanSummary
	out.NextStep, err = s.repo.nextStep(ctx, s.repo.pool, htxID, planID)
	return out, err
}

func (s *service) Step(ctx context.Context, htxID, id uuid.UUID) (api.DiaryStepDetail, error) {
	st, err := s.repo.step(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.DiaryStepDetail{}, err
	}
	p, err := s.repo.plan(ctx, s.repo.pool, htxID, st.PlanId, vnToday(s.now()), false)
	if err != nil {
		return api.DiaryStepDetail{}, err
	}
	rows, err := s.repo.photos(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.DiaryStepDetail{}, err
	}
	out := api.DiaryStepDetail{Plan: p.PlanSummary, Step: st, Photos: make([]api.DiaryPhoto, 0, len(rows))}
	for _, r := range rows {
		ph, err := s.withURL(ctx, r)
		if err != nil {
			return out, err
		}
		out.Photos = append(out.Photos, ph)
	}
	return out, nil
}

// withURL gắn link xem có hạn cho ảnh đã lên kho.
func (s *service) withURL(ctx context.Context, r photoRow) (api.DiaryPhoto, error) {
	ph := r.DiaryPhoto
	if ph.Lat != nil {
		v := fmtCoord(*ph.Lat)
		ph.Lat = &v
	}
	if ph.Lng != nil {
		v := fmtCoord(*ph.Lng)
		ph.Lng = &v
	}
	if !ph.Uploaded || s.store == nil {
		return ph, nil
	}
	u, err := s.store.PresignGet(ctx, r.key, urlTTL)
	if err != nil {
		return ph, fmt.Errorf("production: link xem ảnh: %w", err)
	}
	ph.Url = &u
	return ph, nil
}

// editable đọc bước đã xác nhận và kế hoạch của nó cho Sửa nội dung / Bỏ xác nhận.
func (s *service) editable(ctx context.Context, q querier, htxID, id uuid.UUID, lock bool) (api.DiaryStep, planRow, error) {
	st, err := s.repo.step(ctx, q, htxID, id, lock)
	if err != nil {
		return st, planRow{}, err
	}
	p, err := s.repo.plan(ctx, q, htxID, st.PlanId, vnToday(s.now()), lock)
	if err != nil {
		return st, p, err
	}
	switch {
	case st.IsHarvest:
		return st, p, httpx.InvalidField("id", "Bước Thu hoạch sửa ở màn Sản lượng thu hoạch")
	case st.Status != api.DiaryStepStatusConfirmed:
		return st, p, httpx.InvalidField("id", "Bước chưa xác nhận")
	}
	return st, p, nil
}

// UpdateStep là "Sửa nội dung" bước đã xác nhận (FN-15 luồng phụ, BR-05); kế hoạch đã chốt thì là phiếu điều chỉnh.
func (s *service) UpdateStep(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.UpdateDiaryStep) (api.DiaryStep, error) {
	base, err := baseFrom(in.BaseUpdatedAt)
	if err != nil {
		return api.DiaryStep{}, err
	}
	p, reason, w, err := s.checkUpdateStep(ctx, htxID, actor, id, base, in)
	if err != nil {
		return api.DiaryStep{}, err
	}
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		return s.saveStepUpdate(ctx, tx, htxID, actor, id, base, p, w, reason)
	})
	if err != nil {
		return api.DiaryStep{}, err
	}
	return s.repo.step(ctx, s.repo.pool, htxID, id, false)
}

// checkUpdateStep kiểm "Sửa nội dung" ngoài transaction; trả kế hoạch, lý do điều chỉnh (kế hoạch đã chốt) và nội
// dung mới đã kiểm.
func (s *service) checkUpdateStep(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, base time.Time, in api.UpdateDiaryStep) (planRow, string, work, error) {
	if err := s.guardStep(ctx, htxID, id, actor, base); err != nil {
		return planRow{}, "", work{}, err
	}
	_, p, err := s.editable(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return p, "", work{}, err
	}
	reason, err := closedFor(p, actor, in.Reason)
	if err != nil {
		return p, "", work{}, err
	}
	var fe httpx.FieldErrors
	doneOn := day(in.DoneOn.Time)
	checkDoneOn(&fe, "doneOn", doneOn, vnToday(s.now()))
	w, err := s.checkWork(ctx, &fe, "", p, workInput{in.AreaHa, in.Deviation, in.Note, in.Materials, in.Machines}, doneOn)
	if err != nil {
		return p, "", w, err
	}
	return p, reason, w, fe.Err()
}

// saveStepUpdate ghi "Sửa nội dung" trong transaction (thứ tự khóa: xem conflict.go).
func (s *service) saveStepUpdate(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, actor Actor, id uuid.UUID, base time.Time, p planRow, w work, reason string) error {
	if err := s.lockPlan(ctx, tx, htxID, p.Id); err != nil {
		return err
	}
	if err := s.lockStep(ctx, tx, htxID, id, actor, base); err != nil {
		return err
	}
	now := s.now()
	before, lp, err := s.editable(ctx, tx, htxID, id, true)
	if err != nil {
		return err
	}
	if lp.Status != p.Status {
		return apperr.New(shared.CodeConflict)
	}
	if err := s.repo.saveWork(ctx, tx, htxID, actor.ID, id, w, false, reason != "", now); err != nil {
		return err
	}
	after, err := s.repo.step(ctx, tx, htxID, id, false)
	if err != nil {
		return err
	}
	if reason != "" {
		if err := adjustment(ctx, tx, htxID, actor.ID, p.Id, "diary_step", id, before, after, reason, now); err != nil {
			return err
		}
	}
	return audit(ctx, tx, htxID, actor.ID, "diary.update", "diary_step", id, before, after, now)
}

// Unconfirm là "Bỏ xác nhận": bước quay lại danh sách cần làm (FN-15 luồng phụ, AC-03 không đổi tồn kho).
func (s *service) Unconfirm(ctx context.Context, htxID uuid.UUID, actor Actor, id uuid.UUID, in api.ReasonInput) (api.DiaryStep, error) {
	base, err := requireBase(in.BaseUpdatedAt)
	if err != nil {
		return api.DiaryStep{}, err
	}
	if err := s.guardStep(ctx, htxID, id, actor, base); err != nil {
		return api.DiaryStep{}, err
	}
	_, p, err := s.editable(ctx, s.repo.pool, htxID, id, false)
	if err != nil {
		return api.DiaryStep{}, err
	}
	reason, err := closedFor(p, actor, in.Reason)
	if err != nil {
		return api.DiaryStep{}, err
	}
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := s.lockPlan(ctx, tx, htxID, p.Id); err != nil {
			return err
		}
		if err := s.lockStep(ctx, tx, htxID, id, actor, base); err != nil {
			return err
		}
		now := s.now()
		before, lp, err := s.editable(ctx, tx, htxID, id, true)
		if err != nil {
			return err
		}
		if lp.Status != p.Status {
			return apperr.New(shared.CodeConflict)
		}
		if err := s.repo.unconfirmStep(ctx, tx, htxID, actor.ID, id, reason != "", now); err != nil {
			return err
		}
		if reason != "" {
			if err := adjustment(ctx, tx, htxID, actor.ID, p.Id, "diary_step", id, before, nil, reason, now); err != nil {
				return err
			}
		}
		if err := s.repo.syncStatus(ctx, tx, htxID, p.Id); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "diary.unconfirm", "diary_step", id, before, nil, now)
	})
	if err != nil {
		return api.DiaryStep{}, err
	}
	return s.repo.step(ctx, s.repo.pool, htxID, id, false)
}

func photoKey(htxID, stepID, id uuid.UUID) string {
	return fmt.Sprintf("htx/%s/diary/%s/%s.jpg", htxID, stepID, id)
}

// AddPhoto khai báo ảnh của bước ("Chụp thêm", BR-06 thời gian chụp, GPS). Gửi lại cùng id không tạo bản trùng
// (AC-05).
func (s *service) AddPhoto(ctx context.Context, htxID uuid.UUID, actor Actor, stepID uuid.UUID, in api.PhotoInput) (api.DiaryPhoto, error) {
	var fe httpx.FieldErrors
	if in.Id == uuid.Nil {
		fe.Add("id", "Thiếu id ảnh")
	}
	if (in.Lat == nil) != (in.Lng == nil) || (in.Lat != nil && (!validCoord(*in.Lat, 90) || !validCoord(*in.Lng, 180))) {
		fe.Add("lat", "Vị trí ảnh không hợp lệ")
	}
	if err := fe.Err(); err != nil {
		return api.DiaryPhoto{}, err
	}
	st, err := s.repo.step(ctx, s.repo.pool, htxID, stepID, false)
	if err != nil {
		return api.DiaryPhoto{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		p, err := s.repo.plan(ctx, tx, htxID, st.PlanId, vnToday(now), true)
		if err != nil {
			return err
		}
		if ok, err := s.repo.photoExists(ctx, tx, htxID, in.Id); err != nil {
			return err
		} else if ok {
			return nil
		}
		if p.Status == api.PlanStatusClosed {
			return apperr.New(shared.CodePlanClosed)
		}
		rows, err := s.repo.photos(ctx, tx, htxID, stepID)
		if err != nil {
			return err
		}
		if len(rows) >= maxPhotos {
			return httpx.InvalidField("id", fmt.Sprintf("Mỗi bước tối đa %d ảnh", maxPhotos))
		}
		if err := s.repo.insertPhoto(ctx, tx, htxID, actor.ID, stepID, in, photoKey(htxID, stepID, in.Id), now); err != nil {
			return err
		}
		return audit(ctx, tx, htxID, actor.ID, "diary.photo", "diary_step", stepID, nil, map[string]uuid.UUID{"photoId": in.Id}, now)
	})
	if err != nil {
		return api.DiaryPhoto{}, err
	}
	r, err := s.repo.photo(ctx, s.repo.pool, htxID, in.Id)
	if err != nil {
		return api.DiaryPhoto{}, err
	}
	if r.StepId != stepID {
		return api.DiaryPhoto{}, apperr.New(shared.CodeConflict)
	}
	return s.withURL(ctx, r)
}

// PhotoUploadURL trả link ký sẵn để app PUT tệp ảnh lên kho.
func (s *service) PhotoUploadURL(ctx context.Context, htxID, id uuid.UUID) (api.PhotoUpload, error) {
	r, err := s.repo.photo(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.PhotoUpload{}, err
	}
	if s.store == nil {
		return api.PhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	u, err := s.store.PresignPut(ctx, storage.UploadKey(r.key, r.Uploaded), urlTTL)
	if err != nil {
		return api.PhotoUpload{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
	}
	ph, err := s.withURL(ctx, r)
	if err != nil {
		return api.PhotoUpload{}, err
	}
	return api.PhotoUpload{Photo: ph, UploadUrl: u, ExpiresAt: s.now().Add(urlTTL)}, nil
}

// PhotoUploaded đánh dấu ảnh đã lên kho sau khi kiểm tệp có trên kho.
func (s *service) PhotoUploaded(ctx context.Context, htxID, id uuid.UUID) (api.DiaryPhoto, error) {
	r, err := s.repo.photo(ctx, s.repo.pool, htxID, id)
	if err != nil {
		return api.DiaryPhoto{}, err
	}
	if s.store == nil {
		return api.DiaryPhoto{}, apperr.New(shared.CodePhotoStorageUnavailable)
	}
	if !r.Uploaded {
		ok, err := s.store.Exists(ctx, r.key)
		if err != nil {
			return api.DiaryPhoto{}, apperr.New(shared.CodePhotoStorageUnavailable).Wrap(err)
		}
		if !ok {
			return api.DiaryPhoto{}, httpx.InvalidField("id", "Ảnh chưa lên kho, vui lòng tải lại")
		}
		if err := s.repo.markUploaded(ctx, htxID, id, s.now()); err != nil {
			return api.DiaryPhoto{}, err
		}
		r.Uploaded = true
	}
	return s.withURL(ctx, r)
}
