package weather

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// Ngày trước năm 2000 bị từ chối trước khi đọc vị trí HTX hay gọi nguồn thời tiết (cùng khoảng với Month).
func TestDayRejectsDateBefore2000(t *testing.T) {
	s := &service{now: func() time.Time { return time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC) }}
	for _, d := range []time.Time{
		time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC),
		time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC),
	} {
		_, err := s.Day(context.Background(), uuid.New(), d)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != shared.CodeValidationFailed {
			t.Fatalf("%s: muốn VALIDATION_FAILED, nhận %v", d.Format(time.DateOnly), err)
		}
	}
}

// memSnapshots là nơi lưu trong bộ nhớ, qua JSON như repository.
type memSnapshots struct {
	mu   sync.Mutex
	rows map[string][]byte
	at   map[string]time.Time
}

func (m *memSnapshots) get(_ context.Context, htxID uuid.UUID, key string, out any) (time.Time, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, ok := m.rows[htxID.String()+key]
	if !ok {
		return time.Time{}, false, nil
	}
	return m.at[htxID.String()+key], true, json.Unmarshal(b, out)
}

func (m *memSnapshots) put(_ context.Context, htxID uuid.UUID, key string, v any, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	b, err := json.Marshal(v)
	m.rows[htxID.String()+key], m.at[htxID.String()+key] = b, at
	return err
}

type fixedLocation struct{}

func (fixedLocation) ProfileStatus(context.Context, uuid.UUID) (htx.ProfileStatus, error) {
	return htx.ProfileStatus{Name: "HTX Thử", HqLat: ptr2("10.03"), HqLng: ptr2("105.78")}, nil
}

func ptr2(s string) *string { return &s }

// countingProvider đếm số lần gọi nguồn; err khác nil thì mọi lần gọi lỗi.
type countingProvider struct {
	MockProvider
	observed, forecast, day int
	err                     error
}

func (p *countingProvider) Observed(ctx context.Context, loc Location, y int, m time.Month, today time.Time) (ObservedData, error) {
	p.observed++
	if p.err != nil {
		return ObservedData{}, p.err
	}
	return p.MockProvider.Observed(ctx, loc, y, m, today)
}

func (p *countingProvider) Forecast(ctx context.Context, loc Location, today time.Time) (ForecastData, error) {
	p.forecast++
	if p.err != nil {
		return ForecastData{}, p.err
	}
	return p.MockProvider.Forecast(ctx, loc, today)
}

func (p *countingProvider) Day(ctx context.Context, loc Location, d, today time.Time) (DayData, error) {
	p.day++
	if p.err != nil {
		return DayData{}, p.err
	}
	return p.MockProvider.Day(ctx, loc, d, today)
}

func newTestService(at time.Time) (*service, *countingProvider, *fakeClock) {
	clock, p := &fakeClock{t: at}, &countingProvider{}
	return &service{repo: &memSnapshots{rows: map[string][]byte{}, at: map[string]time.Time{}}, htxs: fixedLocation{}, provider: p,
		logger: slog.New(slog.DiscardHandler), now: clock.now, guard: newFetchGuard(clock.now)}, p, clock
}

// Tháng, ngày đã ổn định chỉ gọi nguồn một lần; dự báo lấy lại sau FreshFor và dùng chung cho mọi tháng.
func TestSettledPastIsFetchedOnce(t *testing.T) {
	s, p, clock := newTestService(time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC))
	ctx, id := context.Background(), uuid.New()
	view := func(m time.Month) api.WeatherMonth {
		t.Helper()
		w, err := s.Month(ctx, id, 2026, m)
		if err != nil || w.Stale || len(w.Forecast) != ForecastDays {
			t.Fatalf("tháng %d: %+v %v", m, w, err)
		}
		return w
	}
	if w := view(time.October); len(w.Observed) != 31 {
		t.Fatalf("tháng 10: %d ngày", len(w.Observed))
	}
	view(time.November)
	if p.observed != 2 || p.forecast != 1 {
		t.Fatalf("dự báo phải dùng chung giữa các tháng: observed %d, forecast %d", p.observed, p.forecast)
	}
	if w := view(time.December); len(w.Observed) != 8 {
		t.Fatalf("tháng 12: %d ngày", len(w.Observed))
	}
	past := date(2026, 11, 20)
	if _, err := s.Day(ctx, id, past); err != nil {
		t.Fatal(err)
	}

	clock.add(48 * time.Hour)
	view(time.October)
	view(time.November)
	if p.observed != 3 || p.forecast != 2 {
		t.Errorf("tháng đã ổn định không được gọi lại: observed %d, forecast %d", p.observed, p.forecast)
	}
	if w := view(time.December); len(w.Observed) != 10 || p.observed != 4 {
		t.Errorf("tháng này sang ngày mới phải lấy lại: %d ngày, observed %d", len(w.Observed), p.observed)
	}
	if _, err := s.Day(ctx, id, past); err != nil || p.day != 1 {
		t.Errorf("ngày đã ổn định không được gọi lại: %d lần, %v", p.day, err)
	}
}

// Kỳ vừa qua chưa ổn định thì lấy lại sau PastFreshFor.
func TestRecentPastIsRefreshed(t *testing.T) {
	s, p, clock := newTestService(time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC))
	ctx, id := context.Background(), uuid.New()
	for i, want := range []int{1, 1, 2} {
		if _, err := s.Day(ctx, id, date(2026, 12, 8)); err != nil || p.day != want {
			t.Fatalf("lần %d: gọi nguồn %d lần, muốn %d (%v)", i, p.day, want, err)
		}
		clock.add(PastFreshFor/2 + time.Minute)
	}
}

// Tháng sau chưa có ngày nào qua: chỉ lấy dự báo, observed là danh sách rỗng.
func TestFutureMonthOnlyFetchesForecast(t *testing.T) {
	s, p, _ := newTestService(time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC))
	w, err := s.Month(context.Background(), uuid.New(), 2027, time.January)
	if err != nil || w.Observed == nil || len(w.Observed) != 0 || p.observed != 0 || p.forecast != 1 {
		t.Fatalf("%+v %v observed %d forecast %d", w, err, p.observed, p.forecast)
	}
}

// Quá hạn mức: trả bản cũ kèm stale và giờ cũ, tháng khác không gọi nguồn nữa.
func TestRateLimitedServesStaleWithoutCalling(t *testing.T) {
	start := time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)
	s, p, clock := newTestService(start)
	ctx, id := context.Background(), uuid.New()
	if _, err := s.Month(ctx, id, 2026, time.October); err != nil {
		t.Fatal(err)
	}
	clock.add(2 * time.Hour)
	p.err = &StatusError{StatusCode: 429, Reason: "Daily API request limit exceeded. Please try again tomorrow."}
	w, err := s.Month(ctx, id, 2026, time.October)
	if err != nil || !w.Stale || !w.FetchedAt.Equal(start) || len(w.Observed) != 31 {
		t.Fatalf("phải trả bản cũ: %+v %v", w, err)
	}
	calls := p.observed + p.forecast
	var ae *apperr.Error
	if _, err := s.Month(ctx, id, 2026, time.September); !errors.As(err, &ae) || ae.Code != shared.CodeWeatherUnavailable {
		t.Errorf("tháng chưa có bản lưu: %v", err)
	}
	if p.observed+p.forecast != calls {
		t.Error("đang bị quá hạn mức thì không được gọi nguồn")
	}
}
