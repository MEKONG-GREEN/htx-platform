// Package config đọc cấu hình từ biến môi trường và kiểm lúc khởi động; sai hoặc thiếu thì dừng (fail-closed).
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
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
	// Access token ngắn để thu hồi quyền nhanh; refresh token dài để mobile offline không phải đăng nhập lại.
	defaultAccessTTL  = 15 * time.Minute
	defaultRefreshTTL = 30 * 24 * time.Hour
	// minJWTSecretLen: HS256 cần khóa ít nhất 256 bit.
	minJWTSecretLen = 32
	// envExampleJWTKey là giá trị mẫu công khai của API_JWT_SECRET trong .env.example; production phải từ chối.
	envExampleJWTKey    = "dev-only-secret-change-me-dev-only-secret"
	devOnlySecretPrefix = "dev-only"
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
	// TrustedProxies là IP hoặc CIDR của reverse proxy được tin header X-Forwarded-For khi lấy IP client (giới hạn
	// request theo IP). Biến API_TRUSTED_PROXIES; trống là không tin ai (chỉ ở dev/test; production bắt buộc).
	TrustedProxies []string
	Auth           Auth
	Mail           Mail
	// WeatherProvider là nguồn thời tiết (FN-29): trống là tắt (API trả WEATHER_UNAVAILABLE), "mock" là số liệu
	// giả để dev, "openmeteo" là Open-Meteo gói miễn phí (chỉ để thử nghiệm, G3-06). Cả hai cấm ở production; riêng
	// "openmeteo" được phép khi WEATHER_ALLOW_NONCOMMERCIAL=true (máy demo chạy image production, phi thương mại).
	WeatherProvider string
	// Storage là kho ảnh S3/MinIO (FN-15 ảnh nhật ký, G4-11).
	Storage Storage
	// PublicWebURL là địa chỉ web công khai: link ký hợp đồng gửi bên mua (FN-21) và trang truy xuất QR /t/<mã>
	// (FN-22). Biến PUBLIC_WEB_URL; máy dev mặc định http://localhost:3000, production bắt buộc https.
	PublicWebURL string
}

// Storage là cấu hình kho ảnh S3/MinIO. Endpoint trống là chưa có kho: khai báo ảnh vẫn được, lấy link tải lên
// trả PHOTO_STORAGE_UNAVAILABLE.
type Storage struct {
	// Endpoint là địa chỉ API gọi kho (kiểm tệp đã lên).
	Endpoint *url.URL
	// PublicEndpoint là địa chỉ app trên điện thoại dùng để tải ảnh lên, xem ảnh (link ký sẵn); mặc định Endpoint.
	PublicEndpoint *url.URL
	Bucket         string
	Region         string
	AccessKey      string
	// SecretKey không ghi log, không đưa vào thông báo lỗi.
	SecretKey string
}

// Enabled cho biết đã cấu hình kho ảnh.
func (s Storage) Enabled() bool { return s.Endpoint != nil }

// Nguồn thời tiết.
const (
	WeatherOff       = ""
	WeatherMock      = "mock"
	WeatherOpenMeteo = "openmeteo"
)

// Mail là cấu hình gửi email qua SMTP. Host trống nghĩa là tắt gửi email (kênh ngoài thiếu cấu hình thì tắt,
// không báo đã gửi giả).
type Mail struct {
	Host     string
	Port     int
	From     string
	Username string
	// Password không ghi log, không đưa vào thông báo lỗi.
	Password string
}

// Enabled cho biết đã cấu hình SMTP.
func (m Mail) Enabled() bool { return m.Host != "" }

// Auth là cấu hình token đăng nhập.
type Auth struct {
	// JWTSecret ký access token (HS256). Không ghi log, không đưa vào thông báo lỗi.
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

// LoadAPI đọc cấu hình của API: Base cộng API_PORT, API_CORS_ORIGINS, API_TRUSTED_PROXIES, API_JWT_SECRET (bắt buộc),
// API_ACCESS_TOKEN_TTL_SECONDS, API_REFRESH_TOKEN_TTL_DAYS.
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

	proxies, err := parseTrustedProxies(getenv("API_TRUSTED_PROXIES"), base.Env == EnvProduction)
	errs = append(errs, err)
	c.TrustedProxies = proxies
	if err == nil && len(proxies) == 0 && base.Env == EnvProduction {
		// Production chạy sau máy chủ web/reverse proxy: không tin proxy nào thì mọi người dùng chung một IP và giới
		// hạn request theo IP chặn nhầm tất cả (H1).
		errs = append(errs, errors.New("API_TRUSTED_PROXIES: bắt buộc khi APP_ENV=production, khai IP máy chủ web/reverse proxy để lấy đúng IP người dùng"))
	}

	auth, err := loadAuth(getenv, base.Env)
	errs = append(errs, err)
	c.Auth = auth

	mail, err := loadMail(getenv)
	errs = append(errs, err)
	c.Mail = mail

	storage, err := loadStorage(getenv, base.Env)
	errs = append(errs, err)
	c.Storage = storage

	c.PublicWebURL = strings.TrimRight(strings.TrimSpace(getenv("PUBLIC_WEB_URL")), "/")
	switch u, err := url.Parse(c.PublicWebURL); {
	case c.PublicWebURL == "" && base.Env == EnvProduction:
		errs = append(errs, errors.New("PUBLIC_WEB_URL: bắt buộc khi APP_ENV=production"))
	case c.PublicWebURL == "":
		c.PublicWebURL = devCORSOrigins
	case err != nil || u.Host == "" || (u.Scheme != "https" && (base.Env == EnvProduction || u.Scheme != "http")):
		errs = append(errs, errors.New("PUBLIC_WEB_URL: phải có dạng https://ten-mien"))
	}

	allowNonCommercial := false
	switch v := strings.TrimSpace(getenv("WEATHER_ALLOW_NONCOMMERCIAL")); v {
	case "", "false":
	case "true":
		allowNonCommercial = true
	default:
		errs = append(errs, fmt.Errorf("WEATHER_ALLOW_NONCOMMERCIAL=%q: chỉ nhận true hoặc false", v))
	}
	switch w := strings.TrimSpace(getenv("WEATHER_PROVIDER")); w {
	case WeatherOff:
	case WeatherMock:
		if base.Env == EnvProduction {
			errs = append(errs, errors.New("WEATHER_PROVIDER=mock: không dùng số liệu giả khi APP_ENV=production"))
		}
		c.WeatherProvider = w
	case WeatherOpenMeteo:
		if base.Env == EnvProduction && !allowNonCommercial {
			errs = append(errs, errors.New("WEATHER_PROVIDER=openmeteo: gói miễn phí Open-Meteo chỉ để thử nghiệm, production cần gói thương mại (máy demo phi thương mại: WEATHER_ALLOW_NONCOMMERCIAL=true)"))
		}
		c.WeatherProvider = w
	default:
		errs = append(errs, fmt.Errorf("WEATHER_PROVIDER=%q: chỉ nhận trống, mock hoặc openmeteo", w))
	}
	return c, errors.Join(errs...)
}

// Dải proxy tin cậy rộng nhất được nhận ở production: IPv4 tối thiểu /8, IPv6 tối thiểu /16. Dải rộng hơn (kể cả
// 0.0.0.0/0, ::/0) là tin mọi nguồn, ai cũng giả được X-Forwarded-For để né giới hạn request theo IP.
const (
	minTrustedPrefixV4 = 8
	minTrustedPrefixV6 = 16
	ipv4InIPv6Bits     = 96
)

// parseTrustedProxies đọc danh sách IP/CIDR cách nhau dấu phẩy; mục sai thì báo lỗi (không bỏ qua âm thầm). Ở
// production chặn dải quá rộng (catchAllPrefix).
func parseTrustedProxies(raw string, production bool) ([]string, error) {
	var out []string
	var errs []error
	for p := range strings.SplitSeq(raw, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(p)
		if err != nil {
			if _, err := netip.ParseAddr(p); err != nil {
				errs = append(errs, fmt.Errorf("API_TRUSTED_PROXIES: %q phải là IP hoặc CIDR (ví dụ 10.0.0.0/8)", p))
				continue
			}
		} else if production && catchAllPrefix(prefix) {
			errs = append(errs, fmt.Errorf("API_TRUSTED_PROXIES: %q quá rộng khi APP_ENV=production (IPv4 tối thiểu /%d, IPv6 tối thiểu /%d), "+
				"chỉ khai IP hoặc dải của máy chủ web/reverse proxy", p, minTrustedPrefixV4, minTrustedPrefixV6))
			continue
		}
		out = append(out, p)
	}
	return out, errors.Join(errs...)
}

// catchAllPrefix báo dải rộng hơn /8 (IPv4, kể cả IPv4 viết dạng ::ffff:a.b.c.d) hoặc /16 (IPv6).
func catchAllPrefix(p netip.Prefix) bool {
	switch {
	case p.Addr().Is4():
		return p.Bits() < minTrustedPrefixV4
	case p.Addr().Is4In6():
		return p.Bits()-ipv4InIPv6Bits < minTrustedPrefixV4
	default:
		return p.Bits() < minTrustedPrefixV6
	}
}

// loadStorage đọc S3_ENDPOINT, S3_PUBLIC_ENDPOINT, S3_BUCKET, S3_REGION (mặc định us-east-1), S3_ACCESS_KEY,
// S3_SECRET_KEY. Máy dev dùng MinIO của `pnpm infra:up`. Có S3_ENDPOINT thì các biến còn lại bắt buộc; production
// phải dùng https, trừ S3_ENDPOINT là dịch vụ trong cùng mạng Docker (http://minio:9000) và đã khai S3_PUBLIC_ENDPOINT.
func loadStorage(getenv Getenv, env string) (Storage, error) {
	raw := strings.TrimSpace(getenv("S3_ENDPOINT"))
	if raw == "" {
		return Storage{}, nil
	}
	var errs []error
	s := Storage{
		Bucket:    strings.TrimSpace(getenv("S3_BUCKET")),
		Region:    strings.TrimSpace(getenv("S3_REGION")),
		AccessKey: strings.TrimSpace(getenv("S3_ACCESS_KEY")),
		SecretKey: getenv("S3_SECRET_KEY"),
	}
	if s.Region == "" {
		s.Region = "us-east-1"
	}
	public := strings.TrimSpace(getenv("S3_PUBLIC_ENDPOINT"))
	parse := func(name, v string, allowHTTP bool) *url.URL {
		u, err := url.Parse(v)
		switch {
		case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.User != nil:
			errs = append(errs, fmt.Errorf("%s: phải có dạng https://host[:port], không có đường dẫn", name))
			return nil
		case env == EnvProduction && u.Scheme != "https" && (!allowHTTP || !isServiceName(u.Hostname())):
			errs = append(errs, fmt.Errorf("%s: phải dùng https khi APP_ENV=production", name))
			return nil
		}
		return u
	}
	// Thiếu S3_PUBLIC_ENDPOINT thì link cho điện thoại dùng chính S3_ENDPOINT, nên khi đó S3_ENDPOINT cũng phải https.
	s.Endpoint = parse("S3_ENDPOINT", raw, public != "")
	s.PublicEndpoint = s.Endpoint
	if public != "" {
		s.PublicEndpoint = parse("S3_PUBLIC_ENDPOINT", public, false)
	}
	if s.Bucket == "" {
		errs = append(errs, errors.New("S3_BUCKET: bắt buộc khi có S3_ENDPOINT"))
	}
	if s.AccessKey == "" || s.SecretKey == "" {
		errs = append(errs, errors.New("S3_ACCESS_KEY, S3_SECRET_KEY: bắt buộc khi có S3_ENDPOINT"))
	}
	if err := errors.Join(errs...); err != nil {
		return Storage{}, err
	}
	return s, nil
}

// isServiceName cho biết host là tên dịch vụ trong mạng Docker (một nhãn, không dấu chấm, không phải IP hay localhost):
// kết nối không ra khỏi máy.
func isServiceName(host string) bool {
	return host != "" && host != "localhost" && !strings.ContainsAny(host, ".:")
}

// loadMail đọc SMTP_HOST, SMTP_PORT (mặc định 587), SMTP_FROM, SMTP_USERNAME, SMTP_PASSWORD. Máy dev dùng Mailpit
// của `pnpm infra:up` (localhost:1025).
func loadMail(getenv Getenv) (Mail, error) {
	m := Mail{
		Host:     strings.TrimSpace(getenv("SMTP_HOST")),
		Port:     587,
		From:     strings.TrimSpace(getenv("SMTP_FROM")),
		Username: strings.TrimSpace(getenv("SMTP_USERNAME")),
		Password: getenv("SMTP_PASSWORD"),
	}
	if m.Host == "" {
		return Mail{}, nil
	}
	var errs []error
	if v := strings.TrimSpace(getenv("SMTP_PORT")); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("SMTP_PORT=%q: phải là số cổng 1–65535", v))
		} else {
			m.Port = p
		}
	}
	if a, err := mail.ParseAddress(m.From); err != nil || a.Name != "" && a.Address == "" {
		errs = append(errs, errors.New("SMTP_FROM: bắt buộc khi có SMTP_HOST, dạng \"Tên <dia-chi@ten-mien>\" hoặc dia-chi@ten-mien"))
	}
	if (m.Username == "") != (m.Password == "") {
		errs = append(errs, errors.New("SMTP_USERNAME và SMTP_PASSWORD: phải có cả hai hoặc bỏ trống cả hai"))
	}
	return m, errors.Join(errs...)
}

func loadAuth(getenv Getenv, env string) (Auth, error) {
	var errs []error
	a := Auth{AccessTTL: defaultAccessTTL, RefreshTTL: defaultRefreshTTL}

	// Không có mặc định ở môi trường nào: máy dev lấy từ .env ở gốc repo.
	secret := strings.TrimSpace(getenv("API_JWT_SECRET"))
	if len(secret) < minJWTSecretLen {
		errs = append(errs, fmt.Errorf("API_JWT_SECRET: bắt buộc, ít nhất %d ký tự (máy dev: nạp .env ở gốc repo)", minJWTSecretLen))
	} else if env == EnvProduction && isSampleJWTSecret(secret) {
		errs = append(errs, errors.New("API_JWT_SECRET: không dùng khóa mẫu dev-only khi APP_ENV=production, sinh khóa ngẫu nhiên"))
	} else {
		a.JWTSecret = []byte(secret)
	}

	if v := strings.TrimSpace(getenv("API_ACCESS_TOKEN_TTL_SECONDS")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 60 || n > 3600 {
			errs = append(errs, fmt.Errorf("API_ACCESS_TOKEN_TTL_SECONDS=%q: phải là số giây 60–3600", v))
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

// isSampleJWTSecret nhận ra khóa mẫu công khai của .env.example (hoặc khóa bắt đầu bằng "dev-only").
func isSampleJWTSecret(secret string) bool {
	return secret == envExampleJWTKey || strings.HasPrefix(strings.ToLower(secret), devOnlySecretPrefix)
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
