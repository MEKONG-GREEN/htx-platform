package report

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Filter là bộ lọc chung của báo cáo (FN-30 luồng phụ: vụ, giống, cán bộ phụ trách).
type Filter struct {
	SeasonID  *uuid.UUID
	VarietyID *uuid.UUID
	StaffID   *uuid.UUID
}

type service struct {
	pool    *pgxpool.Pool
	seasons Seasons
	straw   Straw
	now     func() time.Time
}

// planRow là kế hoạch trong phạm vi báo cáo. Kế hoạch vật nuôi: CropName là tên vật nuôi, Variety là tên giống,
// Area là 0, Heads là số con.
type planRow struct {
	ID        uuid.UUID
	Kind      api.PlanKind
	Heads     int64
	CropName  string
	Variety   string
	VarietyID uuid.UUID
	Unit      api.YieldUnit
	Area      *big.Rat
	Starts    time.Time
}

// share là phần của một Thành viên HTX trong kế hoạch: diện tích của người đó trong kế hoạch (BR-05; bỏ thửa 09/12);
// kế hoạch vật nuôi tính theo số con của người đó. Staff nil là phần chưa có thành viên.
type share struct {
	Staff *uuid.UUID
	Area  *big.Rat
}

// scope là dữ liệu chung của một lần tính báo cáo.
type scope struct {
	Season api.SeasonWindow
	Today  time.Time
	Plans  []planRow
	// Shares theo kế hoạch; tỷ lệ = diện tích của thành viên / tổng diện tích thành viên của kế hoạch.
	Shares map[uuid.UUID][]share
	Names  map[uuid.UUID]string
}

// seasonID chọn vụ: vụ yêu cầu, không có thì vụ mặc định của báo cáo.
func (s *service) season(ctx context.Context, htxID uuid.UUID, id *uuid.UUID) (api.SeasonWindow, error) {
	if id != nil {
		return s.seasons.SeasonWindow(ctx, htxID, *id)
	}
	l, err := s.seasons.ReportSeasons(ctx, htxID)
	if err != nil {
		return api.SeasonWindow{}, err
	}
	for _, w := range l.Items {
		if l.CurrentId != nil && w.SeasonId == *l.CurrentId {
			return w, nil
		}
	}
	return api.SeasonWindow{}, apperr.New(shared.CodeNotFound)
}

// load đọc kế hoạch của vụ theo bộ lọc và phần của từng cán bộ.
func (s *service) load(ctx context.Context, htxID uuid.UUID, f Filter) (scope, error) {
	se, err := s.season(ctx, htxID, f.SeasonID)
	if err != nil {
		return scope{}, err
	}
	sc := scope{Season: se, Today: vnToday(s.now()), Shares: map[uuid.UUID][]share{}, Names: map[uuid.UUID]string{}}
	rows, err := s.pool.Query(ctx, `
SELECT id, kind, COALESCE(head_count, 0), crop_name, variety_name, COALESCE(variety_id, livestock_breed_id), yield_unit,
       area_ha::text, starts_on
FROM plan WHERE htx_id = $1 AND season_id = $2 AND ($3::uuid IS NULL OR COALESCE(variety_id, livestock_breed_id) = $3)
ORDER BY starts_on, crop_name, variety_name, id`, htxID, se.SeasonId, f.VarietyID)
	if err != nil {
		return sc, fmt.Errorf("report: đọc kế hoạch: %w", err)
	}
	for rows.Next() {
		var (
			p    planRow
			area string
		)
		if err := rows.Scan(&p.ID, &p.Kind, &p.Heads, &p.CropName, &p.Variety, &p.VarietyID, &p.Unit, &area, &p.Starts); err != nil {
			rows.Close()
			return sc, fmt.Errorf("report: đọc kế hoạch: %w", err)
		}
		p.Area, p.Starts = rat(area), day(p.Starts)
		sc.Plans = append(sc.Plans, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return sc, fmt.Errorf("report: đọc kế hoạch: %w", err)
	}
	if err := s.loadShares(ctx, htxID, &sc); err != nil {
		return sc, err
	}
	if f.StaffID != nil {
		kept := sc.Plans[:0]
		for _, p := range sc.Plans {
			var mine []share
			for _, sh := range sc.Shares[p.ID] {
				if sh.Staff != nil && *sh.Staff == *f.StaffID {
					mine = append(mine, sh)
				}
			}
			if len(mine) == 0 {
				delete(sc.Shares, p.ID)
				continue
			}
			// Giữ tỷ lệ của người được lọc: thêm phần còn lại không tên để mẫu số không đổi.
			rest := zero()
			for _, sh := range sc.Shares[p.ID] {
				if sh.Staff == nil || *sh.Staff != *f.StaffID {
					rest = add(rest, sh.Area)
				}
			}
			sc.Shares[p.ID] = append(mine, share{Area: rest, Staff: &uuid.Nil})
			kept = append(kept, p)
		}
		sc.Plans = kept
	}
	return sc, nil
}

func (s *service) loadShares(ctx context.Context, htxID uuid.UUID, sc *scope) error {
	ids := sc.planIDs()
	if len(ids) == 0 {
		return nil
	}
	rows, err := s.pool.Query(ctx, `
SELECT m.plan_id, m.staff_id, sp.full_name, COALESCE(m.head_count::text, m.area_ha::text)
FROM plan_member m
JOIN staff_profile sp ON sp.id = m.staff_id AND sp.htx_id = m.htx_id
WHERE m.htx_id = $1 AND m.plan_id = ANY($2)
ORDER BY m.plan_id, sp.full_name`, htxID, ids)
	if err != nil {
		return fmt.Errorf("report: đọc thành viên kế hoạch: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			plan  uuid.UUID
			staff *uuid.UUID
			name  *string
			area  string
		)
		if err := rows.Scan(&plan, &staff, &name, &area); err != nil {
			return fmt.Errorf("report: đọc thành viên kế hoạch: %w", err)
		}
		if staff != nil && name != nil {
			sc.Names[*staff] = *name
		}
		sc.Shares[plan] = mergeShare(sc.Shares[plan], staff, rat(area))
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("report: đọc thành viên kế hoạch: %w", err)
	}
	return nil
}

func mergeShare(l []share, staff *uuid.UUID, area *big.Rat) []share {
	for i := range l {
		if sameStaff(l[i].Staff, staff) {
			l[i].Area = add(l[i].Area, area)
			return l
		}
	}
	return append(l, share{Staff: staff, Area: area})
}

func sameStaff(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// onlyCrops bỏ kế hoạch vật nuôi khỏi phạm vi (báo cáo theo diện tích: xuống giống, vật tư trên 1 ha).
func (sc *scope) onlyCrops() {
	kept := make([]planRow, 0, len(sc.Plans))
	for _, p := range sc.Plans {
		if p.Kind == api.PlanKindLivestock {
			delete(sc.Shares, p.ID)
			continue
		}
		kept = append(kept, p)
	}
	sc.Plans = kept
}

func (sc *scope) planIDs() []uuid.UUID {
	out := make([]uuid.UUID, 0, len(sc.Plans))
	for _, p := range sc.Plans {
		out = append(out, p.ID)
	}
	return out
}

// portion là các phần (thành viên, tỷ lệ) của một kế hoạch, bỏ phần không thuộc người được lọc. Kế hoạch chưa có thành
// viên thì cả kế hoạch là phần chưa có thành viên.
type portion struct {
	Staff *uuid.UUID
	Frac  *big.Rat
}

func (sc *scope) portions(planID uuid.UUID) []portion {
	l := sc.Shares[planID]
	total := zero()
	for _, sh := range l {
		total = add(total, sh.Area)
	}
	if total.Sign() == 0 {
		return []portion{{Frac: big.NewRat(1, 1)}}
	}
	out := make([]portion, 0, len(l))
	for _, sh := range l {
		if sh.Staff != nil && *sh.Staff == uuid.Nil {
			continue
		}
		out = append(out, portion{Staff: sh.Staff, Frac: div(sh.Area, total)})
	}
	return out
}

// staffKey là khóa gom theo cán bộ; uuid.Nil là chưa có người phụ trách.
func staffKey(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func (sc *scope) ref(key uuid.UUID) api.ReportStaffRef {
	if key == uuid.Nil {
		return api.ReportStaffRef{}
	}
	id, name := key, sc.Names[key]
	return api.ReportStaffRef{StaffId: &id, Name: &name}
}

// staffOrder sắp khóa cán bộ theo tên, chưa có người phụ trách cuối cùng.
func (sc *scope) staffOrder(keys []uuid.UUID) []uuid.UUID {
	slices.SortStableFunc(keys, func(a, b uuid.UUID) int {
		switch {
		case a == b:
			return 0
		case a == uuid.Nil:
			return 1
		case b == uuid.Nil:
			return -1
		}
		if c := compareText(sc.Names[a], sc.Names[b]); c != 0 {
			return c
		}
		return compareText(a.String(), b.String())
	})
	return keys
}

func compareText(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
