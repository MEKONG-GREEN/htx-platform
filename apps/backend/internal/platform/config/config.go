// Package config đọc cấu hình từ biến môi trường và kiểm lúc khởi động; sai hoặc thiếu thì dừng (fail-closed).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Môi trường chạy.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

// Mặc định cho máy dev; production phải đặt rõ. API_DATABASE_URL không có mặc định ở môi trường nào:
// máy dev lấy từ .env ở gốc repo (xem apps/backend/README.md).
const (
	devCORSOrigins = "http://localhost:3000"
	defaultPort    = 4000
	// DevSigningKey là khóa ký token mặc định của máy dev (trùng .env.example); production không được dùng.
	DevSigningKey     = "dev-only-secret-change-me-dev-only-secret"
	minJWTSecretLen   = 32
	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 30 * 24 * time.Hour
)

// Base là cấu hình mọi lệnh đều cần (api, migrate, worker).
type Base struct {
	Env         string
	DatabaseURL string
	LogLevel    slog.Level
}

// API là cấu hình của HTTP API.
type API struct {
	Base
	Port        int
	CORSOrigins []string
	Auth        Auth
}

// Auth là cấu hình đăng nhập: khóa ký access token (HS256) và thời hạn token.
type Auth struct {
	JWTSecret  []byte
	AccessTTL  time.Duration
	RefreshTTL time.Duration
}

// Getenv đọc một biến môi trường; truyền os.Getenv, test truyền map.
type Getenv func(string) string

// LoadBase đọc APP_ENV (mặc định development), API_DATABASE_URL (bắt buộc), API_LOG_LEVEL.
func LoadBase(getenv Getenv) (Base, error) {
	var errs []error
	b := Base{Env: strings.TrimSpace(getenv("APP_ENV"))}
	switch b.Env {
	case "":
		b.Env = EnvDevelopment
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV=%q: chỉ nhận %s, %s, %s", b.Env, EnvDevelopment, EnvTest, EnvProduction))
	}

	b.DatabaseURL = strings.TrimSpace(getenv("API_DATABASE_URL"))
	if b.DatabaseURL == "" {
		errs = append(errs, errors.New("API_DATABASE_URL: bắt buộc (máy dev: nạp .env ở gốc repo)"))
	} else if u, err := url.Parse(b.DatabaseURL); err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" {
		// Không đưa URL vào thông báo lỗi: URL chứa mật khẩu DB.
		errs = append(errs, errors.New("API_DATABASE_URL: phải có dạng postgresql://user:pass@host:port/db"))
	}

	level, err := parseLevel(getenv("API_LOG_LEVEL"))
	if err != nil {
		errs = append(errs, err)
	}
	b.LogLevel = level
	return b, errors.Join(errs...)
}

// LoadAPI đọc cấu hình của API: Base cộng API_PORT, API_CORS_ORIGINS và cấu hình đăng nhập
// (API_JWT_SECRET, API_ACCESS_TOKEN_TTL_SECONDS, API_REFRESH_TOKEN_TTL_DAYS).
func LoadAPI(getenv Getenv) (API, error) {
	base, err := LoadBase(getenv)
	errs := []error{err}
	c := API{Base: base, Port: defaultPort}

	if v := strings.TrimSpace(getenv("API_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("API_PORT=%q: phải là số cổng 1–65535", v))
		} else {
			c.Port = p
		}
	}

	origins := strings.TrimSpace(getenv("API_CORS_ORIGINS"))
	if origins == "" {
		if base.Env == EnvProduction {
			errs = append(errs, errors.New("API_CORS_ORIGINS: bắt buộc khi APP_ENV=production"))
		}
		origins = devCORSOrigins
	}
	for o := range strings.SplitSeq(origins, ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if u, err := url.Parse(o); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" {
			errs = append(errs, fmt.Errorf("API_CORS_ORIGINS: %q phải có dạng https://ten-mien (không dùng *, không có đường dẫn)", o))
			continue
		}
		c.CORSOrigins = append(c.CORSOrigins, o)
	}

	auth, err := loadAuth(getenv, base.Env)
	errs = append(errs, err)
	c.Auth = auth
	return c, errors.Join(errs...)
}

// loadAuth đọc cấu hình đăng nhập. Production bắt buộc đặt API_JWT_SECRET riêng; lỗi không in giá trị khóa.
func loadAuth(getenv Getenv, env string) (Auth, error) {
	var errs []error
	a := Auth{AccessTTL: defaultAccessTTL, RefreshTTL: defaultRefreshTTL}

	secret := strings.TrimSpace(getenv("API_JWT_SECRET"))
	switch {
	case secret == "" && env == EnvProduction:
		errs = append(errs, errors.New("API_JWT_SECRET: bắt buộc khi APP_ENV=production"))
	case secret == "":
		secret = DevSigningKey
	case len(secret) < minJWTSecretLen:
		errs = append(errs, fmt.Errorf("API_JWT_SECRET: cần ít nhất %d ký tự", minJWTSecretLen))
	case secret == DevSigningKey && env == EnvProduction:
		errs = append(errs, errors.New("API_JWT_SECRET: production không dùng khóa mặc định của máy dev"))
	}
	a.JWTSecret = []byte(secret)

	if v := strings.TrimSpace(getenv("API_ACCESS_TOKEN_TTL_SECONDS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 60 || n > 86_400 {
			errs = append(errs, fmt.Errorf("API_ACCESS_TOKEN_TTL_SECONDS=%q: phải là số giây 60–86400", v))
		} else {
			a.AccessTTL = time.Duration(n) * time.Second
		}
	}
	if v := strings.TrimSpace(getenv("API_REFRESH_TOKEN_TTL_DAYS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 365 {
			errs = append(errs, fmt.Errorf("API_REFRESH_TOKEN_TTL_DAYS=%q: phải là số ngày 1–365", v))
		} else {
			a.RefreshTTL = time.Duration(n) * 24 * time.Hour
		}
	}
	return a, errors.Join(errs...)
}

// parseLevel nhận tên mức log của slog và tên quen dùng khác (trace, fatal) cho biến API_LOG_LEVEL.
func parseLevel(v string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "info":
		return slog.LevelInfo, nil
	case "debug", "trace":
		return slog.LevelDebug, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error", "fatal":
		return slog.LevelError, nil
	}
	return slog.LevelInfo, fmt.Errorf("API_LOG_LEVEL=%q: chỉ nhận trace, debug, info, warn, error, fatal", v)
}
