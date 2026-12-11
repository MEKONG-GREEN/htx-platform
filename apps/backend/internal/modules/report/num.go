package report

import (
	"math/big"
	"strconv"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"
)

func rat(s string) *big.Rat {
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return r
}

func zero() *big.Rat { return new(big.Rat) }

func add(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }

func mul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }

// div trả a/b, b = 0 thì 0.
func div(a, b *big.Rat) *big.Rat {
	if b.Sign() == 0 {
		return zero()
	}
	return new(big.Rat).Quo(a, b)
}

// fmtQty viết số tối đa 3 chữ số thập phân, bỏ số 0 thừa: "2.500" → "2.5"; số âm rất nhỏ về 0.
func fmtQty(r *big.Rat) string {
	s := r.FloatString(3)
	for len(s) > 0 && s[len(s)-1] == '0' && containsDot(s) {
		s = s[:len(s)-1]
	}
	if len(s) > 0 && s[len(s)-1] == '.' {
		s = s[:len(s)-1]
	}
	if s == "-0" {
		return "0"
	}
	return s
}

func containsDot(s string) bool {
	for i := range len(s) {
		if s[i] == '.' {
			return true
		}
	}
	return false
}

// roundInt làm tròn nửa lên ra số nguyên (tiền đồng).
func roundInt(r *big.Rat) int64 {
	neg := r.Sign() < 0
	a := new(big.Rat).Abs(r)
	q := new(big.Int).Quo(a.Num(), a.Denom())
	rem := new(big.Rat).Sub(a, new(big.Rat).SetInt(q))
	if rem.Cmp(big.NewRat(1, 2)) >= 0 {
		q.Add(q, big.NewInt(1))
	}
	if neg {
		q.Neg(q)
	}
	return q.Int64()
}

func money(n int64) string { return strconv.FormatInt(n, 10) }

func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

var vnZone = time.FixedZone("ICT", 7*3600)

// vnToday là ngày hôm nay theo giờ Việt Nam.
func vnToday(now time.Time) time.Time { return day(now.In(vnZone)) }

func date(t time.Time) openapi_types.Date { return openapi_types.Date{Time: day(t)} }

// kgToTon đổi kg sang tấn.
func kgToTon(kg *big.Rat) *big.Rat { return new(big.Rat).Quo(kg, big.NewRat(1000, 1)) }
