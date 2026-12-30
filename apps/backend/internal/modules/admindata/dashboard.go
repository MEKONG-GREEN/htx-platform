package admindata

import (
	"context"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

const (
	dashboardActivities = 20
	overviewActivities  = 10
)

// Dashboard là WebTongQuan (FN-32).
func (s *service) Dashboard(ctx context.Context) (api.AdminDashboard, error) {
	out := api.AdminDashboard{Sowing: []api.AdminSowingHtx{}, PlanAreaHa: "0"}
	now := s.now().In(vnZone)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, vnZone)
	if err := s.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM htx WHERE status = 'active'),
       (SELECT count(*) FROM htx WHERE status = 'active' AND created_at >= $1),
       (SELECT count(*) FROM "user" WHERE status = 'active'),
       (SELECT count(DISTINCT m.user_id) FROM membership m JOIN "user" u ON u.id = m.user_id WHERE m.status = 'active' AND u.status = 'active'),
       (SELECT count(*) FROM "user" WHERE status = 'active' AND is_platform_admin),
       (SELECT count(*) FROM htx_link WHERE status = 'pending_admin')`, monthStart).Scan(&out.HtxTotal, &out.HtxNewThisMonth,
		&out.Accounts, &out.HtxAccounts, &out.AdminAccounts, &out.PendingLinks); err != nil {
		return out, fmt.Errorf("admindata: đọc thẻ chỉ số: %w", err)
	}
	season, err := s.season(ctx, nil, true)
	if err != nil {
		return out, err
	}
	out.Season = season
	if season != nil {
		if out.PlanAreaHa, out.Sowing, err = s.sowing(ctx, season.Id); err != nil {
			return out, err
		}
		if err := s.pool.QueryRow(ctx, `
SELECT count(*), COALESCE(sum(head_count), 0) FROM plan WHERE season_id = $1 AND kind = 'livestock'`, season.Id).
			Scan(&out.LivestockPlans, &out.LivestockHeads); err != nil {
			return out, fmt.Errorf("admindata: đếm kế hoạch vật nuôi: %w", err)
		}
	}
	out.Activities, err = s.activities(ctx, nil, dashboardActivities)
	return out, err
}

// sowing là diện tích kế hoạch của mùa (AC-01: mọi kế hoạch của mọi HTX) và % xuống giống theo HTX (G8-01: bước nhật ký
// đầu tiên đã xác nhận, diện tích của bước hoặc của kế hoạch). Chỉ kế hoạch cây trồng: kế hoạch vật nuôi không xuống
// giống, không có diện tích.
func (s *service) sowing(ctx context.Context, seasonID uuid.UUID) (string, []api.AdminSowingHtx, error) {
	rows, err := s.pool.Query(ctx, `
WITH first AS (
  SELECT DISTINCT ON (d.plan_id) d.plan_id, d.status, d.done_on, d.area_ha
  FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id WHERE p.season_id = $1
  ORDER BY d.plan_id, d.position
)
SELECT h.id, h.name, sum(p.area_ha)::text,
       COALESCE(sum(COALESCE(f.area_ha, p.area_ha)) FILTER (WHERE f.status = 'confirmed' AND f.done_on <= $2), 0)::text
FROM plan p JOIN htx h ON h.id = p.htx_id LEFT JOIN first f ON f.plan_id = p.id
WHERE p.season_id = $1 AND p.kind = 'crop'
GROUP BY h.id, h.name ORDER BY h.name`, seasonID, vnToday(s.now()))
	if err != nil {
		return "", nil, fmt.Errorf("admindata: đọc xuống giống: %w", err)
	}
	defer rows.Close()
	total := new(big.Rat)
	out := []api.AdminSowingHtx{}
	for rows.Next() {
		var x api.AdminSowingHtx
		if err := rows.Scan(&x.HtxId, &x.HtxName, &x.PlanHa, &x.SownHa); err != nil {
			return "", nil, fmt.Errorf("admindata: đọc xuống giống: %w", err)
		}
		plan, sown := rat(x.PlanHa), rat(x.SownHa)
		total.Add(total, plan)
		x.Pct = ratPct(sown, plan)
		x.PlanHa, x.SownHa = fmtQty(plan), fmtQty(sown)
		out = append(out, x)
	}
	if err := rows.Err(); err != nil {
		return "", nil, fmt.Errorf("admindata: đọc xuống giống: %w", err)
	}
	return fmtQty(total), out, nil
}

// ratPct là phần trăm làm tròn xuống của a/b; b = 0 thì 0.
func ratPct(a, b *big.Rat) int {
	if b.Sign() <= 0 {
		return 0
	}
	r := new(big.Rat).Quo(new(big.Rat).Mul(a, big.NewRat(100, 1)), b)
	return int(new(big.Int).Quo(r.Num(), r.Denom()).Int64())
}

// activities là hoạt động gần đây từ audit_log, bỏ nhật ký truy cập của Admin (FN-32 B3). Yêu cầu liên kết ghi nhật ký
// ở HTX được xin; người làm việc đó thuộc HTX đi xin nên hiện tên HTX đi xin, và cũng nằm trong hoạt động của HTX đó.
func (s *service) activities(ctx context.Context, htxID *uuid.UUID, limit int) ([]api.AdminActivity, error) {
	rows, err := s.pool.Query(ctx, `
SELECT a.created_at, a.action, a.entity, h.id, h.name, u.full_name
FROM audit_log a
LEFT JOIN htx h ON h.id = CASE WHEN a.action = 'link.request' THEN COALESCE((a.after->>'viewerHtxId')::uuid, a.htx_id) ELSE a.htx_id END
LEFT JOIN "user" u ON u.id = a.user_id
WHERE a.action NOT LIKE 'access.%' AND ($1::uuid IS NULL OR a.htx_id = $1 OR h.id = $1)
ORDER BY a.created_at DESC, a.id DESC LIMIT $2`, htxID, limit)
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc hoạt động: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (api.AdminActivity, error) {
		var a api.AdminActivity
		err := r.Scan(&a.At, &a.Action, &a.Entity, &a.HtxId, &a.HtxName, &a.UserName)
		return a, err
	})
	if err != nil {
		return nil, fmt.Errorf("admindata: đọc hoạt động: %w", err)
	}
	if out == nil {
		out = []api.AdminActivity{}
	}
	return out, nil
}

// Overview là tab Tổng quan của chi tiết HTX (WebHTXTongQuan).
func (s *service) Overview(ctx context.Context, htxID uuid.UUID) (api.HtxOverview, error) {
	out := api.HtxOverview{ModulesTotal: len(shared.Modules()), Varieties: []string{}, Progress: []api.HtxPlanProgress{}, PlanAreaHa: "0"}
	err := s.pool.QueryRow(ctx, `
SELECT (SELECT count(*) FROM htx_module hm WHERE hm.htx_id = h.id AND hm.enabled) FROM htx h WHERE h.id = $1`, htxID).Scan(&out.ModulesOn)
	if isNoRows(err) {
		return out, apperr.New(shared.CodeNotFound)
	}
	if err != nil {
		return out, fmt.Errorf("admindata: đọc HTX: %w", err)
	}
	if s.seasons != nil {
		cur, err := s.seasons.CurrentSeason(ctx, htxID)
		if err != nil {
			return out, err
		}
		if cur != nil {
			out.Season = &api.AdminSeasonRef{Id: cur.SeasonId, Kind: cur.Kind, Year: cur.Year}
		}
	}
	today := vnToday(s.now())
	if out.Season != nil {
		if err := s.overviewPlans(ctx, htxID, out.Season.Id, today, &out); err != nil {
			return out, err
		}
	}
	var (
		onHand, minimum []*string
	)
	rows, err := s.pool.Query(ctx, `
SELECT sum(m.qty)::text, max(COALESCE(o.min_qty, mt.min_stock))::text
FROM stock_movement m JOIN material mt ON mt.id = m.material_id
LEFT JOIN stock_min_override o ON o.htx_id = m.htx_id AND o.material_id = m.material_id
WHERE m.htx_id = $1 GROUP BY m.material_id`, htxID)
	if err != nil {
		return out, fmt.Errorf("admindata: đọc tồn kho: %w", err)
	}
	for rows.Next() {
		var a, b *string
		if err := rows.Scan(&a, &b); err != nil {
			rows.Close()
			return out, fmt.Errorf("admindata: đọc tồn kho: %w", err)
		}
		onHand, minimum = append(onHand, a), append(minimum, b)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("admindata: đọc tồn kho: %w", err)
	}
	for i := range onHand {
		q := rat(str(onHand[i]))
		if q.Sign() <= 0 {
			continue
		}
		out.Materials++
		if minimum[i] != nil && q.Cmp(rat(*minimum[i])) <= 0 {
			out.LowStock++
		}
	}
	out.Activities, err = s.activities(ctx, &htxID, overviewActivities)
	return out, err
}

func (s *service) overviewPlans(ctx context.Context, htxID, seasonID uuid.UUID, today time.Time, out *api.HtxOverview) error {
	rows, err := s.pool.Query(ctx, `
SELECT p.id, p.crop_name || ' · ' || p.variety_name, p.variety_name, p.area_ha::text, COALESCE(p.head_count, 0),
       count(d.id) FILTER (WHERE d.status = 'confirmed'), count(d.id),
       count(d.id) FILTER (WHERE d.due_on <= $3), count(d.id) FILTER (WHERE d.due_on <= $3 AND d.status = 'confirmed'),
       count(d.id) FILTER (WHERE d.status = 'confirmed' AND (d.due_until IS NULL OR d.done_on <= d.due_until))
FROM plan p LEFT JOIN diary_step d ON d.plan_id = p.id AND d.htx_id = p.htx_id
WHERE p.htx_id = $1 AND p.season_id = $2
GROUP BY p.id ORDER BY p.starts_on, p.id`, htxID, seasonID, today)
	if err != nil {
		return fmt.Errorf("admindata: đọc kế hoạch HTX: %w", err)
	}
	defer rows.Close()
	area := new(big.Rat)
	seen := map[string]bool{}
	var onTime, confirmedAll int
	for rows.Next() {
		var (
			p                   api.HtxPlanProgress
			variety, a          string
			due, dueDone, early int
			heads               int
		)
		if err := rows.Scan(&p.PlanId, &p.Label, &variety, &a, &heads, &p.Done, &p.Total, &due, &dueDone, &early); err != nil {
			return fmt.Errorf("admindata: đọc kế hoạch HTX: %w", err)
		}
		out.Plans++
		out.LivestockHeads += heads
		area.Add(area, rat(a))
		if !seen[variety] {
			seen[variety] = true
			out.Varieties = append(out.Varieties, variety)
		}
		out.StepsDue += due
		out.StepsConfirmed += dueDone
		onTime += early
		confirmedAll += p.Done
		out.Progress = append(out.Progress, p)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("admindata: đọc kế hoạch HTX: %w", err)
	}
	out.PlanAreaHa, out.OnTimePct = fmtQty(area), pct(onTime, confirmedAll)
	return nil
}
