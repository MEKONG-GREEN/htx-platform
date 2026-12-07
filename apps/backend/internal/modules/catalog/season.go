package catalog

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// FN-01 Danh mục mùa vụ.

// seasonNames là tên hiển thị trong câu báo lỗi (chữ giao diện nằm ở packages/shared/src/i18n/vi.ts).
var seasonNames = map[api.SeasonKind]string{
	api.SeasonKindWinterSpring: "Đông Xuân",
	api.SeasonKindSummerAutumn: "Hè Thu",
	api.SeasonKindAutumnWinter: "Thu Đông",
	api.SeasonKindWholeYear:    "Cả năm",
}

// seasonOrder là thứ tự 4 mùa của một năm sản xuất.
var seasonOrder = []api.SeasonKind{api.SeasonKindWinterSpring, api.SeasonKindSummerAutumn, api.SeasonKindAutumnWinter, api.SeasonKindWholeYear}

func date(y int, m time.Month, d int) openapi_types.Date {
	return openapi_types.Date{Time: time.Date(y, m, d, 0, 0, 0, 0, time.UTC)}
}

// SeasonDefaults trả khung ngày chuẩn của năm sản xuất year ("year – year+1").
//
// Khung 3 mùa theo năm lấy từ thiết kế (WebMuaVu): Đông Xuân 15/11 – 15/03, Hè Thu 01/04 – 31/07, Thu Đông
// 15/08 – 30/11. BRD chưa ghi khung ngày của mùa "Cả năm"; tạm điền từ ngày đầu Đông Xuân tới ngày cuối Thu Đông,
// Admin sửa được (docs/OPEN_QUESTIONS.md).
func (s *service) SeasonDefaults(year int) (api.CreateSeasonYear, error) {
	if year < 2000 || year > 2100 {
		return api.CreateSeasonYear{}, invalidField("year", "Năm phải từ 2000 đến 2100")
	}
	return api.CreateSeasonYear{Year: year, Seasons: []api.SeasonDates{
		{Kind: api.SeasonKindWinterSpring, StartsOn: date(year, time.November, 15), EndsOn: date(year+1, time.March, 15)},
		{Kind: api.SeasonKindSummerAutumn, StartsOn: date(year+1, time.April, 1), EndsOn: date(year+1, time.July, 31)},
		{Kind: api.SeasonKindAutumnWinter, StartsOn: date(year+1, time.August, 15), EndsOn: date(year+1, time.November, 30)},
		{Kind: api.SeasonKindWholeYear, StartsOn: date(year, time.November, 15), EndsOn: date(year+1, time.November, 30)},
	}}, nil
}

func yearLabel(year int) string { return fmt.Sprintf("%d – %d", year, year+1) }

// checkNoOverlap kiểm 3 mùa theo năm không chồng ngày nhau (BR-01, AC-01); mùa Cả năm không tính. Hai mùa chung
// một ngày cũng là chồng. Trả câu báo lỗi cho mùa bắt đầu sau.
func checkNoOverlap(seasons []api.SeasonDates) (idx int, msg string, ok bool) {
	type item struct {
		i int
		s api.SeasonDates
	}
	var yearly []item
	for i, sd := range seasons {
		if sd.Kind != api.SeasonKindWholeYear {
			yearly = append(yearly, item{i, sd})
		}
	}
	slices.SortFunc(yearly, func(a, b item) int { return a.s.StartsOn.Compare(b.s.StartsOn.Time) })
	for k := 1; k < len(yearly); k++ {
		prev, cur := yearly[k-1].s, yearly[k].s
		if !cur.StartsOn.After(prev.EndsOn.Time) {
			return yearly[k].i, fmt.Sprintf("%s bắt đầu trước khi %s kết thúc", seasonNames[cur.Kind], seasonNames[prev.Kind]), false
		}
	}
	return 0, "", true
}

func (s *service) CreateSeasonYear(ctx context.Context, actor uuid.UUID, in api.CreateSeasonYear) (api.SeasonList, error) {
	var fe fieldErrors
	if in.Year < 2000 || in.Year > 2100 {
		fe.add("year", "Năm phải từ 2000 đến 2100")
	}
	seen := map[api.SeasonKind]bool{}
	for i, sd := range in.Seasons {
		p := fmt.Sprintf("seasons[%d]", i)
		if !sd.Kind.Valid() || seen[sd.Kind] {
			fe.add(p+".kind", "Mỗi năm có đúng một mùa mỗi loại")
			continue
		}
		seen[sd.Kind] = true
		if !sd.EndsOn.After(sd.StartsOn.Time) {
			fe.add(p+".endsOn", "Ngày kết thúc phải sau ngày bắt đầu")
		}
	}
	if len(seen) != len(seasonOrder) || len(in.Seasons) != len(seasonOrder) {
		fe.add("seasons", "Cần đủ 3 mùa Đông Xuân, Hè Thu, Thu Đông và mùa Cả năm")
	}
	if len(fe) == 0 {
		if i, msg, ok := checkNoOverlap(in.Seasons); !ok {
			fe.add(fmt.Sprintf("seasons[%d].startsOn", i), msg)
		}
	}
	if err := fe.err(); err != nil {
		return api.SeasonList{}, err
	}
	now := s.now()
	created, err := s.repo.createSeasonYear(ctx, actor, in, now)
	if errors.Is(err, errYearExists) {
		return api.SeasonList{}, invalidField("year", fmt.Sprintf("Năm %s đã có đủ 3 mùa vụ", yearLabel(in.Year)))
	}
	if err != nil {
		return api.SeasonList{}, err
	}
	return seasonList(created, now), nil
}

func (s *service) UpdateSeason(ctx context.Context, actor, id uuid.UUID, in api.UpdateSeason) (api.Season, error) {
	if !in.EndsOn.After(in.StartsOn.Time) {
		return api.Season{}, invalidField("endsOn", "Ngày kết thúc phải sau ngày bắt đầu")
	}
	now := s.now()
	row, err := s.repo.updateSeason(ctx, actor, id, in, now)
	if err != nil {
		return api.Season{}, err
	}
	return toSeason(row, now), nil
}

func (s *service) CloseSeason(ctx context.Context, actor, id uuid.UUID) (api.Season, error) {
	now := s.now()
	row, err := s.repo.closeSeason(ctx, actor, id, now)
	if err != nil {
		return api.Season{}, err
	}
	return toSeason(row, now), nil
}

func (s *service) ListSeasons(ctx context.Context, year *int) (api.SeasonList, error) {
	rows, err := s.repo.listSeasons(ctx, year, false)
	if err != nil {
		return api.SeasonList{}, err
	}
	out := seasonList(rows, s.now())
	years, err := s.repo.seasonYears(ctx)
	if err != nil {
		return api.SeasonList{}, err
	}
	out.Years = years
	return out, nil
}

// PublicSeasons trả mùa chưa đóng: mùa đã đóng không hiện ở bước 1 lập kế hoạch (AC-02).
func (s *service) PublicSeasons(ctx context.Context) (api.SeasonList, error) {
	rows, err := s.repo.listSeasons(ctx, nil, true)
	if err != nil {
		return api.SeasonList{}, err
	}
	out := seasonList(rows, s.now())
	seen := map[int]bool{}
	for _, r := range rows {
		if !seen[r.year] {
			seen[r.year] = true
			out.Years = append(out.Years, r.year)
		}
	}
	return out, nil
}

type seasonRow struct {
	id               uuid.UUID
	year             int
	kind             api.SeasonKind
	startsOn, endsOn time.Time
	closedAt         *time.Time
	updatedAt        time.Time
}

// seasonStatus: Đã đóng khi Admin đóng; chưa tới ngày bắt đầu là Sắp tới; còn lại Đang chạy (FN-01 B1).
func seasonStatus(r seasonRow, now time.Time) api.SeasonStatus {
	switch {
	case r.closedAt != nil:
		return api.SeasonStatusClosed
	case today(now).Before(r.startsOn):
		return api.SeasonStatusUpcoming
	}
	return api.SeasonStatusRunning
}

func toSeason(r seasonRow, now time.Time) api.Season {
	return api.Season{
		Id: r.id, Year: r.year, Kind: r.kind,
		StartsOn: openapi_types.Date{Time: r.startsOn}, EndsOn: openapi_types.Date{Time: r.endsOn},
		Status: seasonStatus(r, now), ClosedAt: r.closedAt, UpdatedAt: r.updatedAt,
	}
}

func seasonList(rows []seasonRow, now time.Time) api.SeasonList {
	out := api.SeasonList{Items: make([]api.Season, 0, len(rows)), Years: []int{}}
	for _, r := range rows {
		out.Items = append(out.Items, toSeason(r, now))
	}
	return out
}

// --- repository ---

var errYearExists = errors.New("catalog: năm đã có mùa vụ")

const seasonCols = `id, year, kind, starts_on, ends_on, closed_at, updated_at`

func scanSeason(row pgx.Row) (seasonRow, error) {
	var r seasonRow
	err := row.Scan(&r.id, &r.year, &r.kind, &r.startsOn, &r.endsOn, &r.closedAt, &r.updatedAt)
	return r, err
}

func (r *repository) listSeasons(ctx context.Context, year *int, openOnly bool) ([]seasonRow, error) {
	rows, err := r.pool.Query(ctx, `
SELECT `+seasonCols+` FROM season
WHERE ($1::int IS NULL OR year = $1) AND (NOT $2 OR closed_at IS NULL)
ORDER BY year DESC, array_position(ARRAY['winter_spring','summer_autumn','autumn_winter','whole_year'], kind)`, year, openOnly)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc mùa vụ: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (seasonRow, error) { return scanSeason(row) })
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc mùa vụ: %w", err)
	}
	return out, nil
}

func (r *repository) seasonYears(ctx context.Context) ([]int, error) {
	rows, err := r.pool.Query(ctx, `SELECT DISTINCT year FROM season ORDER BY year DESC`)
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc năm mùa vụ: %w", err)
	}
	years, err := pgx.CollectRows(rows, pgx.RowTo[int])
	if err != nil {
		return nil, fmt.Errorf("catalog: đọc năm mùa vụ: %w", err)
	}
	if years == nil {
		years = []int{}
	}
	return years, nil
}

// lockYear khóa theo năm để hai request tạo hoặc sửa mùa cùng năm không cùng qua bước kiểm chồng ngày.
func lockYear(ctx context.Context, tx pgx.Tx, year int) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('catalog.season'), $1)`, year); err != nil {
		return fmt.Errorf("catalog: khóa năm mùa vụ: %w", err)
	}
	return nil
}

func (r *repository) createSeasonYear(ctx context.Context, actor uuid.UUID, in api.CreateSeasonYear, now time.Time) ([]seasonRow, error) {
	var out []seasonRow
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		if err := lockYear(ctx, tx, in.Year); err != nil {
			return err
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM season WHERE year = $1)`, in.Year).Scan(&exists); err != nil {
			return fmt.Errorf("catalog: kiểm năm mùa vụ: %w", err)
		}
		if exists {
			return errYearExists
		}
		byKind := map[api.SeasonKind]api.SeasonDates{}
		for _, sd := range in.Seasons {
			byKind[sd.Kind] = sd
		}
		for _, k := range seasonOrder {
			sd := byKind[k]
			id, err := uuid.NewV7()
			if err != nil {
				return fmt.Errorf("catalog: tạo id: %w", err)
			}
			row, err := scanSeason(tx.QueryRow(ctx, `
INSERT INTO season (id, year, kind, starts_on, ends_on, created_by, created_at, updated_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $6, $7)
RETURNING `+seasonCols, id, in.Year, string(k), sd.StartsOn.Time, sd.EndsOn.Time, actor, now))
			if err != nil {
				return fmt.Errorf("catalog: tạo mùa vụ: %w", err)
			}
			if err := audit(ctx, tx, actor, "season.create", "season", id, nil, toSeason(row, now), now); err != nil {
				return err
			}
			out = append(out, row)
		}
		return nil
	})
	return out, err
}

func (r *repository) updateSeason(ctx context.Context, actor, id uuid.UUID, in api.UpdateSeason, now time.Time) (seasonRow, error) {
	var out seasonRow
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		var year int
		if err := tx.QueryRow(ctx, `SELECT year FROM season WHERE id = $1`, id).Scan(&year); errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		} else if err != nil {
			return fmt.Errorf("catalog: đọc mùa vụ: %w", err)
		}
		if err := lockYear(ctx, tx, year); err != nil {
			return err
		}
		before, err := scanSeason(tx.QueryRow(ctx, `SELECT `+seasonCols+` FROM season WHERE id = $1`, id))
		if err != nil {
			return fmt.Errorf("catalog: đọc mùa vụ: %w", err)
		}
		if before.kind != api.SeasonKindWholeYear {
			siblings, err := tx.Query(ctx, `SELECT `+seasonCols+` FROM season WHERE year = $1 AND kind <> 'whole_year' AND id <> $2`, year, id)
			if err != nil {
				return fmt.Errorf("catalog: đọc mùa vụ cùng năm: %w", err)
			}
			others, err := pgx.CollectRows(siblings, func(row pgx.CollectableRow) (seasonRow, error) { return scanSeason(row) })
			if err != nil {
				return fmt.Errorf("catalog: đọc mùa vụ cùng năm: %w", err)
			}
			all := []api.SeasonDates{{Kind: before.kind, StartsOn: in.StartsOn, EndsOn: in.EndsOn}}
			for _, o := range others {
				all = append(all, api.SeasonDates{Kind: o.kind, StartsOn: openapi_types.Date{Time: o.startsOn}, EndsOn: openapi_types.Date{Time: o.endsOn}})
			}
			if _, msg, ok := checkNoOverlap(all); !ok {
				return invalidField("startsOn", msg)
			}
		}
		out, err = scanSeason(tx.QueryRow(ctx, `
UPDATE season SET starts_on = $2, ends_on = $3, updated_by = $4, updated_at = $5 WHERE id = $1
RETURNING `+seasonCols, id, in.StartsOn.Time, in.EndsOn.Time, actor, now))
		if err != nil {
			return fmt.Errorf("catalog: sửa mùa vụ: %w", err)
		}
		return audit(ctx, tx, actor, "season.update", "season", id, toSeason(before, now), toSeason(out, now), now)
	})
	return out, err
}

func (r *repository) closeSeason(ctx context.Context, actor, id uuid.UUID, now time.Time) (seasonRow, error) {
	var out seasonRow
	err := r.inTx(ctx, func(tx pgx.Tx) error {
		before, err := scanSeason(tx.QueryRow(ctx, `SELECT `+seasonCols+` FROM season WHERE id = $1 FOR UPDATE`, id))
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return fmt.Errorf("catalog: đọc mùa vụ: %w", err)
		}
		if before.closedAt != nil {
			out = before
			return nil
		}
		out, err = scanSeason(tx.QueryRow(ctx, `
UPDATE season SET closed_at = $2, updated_by = $3, updated_at = $2 WHERE id = $1 RETURNING `+seasonCols, id, now, actor))
		if err != nil {
			return fmt.Errorf("catalog: đóng mùa vụ: %w", err)
		}
		return audit(ctx, tx, actor, "season.close", "season", id, toSeason(before, now), toSeason(out, now), now)
	})
	return out, err
}
