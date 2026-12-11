package production

import (
	"math/big"
	"regexp"
	"strings"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Số nghiệp vụ (diện tích ha, sản lượng, số lượng vật tư) là chuỗi thập phân tối đa 3 chữ số lẻ, xử lý bằng big.Rat,
// không dùng float (CLAUDE.md).

var (
	qtyRe   = regexp.MustCompile(`^\d{1,11}(\.\d{1,3})?$`)
	pctRe   = regexp.MustCompile(`^\d{1,3}(\.\d{1,2})?$`)
	coordRe = regexp.MustCompile(`^-?\d{1,3}(\.\d{1,6})?$`)
)

// parsePositive đọc số lớn hơn 0; ok = false khi sai dạng hoặc bằng 0.
func parsePositive(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if !qtyRe.MatchString(s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok || r.Sign() <= 0 {
		return nil, false
	}
	return r, true
}

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// fmtQty viết số gọn ("86.5", "123"); số âm (đất vượt) giữ dấu.
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	if s == "-0" {
		return "0"
	}
	return s
}

// day đưa ngày về 00:00 UTC (cột DATE).
func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

// vnToday là ngày hôm nay theo giờ Việt Nam (UTC+7): bước đến hạn khi hôm nay ≥ ngày dự kiến (FN-15 BR-01).
func vnToday(now time.Time) time.Time {
	return day(now.In(time.FixedZone("ICT", 7*3600)))
}

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

func optDate(t *time.Time) *openapi_types.Date {
	if t == nil {
		return nil
	}
	d := date(*t)
	return &d
}

// validCoord kiểm vĩ độ/kinh độ dạng chuỗi trong [-limit, limit].
func validCoord(s string, limit int64) bool {
	if !coordRe.MatchString(s) {
		return false
	}
	r, ok := new(big.Rat).SetString(s)
	return ok && new(big.Rat).Abs(r).Cmp(big.NewRat(limit, 1)) <= 0
}

// fmtCoord bỏ số 0 thừa của tọa độ đọc từ NUMERIC(9, 6).
func fmtCoord(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	}
	return s
}
