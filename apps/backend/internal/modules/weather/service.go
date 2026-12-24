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

const (
	// FreshFor là thời gian dùng lại bản dự báo đã lấy. BR-01 cần cập nhật tối thiểu 3 giờ/lần; lấy lại sau 1 giờ.
	FreshFor = time.Hour
	// PastFreshFor là thời gian dùng lại số liệu ngày đã qua khi nguồn còn có thể chỉnh lại.
	PastFreshFor = 3 * time.Hour
	// settledDays là số ngày sau ngày cuối kỳ thì số liệu coi như không đổi nữa (ERA5 trễ khoảng 5 ngày): bản lấy
	// từ lúc đó dùng mãi, không gọi lại nguồn.
	settledDays = 7
)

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

// snapshots là nơi lưu bản đã lấy (repository thỏa).
type snapshots interface {
	get(ctx context.Context, htxID uuid.UUID, key string, out any) (time.Time, bool, error)
	put(ctx context.Context, htxID uuid.UUID, key string, v any, at time.Time) error
}

type service struct {
	repo     snapshots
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
	at := "@" + loc.Lat + "," + loc.Lng
	first, last := pastRange(year, month, today)
	past := snapshot[ObservedData]{data: ObservedData{Observed: []api.WeatherObservedDay{}}}
	if !first.After(last) {
		past, err = cached(ctx, s, htxID, fmt.Sprintf("observed:%04d-%02d%s", year, month, at), pastFresh(last, today),
			func(ctx context.Context) (ObservedData, error) {
				return s.provider.Observed(ctx, loc, year, month, today)
			})
		if err != nil {
			return api.WeatherMonth{}, err
		}
	}
	next, err := cached(ctx, s, htxID, "forecast"+at, forecastFresh(today),
		func(ctx context.Context) (ForecastData, error) { return s.provider.Forecast(ctx, loc, today) })
	if err != nil {
		return api.WeatherMonth{}, err
	}
	// Giờ cập nhật là của dự báo (app ghi cạnh dải dự báo); chỉ phần mưa đã qua bị cũ thì ghi giờ của phần đó.
	fetchedAt := next.at
	if past.stale && (!next.stale || past.at.Before(next.at)) {
		fetchedAt = past.at
	}
	return api.WeatherMonth{
		Year: year, Month: int(month), LocationName: name, Observed: past.data.Observed, Forecast: next.data.Forecast,
		FetchedAt: fetchedAt.UTC(), Stale: past.stale || next.stale, Source: next.data.Source,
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
	fresh := forecastFresh(today)
	if date.Before(today) {
		fresh = pastFresh(date, today)
	}
	// v2: bản lưu trước đó ghi số liệu thiếu thành 0, không dùng lại.
	snap, err := cached(ctx, s, htxID, fmt.Sprintf("day:v2:%s@%s,%s", date.Format(time.DateOnly), loc.Lat, loc.Lng), fresh,
		func(ctx context.Context) (DayData, error) { return s.provider.Day(ctx, loc, date, today) })
	if err != nil {
		return api.WeatherDay{}, err
	}
	d := snap.data
	return api.WeatherDay{
		Date: dateOf(date), LocationName: name, Kind: d.Kind, Summary: d.Summary, TempMaxC: d.TempMaxC,
		TempMinC: d.TempMinC, RainMm: d.RainMm, RainNightMm: d.RainNightMm, Parts: d.Parts, FetchedAt: snap.at.UTC(), Stale: snap.stale, Source: d.Source,
	}, nil
}

// sourced là số liệu có ghi nguồn.
type sourced interface{ source() api.WeatherSource }

func (o ObservedData) source() api.WeatherSource { return o.Source }
func (f ForecastData) source() api.WeatherSource { return f.Source }
func (d DayData) source() api.WeatherSource      { return d.Source }

// snapshot là số liệu kèm lúc lấy; stale là bản cũ do chưa lấy được bản mới.
type snapshot[T any] struct {
	data  T
	at    time.Time
	stale bool
}

// freshness cho biết bản lấy lúc at còn dùng được ở thời điểm now không.
type freshness func(at, now time.Time) bool

// forecastFresh: dự báo dùng lại trong FreshFor, sang ngày mới thì lấy lại.
func forecastFresh(today time.Time) freshness {
	return func(at, now time.Time) bool { return now.Sub(at) < FreshFor && sameDay(at, today) }
}

// pastFresh: số liệu ngày đã qua (last là ngày cuối kỳ) lấy sau khi đã ổn định thì dùng mãi, chưa thì dùng lại trong
// PastFreshFor cùng ngày.
func pastFresh(last, today time.Time) freshness {
	settled := time.Date(last.Year(), last.Month(), last.Day()+settledDays, 0, 0, 0, 0, vnZone)
	return func(at, now time.Time) bool {
		return !at.Before(settled) || (now.Sub(at) < PastFreshFor && sameDay(at, today))
	}
}

// pastRange trả ngày đầu và ngày cuối đã qua của tháng; tháng chưa có ngày nào qua thì ngày đầu sau ngày cuối.
func pastRange(year int, month time.Month, today time.Time) (first, last time.Time) {
	first = time.Date(year, month, 1, 0, 0, 0, 0, time.UTC)
	return first, minDate(first.AddDate(0, 1, -1), today.AddDate(0, 0, -1))
}

// cached trả bản đã lưu khi còn mới (theo fresh, cùng nguồn đang cấu hình); không thì lấy mới và lưu lại. Đổi nguồn
// (mock sang Open-Meteo) thì lấy lại ngay, không trả số liệu của nguồn cũ như bản mới. Lấy mới lỗi: còn bản cũ thì
// trả bản cũ kèm stale = true (FN-29 ngoại lệ), không có thì WEATHER_UNAVAILABLE. Sau lần lỗi, trong thời gian chờ
// (fetchGuard) không gọi lại nguồn; nhiều yêu cầu cùng HTX, cùng khóa chỉ gọi nguồn một lần. Lưu ngay trong lần lấy
// để người mở đóng app giữa chừng vẫn không phí lượt gọi.
func cached[T sourced](ctx context.Context, s *service, htxID uuid.UUID, key string, fresh freshness, fetch func(context.Context) (T, error)) (snapshot[T], error) {
	var old snapshot[T]
	at, found, err := s.repo.get(ctx, htxID, key, &old.data)
	if err != nil {
		return old, err
	}
	old.at = at
	sameSource := s.provider == nil || old.data.source() == s.provider.Source()
	if found && sameSource && fresh(at, s.now()) {
		return old, nil
	}
	ferr := errNoProvider
	if s.provider != nil {
		var got snapshot[T]
		got, ferr = guarded(ctx, s.guard, htxID.String()+"|"+key, func(ctx context.Context) (snapshot[T], error) {
			data, err := fetch(ctx)
			if err != nil {
				s.logger.WarnContext(ctx, "chưa lấy được thời tiết", "htx_id", htxID, "err", err)
				return snapshot[T]{}, err
			}
			now := s.now()
			if err := s.repo.put(ctx, htxID, key, data, now); err != nil {
				// Đã có số liệu: vẫn trả cho người dùng, lần sau lấy lại.
				s.logger.ErrorContext(ctx, "không lưu được bản thời tiết", "htx_id", htxID, "err", err)
			}
			return snapshot[T]{data: data, at: now}, nil
		})
		if ferr == nil {
			return got, nil
		}
		if errors.Is(ferr, errFetchAborted) {
			s.logger.ErrorContext(ctx, "lấy thời tiết dừng giữa chừng", "htx_id", htxID, "err", ferr)
		}
	}
	if found {
		old.stale = true
		return old, nil
	}
	return old, apperr.New(shared.CodeWeatherUnavailable).Wrap(ferr)
}

func sameDay(at, today time.Time) bool {
	t := at.In(vnZone)
	return t.Year() == today.Year() && t.Month() == today.Month() && t.Day() == today.Day()
}
