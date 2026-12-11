package inventory

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// MaterialPrice là giá nhập gần nhất của một vật tư (phiếu nhập mua, chưa hủy) cho liên kết HTX (FN-26, G7-12).
type MaterialPrice struct {
	MaterialID uuid.UUID
	Name, Unit string
	UnitPrice  int64
	On         time.Time
}

// RecentPrices trả giá nhập mua gần nhất theo vật tư từ ngày since.
func (s *service) RecentPrices(ctx context.Context, htxID uuid.UUID, since time.Time) ([]MaterialPrice, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT DISTINCT ON (l.material_id) l.material_id, l.material_name, l.unit, l.unit_price, r.received_on
FROM stock_receipt_line l JOIN stock_receipt r ON r.htx_id = l.htx_id AND r.id = l.receipt_id
WHERE l.htx_id = $1 AND r.cancelled_at IS NULL AND r.source = 'purchase' AND r.received_on >= $2 AND l.unit_price > 0
ORDER BY l.material_id, r.received_on DESC, r.created_at DESC, r.id DESC, l.position`, htxID, since)
	if err != nil {
		return nil, fmt.Errorf("inventory: giá nhập gần nhất: %w", err)
	}
	defer rows.Close()
	var out []MaterialPrice
	for rows.Next() {
		var p MaterialPrice
		if err := rows.Scan(&p.MaterialID, &p.Name, &p.Unit, &p.UnitPrice, &p.On); err != nil {
			return nil, fmt.Errorf("inventory: đọc giá nhập: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("inventory: đọc giá nhập: %w", err)
	}
	return out, nil
}
