package weather

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

var testLoc = Location{Lat: "10.03", Lng: "105.78"}

// fakeOpenMeteo trả phản hồi theo đường dẫn (/forecast, /archive) và ghi lại query đã nhận.
type fakeOpenMeteo struct {
	bodies  map[string]func(q map[string]string) string
	queries []string
}

func (f *fakeOpenMeteo) start(t *testing.T) *OpenMeteoProvider {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.queries = append(f.queries, r.URL.Path+"?"+r.URL.RawQuery)
		q := map[string]string{}
		for k, v := range r.URL.Query() {
			q[k] = v[0]
		}
		body, ok := f.bodies[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":true,"reason":"Parameter 'start_date' is out of allowed range"}`))
			return
		}
		_, _ = w.Write([]byte(body(q)))
	}))
	t.Cleanup(srv.Close)
	return &OpenMeteoProvider{client: srv.Client(), forecastURL: srv.URL + "/forecast", archiveURL: srv.URL + "/archive"}
}

// dailyJSON sinh số liệu ngày từ start_date đến end_date: mưa = số ngày trong tháng / 10 mm, mã 61, 30/24 độ, 70%.
func dailyJSON(q map[string]string) string {
	from, _ := time.Parse(time.DateOnly, q["start_date"])
	to, _ := time.Parse(time.DateOnly, q["end_date"])
	var days, rain, code, tmax, tmin, chance []string
	for d := from; !d.After(to); d = d.AddDate(0, 0, 1) {
		days = append(days, `"`+d.Format(time.DateOnly)+`"`)
		rain = append(rain, fmt.Sprintf("%d.04", d.Day()))
		code = append(code, "61")
		tmax = append(tmax, "30.6")
		tmin = append(tmin, "24.4")
		chance = append(chance, "70")
	}
	j := func(s []string) string { return "[" + strings.Join(s, ",") + "]" }
	return fmt.Sprintf(`{"daily":{"time":%s,"precipitation_sum":%s,"weather_code":%s,"temperature_2m_max":%s,"temperature_2m_min":%s,"precipitation_probability_max":%s}}`,
		j(days), j(rain), j(code), j(tmax), j(tmin), j(chance))
}

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

func TestOpenMeteoObservedAndForecast(t *testing.T) {
	f := &fakeOpenMeteo{bodies: map[string]func(map[string]string) string{"/forecast": dailyJSON, "/archive": dailyJSON}}
	p := f.start(t)
	ctx, today := context.Background(), date(2026, 12, 9)

	for _, c := range []struct {
		name    string
		month   time.Month
		queries []string // đường dẫn, start_date, end_date của từng lần gọi
		days    int
	}{
		{"tháng này", time.December, []string{"/forecast 2026-12-01 2026-12-08"}, 8},
		{"tháng cũ hơn 90 ngày", time.August, []string{"/archive 2026-08-01 2026-08-31"}, 31},
		{"tháng vắt qua mốc 90 ngày", time.September, []string{"/archive 2026-09-01 2026-09-09", "/forecast 2026-09-10 2026-09-30"}, 30},
	} {
		f.queries = nil
		o, err := p.Observed(ctx, testLoc, 2026, c.month, today)
		if err != nil {
			t.Fatal(err)
		}
		if len(f.queries) != len(c.queries) || len(o.Observed) != c.days || o.Source != api.WeatherSourceOpenMeteo {
			t.Fatalf("%s: %d ngày, gọi %v", c.name, len(o.Observed), f.queries)
		}
		for i, q := range c.queries {
			w := strings.Fields(q)
			if g := f.queries[i]; !strings.HasPrefix(g, w[0]+"?") || !strings.Contains(g, "start_date="+w[1]) || !strings.Contains(g, "end_date="+w[2]) {
				t.Errorf("%s: gọi %s, muốn %s", c.name, g, q)
			}
		}
		if o.Observed[0].RainMm != "1" || o.Observed[0].Date.Day() != 1 {
			t.Errorf("%s: ngày đầu %+v", c.name, o.Observed[0])
		}
	}

	f.queries = nil
	n, err := p.Forecast(ctx, testLoc, today)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.queries) != 1 || len(n.Forecast) != ForecastDays || n.Forecast[0].Date.Format(time.DateOnly) != "2026-12-09" {
		t.Fatalf("dự báo: %+v, gọi %v", n.Forecast, f.queries)
	}
	if fc := n.Forecast[0]; fc.Summary != "Mưa nhỏ" || fc.Condition != api.WeatherConditionRain || val(fc.TempMaxC) != 31 || val(fc.TempMinC) != 24 || val(fc.RainChancePct) != 70 {
		t.Errorf("một ngày dự báo: %+v", fc)
	}
}

func TestOpenMeteoDayParts(t *testing.T) {
	hourly := func(q map[string]string) string {
		var times, rain, chance, code, temp, wind, dir, hum []string
		d, _ := time.Parse(time.DateOnly, q["start_date"])
		for h := 0; h <= 24; h++ {
			times = append(times, `"`+d.Add(time.Duration(h)*time.Hour).Format("2006-01-02T15:04")+`"`)
			r, c, k := "0", "10", "1"
			if h > 12 && h <= 18 { // chiều mưa dông: 6 giờ × 1,5 mm
				r, c, k = "1.5", "80", "95"
			}
			rain, chance, code = append(rain, r), append(chance, c), append(code, k)
			temp = append(temp, fmt.Sprint(24+h/4))
			wind = append(wind, "10")
			dir = append(dir, "90") // gió Đông
			hum = append(hum, "80")
		}
		j := func(s []string) string { return "[" + strings.Join(s, ",") + "]" }
		return fmt.Sprintf(`{"daily":{"time":["%s","%s"],"precipitation_sum":[9,0],"weather_code":[95,1],"temperature_2m_max":[31,30],"temperature_2m_min":[24,24]},
"hourly":{"time":%s,"precipitation":%s,"precipitation_probability":%s,"weather_code":%s,"temperature_2m":%s,"wind_speed_10m":%s,"wind_direction_10m":%s,"relative_humidity_2m":%s}}`,
			q["start_date"], q["end_date"], j(times), j(rain), j(chance), j(code), j(temp), j(wind), j(dir), j(hum))
	}
	f := &fakeOpenMeteo{bodies: map[string]func(map[string]string) string{"/forecast": hourly}}
	p := f.start(t)
	today := date(2026, 12, 9)

	d, err := p.Day(context.Background(), testLoc, today, today)
	if err != nil {
		t.Fatal(err)
	}
	if d.Kind != api.WeatherDayKindForecast || d.Summary != "Mưa dông" || val(d.RainMm) != "9" || len(d.Parts) != 3 {
		t.Fatalf("ngày: %+v", d)
	}
	morning, afternoon := d.Parts[0], d.Parts[1]
	if val(morning.RainMm) != "0" || morning.Summary != "Nắng nhẹ" || val(morning.RainChancePct) != 10 || val(morning.WindDir) != "Đ" {
		t.Errorf("buổi sáng: %+v", morning)
	}
	if val(afternoon.RainMm) != "9" || val(afternoon.RainChancePct) != 80 || afternoon.Summary != "Mưa dông" || val(afternoon.HumidityPct) != 80 || val(afternoon.WindKmh) != 10 {
		t.Errorf("buổi chiều: %+v", afternoon)
	}

	past, err := p.Day(context.Background(), testLoc, today.AddDate(0, 0, -1), today)
	if err != nil || past.Kind != api.WeatherDayKindObserved {
		t.Errorf("hôm qua là số liệu đã đo: %+v %v", past, err)
	}
	if _, err := p.Day(context.Background(), testLoc, today.AddDate(0, 0, ForecastDays), today); !errors.Is(err, ErrOutOfRange) {
		t.Errorf("ngoài khoảng dự báo: %v", err)
	}
}

func TestOpenMeteoErrors(t *testing.T) {
	f := &fakeOpenMeteo{bodies: map[string]func(map[string]string) string{}}
	p := f.start(t)
	_, err := p.Forecast(context.Background(), testLoc, date(2026, 12, 9))
	if err == nil || !strings.Contains(err.Error(), "out of allowed range") {
		t.Errorf("lỗi của Open-Meteo phải kèm lý do: %v", err)
	}
}

func TestOpenMeteoStatusError(t *testing.T) {
	for _, code := range []int{http.StatusTooManyRequests, http.StatusBadGateway} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Retry-After", "120")
			w.WriteHeader(code)
			_, _ = w.Write([]byte("<html>upstream</html>"))
		}))
		p := &OpenMeteoProvider{client: srv.Client(), forecastURL: srv.URL + "/forecast", archiveURL: srv.URL + "/archive"}
		_, err := p.Forecast(context.Background(), testLoc, date(2026, 12, 9))
		srv.Close()
		var se *StatusError
		if !errors.As(err, &se) || se.StatusCode != code || se.RetryAfter != 2*time.Minute || !strings.Contains(err.Error(), fmt.Sprintf("HTTP %d", code)) {
			t.Errorf("mã %d phải báo rõ mã HTTP: %v", code, err)
		}
	}
}

func TestCompassAndSummary(t *testing.T) {
	for _, c := range []struct {
		deg  float64
		want string
	}{{0, "B"}, {44, "ĐB"}, {90, "Đ"}, {200, "N"}, {315, "TB"}, {350, "B"}} {
		e, n := 10*sinDeg(c.deg), 10*cosDeg(c.deg)
		if got := val(compass(e, n)); got != c.want {
			t.Errorf("compass(%v) = %q, muốn %q", c.deg, got, c.want)
		}
	}
	if summaryOf(nil, false) != "Không rõ" || summaryOf(ptr(3), true) != "Nhiều mây" || summaryOf(ptr(82), true) != "Mưa rào to" {
		t.Error("summaryOf sai")
	}
}

// Số liệu thiếu phải là nil (app hiện "–"), không đổi thành 0; buổi tối trời quang không gọi là nắng; mưa 00–06h
// tách riêng vì không thuộc buổi nào.
func TestOpenMeteoDayMissingValuesAndNight(t *testing.T) {
	body := func(map[string]string) string {
		return `{"daily":{"time":["2026-06-01"],"precipitation_sum":[12.5],"weather_code":[0],"temperature_2m_max":[null],"temperature_2m_min":[0]},
"hourly":{"time":["2026-06-01T00:00","2026-06-01T03:00","2026-06-01T06:00","2026-06-01T10:00","2026-06-01T20:00"],
"precipitation":[7,4.5,8,null,0],"weather_code":[63,63,63,0,0],"temperature_2m":[24,24,24,null,0],"wind_speed_10m":[1,1,1,null,0],"wind_direction_10m":[0,0,0,null,0]}}`
	}
	f := &fakeOpenMeteo{bodies: map[string]func(map[string]string) string{"/archive": body}}
	d, err := f.start(t).Day(context.Background(), testLoc, date(2026, 6, 1), date(2026, 12, 9))
	if err != nil {
		t.Fatal(err)
	}
	if d.TempMaxC != nil || d.TempMinC == nil || *d.TempMinC != 0 {
		t.Errorf("cao thiếu phải nil, thấp 0 độ thật phải giữ 0: %v %v", d.TempMaxC, d.TempMinC)
	}
	// 00:00 là mưa của giờ cuối hôm trước, không tính.
	if val(d.RainMm) != "12.5" || val(d.RainNightMm) != "12.5" {
		t.Errorf("mưa ngày %q, mưa đêm %q", val(d.RainMm), val(d.RainNightMm))
	}
	morning, evening := d.Parts[0], d.Parts[2]
	if morning.TempC != nil || morning.RainMm != nil || morning.RainChancePct != nil || morning.WindKmh != nil || morning.WindDir != nil || morning.HumidityPct != nil {
		t.Errorf("buổi sáng thiếu số liệu phải nil: %+v", morning)
	}
	if morning.Summary != "Nắng" || evening.Summary != "Trời quang" {
		t.Errorf("trời quang: sáng %q, tối %q", morning.Summary, evening.Summary)
	}
	if evening.TempC == nil || val(evening.RainMm) != "0" || evening.WindKmh == nil || evening.WindDir != nil {
		t.Errorf("số 0 thật phải giữ, lặng gió không có hướng: %+v", evening)
	}
}

func TestConditionOf(t *testing.T) {
	if conditionOf(nil) != api.WeatherConditionUnknown {
		t.Error("thiếu mã phải là unknown")
	}
	for code, want := range map[int]api.WeatherCondition{
		0: api.WeatherConditionClear, 3: api.WeatherConditionCloudy, 45: api.WeatherConditionFog, 61: api.WeatherConditionRain,
		82: api.WeatherConditionRain, 95: api.WeatherConditionStorm, 99: api.WeatherConditionStorm, 100: api.WeatherConditionUnknown,
	} {
		if got := conditionOf(&code); got != want {
			t.Errorf("conditionOf(%d) = %q, muốn %q", code, got, want)
		}
	}
}

// val đọc con trỏ; nil trả giá trị rỗng để so sánh gọn.
func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func sinDeg(d float64) float64 { return math.Sin(d * math.Pi / 180) }
func cosDeg(d float64) float64 { return math.Cos(d * math.Pi / 180) }
func ptr(v int) *int           { return &v }
