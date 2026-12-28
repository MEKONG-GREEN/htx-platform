package weather

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"
)

// FailureBackoff là thời gian không gọi lại nguồn thời tiết cho một khóa sau lần lấy lỗi (tránh dồn yêu cầu khi
// nguồn đang lỗi hoặc đã chặn vì quá hạn mức).
const FailureBackoff = time.Minute

// errBackoff là đang trong thời gian chờ sau lần lấy lỗi, chưa gọi lại nguồn.
var errBackoff = errors.New("weather: nguồn vừa lỗi, tạm chưa gọi lại")

// errFetchAborted là lần lấy dừng giữa chừng (panic) nên không có kết quả.
var errFetchAborted = errors.New("weather: lần lấy dừng giữa chừng")

// flight là một lần gọi nguồn đang chạy; các yêu cầu cùng khóa chờ done rồi dùng chung val, err.
type flight struct {
	done    chan struct{}
	val     any
	err     error
	waiters int // số yêu cầu đang chờ dùng chung kết quả
}

// fetchTimeout là tổng thời gian một lần lấy (một tháng có thể gọi hai API, mỗi lần tối đa openMeteoTimeout).
const fetchTimeout = 25 * time.Second

// Thời gian ngừng gọi nguồn cho mọi khóa sau khi bị báo quá hạn mức (HTTP 429), theo loại hạn mức.
const (
	rateLimitMinute  = time.Minute
	rateLimitDefault = 5 * time.Minute
	// rateLimitMax là chờ lâu nhất: hết hạn mức giờ, ngày thì cứ một giờ thử lại một lần.
	rateLimitMax = time.Hour
)

// fetchGuard gom các lần gọi nguồn cùng khóa đang chạy đồng thời thành một, và sau lần lỗi thì không gọi lại khóa đó
// trong FailureBackoff; nguồn báo quá hạn mức thì ngừng gọi mọi khóa tới blockedUntil. Lần lấy chạy riêng, không
// theo yêu cầu nào: người mở đầu tiên đóng app thì những người đang chờ vẫn nhận được kết quả. Bộ nhớ có giới hạn:
// lần gọi xong thì bỏ khỏi inflight, khóa hết hạn chờ thì bị dọn.
type fetchGuard struct {
	mu           sync.Mutex
	now          func() time.Time
	inflight     map[string]*flight
	failed       map[string]time.Time // khóa → hết thời gian chờ
	blockedUntil time.Time            // quá hạn mức: chưa gọi nguồn cho khóa nào
}

func newFetchGuard(now func() time.Time) *fetchGuard {
	return &fetchGuard{now: now, inflight: map[string]*flight{}, failed: map[string]time.Time{}}
}

// guarded gọi fetch qua g: đang chờ sau lỗi thì trả errBackoff, đã có lần gọi cùng khóa đang chạy thì chờ và dùng
// chung kết quả. ctx chỉ là thời gian yêu cầu này chịu chờ; fetch nhận ctx riêng, có hạn fetchTimeout.
func guarded[T any](ctx context.Context, g *fetchGuard, key string, fetch func(context.Context) (T, error)) (T, error) {
	var zero T
	v, err := g.do(ctx, key, func(ctx context.Context) (any, error) { return fetch(ctx) })
	if err != nil {
		return zero, err
	}
	t, ok := v.(T)
	if !ok {
		return zero, errFetchAborted
	}
	return t, nil
}

func (g *fetchGuard) do(ctx context.Context, key string, fetch func(context.Context) (any, error)) (any, error) {
	g.mu.Lock()
	f, ok := g.inflight[key]
	if ok {
		f.waiters++
	} else {
		now := g.now()
		g.pruneLocked(now)
		if _, failed := g.failed[key]; failed || now.Before(g.blockedUntil) {
			g.mu.Unlock()
			return nil, errBackoff
		}
		f = &flight{done: make(chan struct{}), err: errFetchAborted}
		g.inflight[key] = f
		go g.run(context.WithoutCancel(ctx), key, f, fetch)
	}
	g.mu.Unlock()

	select {
	case <-f.done:
		return f.val, f.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// run lấy số liệu cho một khóa rồi báo cho các yêu cầu đang chờ. Panic được chặn ở đây vì chạy ngoài request, không
// có middleware recovery nào đỡ.
func (g *fetchGuard) run(ctx context.Context, key string, f *flight, fetch func(context.Context) (any, error)) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	defer g.finish(key, f)
	defer func() {
		if p := recover(); p != nil {
			f.val, f.err = nil, fmt.Errorf("%w: %v", errFetchAborted, p)
		}
	}()
	f.val, f.err = fetch(ctx)
}

// finish bỏ lần gọi khỏi inflight, ghi thời gian chờ nếu lỗi rồi báo cho các yêu cầu đang chờ.
func (g *fetchGuard) finish(key string, f *flight) {
	g.mu.Lock()
	delete(g.inflight, key)
	if f.err != nil {
		now := g.now()
		g.failed[key] = now.Add(FailureBackoff)
		var se *StatusError
		if errors.As(f.err, &se) && se.StatusCode == http.StatusTooManyRequests {
			if until := now.Add(se.rateLimitWait()); until.After(g.blockedUntil) {
				g.blockedUntil = until
			}
		}
	}
	g.mu.Unlock()
	close(f.done)
}

// pruneLocked dọn các khóa đã hết thời gian chờ; gọi khi đang giữ mu.
func (g *fetchGuard) pruneLocked(now time.Time) {
	for k, until := range g.failed {
		if !now.Before(until) {
			delete(g.failed, k)
		}
	}
}
