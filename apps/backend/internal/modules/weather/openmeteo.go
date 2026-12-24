package weather

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
)

// Open-Meteo (G3-06, chốt 09/12): gói miễn phí chỉ cho dùng phi thương mại và thử nghiệm, tối đa 10.000 lượt/ngày,
// dữ liệu CC BY 4.0 (app ghi nguồn). Production phải mua gói thương mại (đổi tên miền, thêm khóa) nên config chặn
// WEATHER_PROVIDER=openmeteo khi APP_ENV=production.
const (
	openMeteoForecastURL = "https://api.open-meteo.com/v1/forecast"
	openMeteoArchiveURL  = "https://archive-api.open-meteo.com/v1/archive"
	// openMeteoPastDays: API dự báo chỉ trả khoảng 3 tháng gần nhất; ngày cũ hơn lấy ở API lịch sử (archive).
	openMeteoPastDays = 90
	openMeteoTimeout  = 10 * time.Second
	openMeteoTimezone = "Asia/Ho_Chi_Minh"
	openMeteoDaily    = "precipitation_sum,weather_code,temperature_2m_max,temperature_2m_min,precipitation_probability_max"
	openMeteoHourly   = "precipitation,precipitation_probability,weather_code,temperature_2m,wind_speed_10m,wind_direction_10m,relative_humidity_2m"
	// openMeteoMaxBody giới hạn cỡ phản hồi đọc vào (một tháng số liệu ngày chỉ vài KB).
	openMeteoMaxBody = 1 << 20
)

// OpenMeteoProvider lấy thời tiết từ Open-Meteo.com.
type OpenMeteoProvider struct {
	client                  *http.Client
	forecastURL, archiveURL string
}

var _ Provider = (*OpenMeteoProvider)(nil)

// NewOpenMeteo dựng nguồn Open-Meteo gói miễn phí.
func NewOpenMeteo() *OpenMeteoProvider {
	return &OpenMeteoProvider{
		client:      &http.Client{Timeout: openMeteoTimeout},
		forecastURL: openMeteoForecastURL,
		archiveURL:  openMeteoArchiveURL,
	}
}

// Source là Open-Meteo.
func (*OpenMeteoProvider) Source() api.WeatherSource { return api.WeatherSourceOpenMeteo }

// Observed trả mưa các ngày đã qua của tháng; ngày cũ hơn openMeteoPastDays lấy ở API lịch sử.
func (p *OpenMeteoProvider) Observed(ctx context.Context, loc Location, year int, month time.Month, today time.Time) (ObservedData, error) {
	out := ObservedData{Observed: []api.WeatherObservedDay{}, Source: p.Source()}
	first, last := pastRange(year, month, today)
	cutoff := today.AddDate(0, 0, -openMeteoPastDays)
	for _, part := range []struct {
		base     string
		from, to time.Time
	}{
		{p.archiveURL, first, minDate(last, cutoff.AddDate(0, 0, -1))},
		{p.forecastURL, maxDate(first, cutoff), last},
	} {
		if part.from.After(part.to) {
			continue
		}
		r, err := p.fetch(ctx, part.base, loc, part.from, part.to, false)
		if err != nil {
			return out, err
		}
		out.Observed = append(out.Observed, r.observed(part.from, part.to)...)
	}
	return out, nil
}

// Forecast trả ForecastDays ngày dự báo từ today.
func (p *OpenMeteoProvider) Forecast(ctx context.Context, loc Location, today time.Time) (ForecastData, error) {
	last := today.AddDate(0, 0, ForecastDays-1)
	r, err := p.fetch(ctx, p.forecastURL, loc, today, last, false)
	if err != nil {
		return ForecastData{}, err
	}
	return ForecastData{Forecast: r.forecast(today, last), Source: p.Source()}, nil
}

// Day trả chi tiết một ngày chia ba buổi; ngày từ today trở đi là dự báo, sau khoảng dự báo trả ErrOutOfRange.
func (p *OpenMeteoProvider) Day(ctx context.Context, loc Location, date, today time.Time) (DayData, error) {
	if !date.Before(today.AddDate(0, 0, ForecastDays)) {
		return DayData{}, ErrOutOfRange
	}
	base := p.forecastURL
	if date.Before(today.AddDate(0, 0, -openMeteoPastDays)) {
		base = p.archiveURL
	}
	// Lấy thêm 00:00 ngày sau: lượng mưa mỗi giờ là tổng của giờ trước đó, buổi tối tính đến hết 24h.
	r, err := p.fetch(ctx, base, loc, date, date.AddDate(0, 0, 1), true)
	if err != nil {
		return DayData{}, err
	}
	return r.day(date, today)
}

// omResponse là phần phản hồi Open-Meteo dùng tới; giá trị thiếu là null.
type omResponse struct {
	Error  bool   `json:"error"`
	Reason string `json:"reason"`
	Daily  struct {
		Time     []string   `json:"time"`
		Rain     []*float64 `json:"precipitation_sum"`
		Code     []*int     `json:"weather_code"`
		TempMax  []*float64 `json:"temperature_2m_max"`
		TempMin  []*float64 `json:"temperature_2m_min"`
		ChanceMx []*float64 `json:"precipitation_probability_max"`
	} `json:"daily"`
	Hourly struct {
		Time     []string   `json:"time"`
		Rain     []*float64 `json:"precipitation"`
		Chance   []*float64 `json:"precipitation_probability"`
		Code     []*int     `json:"weather_code"`
		Temp     []*float64 `json:"temperature_2m"`
		Wind     []*float64 `json:"wind_speed_10m"`
		WindDir  []*float64 `json:"wind_direction_10m"`
		Humidity []*float64 `json:"relative_humidity_2m"`
	} `json:"hourly"`
}

func (p *OpenMeteoProvider) fetch(ctx context.Context, base string, loc Location, from, to time.Time, hourly bool) (omResponse, error) {
	var r omResponse
	q := url.Values{
		"latitude":   {loc.Lat},
		"longitude":  {loc.Lng},
		"timezone":   {openMeteoTimezone},
		"start_date": {from.Format(time.DateOnly)},
		"end_date":   {to.Format(time.DateOnly)},
		"daily":      {openMeteoDaily},
	}
	if base == p.archiveURL {
		// API lịch sử không có xác suất mưa.
		q.Set("daily", "precipitation_sum,weather_code,temperature_2m_max,temperature_2m_min")
	}
	if hourly {
		q.Set("hourly", openMeteoHourly)
		if base == p.archiveURL {
			q.Set("hourly", "precipitation,weather_code,temperature_2m,wind_speed_10m,wind_direction_10m,relative_humidity_2m")
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if err != nil {
		return r, fmt.Errorf("weather: tạo yêu cầu Open-Meteo: %w", err)
	}
	res, err := p.client.Do(req)
	if err != nil {
		return r, fmt.Errorf("weather: gọi Open-Meteo: %w", err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, openMeteoMaxBody))
	if err != nil {
		return r, fmt.Errorf("weather: đọc phản hồi Open-Meteo: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		// Kiểm mã trước khi đọc JSON: 429 (quá hạn mức), 502/503 (nguồn lỗi) thường không có thân JSON.
		var e struct {
			Reason string `json:"reason"`
		}
		_ = json.Unmarshal(body, &e) // lý do chỉ để ghi log; thân không phải JSON thì để trống
		return r, &StatusError{StatusCode: res.StatusCode, Reason: e.Reason, RetryAfter: retryAfter(res.Header)}
	}
	if err := json.Unmarshal(body, &r); err != nil {
		return r, fmt.Errorf("weather: Open-Meteo trả 200, không đọc được: %w", err)
	}
	if r.Error {
		return r, fmt.Errorf("weather: Open-Meteo báo lỗi: %s", r.Reason)
	}
	return r, nil
}

// StatusError là Open-Meteo trả mã HTTP khác 200 (ví dụ 429 quá hạn mức, 502 nguồn lỗi); Reason là lý do trong thân
// JSON nếu có.
type StatusError struct {
	StatusCode int
	Reason     string
	// RetryAfter là thời gian nguồn yêu cầu chờ (header Retry-After dạng giây); 0 là không có.
	RetryAfter time.Duration
}

func retryAfter(h http.Header) time.Duration {
	s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After")))
	if err != nil || s <= 0 {
		return 0
	}
	return time.Duration(min(s, int(rateLimitMax/time.Second))) * time.Second
}

// rateLimitWait là thời gian ngừng gọi nguồn sau HTTP 429: theo Retry-After nếu có, không thì theo loại hạn mức
// trong lý do ("Minutely/Hourly/Daily API request limit exceeded…").
func (e *StatusError) rateLimitWait() time.Duration {
	reason := strings.ToLower(e.Reason)
	switch {
	case e.RetryAfter > 0:
		return min(max(e.RetryAfter, rateLimitMinute), rateLimitMax)
	case strings.Contains(reason, "minutely"):
		return rateLimitMinute
	case strings.Contains(reason, "hourly"), strings.Contains(reason, "daily"):
		return rateLimitMax
	}
	return rateLimitDefault
}

func (e *StatusError) Error() string {
	reason := e.Reason
	if reason == "" {
		reason = http.StatusText(e.StatusCode)
	}
	return fmt.Sprintf("weather: Open-Meteo trả HTTP %d: %s", e.StatusCode, reason)
}

// observed trả mưa các ngày trong [from, to] có số liệu.
func (r omResponse) observed(from, to time.Time) []api.WeatherObservedDay {
	out := []api.WeatherObservedDay{}
	for i, s := range r.Daily.Time {
		d, err := time.Parse(time.DateOnly, s)
		rain := at(r.Daily.Rain, i)
		if err != nil || d.Before(from) || d.After(to) || rain == nil {
			continue
		}
		out = append(out, api.WeatherObservedDay{Date: dateOf(d), RainMm: mmStr(*rain)})
	}
	return out
}

// forecast trả dự báo các ngày trong [from, to].
func (r omResponse) forecast(from, to time.Time) []api.WeatherForecastDay {
	out := []api.WeatherForecastDay{}
	for i, s := range r.Daily.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil || d.Before(from) || d.After(to) {
			continue
		}
		out = append(out, api.WeatherForecastDay{
			Date: dateOf(d), Condition: conditionOf(atInt(r.Daily.Code, i)), Summary: summaryOf(atInt(r.Daily.Code, i), false),
			TempMaxC: round(at(r.Daily.TempMax, i)),
			TempMinC: round(at(r.Daily.TempMin, i)), RainChancePct: round(at(r.Daily.ChanceMx, i)),
		})
	}
	return out
}

// nightLo, nightHi là 00–06h: tính vào tổng mưa của ngày nhưng không thuộc buổi nào.
const nightLo, nightHi = 0, 6

// dayParts là ba buổi (FN-29 B3) theo giờ kết thúc, tính từ 00:00 của ngày: Sáng (6, 12], Chiều (12, 18], Tối (18, 24].
var dayParts = []struct {
	part   api.DayPart
	lo, hi int
}{{api.DayPartMorning, 6, 12}, {api.DayPartAfternoon, 12, 18}, {api.DayPartEvening, 18, 24}}

func (r omResponse) day(date, today time.Time) (DayData, error) {
	i := -1
	for j, s := range r.Daily.Time {
		if s == date.Format(time.DateOnly) {
			i = j
		}
	}
	if i < 0 {
		return DayData{}, fmt.Errorf("weather: Open-Meteo không có số liệu ngày %s", date.Format(time.DateOnly))
	}
	out := DayData{
		Kind: api.WeatherDayKindForecast, Summary: summaryOf(atInt(r.Daily.Code, i), false), TempMaxC: round(at(r.Daily.TempMax, i)),
		TempMinC: round(at(r.Daily.TempMin, i)), RainMm: mmPtr(at(r.Daily.Rain, i)), RainNightMm: r.rainBetween(date, nightLo, nightHi), Source: api.WeatherSourceOpenMeteo,
	}
	if date.Before(today) {
		out.Kind = api.WeatherDayKindObserved
	}
	for _, dp := range dayParts {
		out.Parts = append(out.Parts, r.part(date, dp.part, dp.lo, dp.hi))
	}
	return out, nil
}

// hourIn đổi giờ thứ i ra số giờ tính từ 00:00 của date; ok = false khi ngoài (lo, hi].
func (r omResponse) hourIn(date time.Time, i, lo, hi int) bool {
	t, err := time.Parse("2006-01-02T15:04", r.Hourly.Time[i])
	if err != nil {
		return false
	}
	hour := int(t.Sub(date) / time.Hour)
	return hour > lo && hour <= hi
}

// rainBetween cộng mưa các giờ trong (lo, hi]; nil khi nguồn không có giờ nào.
func (r omResponse) rainBetween(date time.Time, lo, hi int) *string {
	var sum *float64
	for i := range r.Hourly.Time {
		if v := at(r.Hourly.Rain, i); v != nil && r.hourIn(date, i, lo, hi) {
			total := deref(sum) + *v
			sum = &total
		}
	}
	return mmPtr(sum)
}

// part gộp các giờ của một buổi: mưa cộng dồn, khả năng mưa lấy cao nhất, nhiệt độ, gió, độ ẩm lấy trung bình,
// trời lấy mã thời tiết nặng nhất. Chỉ số không có giờ nào thì nil.
func (r omResponse) part(date time.Time, part api.DayPart, lo, hi int) api.WeatherPart {
	var chance *float64
	var temp, wind, hum mean
	var east, north float64
	code := -1
	h := r.Hourly
	for i := range h.Time {
		if !r.hourIn(date, i, lo, hi) {
			continue
		}
		if v := at(h.Chance, i); v != nil && (chance == nil || *v > *chance) {
			chance = v
		}
		temp.add(at(h.Temp, i))
		wind.add(at(h.Wind, i))
		hum.add(at(h.Humidity, i))
		if c := atInt(h.Code, i); c != nil {
			code = max(code, *c)
		}
		if d, s := at(h.WindDir, i), at(h.Wind, i); d != nil && s != nil {
			rad := *d * math.Pi / 180
			east += *s * math.Sin(rad)
			north += *s * math.Cos(rad)
		}
	}
	var c *int
	if code >= 0 {
		c = &code
	}
	return api.WeatherPart{
		Part: part, Summary: summaryOf(c, part == api.DayPartEvening), TempC: temp.round(), RainMm: r.rainBetween(date, lo, hi),
		RainChancePct: round(chance),
		WindKmh:       wind.round(), WindDir: compass(east, north), HumidityPct: hum.round(),
	}
}

type mean struct {
	sum float64
	n   int
}

func (m *mean) add(v *float64) {
	if v != nil {
		m.sum += *v
		m.n++
	}
}

func (m mean) round() *int {
	if m.n == 0 {
		return nil
	}
	v := m.sum / float64(m.n)
	return round(&v)
}

// compass đổi hướng gió trung bình (cộng vector) ra 8 hướng viết tắt tiếng Việt; hướng là phía gió thổi đến
// (quy ước khí tượng, như Open-Meteo). Lặng gió hoặc không có số liệu thì nil.
func compass(east, north float64) *string {
	if math.Hypot(east, north) < 1e-6 {
		return nil
	}
	deg := math.Mod(math.Atan2(east, north)*180/math.Pi+360, 360)
	return &mockWinds[int(math.Round(deg/45))%len(mockWinds)]
}

// conditionOf đổi mã thời tiết WMO ra loại để app chọn biểu tượng.
func conditionOf(code *int) api.WeatherCondition {
	if code == nil {
		return api.WeatherConditionUnknown
	}
	switch c := *code; {
	case c == 0 || c == 1:
		return api.WeatherConditionClear
	case c == 2 || c == 3:
		return api.WeatherConditionCloudy
	case c == 45 || c == 48:
		return api.WeatherConditionFog
	case c >= 51 && c <= 86:
		return api.WeatherConditionRain
	case c >= 95 && c <= 99:
		return api.WeatherConditionStorm
	}
	return api.WeatherConditionUnknown
}

// summaryOf đổi mã thời tiết WMO ra chữ tiếng Việt ngắn; night là buổi tối, trời quang không gọi là nắng.
func summaryOf(code *int, night bool) string {
	if code == nil {
		return "Không rõ"
	}
	switch c := *code; {
	case night && c == 0:
		return "Trời quang"
	case night && c == 1:
		return "Ít mây"
	case c == 0:
		return "Nắng"
	case c == 1:
		return "Nắng nhẹ"
	case c == 2:
		return "Ít mây"
	case c == 3:
		return "Nhiều mây"
	case c == 45 || c == 48:
		return "Sương mù"
	case c >= 51 && c <= 57:
		return "Mưa phùn"
	case c == 61 || c == 66:
		return "Mưa nhỏ"
	case c == 63:
		return "Mưa vừa"
	case c == 65 || c == 67:
		return "Mưa to"
	case c >= 71 && c <= 77, c == 85 || c == 86:
		return "Mưa tuyết"
	case c == 80:
		return "Mưa rào nhẹ"
	case c == 81:
		return "Mưa rào"
	case c == 82:
		return "Mưa rào to"
	case c == 95:
		return "Mưa dông"
	case c == 96 || c == 99:
		return "Dông, mưa đá"
	}
	return "Không rõ"
}

// mmStr làm tròn lượng mưa 0,1 mm (số hiển thị, không phải số nghiệp vụ).
func mmStr(v float64) string {
	return tenthsStr(uint64(math.Round(math.Max(v, 0) * 10)))
}

// mmPtr là mmStr cho số có thể thiếu.
func mmPtr(v *float64) *string {
	if v == nil {
		return nil
	}
	s := mmStr(*v)
	return &s
}

// round làm tròn số nguyên; nguồn không có số liệu thì nil, không đổi thành 0.
func round(v *float64) *int {
	if v == nil {
		return nil
	}
	n := int(math.Round(*v))
	return &n
}

func deref(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v
}

func at(s []*float64, i int) *float64 {
	if i < len(s) {
		return s[i]
	}
	return nil
}

func atInt(s []*int, i int) *int {
	if i < len(s) {
		return s[i]
	}
	return nil
}

func minDate(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func maxDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
