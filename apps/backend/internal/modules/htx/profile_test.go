package htx

import (
	"errors"
	"fmt"
	"math/big"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

func TestTrimZeros(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"35.000", "35"}, {"0.350", "0.35"}, {"123", "123"}, {"86.5", "86.5"}, {"10.035000", "10.035"},
	} {
		if got := trimZeros(tc.in); got != tc.want {
			t.Errorf("trimZeros(%q) = %q, muốn %q", tc.in, got, tc.want)
		}
	}
}

func TestParseArea(t *testing.T) {
	for _, tc := range []struct {
		in   string
		ok   bool
		want string
	}{
		{" 12.5 ", true, "12.5"}, {"1", true, "1"}, {"0", false, ""}, {"0.000", false, ""},
		{"1.2345", false, ""}, {"-1", false, ""}, {"1,5", false, ""}, {"", false, ""},
	} {
		r, ok := parseArea(tc.in)
		if ok != tc.ok || (ok && formatArea(r) != tc.want) {
			t.Errorf("parseArea(%q) = %v, %v; muốn %q, %v", tc.in, r, ok, tc.want, tc.ok)
		}
	}
}

func TestSameArea(t *testing.T) {
	rice, melon := uuid.New(), uuid.New()
	on := &openapi_types.Date{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)}
	cur := api.HtxProfile{LandEffectiveOn: on, Areas: []api.LandUseArea{{CropId: rice, AreaHa: "86.5"}, {CropId: melon, AreaHa: "12"}}}
	rat := func(s string) *big.Rat {
		r, _ := new(big.Rat).SetString(s)
		return r
	}
	for _, tc := range []struct {
		name string
		cur  api.HtxProfile
		next []landUse
		want bool
	}{
		{"giống, khác thứ tự", cur, []landUse{{melon, rat("12.000")}, {rice, rat("86.50")}}, true},
		{"chưa khai", api.HtxProfile{}, nil, false},
		{"khác số dòng", cur, []landUse{{rice, rat("86.5")}}, false},
		{"khác diện tích", cur, []landUse{{rice, rat("86.5")}, {melon, rat("13")}}, false},
		{"khác cây", cur, []landUse{{rice, rat("86.5")}, {uuid.New(), rat("12")}}, false},
	} {
		if got := sameArea(tc.cur, tc.next); got != tc.want {
			t.Errorf("%s: sameArea = %v, muốn %v", tc.name, got, tc.want)
		}
	}
}

func TestCheckCrops(t *testing.T) {
	visible, hiddenKept, hiddenNew, unknown := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	before := api.HtxProfile{Areas: []api.LandUseArea{{CropId: hiddenKept}}}
	hidden := map[uuid.UUID]bool{visible: false, hiddenKept: true, hiddenNew: true}
	one := big.NewRat(1, 1)
	if err := checkCrops(before, []landUse{{visible, one}, {hiddenKept, one}}, hidden); err != nil {
		t.Errorf("cây đang hiện và cây ẩn đã khai phải nhận: %v", err)
	}
	for _, c := range []uuid.UUID{hiddenNew, unknown} {
		if err := checkCrops(before, []landUse{{visible, one}, {c, one}}, hidden); err == nil {
			t.Errorf("cây %s phải bị chặn", c)
		}
	}
}

func TestPgErrorHelpers(t *testing.T) {
	unique := fmt.Errorf("bọc: %w", &pgconn.PgError{Code: "23505", ConstraintName: "htx_registration_no_key"})
	fk := &pgconn.PgError{Code: "23503", ConstraintName: "htx_land_use_crop_id_fkey"}
	if !uniqueViolation(unique, "htx_registration_no_key") || uniqueViolation(unique, "khac") || uniqueViolation(fk, "htx_land_use_crop_id_fkey") {
		t.Error("uniqueViolation sai")
	}
	if !foreignKeyViolation(fk, "htx_land_use_crop_id_fkey") || foreignKeyViolation(unique, "htx_registration_no_key") ||
		foreignKeyViolation(errors.New("x"), "htx_land_use_crop_id_fkey") {
		t.Error("foreignKeyViolation sai")
	}
}

func TestTodayUsesVietnamDate(t *testing.T) {
	// 18:00 UTC ngày 1 là 01:00 ngày 2 giờ Việt Nam.
	got := today(time.Date(2026, 12, 1, 18, 0, 0, 0, time.UTC))
	if want := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("today = %v, muốn %v", got, want)
	}
}
