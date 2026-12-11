package production

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// Kế hoạch sản xuất năm (FN-14 B1) và khung vụ HTX (B2 Bước 1).

// pickYear chọn năm sản xuất: năm yêu cầu, không có thì năm chứa hôm nay, không có thì năm mới nhất.
func pickYear(all []api.Season, year *int, today time.Time) (int, []int) {
	years := []int{}
	cur := 0
	for _, se := range all {
		if !slices.Contains(years, se.Year) {
			years = append(years, se.Year)
		}
		if !today.Before(day(se.StartsOn.Time)) && !today.After(day(se.EndsOn.Time)) && (cur == 0 || se.Year > cur) {
			cur = se.Year
		}
	}
	slices.Sort(years)
	switch {
	case year != nil:
		return *year, years
	case cur != 0:
		return cur, years
	case len(years) > 0:
		return years[len(years)-1], years
	}
	return today.Year(), years
}

// seasonOrder: mùa theo năm trước, Cả năm sau (KeHoachNam).
func seasonOrder(k api.SeasonKind) int {
	return slices.Index([]api.SeasonKind{api.SeasonKindWinterSpring, api.SeasonKindSummerAutumn, api.SeasonKindAutumnWinter, api.SeasonKindWholeYear}, k)
}

// summarize dựng thẻ mùa vụ với nhãn G4-06.
func summarize(se api.Season, frames map[uuid.UUID][2]time.Time, plans []planRow) api.PlanSeasonSummary {
	out := api.PlanSeasonSummary{
		SeasonId: se.Id, Kind: se.Kind, Year: se.Year, SeasonClosed: se.ClosedAt != nil,
		StandardStartsOn: date(se.StartsOn.Time), StandardEndsOn: date(se.EndsOn.Time),
	}
	f, hasFrame := frames[se.Id]
	if hasFrame {
		out.StartsOn, out.EndsOn = optDate(&f[0]), optDate(&f[1])
	}
	used := new(big.Rat)
	crops := map[uuid.UUID]bool{}
	closed, running := 0, 0
	for _, p := range plans {
		if p.SeasonId != se.Id {
			continue
		}
		out.PlanCount++
		if p.CropId != nil { // số cây trồng; kế hoạch vật nuôi không tính
			crops[*p.CropId] = true
		}
		used.Add(used, rat(p.AreaHa))
		switch p.Status {
		case api.PlanStatusClosed:
			closed++
		case api.PlanStatusInProgress:
			running++
		}
	}
	out.CropCount, out.UsedHa = len(crops), fmtQty(used)
	switch {
	case out.PlanCount == 0 && hasFrame:
		out.Status = api.SeasonPlanStatusDraft
	case out.PlanCount == 0:
		out.Status = api.SeasonPlanStatusNotPlanned
	case closed == out.PlanCount:
		out.Status = api.SeasonPlanStatusClosed
	case running > 0 || closed > 0:
		out.Status = api.SeasonPlanStatusRunning
	default:
		out.Status = api.SeasonPlanStatusPlanned
	}
	return out
}

func (s *service) Year(ctx context.Context, htxID uuid.UUID, year *int) (api.PlanYear, error) {
	all, err := s.seasons(ctx, nil)
	if err != nil {
		return api.PlanYear{}, err
	}
	today := vnToday(s.now())
	y, years := pickYear(all, year, today)
	total, err := s.totalArea(ctx, htxID)
	if err != nil {
		return api.PlanYear{}, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.PlanYear{}, err
	}
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, today, ` AND p.season_year = $3`, y)
	if err != nil {
		return api.PlanYear{}, err
	}
	out := api.PlanYear{Year: y, Years: years, LandTotalHa: total, Seasons: []api.PlanSeasonSummary{}, Plans: make([]api.PlanSummary, 0, len(plans))}
	for _, se := range all {
		if se.Year != y {
			continue
		}
		sum := summarize(se, frames, plans)
		// Mùa vụ Admin đã đóng mà HTX chưa lập kế hoạch nào thì không còn việc gì để làm: ẩn khỏi màn của HTX.
		if se.ClosedAt != nil && sum.PlanCount == 0 {
			continue
		}
		out.Seasons = append(out.Seasons, sum)
	}
	slices.SortStableFunc(out.Seasons, func(a, b api.PlanSeasonSummary) int { return seasonOrder(a.Kind) - seasonOrder(b.Kind) })
	for _, p := range plans {
		out.Plans = append(out.Plans, p.PlanSummary)
	}
	return out, nil
}

func (s *service) Season(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanSeasonDetail, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.PlanSeasonDetail{}, err
	}
	total, err := s.totalArea(ctx, htxID)
	if err != nil {
		return api.PlanSeasonDetail{}, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.PlanSeasonDetail{}, err
	}
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, vnToday(s.now()), ` AND p.season_id = $3`, seasonID)
	if err != nil {
		return api.PlanSeasonDetail{}, err
	}
	out := api.PlanSeasonDetail{Season: summarize(se, frames, plans), LandTotalHa: total, Plans: make([]api.PlanSummary, 0, len(plans))}
	for _, p := range plans {
		out.Plans = append(out.Plans, p.PlanSummary)
	}
	return out, nil
}

// SaveSeason lưu khung vụ HTX chọn ở Bước 1 (G4-03), nằm trong khung chuẩn Admin.
func (s *service) SaveSeason(ctx context.Context, htxID uuid.UUID, actor Actor, seasonID uuid.UUID, in api.HtxSeasonInput) (api.PlanSeasonSummary, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.PlanSeasonSummary{}, err
	}
	if se.ClosedAt != nil {
		return api.PlanSeasonSummary{}, httpx.InvalidField("seasonId", "Mùa vụ đã đóng, không lập thêm kế hoạch")
	}
	from, to := day(in.StartsOn.Time), day(in.EndsOn.Time)
	var fe httpx.FieldErrors
	if !to.After(from) {
		fe.Add("endsOn", "Ngày kết thúc phải sau ngày bắt đầu")
	}
	if from.Before(day(se.StartsOn.Time)) || to.After(day(se.EndsOn.Time)) {
		fe.Add("startsOn", "Chọn ngày trong khung chuẩn của mùa vụ")
	}
	if err := fe.Err(); err != nil {
		return api.PlanSeasonSummary{}, err
	}
	now := s.now()
	err = s.repo.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockHtx(ctx, tx, htxID); err != nil {
			return err
		}
		if err := s.repo.saveHtxSeason(ctx, tx, htxID, actor.ID, seasonID, from, to, now); err != nil {
			return err
		}
		if se.Kind == api.SeasonKindWholeYear {
			if err := s.repo.updateOccupancy(ctx, tx, htxID, seasonID, from, to); err != nil {
				return err
			}
		}
		return audit(ctx, tx, htxID, actor.ID, "plan.season", "season", seasonID, nil, in, now)
	})
	if err != nil {
		return api.PlanSeasonSummary{}, err
	}
	d, err := s.Season(ctx, htxID, seasonID)
	return d.Season, err
}

// CopySources trả kế hoạch cùng vụ năm trước để "Chép từ cùng vụ năm trước" (G4-13: chọn một kế hoạch để chép).
func (s *service) CopySources(ctx context.Context, htxID, seasonID uuid.UUID) (api.PlanDetailList, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.PlanDetailList{}, err
	}
	prev := se.Year - 1
	all, err := s.seasons(ctx, &prev)
	if err != nil {
		return api.PlanDetailList{}, err
	}
	out := api.PlanDetailList{Items: []api.PlanDetail{}}
	i := slices.IndexFunc(all, func(x api.Season) bool { return x.Kind == se.Kind && x.Year == prev })
	if i < 0 {
		return out, nil
	}
	plans, err := s.repo.plans(ctx, s.repo.pool, htxID, vnToday(s.now()), ` AND p.season_id = $3`, all[i].Id)
	if err != nil {
		return out, err
	}
	for _, p := range plans {
		d, err := s.detail(ctx, htxID, p)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, d)
	}
	return out, nil
}

// closedFor chặn sửa bản ghi của kế hoạch đã chốt (BR-06, BR-07): Cán bộ HTX nhận PLAN_CLOSED; Quản lý HTX phải nhập
// lý do (phiếu điều chỉnh). Trả lý do đã chuẩn hóa, rỗng khi kế hoạch chưa chốt.
func closedFor(p planRow, actor Actor, reason *string) (string, error) {
	if p.Status != api.PlanStatusClosed {
		return "", nil
	}
	if !actor.Manager {
		return "", apperr.New(shared.CodePlanClosed)
	}
	r := httpx.CleanText(deref(reason))
	if r == "" {
		return "", httpx.InvalidField("reason", "Nhập lý do điều chỉnh")
	}
	return r, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// CurrentSeason trả vụ của HTX đang chạy theo hôm nay (giờ Việt Nam) theo khung vụ HTX, chưa chọn thì khung chuẩn
// (G6-20: DSDichVu, DSThuGom không có nút chọn vụ). Mùa theo năm được ưu tiên hơn "Cả năm"; không có vụ nào thì nil.
func (s *service) CurrentSeason(ctx context.Context, htxID uuid.UUID) (*api.SeasonWindow, error) {
	all, err := s.seasons(ctx, nil)
	if err != nil {
		return nil, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return nil, err
	}
	today := vnToday(s.now())
	var best *api.SeasonWindow
	for _, se := range all {
		from, to := frame(se, frames)
		if today.Before(from) || today.After(to) {
			continue
		}
		w := &api.SeasonWindow{SeasonId: se.Id, Kind: se.Kind, Year: se.Year, StartsOn: date(from), EndsOn: date(to)}
		if best == nil || seasonOrder(w.Kind) < seasonOrder(best.Kind) {
			best = w
		}
	}
	return best, nil
}

// SeasonWindow trả khung một vụ của HTX (khung HTX chọn ở Bước 1, chưa chọn thì khung chuẩn Admin).
func (s *service) SeasonWindow(ctx context.Context, htxID, seasonID uuid.UUID) (api.SeasonWindow, error) {
	se, err := s.season(ctx, seasonID)
	if err != nil {
		return api.SeasonWindow{}, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return api.SeasonWindow{}, err
	}
	from, to := frame(se, frames)
	return api.SeasonWindow{SeasonId: se.Id, Kind: se.Kind, Year: se.Year, StartsOn: date(from), EndsOn: date(to)}, nil
}

// ReportSeasons là chip chọn vụ của báo cáo (FN-30): vụ có kế hoạch của HTX và vụ đang chạy, mới nhất trước. Vụ mặc
// định là vụ đang chạy nếu vụ đó có kế hoạch, không thì vụ gần nhất có kế hoạch.
func (s *service) ReportSeasons(ctx context.Context, htxID uuid.UUID) (api.ReportSeasons, error) {
	out := api.ReportSeasons{Items: []api.SeasonWindow{}}
	rows, err := s.repo.pool.Query(ctx, `SELECT DISTINCT season_id FROM plan WHERE htx_id = $1`, htxID)
	if err != nil {
		return out, fmt.Errorf("production: đọc vụ có kế hoạch: %w", err)
	}
	used, planned := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, fmt.Errorf("production: đọc vụ có kế hoạch: %w", err)
		}
		used[id], planned[id] = true, true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("production: đọc vụ có kế hoạch: %w", err)
	}
	cur, err := s.CurrentSeason(ctx, htxID)
	if err != nil {
		return out, err
	}
	if cur != nil {
		used[cur.SeasonId] = true
	}
	all, err := s.seasons(ctx, nil)
	if err != nil {
		return out, err
	}
	frames, err := s.repo.htxSeasons(ctx, s.repo.pool, htxID)
	if err != nil {
		return out, err
	}
	for _, se := range all {
		if !used[se.Id] {
			continue
		}
		from, to := frame(se, frames)
		out.Items = append(out.Items, api.SeasonWindow{SeasonId: se.Id, Kind: se.Kind, Year: se.Year, StartsOn: date(from), EndsOn: date(to)})
	}
	slices.SortStableFunc(out.Items, func(a, b api.SeasonWindow) int { return b.StartsOn.Compare(a.StartsOn.Time) })
	// Vụ đang chạy chỉ làm mặc định khi đã có kế hoạch; chưa có thì báo cáo trống, nên chọn vụ gần nhất có kế hoạch
	// (đã bắt đầu, mới nhất trước; chưa vụ nào bắt đầu thì vụ sắp tới gần nhất).
	if cur != nil && planned[cur.SeasonId] {
		out.CurrentId = &cur.SeasonId
		return out, nil
	}
	today := vnToday(s.now())
	var upcoming *uuid.UUID
	for i := range out.Items {
		w := &out.Items[i]
		if !planned[w.SeasonId] {
			continue
		}
		if !w.StartsOn.After(today) {
			out.CurrentId = &w.SeasonId
			return out, nil
		}
		upcoming = &w.SeasonId // danh sách mới nhất trước: vụ chưa bắt đầu gặp sau cùng là vụ gần nhất
	}
	switch {
	case upcoming != nil:
		out.CurrentId = upcoming
	case cur != nil:
		out.CurrentId = &cur.SeasonId
	}
	return out, nil
}
