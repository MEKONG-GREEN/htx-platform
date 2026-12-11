package weather

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// repository là bộ nhớ đệm weather_snapshot; mọi hàm nhận htxID ngay sau ctx.
type repository struct {
	pool *pgxpool.Pool
}

// get đọc bản đã lưu vào out; found = false khi chưa có.
func (r *repository) get(ctx context.Context, htxID uuid.UUID, key string, out any) (time.Time, bool, error) {
	var (
		payload []byte
		at      time.Time
	)
	err := r.pool.QueryRow(ctx, `SELECT payload, fetched_at FROM weather_snapshot WHERE htx_id = $1 AND key = $2`,
		htxID, key).Scan(&payload, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, fmt.Errorf("weather: đọc bản lưu: %w", err)
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return time.Time{}, false, fmt.Errorf("weather: đọc bản lưu: %w", err)
	}
	return at, true, nil
}

func (r *repository) put(ctx context.Context, htxID uuid.UUID, key string, v any, at time.Time) error {
	payload, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("weather: ghi bản lưu: %w", err)
	}
	if _, err := r.pool.Exec(ctx, `
INSERT INTO weather_snapshot (htx_id, key, payload, fetched_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (htx_id, key) DO UPDATE SET payload = EXCLUDED.payload, fetched_at = EXCLUDED.fetched_at`,
		htxID, key, payload, at); err != nil {
		return fmt.Errorf("weather: ghi bản lưu: %w", err)
	}
	return nil
}
