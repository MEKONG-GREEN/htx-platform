package httpserver

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/ratelimit"
)

// Giới hạn mặc định theo IP cho endpoint không cần đăng nhập (H6). Mỗi đăng nhập, đặt lại mật khẩu chạy Argon2id
// (~19 MiB, vài chục ms) kể cả khi SĐT không tồn tại, nên phải chặn dội request. Giới hạn đủ rộng cho nhiều điện
// thoại chung một IP (NAT nhà mạng); dò mật khẩu một tài khoản đã có khóa 5 lần sai và giới hạn theo tài khoản
// ở module auth.
const (
	LoginPerIPPerMinute    = 20
	RefreshPerIPPerMinute  = 60
	PasswordPerIPPerMinute = 10
	PublicPerIPPerMinute   = 60
)

// RateLimit giới hạn số request mỗi IP client cho các route có mẫu đường dẫn (c.FullPath()) bắt đầu bằng
// RoutePrefix. Mỗi RateLimit đếm riêng.
type RateLimit struct {
	RoutePrefix string
	Limit       int
	Window      time.Duration
}

// DefaultRateLimits là giới hạn API dùng khi chạy thật (cmd/api).
func DefaultRateLimits() []RateLimit {
	return []RateLimit{
		{RoutePrefix: "/v1/auth/login", Limit: LoginPerIPPerMinute, Window: time.Minute},
		{RoutePrefix: "/v1/auth/refresh", Limit: RefreshPerIPPerMinute, Window: time.Minute},
		{RoutePrefix: "/v1/auth/password/forgot", Limit: PasswordPerIPPerMinute, Window: time.Minute},
		{RoutePrefix: "/v1/auth/password/verify-otp", Limit: PasswordPerIPPerMinute, Window: time.Minute},
		{RoutePrefix: "/v1/auth/password/reset", Limit: PasswordPerIPPerMinute, Window: time.Minute},
		// Trang truy xuất QR (/v1/public/trace) và link hợp đồng gửi bên mua (/v1/public/contract-links).
		{RoutePrefix: "/v1/public/", Limit: PublicPerIPPerMinute, Window: time.Minute},
	}
}

type ipRule struct {
	prefix  string
	limiter *ratelimit.Limiter
}

// rateLimitByIP chặn request vượt giới hạn của luật đầu tiên khớp route. IP lấy từ c.ClientIP(): chỉ tin
// X-Forwarded-For khi request đến từ proxy khai trong API_TRUSTED_PROXIES.
func rateLimitByIP(limits []RateLimit) gin.HandlerFunc {
	rules := make([]ipRule, 0, len(limits))
	for _, l := range limits {
		rules = append(rules, ipRule{prefix: l.RoutePrefix, limiter: ratelimit.New(l.Limit, l.Window)})
	}
	return func(c *gin.Context) {
		route := c.FullPath()
		for _, r := range rules {
			if route == "" || !strings.HasPrefix(route, r.prefix) {
				continue
			}
			if ok, retry := r.limiter.Allow(c.ClientIP()); !ok {
				TooManyRequests(c, retry)
				return
			}
			break
		}
		c.Next()
	}
}

// TooManyRequests trả 429 RATE_LIMITED kèm Retry-After (giây, làm tròn lên) và dừng chuỗi handler.
func TooManyRequests(c *gin.Context, retryAfter time.Duration) {
	c.Header(retryAfterHeader, retryAfterSeconds(retryAfter))
	_ = c.Error(apperr.New(shared.CodeRateLimited))
	c.Abort()
}

const retryAfterHeader = "Retry-After"

// defaultRetryAfter dùng khi lỗi RATE_LIMITED đến từ nghiệp vụ không biết thời gian chờ (ví dụ máy đang quá tải
// băm mật khẩu).
const defaultRetryAfter = 5 * time.Second

func retryAfterSeconds(d time.Duration) string {
	return strconv.Itoa(max(1, int(math.Ceil(d.Seconds()))))
}
