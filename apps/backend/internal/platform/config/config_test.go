package config_test

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

func env(m map[string]string) config.Getenv {
	return func(k string) string { return m[k] }
}

const (
	devDB     = "postgresql://htx:htx@localhost:5432/htx"
	jwtSecret = "khoa-ky-token-cho-test-du-32-ky-tu"
)

func TestLoadAPIDefaultsForDevelopment(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Env != config.EnvDevelopment || c.Port != 4000 || c.LogLevel != slog.LevelInfo {
		t.Errorf("mặc định sai: %+v", c)
	}
	if c.Auth.AccessTTL != 15*time.Minute || c.Auth.RefreshTTL != 30*24*time.Hour || string(c.Auth.JWTSecret) != jwtSecret {
		t.Errorf("Auth mặc định sai: TTL %v / %v", c.Auth.AccessTTL, c.Auth.RefreshTTL)
	}
	if c.Mail.Enabled() {
		t.Error("không có SMTP_HOST thì phải tắt gửi email")
	}
	if c.WeatherProvider != config.WeatherOff {
		t.Errorf("không có WEATHER_PROVIDER thì phải tắt thời tiết, có %q", c.WeatherProvider)
	}
	if c.PublicWebURL != "http://localhost:3000" {
		t.Errorf("PublicWebURL mặc định = %q", c.PublicWebURL)
	}
	if !slices.Equal(c.CORSOrigins, []string{"http://localhost:3000"}) {
		t.Errorf("CORSOrigins = %v", c.CORSOrigins)
	}
}

func TestLoadAPIReadsValues(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{
		"APP_ENV":          "production",
		"API_DATABASE_URL": "postgresql://htx:pw@db:5432/htx",
		"API_PORT":         "8080",
		"API_CORS_ORIGINS": "https://a.example.vn, https://b.example.vn",
		"API_LOG_LEVEL":    "warn",
		"API_JWT_SECRET":   jwtSecret,

		"API_ACCESS_TOKEN_TTL_SECONDS": "600",
		"API_REFRESH_TOKEN_TTL_DAYS":   "7",
		"SMTP_HOST":                    "localhost",
		"SMTP_PORT":                    "1025",
		"SMTP_FROM":                    "HTX <no-reply@example.vn>",
		"PUBLIC_WEB_URL":               "https://htx.example.vn/",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8080 || c.LogLevel != slog.LevelWarn || len(c.CORSOrigins) != 2 {
		t.Errorf("đọc sai: %+v", c)
	}
	if !c.Mail.Enabled() || c.Mail.Port != 1025 || c.Mail.From != "HTX <no-reply@example.vn>" {
		t.Errorf("Mail sai: host %q port %d from %q", c.Mail.Host, c.Mail.Port, c.Mail.From)
	}
	if c.PublicWebURL != "https://htx.example.vn" {
		t.Errorf("PublicWebURL = %q", c.PublicWebURL)
	}
	if c.Auth.AccessTTL != 10*time.Minute || c.Auth.RefreshTTL != 7*24*time.Hour {
		t.Errorf("TTL sai: %v / %v", c.Auth.AccessTTL, c.Auth.RefreshTTL)
	}
}

func TestLoadAPIFailsClosed(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "production thiếu DB và CORS",
			env:  map[string]string{"APP_ENV": "production"},
			want: []string{"API_DATABASE_URL", "API_CORS_ORIGINS", "PUBLIC_WEB_URL"},
		},
		{
			name: "web công khai không phải http(s)",
			env:  map[string]string{"PUBLIC_WEB_URL": "ftp://htx.example.vn"},
			want: []string{"PUBLIC_WEB_URL"},
		},
		{
			name: "development cũng phải có DB",
			env:  map[string]string{},
			want: []string{"API_DATABASE_URL"},
		},
		{
			name: "APP_ENV lạ",
			env:  map[string]string{"APP_ENV": "prod"},
			want: []string{"APP_ENV"},
		},
		{
			name: "cổng sai",
			env:  map[string]string{"API_PORT": "70000"},
			want: []string{"API_PORT"},
		},
		{
			name: "CORS dấu sao",
			env:  map[string]string{"API_CORS_ORIGINS": "*"},
			want: []string{"API_CORS_ORIGINS"},
		},
		{
			name: "mức log lạ",
			env:  map[string]string{"API_LOG_LEVEL": "verbose"},
			want: []string{"API_LOG_LEVEL"},
		},
		{
			name: "thiếu khóa ký token",
			env:  map[string]string{"API_DATABASE_URL": devDB},
			want: []string{"API_JWT_SECRET"},
		},
		{
			name: "khóa ký token quá ngắn",
			env:  map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": "ngan-qua"},
			want: []string{"API_JWT_SECRET"},
		},
		{
			name: "TTL ngoài khoảng",
			env: map[string]string{
				"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"API_ACCESS_TOKEN_TTL_SECONDS": "86400", "API_REFRESH_TOKEN_TTL_DAYS": "0",
			},
			want: []string{"API_ACCESS_TOKEN_TTL_SECONDS", "API_REFRESH_TOKEN_TTL_DAYS"},
		},
		{
			name: "SMTP thiếu người gửi, thiếu mật khẩu",
			env: map[string]string{
				"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"SMTP_HOST": "smtp.example.vn", "SMTP_USERNAME": "htx",
			},
			want: []string{"SMTP_FROM", "SMTP_PASSWORD"},
		},
		{
			name: "thời tiết giả ở production",
			env: map[string]string{
				"APP_ENV": "production", "API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"API_CORS_ORIGINS": "https://a.example.vn", "WEATHER_PROVIDER": "mock",
			},
			want: []string{"WEATHER_PROVIDER"},
		},
		{
			name: "nguồn thời tiết lạ",
			env:  map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret, "WEATHER_PROVIDER": "abc"},
			want: []string{"WEATHER_PROVIDER"},
		},
		{
			name: "kho ảnh thiếu bucket, khóa",
			env:  map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret, "S3_ENDPOINT": "http://localhost:9000"},
			want: []string{"S3_BUCKET", "S3_ACCESS_KEY"},
		},
		{
			name: "kho ảnh có đường dẫn",
			env: map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret, "S3_ENDPOINT": "http://localhost:9000/x",
				"S3_BUCKET": "b", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "s"},
			want: []string{"S3_ENDPOINT"},
		},
		{
			name: "URL DB sai scheme",
			env:  map[string]string{"API_DATABASE_URL": "mysql://u:matkhau-db@h/db"},
			want: []string{"API_DATABASE_URL"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadAPI(env(tt.env))
			if err == nil {
				t.Fatal("phải báo lỗi")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("lỗi %q thiếu %s", err, w)
				}
			}
			if strings.Contains(err.Error(), "matkhau-db") || strings.Contains(err.Error(), "ngan-qua") {
				t.Errorf("lỗi lộ mật khẩu DB: %q", err)
			}
		})
	}
}

// Kho ảnh: không có S3_ENDPOINT là tắt; S3_PUBLIC_ENDPOINT mặc định bằng S3_ENDPOINT.
func TestLoadAPIStorage(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret}))
	if err != nil || c.Storage.Enabled() {
		t.Fatalf("mặc định phải tắt kho ảnh: %v %+v", err, c.Storage)
	}
	c, err = config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
		"S3_ENDPOINT": "http://localhost:9000", "S3_BUCKET": "htx-dev", "S3_ACCESS_KEY": "htx", "S3_SECRET_KEY": "bi-mat"}))
	if err != nil || !c.Storage.Enabled() || c.Storage.PublicEndpoint.Host != "localhost:9000" || c.Storage.Region != "us-east-1" {
		t.Fatalf("kho ảnh: %v %+v", err, c.Storage)
	}
	_, err = config.LoadAPI(env(map[string]string{"APP_ENV": "production", "API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
		"API_CORS_ORIGINS": "https://htx.vn", "S3_ENDPOINT": "http://s3.local", "S3_BUCKET": "b", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "bi-mat"}))
	if err == nil || !strings.Contains(err.Error(), "https") || strings.Contains(err.Error(), "bi-mat") {
		t.Errorf("production phải dùng https, không lộ khóa: %v", err)
	}
}

func TestLoadBaseAcceptsPinoLevels(t *testing.T) {
	for in, want := range map[string]slog.Level{"trace": slog.LevelDebug, "fatal": slog.LevelError, "INFO": slog.LevelInfo} {
		b, err := config.LoadBase(env(map[string]string{"API_DATABASE_URL": devDB, "API_LOG_LEVEL": in}))
		if err != nil || b.LogLevel != want {
			t.Errorf("%s → %v, %v; muốn %v", in, b.LogLevel, err, want)
		}
	}
}
