// Package ratelimit giới hạn số lần gọi theo khóa (IP, SĐT...) trong bộ nhớ của một tiến trình API.
//
// Thuật toán GCRA (tương đương token bucket): mỗi khóa được tối đa limit lượt liền nhau, sau đó hồi một lượt mỗi
// window/limit. Mỗi khóa chỉ giữ một mốc thời gian; khóa đã hồi đầy lượt bị dọn định kỳ để bộ nhớ không tăng mãi.
// Chạy nhiều tiến trình API thì mỗi tiến trình đếm riêng (giới hạn thực tế nhân theo số tiến trình).
package ratelimit

import (
	"fmt"
	"sync"
	"time"
)

// Limiter giới hạn số lần gọi theo khóa; dùng được từ nhiều goroutine.
type Limiter struct {
	limit    int
	window   time.Duration
	interval time.Duration
	now      func() time.Time

	mu sync.Mutex
	// tat (theoretical arrival time) của từng khóa: lượt kế tiếp hợp lệ khi tat+interval-now <= window.
	tat       map[string]time.Time
	lastSweep time.Time
}

// Option chỉnh Limiter khi tạo.
type Option func(*Limiter)

// WithClock thay nguồn thời gian (test truyền đồng hồ giả).
func WithClock(now func() time.Time) Option {
	return func(l *Limiter) { l.now = now }
}

// New tạo Limiter cho phép limit lượt mỗi window cho mỗi khóa. limit < 1 hoặc window quá nhỏ là lỗi lập trình:
// panic ngay lúc khởi động.
func New(limit int, window time.Duration, opts ...Option) *Limiter {
	if limit < 1 || window < time.Duration(limit) {
		panic(fmt.Sprintf("ratelimit: chính sách không hợp lệ (%d lượt / %v)", limit, window))
	}
	l := &Limiter{
		limit:    limit,
		window:   window,
		interval: window / time.Duration(limit),
		now:      time.Now,
		tat:      map[string]time.Time{},
	}
	for _, o := range opts {
		o(l)
	}
	l.lastSweep = l.now()
	return l
}

// Allow trừ một lượt của key. Hết lượt thì trả ok = false và thời gian chờ tới khi có lượt mới.
func (l *Limiter) Allow(key string) (ok bool, retryAfter time.Duration) {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sweep(now)

	tat, found := l.tat[key]
	if !found || tat.Before(now) {
		tat = now
	}
	next := tat.Add(l.interval)
	if wait := next.Sub(now) - l.window; wait > 0 {
		return false, wait
	}
	l.tat[key] = next
	return true, 0
}

// sweep xóa khóa đã hồi đầy lượt (tat <= now), mỗi window một lần. Gọi khi đang giữ mu.
func (l *Limiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < l.window {
		return
	}
	for k, tat := range l.tat {
		if !tat.After(now) {
			delete(l.tat, k)
		}
	}
	l.lastSweep = now
}

// size trả số khóa đang theo dõi (cho test).
func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.tat)
}
