package sales

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// SalePrice là giá hợp đồng đã ký gần nhất của một sản phẩm cho liên kết HTX (FN-26, G7-12).
type SalePrice struct {
	Product, Unit string
	Price         int64
	On            time.Time
}

// RecentPrices trả giá hợp đồng đã ký (hoặc đã xong) gần nhất theo tên sản phẩm và đơn vị.
func (s *service) RecentPrices(ctx context.Context, htxID uuid.UUID) ([]SalePrice, error) {
	rows, err := s.repo.pool.Query(ctx, `
SELECT DISTINCT ON (product_name, unit) product_name, unit, price, effective_on
FROM sales_contract
WHERE htx_id = $1 AND status IN ('signed', 'completed')
ORDER BY product_name, unit, effective_on DESC, created_at DESC, id DESC`, htxID)
	if err != nil {
		return nil, fmt.Errorf("sales: giá bán gần nhất: %w", err)
	}
	defer rows.Close()
	var out []SalePrice
	for rows.Next() {
		var p SalePrice
		if err := rows.Scan(&p.Product, &p.Unit, &p.Price, &p.On); err != nil {
			return nil, fmt.Errorf("sales: đọc giá bán: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sales: đọc giá bán: %w", err)
	}
	return out, nil
}
