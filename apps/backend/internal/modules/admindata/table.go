package admindata

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/textfold"
)

// Filter là bộ lọc chung của các mục (FN-31 B2). SeasonID nil: mục theo vụ dùng mùa đang chạy.
type Filter struct {
	Tab      string
	HtxID    *uuid.UUID
	SeasonID *uuid.UUID
	CropID   *uuid.UUID
	// LivestockID lọc kế hoạch vật nuôi (Kế hoạch, Nhật ký, Thành viên HTX), như CropID với cây trồng.
	LivestockID *uuid.UUID
	PlanID      *uuid.UUID
	Group       *string
	Flag        *string
	From, To    *time.Time
	Q           *string
}

// query là bộ lọc đã chuẩn hóa để chạy SQL.
type query struct {
	Filter
	season *api.AdminSeasonRef
	today  time.Time
}

// col là một cột của bảng: key là tiêu đề CSV (G8-04), label là tiêu đề Excel.
type col struct {
	key, label string
	kind       api.AdminDataColumnKind
	// exportOnly: chỉ có trong tệp xuất (CCCD che của Cán bộ HTX).
	exportOnly bool
}

// row là một dòng; tags dùng cho tab và bộ lọc cờ.
type row struct {
	id, htxID uuid.UUID
	htxReg    string
	cells     map[string]string
	tags      []string
}

func (r row) has(tag string) bool { return tag == "" || slices.Contains(r.tags, tag) }

// view là một bảng (cột + cách đọc). Một mục có thể có nhiều bảng (Nhật ký, Kho).
type view struct {
	cols []col
	load func(ctx context.Context, s *service, q query) ([]row, error)
}

type tabDef struct{ key, view, tag string }

type section struct {
	module   shared.ModuleKey
	tabs     []tabDef
	views    map[string]view
	seasonal bool
	// htxTabs: tab "Tất cả" rồi mỗi HTX một tab (mục Cán bộ HTX theo thiết kế).
	htxTabs bool
}

func sectionOf(key api.AdminDataSectionKey) (section, error) {
	s, ok := sections[key]
	if !ok {
		return section{}, apperr.New(shared.CodeNotFound)
	}
	return s, nil
}

// tabOf trả tab đang chọn (trống là tab đầu); tab theo HTX là "htx:<id>".
func (sec section) tabOf(key string) (tabDef, error) {
	if key == "" {
		return sec.tabs[0], nil
	}
	for _, t := range sec.tabs {
		if t.key == key {
			return t, nil
		}
	}
	if sec.htxTabs && strings.HasPrefix(key, "htx:") {
		if _, err := uuid.Parse(strings.TrimPrefix(key, "htx:")); err == nil {
			return tabDef{key: key, view: sec.tabs[0].view, tag: key}, nil
		}
	}
	return tabDef{}, httpx.InvalidField("tab", "Tab không có trong mục này")
}

// prepare kiểm bộ lọc và tìm mùa vụ áp dụng.
func (s *service) prepare(ctx context.Context, sec section, f Filter) (query, error) {
	q := query{Filter: f, today: vnToday(s.now())}
	if f.From != nil && f.To != nil && f.To.Before(*f.From) {
		return q, httpx.InvalidField("to", "Đến ngày phải sau Từ ngày")
	}
	season, err := s.season(ctx, f.SeasonID, sec.seasonal)
	if err != nil {
		return q, err
	}
	q.season = season
	return q, nil
}

// season trả mùa đã chọn; không chọn thì mùa đang chạy khi fallback, không thì nil (mọi mùa).
func (s *service) season(ctx context.Context, id *uuid.UUID, fallback bool) (*api.AdminSeasonRef, error) {
	if id != nil {
		var ref api.AdminSeasonRef
		err := s.pool.QueryRow(ctx, `SELECT id, kind, year FROM season WHERE id = $1`, *id).Scan(&ref.Id, &ref.Kind, &ref.Year)
		if err != nil {
			if isNoRows(err) {
				return nil, httpx.InvalidField("seasonId", "Không tìm thấy mùa vụ")
			}
			return nil, fmt.Errorf("admindata: đọc mùa vụ: %w", err)
		}
		return &ref, nil
	}
	if !fallback || s.seasons == nil {
		return nil, nil
	}
	cur, err := s.seasons.CurrentSeason(ctx, uuid.Nil)
	if err != nil || cur == nil {
		return nil, err
	}
	return &api.AdminSeasonRef{Id: cur.SeasonId, Kind: cur.Kind, Year: cur.Year}, nil
}

func (q query) seasonID() *uuid.UUID {
	if q.season == nil {
		return nil
	}
	return &q.season.Id
}

// rows đọc dòng của bảng rồi áp bộ lọc cờ và ô tìm kiếm (trước khi đếm tab, AC-02).
func (s *service) rows(ctx context.Context, v view, q query) ([]row, error) {
	all, err := v.load(ctx, s, q)
	if err != nil {
		return nil, err
	}
	needle := ""
	if q.Q != nil {
		needle = textfold.Fold(strings.TrimSpace(*q.Q))
	}
	out := all[:0]
	for _, r := range all {
		if q.Flag != nil && *q.Flag != "" && !r.has(*q.Flag) {
			continue
		}
		if needle != "" && !matches(r, v.cols, needle) {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func matches(r row, cols []col, needle string) bool {
	for _, c := range cols {
		if c.kind == kText && strings.Contains(textfold.Fold(r.cells[c.key]), needle) {
			return true
		}
	}
	return false
}

// Table là bảng của một mục (FN-31 B1, B2).
func (s *service) Table(ctx context.Context, key api.AdminDataSectionKey, f Filter, page, pageSize int) (api.AdminDataTable, error) {
	sec, err := sectionOf(key)
	if err != nil {
		return api.AdminDataTable{}, err
	}
	tab, err := sec.tabOf(f.Tab)
	if err != nil {
		return api.AdminDataTable{}, err
	}
	q, err := s.prepare(ctx, sec, f)
	if err != nil {
		return api.AdminDataTable{}, err
	}
	out := api.AdminDataTable{Section: key, Tab: tab.key, Season: q.season, Page: page, PageSize: pageSize,
		Tabs: []api.AdminDataTabCount{}, Rows: []api.AdminDataRow{}, ModuleOffHtxIds: []uuid.UUID{}}
	byView := map[string][]row{}
	for _, t := range sec.tabs {
		if _, ok := byView[t.view]; ok {
			continue
		}
		rs, err := s.rows(ctx, sec.views[t.view], q)
		if err != nil {
			return out, err
		}
		byView[t.view] = rs
	}
	for _, t := range sec.tabs {
		out.Tabs = append(out.Tabs, api.AdminDataTabCount{Key: t.key, Count: count(byView[t.view], t.tag)})
	}
	if sec.htxTabs {
		out.Tabs = append(out.Tabs, htxTabs(byView[sec.tabs[0].view])...)
	}
	for _, c := range sec.views[tab.view].cols {
		if !c.exportOnly {
			out.Columns = append(out.Columns, api.AdminDataColumn{Key: c.key, Kind: c.kind})
		}
	}
	var picked []row
	for _, r := range byView[tab.view] {
		if r.has(tab.tag) {
			picked = append(picked, r)
		}
	}
	out.Total = len(picked)
	from := min((page-1)*pageSize, len(picked))
	to := min(from+pageSize, len(picked))
	for _, r := range picked[from:to] {
		cells := map[string]string{}
		for _, c := range out.Columns {
			cells[c.Key] = r.cells[c.Key]
		}
		out.Rows = append(out.Rows, api.AdminDataRow{Id: r.id, HtxId: r.htxID, Cells: cells})
	}
	out.HtxEnabled, out.HtxTotal, out.ModuleOffHtxIds, err = s.moduleState(ctx, sec.module)
	return out, err
}

func count(rs []row, tag string) int {
	n := 0
	for _, r := range rs {
		if r.has(tag) {
			n++
		}
	}
	return n
}

// htxTabs là tab theo từng HTX có dòng, sắp theo tên HTX.
func htxTabs(rs []row) []api.AdminDataTabCount {
	var out []api.AdminDataTabCount
	idx := map[uuid.UUID]int{}
	for _, r := range rs {
		i, ok := idx[r.htxID]
		if !ok {
			i = len(out)
			idx[r.htxID] = i
			out = append(out, api.AdminDataTabCount{Key: "htx:" + r.htxID.String(), Label: ptr(r.cells["htx_name"])})
		}
		out[i].Count++
	}
	slices.SortStableFunc(out, func(a, b api.AdminDataTabCount) int { return strings.Compare(*a.Label, *b.Label) })
	return out
}

// moduleState trả số HTX đang hoạt động bật module, tổng số HTX đang hoạt động và HTX tắt module.
func (s *service) moduleState(ctx context.Context, m shared.ModuleKey) (int, int, []uuid.UUID, error) {
	rows, err := s.pool.Query(ctx, `
SELECT h.id, h.status = 'active',
       EXISTS (SELECT 1 FROM htx_module hm WHERE hm.htx_id = h.id AND hm.module = $1::module_key AND hm.enabled)
FROM htx h ORDER BY h.name`, string(m))
	if err != nil {
		return 0, 0, nil, fmt.Errorf("admindata: đọc module HTX: %w", err)
	}
	defer rows.Close()
	on, total, off := 0, 0, []uuid.UUID{}
	for rows.Next() {
		var (
			id             uuid.UUID
			active, enable bool
		)
		if err := rows.Scan(&id, &active, &enable); err != nil {
			return 0, 0, nil, fmt.Errorf("admindata: đọc module HTX: %w", err)
		}
		if !enable {
			off = append(off, id)
		}
		if active {
			total++
			if enable {
				on++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return 0, 0, nil, fmt.Errorf("admindata: đọc module HTX: %w", err)
	}
	return on, total, off, nil
}

func ptr[T any](v T) *T { return &v }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
