// Package admunit nạp danh mục đơn vị hành chính sau sắp xếp 2025 (tỉnh, xã) do Mekong Green cung cấp (BRD v1.8
// FN-06 BR-07). Danh mục dùng cho bảng giá phụ phẩm theo tỉnh (FN-04) và địa chỉ HTX (G2). Không có màn sửa: cập
// nhật bằng cách nạp lại tệp CSV mới.
package admunit

import (
	"context"
	_ "embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Default là tệp danh mục 2025 kèm theo bản phát hành (xuất từ Danh-muc-DVHC.xlsx, 34 tỉnh, 3.321 xã, hiệu lực
// 01/07/2025).
//
//go:embed data/dvhc-2025.csv
var Default string

// Unit là một dòng của tệp.
type Unit struct {
	Code          string
	Name          string
	Province      bool
	ParentCode    string
	EffectiveFrom time.Time
	ExpiredOn     *time.Time
	ReplacedBy    string
}

// Summary đếm kết quả nạp.
type Summary struct {
	Provinces, Communes int
	Inserted, Updated   int64
}

var (
	provinceCodeRe = regexp.MustCompile(`^\d{2}$`)
	communeCodeRe  = regexp.MustCompile(`^\d{5}$`)
)

// header là tiêu đề cột của tệp mẫu; chỉ kiểm cột đầu để biết đúng tệp, các cột đọc theo vị trí.
const firstHeader = "Mã ĐVHC"

// Parse đọc tệp CSV (UTF-8, dấu phẩy) theo cột của mẫu: Mã ĐVHC, Tên, Cấp (TINH/XA), Loại, Mã cấp trên, Ngày hiệu
// lực (dd/mm/yyyy), Hết hiệu lực (dd/mm/yyyy), Mã mới. Lỗi ghi rõ số dòng.
func Parse(r io.Reader) ([]Unit, error) {
	cr := csv.NewReader(r)
	cr.FieldsPerRecord = -1
	records, err := cr.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("admunit: đọc CSV: %w", err)
	}
	if len(records) == 0 || !strings.HasPrefix(strings.TrimPrefix(strings.TrimSpace(records[0][0]), "\ufeff"), firstHeader) {
		return nil, fmt.Errorf("admunit: dòng 1 phải là tiêu đề, cột đầu %q", firstHeader)
	}
	var (
		units []Unit
		errs  []error
		seen  = map[string]int{}
	)
	for i, rec := range records[1:] {
		line := i + 2
		if blank(rec) {
			continue
		}
		u, err := parseRow(rec)
		if err != nil {
			errs = append(errs, fmt.Errorf("dòng %d: %w", line, err))
			continue
		}
		if prev, dup := seen[u.Code]; dup {
			errs = append(errs, fmt.Errorf("dòng %d: mã %s trùng dòng %d", line, u.Code, prev))
			continue
		}
		seen[u.Code] = line
		units = append(units, u)
	}
	provinces := map[string]bool{}
	for _, u := range units {
		if u.Province {
			provinces[u.Code] = true
		}
	}
	for _, u := range units {
		if !u.Province && !provinces[u.ParentCode] {
			errs = append(errs, fmt.Errorf("dòng %d: mã cấp trên %s không có trong tệp", seen[u.Code], u.ParentCode))
		}
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("admunit: tệp có %d lỗi: %w", len(errs), errors.Join(errs...))
	}
	return units, nil
}

func blank(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

func col(rec []string, i int) string {
	if i < len(rec) {
		return strings.TrimSpace(rec[i])
	}
	return ""
}

func parseDate(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse("02/01/2006", s)
	if err != nil {
		return nil, fmt.Errorf("ngày %q không đúng dạng dd/mm/yyyy", s)
	}
	return &t, nil
}

func parseRow(rec []string) (Unit, error) {
	u := Unit{Code: col(rec, 0), Name: strings.Join(strings.Fields(col(rec, 1)), " "), ParentCode: col(rec, 4), ReplacedBy: col(rec, 7)}
	if u.Name == "" {
		return u, errors.New("thiếu tên")
	}
	switch col(rec, 2) {
	case "TINH":
		u.Province = true
		if !provinceCodeRe.MatchString(u.Code) {
			return u, fmt.Errorf("mã tỉnh %q phải gồm 2 chữ số", u.Code)
		}
		if u.ParentCode != "" {
			return u, errors.New("tỉnh không có mã cấp trên")
		}
	case "XA":
		if !communeCodeRe.MatchString(u.Code) {
			return u, fmt.Errorf("mã xã %q phải gồm 5 chữ số", u.Code)
		}
		if !provinceCodeRe.MatchString(u.ParentCode) {
			return u, fmt.Errorf("xã cần mã cấp trên là mã tỉnh 2 chữ số, đang là %q", u.ParentCode)
		}
	default:
		return u, fmt.Errorf("cấp %q phải là TINH hoặc XA", col(rec, 2))
	}
	from, err := parseDate(col(rec, 5))
	if err != nil {
		return u, err
	}
	if from == nil {
		return u, errors.New("thiếu ngày hiệu lực")
	}
	u.EffectiveFrom = *from
	if u.ExpiredOn, err = parseDate(col(rec, 6)); err != nil {
		return u, err
	}
	if u.ExpiredOn != nil && !u.ExpiredOn.After(u.EffectiveFrom) {
		return u, errors.New("ngày hết hiệu lực phải sau ngày hiệu lực")
	}
	return u, nil
}

// Import ghi danh mục trong một transaction: thêm mã mới, cập nhật mã đã có (tên, cấp trên, ngày hiệu lực, mã
// mới). Không xóa mã vắng mặt trong tệp vì bảng giá và địa chỉ cũ còn tham chiếu; mã bỏ thì ghi ngày hết hiệu lực.
// Chạy lại cùng tệp không đổi gì.
func Import(ctx context.Context, pool *pgxpool.Pool, units []Unit, now time.Time) (Summary, error) {
	var sum Summary
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		// Tỉnh trước để khóa ngoại parent_code của xã hợp lệ.
		for _, province := range []bool{true, false} {
			for _, u := range units {
				if u.Province != province {
					continue
				}
				var parent *string
				if !u.Province {
					parent = &u.ParentCode
				}
				var replaced *string
				if u.ReplacedBy != "" {
					replaced = &u.ReplacedBy
				}
				level := "commune"
				if u.Province {
					level = "province"
					sum.Provinces++
				} else {
					sum.Communes++
				}
				var inserted bool
				err := tx.QueryRow(ctx, `
INSERT INTO adm_unit (code, name, level, parent_code, effective_from, expired_on, replaced_by, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (code) DO UPDATE SET name = EXCLUDED.name, level = EXCLUDED.level, parent_code = EXCLUDED.parent_code,
    effective_from = EXCLUDED.effective_from, expired_on = EXCLUDED.expired_on, replaced_by = EXCLUDED.replaced_by,
    updated_at = EXCLUDED.updated_at
WHERE (adm_unit.name, adm_unit.level, adm_unit.parent_code, adm_unit.effective_from, adm_unit.expired_on, adm_unit.replaced_by)
      IS DISTINCT FROM (EXCLUDED.name, EXCLUDED.level, EXCLUDED.parent_code, EXCLUDED.effective_from, EXCLUDED.expired_on, EXCLUDED.replaced_by)
RETURNING xmax = 0`, u.Code, u.Name, level, parent, u.EffectiveFrom, u.ExpiredOn, replaced, now).Scan(&inserted)
				switch {
				case errors.Is(err, pgx.ErrNoRows):
					// Đã có, không đổi.
				case err != nil:
					return fmt.Errorf("admunit: ghi mã %s: %w", u.Code, err)
				case inserted:
					sum.Inserted++
				default:
					sum.Updated++
				}
			}
		}
		return nil
	})
	return sum, err
}
