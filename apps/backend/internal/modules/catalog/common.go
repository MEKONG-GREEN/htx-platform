package catalog

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// vnZone là giờ Việt Nam (UTC+7, không đổi giờ mùa hè): ngày "hôm nay" của trạng thái mùa vụ và giá sắp áp dụng.
var vnZone = time.FixedZone("ICT", 7*3600)

// today trả ngày hôm nay theo giờ Việt Nam, giờ 00:00 UTC (cùng dạng với cột DATE đọc từ DB).
func today(now time.Time) time.Time {
	y, m, d := now.In(vnZone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// fieldErrors gom lỗi theo trường; rỗng là hợp lệ.
type fieldErrors []api.FieldError

func (f *fieldErrors) add(path, message string) {
	*f = append(*f, api.FieldError{Path: path, Message: message})
}

// err trả VALIDATION_FAILED kèm danh sách lỗi, hoặc nil khi không có lỗi.
func (f fieldErrors) err() error {
	if len(f) == 0 {
		return nil
	}
	return invalid(f...)
}

func invalid(errs ...api.FieldError) error {
	return apperr.New(shared.CodeValidationFailed).WithDetails(errs)
}

func invalidField(path, message string) error {
	return invalid(api.FieldError{Path: path, Message: message})
}

var (
	errNotFound = apperr.New(shared.CodeNotFound)
	errConflict = apperr.New(shared.CodeConflict)
)

// cleanName bỏ khoảng trắng thừa đầu, cuối và giữa các từ.
func cleanName(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

var (
	moneyRe    = regexp.MustCompile(`^\d{1,15}$`)
	quantityRe = regexp.MustCompile(`^\d{1,11}(\.\d{1,3})?$`)
)

// parseMoney đọc số tiền nguyên đồng dạng chuỗi (BRD: tiền là số nguyên đồng); nil là không nhập.
func parseMoney(s *string) (*int64, bool) {
	if s == nil {
		return nil, true
	}
	if !moneyRe.MatchString(*s) {
		return nil, false
	}
	var v int64
	if _, err := fmt.Sscan(*s, &v); err != nil {
		return nil, false
	}
	return &v, true
}

// parseQuantity đọc số thập phân không âm dạng chuỗi (tối đa 3 chữ số lẻ, dấu chấm); không dùng float.
func parseQuantity(s *string) (*big.Rat, bool) {
	if s == nil {
		return nil, true
	}
	if !quantityRe.MatchString(*s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(*s)
	return r, ok
}

// viNumber đổi "15.5" thành "15,5" để hiện trong câu báo lỗi tiếng Việt.
func viNumber(s string) string {
	return strings.Replace(s, ".", ",", 1)
}

// kgNumber viết khối lượng có ít nhất một chữ số thập phân như trên form ("15" thành "15,0").
func kgNumber(s string) string {
	s = trimZeros(strings.TrimSpace(s))
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return viNumber(s)
}

// uniqueViolation cho biết err là vi phạm ràng buộc duy nhất có tên constraint.
func uniqueViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505" && pg.ConstraintName == constraint
}

// foreignKeyViolation cho biết err là vi phạm khóa ngoại có tên constraint (dòng được tham chiếu vừa bị xóa, hoặc
// dòng bị xóa vừa có nơi tham chiếu).
func foreignKeyViolation(err error, constraint string) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23503" && pg.ConstraintName == constraint
}

// page chuẩn hóa tham số phân trang: page từ 1, pageSize 1–100 (mặc định 20).
func page(p, size *int) (int, int) {
	pg, sz := 1, 20
	if p != nil && *p > 0 {
		pg = *p
	}
	if size != nil && *size > 0 {
		sz = min(*size, 100)
	}
	return pg, sz
}

// likePattern trả mẫu LIKE cho ô tìm kiếm (so qua hàm SQL search_fold), thoát ký tự đặc biệt; rỗng là không lọc.
func likePattern(q *string) string {
	if q == nil {
		return ""
	}
	s := strings.TrimSpace(*q)
	if s == "" {
		return ""
	}
	return "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}

func bigInt(n int64) *big.Rat { return new(big.Rat).SetInt64(n) }
