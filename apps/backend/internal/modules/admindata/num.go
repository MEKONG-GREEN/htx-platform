package admindata

import (
	"errors"
	"math/big"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Cách định dạng ô (gọn tên cho bảng cột).
const (
	kText   = api.AdminDataColumnKindText
	kMoney  = api.AdminDataColumnKindMoney
	kQty    = api.AdminDataColumnKindQty
	kDate   = api.AdminDataColumnKindDate
	kCount  = api.AdminDataColumnKindCount
	kRatio  = api.AdminDataColumnKindRatio
	kStatus = api.AdminDataColumnKindStatus
	kMasked = api.AdminDataColumnKindMasked
)

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

var vnZone = time.FixedZone("ICT", 7*3600)

// vnToday là ngày hôm nay theo giờ Việt Nam.
func vnToday(now time.Time) time.Time { return day(now.In(vnZone)) }

// ymd viết ngày yyyy-MM-dd; nil là chuỗi rỗng.
func ymd(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

// fmtQty viết số tối đa 3 chữ số thập phân, bỏ số 0 thừa.
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	for len(s) > 0 && s[len(s)-1] == '0' {
		s = s[:len(s)-1]
	}
	if len(s) > 0 && s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}

// pct là phần trăm làm tròn xuống của a/b; b = 0 thì 0.
func pct(a, b int) int {
	if b <= 0 {
		return 0
	}
	return a * 100 / b
}

func apiDate(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }
