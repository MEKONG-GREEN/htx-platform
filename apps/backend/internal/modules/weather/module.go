// Package weather là lịch thời tiết theo vị trí trụ sở HTX (BRD v1.8 FN-29): lượng mưa các ngày đã qua trong tháng, dự
// báo 7 ngày tới, chi tiết một ngày theo buổi. Nguồn dữ liệu qua interface Provider (nhà cung cấp do Dev Lead chọn,
// Mục IX.1): MockProvider cho máy dev, OpenMeteoProvider (Open-Meteo.com, gói miễn phí chỉ để thử, G3-06). Bản lấy được lưu ở weather_snapshot: còn mới thì dùng lại, không lấy
// được bản mới thì trả bản gần nhất kèm thời điểm (luồng ngoại lệ).
package weather

import (
	"context"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/api"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/modules/htx"
)

// Location là vị trí trụ sở: vĩ độ, kinh độ dạng chuỗi thập phân.
type Location struct {
	Lat, Lng string
}

// ObservedData là mưa các ngày đã qua của một tháng (Open-Meteo là số ước tính từ mô hình).
type ObservedData struct {
	Observed []api.WeatherObservedDay `json:"observed"`
	Source   api.WeatherSource        `json:"source"`
}

// ForecastData là dự báo ForecastDays ngày từ hôm nay, dùng chung cho mọi tháng đang xem.
type ForecastData struct {
	Forecast []api.WeatherForecastDay `json:"forecast"`
	Source   api.WeatherSource        `json:"source"`
}

// DayData là chi tiết một ngày (chưa có tên địa điểm, giờ cập nhật).
type DayData struct {
	Kind     api.WeatherDayKind `json:"kind"`
	Summary  string             `json:"summary"`
	TempMaxC *int               `json:"tempMaxC"`
	TempMinC *int               `json:"tempMinC"`
	RainMm   *string            `json:"rainMm"`
	// RainNightMm là mưa 00–06h, có trong RainMm nhưng không thuộc buổi nào.
	RainNightMm *string           `json:"rainNightMm"`
	Parts       []api.WeatherPart `json:"parts"`
	Source      api.WeatherSource `json:"source"`
}

// Provider lấy thời tiết từ nhà cung cấp. Ngày tính theo giờ Việt Nam; today là hôm nay.
type Provider interface {
	// Source là nguồn số liệu, app ghi dưới lịch (Open-Meteo bắt buộc ghi nguồn, CC BY 4.0).
	Source() api.WeatherSource
	// Observed trả mưa các ngày trước today trong tháng.
	Observed(ctx context.Context, loc Location, year int, month time.Month, today time.Time) (ObservedData, error)
	// Forecast trả ForecastDays ngày dự báo từ today.
	Forecast(ctx context.Context, loc Location, today time.Time) (ForecastData, error)
	// Day trả chi tiết một ngày; ngày ngoài khoảng có số liệu trả ErrOutOfRange.
	Day(ctx context.Context, loc Location, date, today time.Time) (DayData, error)
}

// HtxLocations đọc tên và vị trí trụ sở HTX (htx.Service thỏa).
type HtxLocations interface {
	ProfileStatus(ctx context.Context, htxID uuid.UUID) (htx.ProfileStatus, error)
}

// New dựng module. provider nil là chưa cấu hình nguồn thời tiết: chỉ trả bản đã lưu, không có thì
// WEATHER_UNAVAILABLE. now nil là time.Now.
func New(pool *pgxpool.Pool, htxs HtxLocations, provider Provider, logger *slog.Logger, now func() time.Time) *Handler {
	if now == nil {
		now = time.Now
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{svc: &service{repo: &repository{pool: pool}, htxs: htxs, provider: provider, logger: logger, now: now,
		guard: newFetchGuard(now)}}
}
