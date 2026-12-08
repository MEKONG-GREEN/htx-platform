package admindata

import (
	"context"
	"fmt"
	"math/big"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Completeness là tab "Mức độ đầy đủ dữ liệu" (FN-31 B6, BR-04, Mục IV.5, G8-07). Cách hiểu từng hạng mục ghi ở
// docs/OPEN_QUESTIONS.md mục G8.
func (s *service) Completeness(ctx context.Context, seasonID *uuid.UUID) (api.Completeness, error) {
	season, err := s.season(ctx, seasonID, true)
	if err != nil {
		return api.Completeness{}, err
	}
	out := api.Completeness{Season: season, Items: []api.CompletenessRow{}}
	if season == nil {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `
WITH fr AS (
  SELECT h.id AS htx_id, COALESCE(hs.starts_on, se.starts_on) AS f, COALESCE(hs.ends_on, se.ends_on) AS t
  FROM htx h CROSS JOIN season se LEFT JOIN htx_season hs ON hs.htx_id = h.id AND hs.season_id = se.id WHERE se.id = $1
), lv AS (
  SELECT DISTINCT ON (htx_id) id, htx_id FROM htx_land_version ORDER BY htx_id, created_at DESC, id DESC
), pp AS (
  SELECT p.htx_id, p.id AS plan_id, p.starts_on, p.ends_on, x.parcel_id
  FROM plan p JOIN plan_parcel x ON x.plan_id = p.id AND x.htx_id = p.htx_id WHERE p.season_id = $1
), due AS (
  SELECT d.* FROM diary_step d JOIN plan p ON p.id = d.plan_id AND p.htx_id = d.htx_id WHERE p.season_id = $1 AND d.due_on <= $2
)
SELECT h.id, h.name,
  EXISTS (SELECT 1 FROM terms_acceptance ta WHERE ta.htx_id = h.id) AND btrim(h.registration_no) <> ''
    AND h.commune_code IS NOT NULL AND btrim(COALESCE(h.representative, '')) <> ''
    AND EXISTS (SELECT 1 FROM lv JOIN htx_land_area a ON a.version_id = lv.id WHERE lv.htx_id = h.id AND a.area_ha > 0),
  EXISTS (SELECT 1 FROM pp WHERE pp.htx_id = h.id)
    AND NOT EXISTS (SELECT 1 FROM pp JOIN parcel pa ON pa.id = pp.parcel_id
                    WHERE pp.htx_id = h.id AND (pa.lat IS NULL OR pa.lng IS NULL OR btrim(pa.code) = '' OR pa.area_ha <= 0)),
  EXISTS (SELECT 1 FROM membership m JOIN "user" u ON u.id = m.user_id
          WHERE m.htx_id = h.id AND m.role = 'manager' AND m.status = 'active' AND u.status = 'active')
    AND EXISTS (SELECT 1 FROM pp WHERE pp.htx_id = h.id)
    AND NOT EXISTS (SELECT 1 FROM pp WHERE pp.htx_id = h.id AND NOT EXISTS (
          SELECT 1 FROM parcel_assignment a WHERE a.htx_id = pp.htx_id AND a.parcel_id = pp.parcel_id
            AND a.from_on <= pp.ends_on AND (a.to_on IS NULL OR a.to_on > pp.starts_on))),
  (SELECT COALESCE(sum(p.area_ha), 0)::text FROM plan p WHERE p.htx_id = h.id AND p.season_id = $1 AND NOT p.intercrop),
  (SELECT COALESCE(sum(a.area_ha), 0)::text FROM lv JOIN htx_land_area a ON a.version_id = lv.id WHERE lv.htx_id = h.id),
  (SELECT count(*) FROM due WHERE due.htx_id = h.id),
  (SELECT count(*) FROM due WHERE due.htx_id = h.id AND due.status = 'confirmed'
     AND (due.machine_type_id IS NULL OR EXISTS (SELECT 1 FROM machine_usage mu WHERE mu.htx_id = due.htx_id AND mu.diary_step_id = due.id))
     AND (due.suggested_materials IS NULL OR jsonb_typeof(due.suggested_materials) <> 'array'
          OR jsonb_array_length(due.suggested_materials) = 0
          OR EXISTS (SELECT 1 FROM diary_material dm WHERE dm.htx_id = due.htx_id AND dm.step_id = due.id))),
  EXISTS (SELECT 1 FROM plan p WHERE p.htx_id = h.id AND p.season_id = $1)
    AND NOT EXISTS (SELECT 1 FROM plan p WHERE p.htx_id = h.id AND p.season_id = $1 AND (p.status <> 'closed' OR NOT EXISTS (
          SELECT 1 FROM harvest_batch b WHERE b.htx_id = p.htx_id AND b.plan_id = p.id AND b.deleted_at IS NULL))),
  EXISTS (SELECT 1 FROM stock_receipt r WHERE r.htx_id = h.id AND r.cancelled_at IS NULL AND r.received_on BETWEEN fr.f AND fr.t)
    AND EXISTS (SELECT 1 FROM stocktake k WHERE k.htx_id = h.id AND k.status = 'saved' AND k.counted_on BETWEEN fr.f AND fr.t)
    AND NOT EXISTS (SELECT 1 FROM plan p WHERE p.htx_id = h.id AND p.season_id = $1
          AND EXISTS (SELECT 1 FROM diary_step d JOIN diary_material dm ON dm.htx_id = d.htx_id AND dm.step_id = d.id
                      WHERE d.htx_id = p.htx_id AND d.plan_id = p.id AND d.status = 'confirmed')
          AND NOT EXISTS (SELECT 1 FROM stock_issue i WHERE i.htx_id = p.htx_id AND i.plan_id = p.id AND i.cancelled_at IS NULL))
FROM htx h JOIN fr ON fr.htx_id = h.id
WHERE h.status = 'active'
ORDER BY h.name`, season.Id, vnToday(s.now()))
	if err != nil {
		return out, fmt.Errorf("admindata: tính mức độ đầy đủ: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var (
			r                  api.CompletenessRow
			i1, i2, i3, i6, i7 bool
			planned, land      string
			dueSteps, okSteps  int64
		)
		if err := rows.Scan(&r.HtxId, &r.HtxName, &i1, &i2, &i3, &planned, &land, &dueSteps, &okSteps, &i6, &i7); err != nil {
			return out, fmt.Errorf("admindata: tính mức độ đầy đủ: %w", err)
		}
		scores := []*big.Rat{flag(i1), flag(i2), flag(i3), ratio(rat(planned), rat(land)),
			ratio(big.NewRat(okSteps, 1), big.NewRat(dueSteps, 1)), flag(i6), flag(i7)}
		total := new(big.Rat)
		for i, sc := range scores {
			total.Add(total, sc)
			r.Items = append(r.Items, api.CompletenessItem{Item: i + 1, Score: sc.FloatString(2), Met: sc.Cmp(big.NewRat(1, 1)) == 0})
		}
		pc := new(big.Rat).Quo(new(big.Rat).Mul(total, big.NewRat(100, 1)), big.NewRat(7, 1))
		r.Pct = int(new(big.Int).Quo(pc.Num(), pc.Denom()).Int64())
		out.Items = append(out.Items, r)
	}
	if err := rows.Err(); err != nil {
		return out, fmt.Errorf("admindata: tính mức độ đầy đủ: %w", err)
	}
	return out, nil
}

func flag(b bool) *big.Rat {
	if b {
		return big.NewRat(1, 1)
	}
	return new(big.Rat)
}

// ratio là a/b, tối đa 1; b = 0 thì 0 (chưa có số để tính).
func ratio(a, b *big.Rat) *big.Rat {
	if b.Sign() <= 0 {
		return new(big.Rat)
	}
	r := new(big.Rat).Quo(a, b)
	if r.Cmp(big.NewRat(1, 1)) > 0 {
		return big.NewRat(1, 1)
	}
	return r
}
