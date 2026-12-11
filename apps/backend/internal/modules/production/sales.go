package production

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Phần kế hoạch cho G6: hợp đồng bán (FN-21 BR-02), QR và trang truy xuất (FN-22), thu gom rơm (FN-23 BR-03).

// SalesPlan là kế hoạch kèm sản lượng để bán.
type SalesPlan struct {
	ID uuid.UUID
	// Kind là cây trồng hoặc vật nuôi; kế hoạch vật nuôi có HeadCount (số con), CropName là tên vật nuôi, VarietyName là
	// tên giống, AreaHa là 0.
	Kind        api.PlanKind
	HeadCount   *int
	CropName    string
	CropGroup   api.CropGroup
	VarietyID   uuid.UUID
	VarietyName string
	SeasonKind  api.SeasonKind
	SeasonYear  int
	ProcessCode string
	YieldUnit   api.YieldUnit
	AreaHa      string
	Status      api.PlanStatus
	// Expected là sản lượng dự kiến; Harvested là tổng các đợt thu (nil khi chưa có đợt nào, FN-21 BR-02).
	Expected  string
	Harvested *string
	// FirstHarvest, LastHarvest là ngày thu hoạch đầu, cuối (tem QR, trang truy xuất).
	FirstHarvest, LastHarvest *time.Time
}

const salesPlanCols = `
SELECT p.id, p.kind, p.head_count, p.crop_name, p.crop_group, COALESCE(p.variety_id, p.livestock_breed_id), p.variety_name, p.season_kind, p.season_year, p.process_code, p.yield_unit,
       p.area_ha::text, p.status, p.expected_yield::text,
       (SELECT sum(b.quantity)::text FROM harvest_batch b WHERE b.htx_id = p.htx_id AND b.plan_id = p.id AND b.deleted_at IS NULL),
       (SELECT min(b.harvested_on) FROM harvest_batch b WHERE b.htx_id = p.htx_id AND b.plan_id = p.id AND b.deleted_at IS NULL),
       (SELECT max(b.harvested_on) FROM harvest_batch b WHERE b.htx_id = p.htx_id AND b.plan_id = p.id AND b.deleted_at IS NULL)
FROM plan p`

func scanSalesPlan(row pgx.Row) (SalesPlan, error) {
	var p SalesPlan
	err := row.Scan(&p.ID, &p.Kind, &p.HeadCount, &p.CropName, &p.CropGroup, &p.VarietyID, &p.VarietyName, &p.SeasonKind, &p.SeasonYear, &p.ProcessCode,
		&p.YieldUnit, &p.AreaHa, &p.Status, &p.Expected, &p.Harvested, &p.FirstHarvest, &p.LastHarvest)
	if err != nil {
		return p, err
	}
	p.AreaHa, p.Expected = fmtQty(rat(p.AreaHa)), fmtQty(rat(p.Expected))
	if p.Harvested != nil {
		h := fmtQty(rat(*p.Harvested))
		p.Harvested = &h
	}
	return p, nil
}

// SalesPlans trả kế hoạch của HTX (mới nhất trước) để chọn sản phẩm hợp đồng, phiếu thu gom.
func (s *service) SalesPlans(ctx context.Context, htxID uuid.UUID) ([]SalesPlan, error) {
	rows, err := s.repo.pool.Query(ctx, salesPlanCols+` WHERE p.htx_id = $1 ORDER BY p.season_year DESC, p.starts_on DESC, p.id`, htxID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (SalesPlan, error) { return scanSalesPlan(row) })
	if err != nil {
		return nil, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	return out, nil
}

// SalesPlan trả một kế hoạch; không có thì NOT_FOUND.
func (s *service) SalesPlan(ctx context.Context, htxID, id uuid.UUID) (SalesPlan, error) {
	p, err := scanSalesPlan(s.repo.pool.QueryRow(ctx, salesPlanCols+` WHERE p.htx_id = $1 AND p.id = $2`, htxID, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return p, notFound()
	}
	if err != nil {
		return p, fmt.Errorf("production: đọc kế hoạch: %w", err)
	}
	return p, nil
}

// TraceStep là một việc nhật ký đã xác nhận trên trang truy xuất (FN-22 BR-02): không có người làm, giá, công nợ.
type TraceStep struct {
	ID        uuid.UUID
	Name      string
	DoneOn    time.Time
	Materials []string
	Note      *string
	PhotoKeys []string
}

// TraceDiary trả nhật ký đã xác nhận của kế hoạch theo ngày làm, đọc lúc gọi nên bước, ảnh mới thêm hiện ngay (BR-04).
func (s *service) TraceDiary(ctx context.Context, htxID, planID uuid.UUID) ([]TraceStep, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT d.id, d.name, d.done_on, d.note,
       COALESCE((SELECT array_agg(m.material_name || ' ' || trim(trailing '.' FROM trim(trailing '0' FROM m.qty::text)) || ' ' || m.unit
                 ORDER BY m.material_name) FROM diary_material m WHERE m.htx_id = d.htx_id AND m.step_id = d.id), '{}'),
       COALESCE((SELECT array_agg(ph.object_key ORDER BY ph.created_at) FROM diary_photo ph
                 WHERE ph.htx_id = d.htx_id AND ph.step_id = d.id AND ph.uploaded_at IS NOT NULL), '{}')
FROM diary_step d
WHERE d.htx_id = $1 AND d.plan_id = $2 AND d.status = 'confirmed'
ORDER BY d.done_on, d.position`, htxID, planID)
	if err != nil {
		return nil, fmt.Errorf("production: đọc nhật ký truy xuất: %w", err)
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (TraceStep, error) {
		var t TraceStep
		err := row.Scan(&t.ID, &t.Name, &t.DoneOn, &t.Note, &t.Materials, &t.PhotoKeys)
		return t, err
	})
	if err != nil {
		return nil, fmt.Errorf("production: đọc nhật ký truy xuất: %w", err)
	}
	return out, nil
}
