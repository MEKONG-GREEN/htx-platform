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
	if c.TrustedProxies != nil {
		t.Errorf("không có API_TRUSTED_PROXIES thì không tin proxy nào, có %v", c.TrustedProxies)
	}
}

// Máy demo chạy image production nhưng phi thương mại: WEATHER_ALLOW_NONCOMMERCIAL=true cho phép Open-Meteo miễn phí,
// không cho phép số liệu giả.
func TestLoadAPIAllowsNonCommercialWeather(t *testing.T) {
	c, err := config.LoadAPI(env(prodEnv(map[string]string{
		"API_TRUSTED_PROXIES": "10.0.0.0/8", "WEATHER_PROVIDER": "openmeteo", "WEATHER_ALLOW_NONCOMMERCIAL": "true",
	})))
	if err != nil {
		t.Fatal(err)
	}
	if c.WeatherProvider != config.WeatherOpenMeteo {
		t.Errorf("WeatherProvider = %q", c.WeatherProvider)
	}

	for name, m := range map[string]map[string]string{
		"cờ false":            {"WEATHER_PROVIDER": "openmeteo", "WEATHER_ALLOW_NONCOMMERCIAL": "false"},
		"cờ không mở mock":    {"WEATHER_PROVIDER": "mock", "WEATHER_ALLOW_NONCOMMERCIAL": "true"},
		"giá trị cờ lạ":       {"WEATHER_PROVIDER": "openmeteo", "WEATHER_ALLOW_NONCOMMERCIAL": "yes"},
		"cờ lạ khi tắt nguồn": {"WEATHER_ALLOW_NONCOMMERCIAL": "1"},
	} {
		m["API_TRUSTED_PROXIES"] = "10.0.0.0/8"
		if _, err := config.LoadAPI(env(prodEnv(m))); err == nil || !strings.Contains(err.Error(), "WEATHER_") {
			t.Errorf("%s: phải báo lỗi WEATHER_, có %v", name, err)
		}
	}
}

func TestLoadAPIReadsTrustedProxies(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{
		"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
		"API_TRUSTED_PROXIES": " 10.0.0.0/8, 192.168.1.10 ,, ::1 ",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.TrustedProxies, []string{"10.0.0.0/8", "192.168.1.10", "::1"}) {
		t.Errorf("TrustedProxies = %v", c.TrustedProxies)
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
		"API_TRUSTED_PROXIES":          "10.0.0.5",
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
			name: "Open-Meteo miễn phí ở production",
			env: map[string]string{
				"APP_ENV": "production", "API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"API_CORS_ORIGINS": "https://a.example.vn", "WEATHER_PROVIDER": "openmeteo",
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
			name: "proxy tin cậy không phải IP/CIDR",
			env: map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"API_TRUSTED_PROXIES": "10.0.0.0/8, proxy.example.vn"},
			want: []string{"API_TRUSTED_PROXIES", "proxy.example.vn"},
		},
		{
			name: "production thiếu proxy tin cậy",
			env: map[string]string{
				"APP_ENV": "production", "API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
				"API_CORS_ORIGINS": "https://a.example.vn", "PUBLIC_WEB_URL": "https://htx.example.vn",
			},
			want: []string{"API_TRUSTED_PROXIES", "production"},
		},
		{
			name: "production proxy tin cậy 0.0.0.0/0",
			env:  prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.5, 0.0.0.0/0"}),
			want: []string{"API_TRUSTED_PROXIES", "0.0.0.0/0", "quá rộng"},
		},
		{
			name: "production proxy tin cậy ::/0",
			env:  prodEnv(map[string]string{"API_TRUSTED_PROXIES": "::/0"}),
			want: []string{"API_TRUSTED_PROXIES", "::/0", "quá rộng"},
		},
		{
			name: "production proxy tin cậy IPv4 rộng hơn /8",
			env:  prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.0/7"}),
			want: []string{"10.0.0.0/7", "quá rộng"},
		},
		{
			name: "production proxy tin cậy IPv6 rộng hơn /16",
			env:  prodEnv(map[string]string{"API_TRUSTED_PROXIES": "2001::/15"}),
			want: []string{"2001::/15", "quá rộng"},
		},
		{
			name: "production proxy tin cậy IPv4 dạng IPv6 rộng",
			env:  prodEnv(map[string]string{"API_TRUSTED_PROXIES": "::ffff:0.0.0.0/96"}),
			want: []string{"::ffff:0.0.0.0/96", "quá rộng"},
		},
		{
			name: "proxy tin cậy CIDR sai",
			env:  map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret, "API_TRUSTED_PROXIES": "10.0.0.0/99"},
			want: []string{"API_TRUSTED_PROXIES"},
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

// Production: API gọi MinIO cùng mạng Docker bằng http được, nhưng link gửi cho điện thoại luôn phải https.
func TestLoadAPIStorageInternalHTTPInProduction(t *testing.T) {
	for _, tc := range []struct {
		name, endpoint, public, wantErr string
	}{
		{name: "dịch vụ nội bộ, link công khai https", endpoint: "http://minio:9000", public: "https://htx.vn"},
		{name: "thiếu địa chỉ công khai", endpoint: "http://minio:9000", wantErr: "S3_ENDPOINT"},
		{name: "địa chỉ công khai http", endpoint: "http://minio:9000", public: "http://htx.vn", wantErr: "S3_PUBLIC_ENDPOINT"},
		{name: "địa chỉ công khai là tên dịch vụ", endpoint: "http://minio:9000", public: "http://minio:9000", wantErr: "S3_PUBLIC_ENDPOINT"},
		{name: "tên miền ngoài", endpoint: "http://s3.example.vn", public: "https://htx.vn", wantErr: "S3_ENDPOINT"},
		{name: "địa chỉ IP", endpoint: "http://10.0.0.5:9000", public: "https://htx.vn", wantErr: "S3_ENDPOINT"},
		{name: "địa chỉ IPv6", endpoint: "http://[fd00::5]:9000", public: "https://htx.vn", wantErr: "S3_ENDPOINT"},
		{name: "localhost", endpoint: "http://localhost:9000", public: "https://htx.vn", wantErr: "S3_ENDPOINT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := config.LoadAPI(env(prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.5", "S3_ENDPOINT": tc.endpoint,
				"S3_PUBLIC_ENDPOINT": tc.public, "S3_BUCKET": "b", "S3_ACCESS_KEY": "a", "S3_SECRET_KEY": "s"})))
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr+": phải dùng https") {
					t.Fatalf("muốn lỗi %s phải dùng https, có: %v", tc.wantErr, err)
				}
				return
			}
			if err != nil || c.Storage.Endpoint.Host != "minio:9000" || c.Storage.PublicEndpoint.Scheme != "https" {
				t.Fatalf("cấu hình hợp lệ bị từ chối: %v %+v", err, c.Storage)
			}
		})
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

// Khóa mẫu công khai của .env.example: production từ chối, development vẫn nhận.
func TestLoadAPIRejectsSampleJWTSecretInProduction(t *testing.T) {
	const sample = "dev-only-secret-change-me-dev-only-secret"
	for _, s := range []string{sample, "DEV-ONLY-khoa-khac-nhung-van-du-32-ky-tu"} {
		_, err := config.LoadAPI(env(prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.5", "API_JWT_SECRET": s})))
		if err == nil || !strings.Contains(err.Error(), "API_JWT_SECRET") {
			t.Fatalf("production nhận khóa mẫu: %v", err)
		}
		if strings.Contains(err.Error(), s) {
			t.Errorf("lỗi lộ khóa: %q", err)
		}
	}
	if _, err := config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": sample})); err != nil {
		t.Fatalf("development phải nhận khóa mẫu: %v", err)
	}
	// Giá trị test lặp ký tự cho rõ là khóa giả (khóa thật ở production là chuỗi ngẫu nhiên).
	c, err := config.LoadAPI(env(prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.5", "API_JWT_SECRET": strings.Repeat("k", 40)})))
	if err != nil || len(c.Auth.JWTSecret) != 40 {
		t.Fatalf("production phải nhận khóa riêng 40 ký tự: %v", err)
	}
}

// prodEnv là cấu hình production đủ biến bắt buộc, ghi đè bằng extra.
func prodEnv(extra map[string]string) map[string]string {
	m := map[string]string{
		"APP_ENV": "production", "API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret,
		"API_CORS_ORIGINS": "https://a.example.vn", "PUBLIC_WEB_URL": "https://htx.example.vn",
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// Production nhận dải proxy hẹp đúng ngưỡng (/8, /16); development vẫn nhận dải rộng (máy dev, docker).
func TestLoadAPITrustedProxyRanges(t *testing.T) {
	c, err := config.LoadAPI(env(prodEnv(map[string]string{"API_TRUSTED_PROXIES": "10.0.0.0/8, 2001:db8::/16, 192.168.1.10, ::1"})))
	if err != nil {
		t.Fatalf("production dải đúng ngưỡng: %v", err)
	}
	if len(c.TrustedProxies) != 4 {
		t.Errorf("proxy tin cậy: %v", c.TrustedProxies)
	}
	c, err = config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB, "API_JWT_SECRET": jwtSecret, "API_TRUSTED_PROXIES": "0.0.0.0/0"}))
	if err != nil || len(c.TrustedProxies) != 1 {
		t.Errorf("development nhận 0.0.0.0/0: %v %v", c.TrustedProxies, err)
	}
}
