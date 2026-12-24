package weather

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/httpx"
)

// FreshFor là thời gian dùng lại bản đã lấy. BR-01 cần cập nhật tối thiểu 3 giờ/lần; lấy lại sau 1 giờ.
const FreshFor = time.Hour

// minYear, maxYear là khoảng năm nhận khi xem thời tiết tháng, ngày.
const (
	minYear = 2000
	maxYear = 2100
)

var vnZone = time.FixedZone("ICT", 7*3600)

// errNoProvider là chưa cấu hình nguồn thời tiết.
var errNoProvider = errors.New("weather: chưa cấu hình nguồn thời tiết")

// Service là nghiệp vụ thời tiết. htxID đã qua access.Guard.
type Service interface {
	Month(ctx context.Context, htxID uuid.UUID, year int, month time.Month) (api.WeatherMonth, error)
	Day(ctx context.Context, htxID uuid.UUID, date time.Time) (api.WeatherDay, error)
}

type service struct {
	repo     *repository
	htxs     HtxLocations
	provider Provider
	logger   *slog.Logger
	now      func() time.Time
	guard    *fetchGuard
}

var _ Service = (*service)(nil)

// today trả hôm nay theo giờ Việt Nam, dạng 00:00 UTC cùng ngày (để so ngày).
func (s *service) today() time.Time {
	t := s.now().In(vnZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

func (s *service) location(ctx context.Context, htxID uuid.UUID) (string, Location, error) {
	st, err := s.htxs.ProfileStatus(ctx, htxID)
	if err != nil {
		return "", Location{}, err
	}
	if st.HqLat == nil || st.HqLng == nil {
		return "", Location{}, apperr.New(shared.CodeHqLocationRequired)
	}
	return st.Name, Location{Lat: *st.HqLat, Lng: *st.HqLng}, nil
}

func (s *service) Month(ctx context.Context, htxID uuid.UUID, year int, month time.Month) (api.WeatherMonth, error) {
	if year < minYear || year > maxYear || month < 1 || month > 12 {
		return api.WeatherMonth{}, httpx.InvalidField("month", "Tháng không hợp lệ")
	}
	name, loc, err := s.location(ctx, htxID)
	if err != nil {
		return api.WeatherMonth{}, err
	}
	today := s.today()
	// v2: bản lưu trước khi có condition và số liệu null (thiếu số từng lưu thành 0) thì bỏ, lấy lại.
	key := fmt.Sprintf("month:v2:%04d-%02d@%s,%s", year, month, loc.Lat, loc.Lng)
	data, at, stale, err := cached(ctx, s, htxID, key, today, func() (MonthData, error) {
		if s.provider == nil {
			return MonthData{}, errNoProvider
		}
		return s.provider.Month(ctx, loc, year, month, today)
	})
	if err != nil {
		return api.WeatherMonth{}, err
	}
	return api.WeatherMonth{
		Year: year, Month: int(month), LocationName: name, Observed: data.Observed, Forecast: data.Forecast,
		FetchedAt: at.UTC(), Stale: stale, Source: data.Source,
	}, nil
}

func (s *service) Day(ctx context.Context, htxID uuid.UUID, date time.Time) (api.WeatherDay, error) {
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	if date.Year() < minYear {
		return api.WeatherDay{}, httpx.InvalidField("date", fmt.Sprintf("Ngày không hợp lệ (từ năm %d)", minYear))
	}
	today := s.today()
	if !date.Before(today.AddDate(0, 0, ForecastDays)) {
		return api.WeatherDay{}, httpx.InvalidField("date", fmt.Sprintf("Chỉ có dự báo %d ngày tới", ForecastDays))
	}
	name, loc, err := s.location(ctx, htxID)
	if err != nil {
		return api.WeatherDay{}, err
	}
	key := fmt.Sprintf("day:v2:%s@%s,%s", date.Format(time.DateOnly), loc.Lat, loc.Lng)
	d, at, stale, err := cached(ctx, s, htxID, key, today, func() (DayData, error) {
		if s.provider == nil {
			return DayData{}, errNoProvider
		}
		return s.provider.Day(ctx, loc, date, today)
	})
	if err != nil {
		return api.WeatherDay{}, err
	}
	return api.WeatherDay{
		Date: dateOf(date), LocationName: name, Kind: d.Kind, Summary: d.Summary, TempMaxC: d.TempMaxC,
		TempMinC: d.TempMinC, RainMm: d.RainMm, RainNightMm: d.RainNightMm, Parts: d.Parts, FetchedAt: at.UTC(), Stale: stale, Source: d.Source,
	}, nil
}

// sourced là số liệu có ghi nguồn (MonthData, DayData).
type sourced interface{ source() api.WeatherSource }

func (m MonthData) source() api.WeatherSource { return m.Source }
func (d DayData) source() api.WeatherSource   { return d.Source }

// cached trả bản đã lưu khi còn mới (lấy trong FreshFor, cùng ngày hôm nay, cùng nguồn đang cấu hình); không thì lấy
// mới và lưu lại. Đổi nguồn (mock sang Open-Meteo) thì lấy lại ngay, không trả số liệu của nguồn cũ như bản mới.
// Lấy mới lỗi: còn bản cũ thì trả bản cũ kèm stale = true (FN-29 ngoại lệ), không có thì WEATHER_UNAVAILABLE. Sau
// lần lỗi, trong FailureBackoff không gọi lại nguồn cho khóa đó; nhiều yêu cầu cùng HTX, cùng khóa chỉ gọi nguồn một lần.
func cached[T sourced](ctx context.Context, s *service, htxID uuid.UUID, key string, today time.Time, fetch func() (T, error)) (T, time.Time, bool, error) {
	var old T
	at, found, err := s.repo.get(ctx, htxID, key, &old)
	if err != nil {
		return old, time.Time{}, false, err
	}
	now := s.now()
	sameSource := s.provider == nil || old.source() == s.provider.Source()
	if found && sameSource && now.Sub(at) < FreshFor && sameDay(at, today) {
		return old, at, false, nil
	}
	fresh, ferr := guarded(ctx, s.guard, htxID.String()+"|"+key, fetch)
	if ferr == nil {
		if err := s.repo.put(ctx, htxID, key, fresh, now); err != nil {
			return fresh, now, false, err
		}
		return fresh, now, false, nil
	}
	if !errors.Is(ferr, errNoProvider) && !errors.Is(ferr, errBackoff) {
		s.logger.WarnContext(ctx, "chưa lấy được thời tiết", "htx_id", htxID, "err", ferr)
	}
	if found {
		return old, at, true, nil
	}
	return old, time.Time{}, false, apperr.New(shared.CodeWeatherUnavailable).Wrap(ferr)
}

func sameDay(at, today time.Time) bool {
	t := at.In(vnZone)
	return t.Year() == today.Year() && t.Month() == today.Month() && t.Day() == today.Day()
}
