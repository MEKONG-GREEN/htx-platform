package production

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Số liệu so sánh cho liên kết HTX (FN-26, G7-12): chỉ đọc, theo một mùa, mọi kế hoạch đã lập (kể cả chưa bắt đầu).

// LinkFacts là số liệu một HTX trong một mùa.
type LinkFacts struct {
	// Lịch vụ: ngày bắt đầu sớm nhất, diện tích lúa, giống có diện tích lớn nhất, % diện tích đã tới ngày bắt đầu,
	// bước đang chờ của kế hoạch có diện tích lớn nhất. Giống chính, bước đang chờ chỉ xét kế hoạch cây trồng (kế hoạch
	// vật nuôi không có diện tích); sản lượng gồm cả vật nuôi, theo tên vật nuôi.
	StartsOn    *time.Time
	RiceAreaHa  string
	MainVariety *string
	SownPct     *int
	CurrentStep *string
	// Nhật ký: số bước đã xác nhận trên tổng, bước xác nhận gần nhất.
	StepsDone, StepsTotal int
	LastStep              *string
	LastStepOn            *time.Time
	// Sản lượng theo cây trồng và đơn vị.
	Yields []YieldFact
}

// YieldFact là sản lượng dự kiến và đã thu của một cây trồng; Harvested nil khi chưa có đợt thu.
type YieldFact struct {
	Crop, Unit string
	Expected   string
	Harvested  *string
}

// LinkFacts đọc số liệu so sánh của htxID trong mùa seasonID tính tới ngày today (giờ VN).
func (s *service) LinkFacts(ctx context.Context, htxID, seasonID uuid.UUID, today time.Time) (LinkFacts, error) {
	var f LinkFacts
	q := s.repo.pool
	var rice string
	err := q.QueryRow(ctx, `
SELECT min(starts_on), COALESCE(sum(area_ha) FILTER (WHERE crop_group = 'rice'), 0)::text,
       CASE WHEN sum(area_ha) > 0 THEN round(100 * COALESCE(sum(area_ha) FILTER (WHERE starts_on <= $3), 0) / sum(area_ha))::int END
FROM plan WHERE htx_id = $1 AND season_id = $2`, htxID, seasonID, today).Scan(&f.StartsOn, &rice, &f.SownPct)
	if err != nil {
		return f, fmt.Errorf("production: số liệu lịch vụ: %w", err)
	}
	f.RiceAreaHa = fmtQty(rat(rice))
	if err := q.QueryRow(ctx, `
SELECT
  (SELECT variety_name FROM plan WHERE htx_id = $1 AND season_id = $2 AND kind = 'crop'
   GROUP BY variety_name ORDER BY sum(area_ha) DESC, variety_name LIMIT 1),
  (SELECT d.name FROM diary_step d
   WHERE d.htx_id = $1 AND d.status = 'pending' AND d.plan_id = (
     SELECT id FROM plan WHERE htx_id = $1 AND season_id = $2 AND kind = 'crop' ORDER BY area_ha DESC, starts_on, id LIMIT 1)
   ORDER BY d.position LIMIT 1)`, htxID, seasonID).Scan(&f.MainVariety, &f.CurrentStep); err != nil {
		return f, fmt.Errorf("production: giống chính, bước hiện tại: %w", err)
	}
	if err := q.QueryRow(ctx, `
SELECT count(*) FILTER (WHERE d.status = 'confirmed'), count(*)
FROM diary_step d JOIN plan p ON p.htx_id = d.htx_id AND p.id = d.plan_id
WHERE d.htx_id = $1 AND p.season_id = $2`, htxID, seasonID).Scan(&f.StepsDone, &f.StepsTotal); err != nil {
		return f, fmt.Errorf("production: đếm bước nhật ký: %w", err)
	}
	var last struct {
		name string
		on   time.Time
	}
	err = q.QueryRow(ctx, `
SELECT d.name, d.done_on
FROM diary_step d JOIN plan p ON p.htx_id = d.htx_id AND p.id = d.plan_id
WHERE d.htx_id = $1 AND p.season_id = $2 AND d.status = 'confirmed'
ORDER BY d.done_on DESC, d.confirmed_at DESC, d.position DESC LIMIT 1`, htxID, seasonID).Scan(&last.name, &last.on)
	switch {
	case err == nil:
		f.LastStep, f.LastStepOn = &last.name, &last.on
	case !errors.Is(err, pgx.ErrNoRows):
		return f, fmt.Errorf("production: bước gần nhất: %w", err)
	}
	rows, err := q.Query(ctx, `
SELECT p.crop_name, p.yield_unit, sum(p.expected_yield)::text, sum(h.qty)::text
FROM plan p
LEFT JOIN LATERAL (SELECT sum(b.quantity) AS qty FROM harvest_batch b
                   WHERE b.htx_id = p.htx_id AND b.plan_id = p.id AND b.deleted_at IS NULL) h ON true
WHERE p.htx_id = $1 AND p.season_id = $2
GROUP BY p.crop_name, p.yield_unit ORDER BY p.crop_name, p.yield_unit`, htxID, seasonID)
	if err != nil {
		return f, fmt.Errorf("production: sản lượng theo cây: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var y YieldFact
		if err := rows.Scan(&y.Crop, &y.Unit, &y.Expected, &y.Harvested); err != nil {
			return f, fmt.Errorf("production: đọc sản lượng: %w", err)
		}
		y.Expected = fmtQty(rat(y.Expected))
		if y.Harvested != nil {
			v := fmtQty(rat(*y.Harvested))
			y.Harvested = &v
		}
		f.Yields = append(f.Yields, y)
	}
	if err := rows.Err(); err != nil {
		return f, fmt.Errorf("production: đọc sản lượng: %w", err)
	}
	return f, nil
}
