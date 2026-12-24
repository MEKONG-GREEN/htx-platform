package weather

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/oapi-codegen/runtime/types"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// ForecastDays là số ngày dự báo, tính cả hôm nay (FN-29 B2 "7 ngày tới").
const ForecastDays = 7

// ErrOutOfRange là ngày nằm ngoài khoảng nhà cung cấp có số liệu (sau khoảng dự báo).
var ErrOutOfRange = errors.New("weather: ngày ngoài khoảng có số liệu")

// MockProvider sinh số liệu giả, cố định theo vị trí và ngày, cho máy dev và thử nghiệm (WEATHER_PROVIDER=mock).
// Không dùng ở production (config chặn).
type MockProvider struct{}

var _ Provider = MockProvider{}

// Source là số liệu giả.
func (MockProvider) Source() api.WeatherSource { return api.WeatherSourceMock }

var mockSummaries = [...]string{"Nắng", "Nắng nhẹ", "Nhiều mây", "Mưa rào", "Mưa dông"}
var mockConditions = [...]api.WeatherCondition{api.WeatherConditionClear, api.WeatherConditionClear, api.WeatherConditionCloudy, api.WeatherConditionRain, api.WeatherConditionStorm}
var mockWinds = [...]string{"B", "ĐB", "Đ", "ĐN", "N", "TN", "T", "TB"}

// seed trả số giả ngẫu nhiên cố định cho (vị trí, ngày, phần).
func seed(loc Location, d time.Time, part uint64) uint64 {
	h := fnv.New64a()
	_, _ = h.Write([]byte(loc.Lat + "," + loc.Lng + "," + d.Format(time.DateOnly)))
	var b [8]byte
	binary.BigEndian.PutUint64(b[:], part)
	_, _ = h.Write(b[:])
	return h.Sum64()
}

func mockRain(loc Location, d time.Time) (tenths uint64, summary int) {
	r := seed(loc, d, 0)
	summary = int(r % uint64(len(mockSummaries)))
	if summary < 3 { // nắng, mây: ít hoặc không mưa
		return (r >> 8) % 20, summary
	}
	return 50 + (r>>8)%400, summary
}

func tenthsStr(v uint64) string {
	if v%10 == 0 {
		return fmt.Sprint(v / 10)
	}
	return fmt.Sprintf("%d.%d", v/10, v%10)
}

func dateOf(t time.Time) types.Date {
	return types.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)}
}

// Observed sinh mưa từ ngày 1 đến hôm qua (nếu thuộc tháng).
func (p MockProvider) Observed(_ context.Context, loc Location, year int, month time.Month, today time.Time) (ObservedData, error) {
	out := ObservedData{Observed: []api.WeatherObservedDay{}, Source: p.Source()}
	first, last := pastRange(year, month, today)
	for d := first; !d.After(last); d = d.AddDate(0, 0, 1) {
		rain, _ := mockRain(loc, d)
		out.Observed = append(out.Observed, api.WeatherObservedDay{Date: dateOf(d), RainMm: tenthsStr(rain)})
	}
	return out, nil
}

// Forecast sinh 7 ngày dự báo từ hôm nay.
func (p MockProvider) Forecast(_ context.Context, loc Location, today time.Time) (ForecastData, error) {
	out := ForecastData{Forecast: []api.WeatherForecastDay{}, Source: p.Source()}
	for i := range ForecastDays {
		d := today.AddDate(0, 0, i)
		day := mockDay(loc, d)
		_, s := mockRain(loc, d)
		out.Forecast = append(out.Forecast, api.WeatherForecastDay{
			Date: dateOf(d), Condition: mockConditions[s], Summary: mockSummaries[s], TempMaxC: day.TempMaxC, TempMinC: day.TempMinC,
			RainChancePct: maxChance(day.Parts),
		})
	}
	return out, nil
}

// Day sinh chi tiết một ngày; ngày từ hôm nay trở đi là dự báo, sau khoảng dự báo thì ErrOutOfRange.
func (MockProvider) Day(_ context.Context, loc Location, date, today time.Time) (DayData, error) {
	if !date.Before(today.AddDate(0, 0, ForecastDays)) {
		return DayData{}, ErrOutOfRange
	}
	d := mockDay(loc, date)
	if date.Before(today) {
		d.Kind = api.WeatherDayKindObserved
	}
	return d, nil
}

func mockDay(loc Location, d time.Time) DayData {
	rain, s := mockRain(loc, d)
	r := seed(loc, d, 1)
	minC := 23 + int(r%3)
	maxC := 30 + int((r>>4)%4)
	parts := []api.DayPart{api.DayPartMorning, api.DayPartAfternoon, api.DayPartEvening}
	// Chia mưa: sáng 20%, chiều 50%, tối 30% (làm tròn 0,1 mm, phần dư dồn buổi tối).
	share := []uint64{rain * 2 / 10, rain * 5 / 10, 0}
	share[2] = rain - share[0] - share[1]
	out := DayData{Kind: api.WeatherDayKindForecast, Summary: mockSummaries[s], TempMaxC: &maxC, TempMinC: &minC, RainMm: new(tenthsStr(rain)), RainNightMm: new("0"), Source: api.WeatherSourceMock}
	for i, p := range parts {
		pr := seed(loc, d, uint64(2+i))
		temp := []int{minC + 3, maxC, minC + 2}[i]
		chance := int(pr % 30)
		if share[i] > 0 {
			chance = 30 + int(pr%60)
		}
		out.Parts = append(out.Parts, api.WeatherPart{
			Part: p, Summary: mockSummary(s, p), TempC: &temp, RainMm: new(tenthsStr(share[i])), RainChancePct: &chance,
			WindKmh: new(5 + int((pr>>8)%20)), WindDir: &mockWinds[(pr>>16)%uint64(len(mockWinds))], HumidityPct: new(65 + int((pr>>24)%30)),
		})
	}
	return out
}

// mockSummary là chữ của một buổi; buổi tối không gọi là nắng.
func mockSummary(s int, p api.DayPart) string {
	if p == api.DayPartEvening && mockConditions[s] == api.WeatherConditionClear {
		return "Trời quang"
	}
	return mockSummaries[s]
}

func maxChance(parts []api.WeatherPart) *int {
	var m *int
	for _, p := range parts {
		if p.RainChancePct != nil && (m == nil || *p.RainChancePct > *m) {
			m = p.RainChancePct
		}
	}
	return m
}
