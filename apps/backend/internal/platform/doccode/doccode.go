// Package doccode cấp số chứng từ theo HTX: mã Thành viên HTX TV-0001, đối tác DT-0001 (không theo năm) và phiếu kho
// PN-2026-0001, PX-2026-0001, KK-2026-0001 (theo năm, FN-18 B2). Bảng doc_counter tăng trong cùng transaction với
// chứng từ nên rollback thì số không bị nhảy.
package doccode

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Loại chứng từ.
const (
	Staff     = "TV"
	Partner   = "DT"
	Receipt   = "PN"
	Issue     = "PX"
	Stocktake = "KK"
	// G6: phiếu dịch vụ DV-2026-0001 (FN-20 B2), hợp đồng HD-0001 (không theo năm, như thiết kế), phiếu thu gom
	// CT-TG-2026-0001 và phiếu cân CT-PCK-2026-0001 (FN-23, G6-14).
	Service    = "DV"
	Contract   = "HD"
	Collection = "CT-TG"
	Weigh      = "CT-PCK"
)

// Next cấp số tiếp theo. year = 0 với mã không theo năm (TV, DT, HD).
func Next(ctx context.Context, tx pgx.Tx, htxID uuid.UUID, kind string, year int) (string, error) {
	var n int
	if err := tx.QueryRow(ctx, `
INSERT INTO doc_counter (htx_id, kind, year, last) VALUES ($1, $2, $3, 1)
ON CONFLICT (htx_id, kind, year) DO UPDATE SET last = doc_counter.last + 1
RETURNING last`, htxID, kind, year).Scan(&n); err != nil {
		return "", fmt.Errorf("doccode: cấp số %s: %w", kind, err)
	}
	if year == 0 {
		return fmt.Sprintf("%s-%04d", kind, n), nil
	}
	return fmt.Sprintf("%s-%d-%04d", kind, year, n), nil
}
