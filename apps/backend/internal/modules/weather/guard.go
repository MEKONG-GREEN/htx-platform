package weather

import (
	"context"
	"errors"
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

// fetchGuard gom các lần gọi nguồn cùng khóa đang chạy đồng thời thành một, và sau lần lỗi thì không gọi lại khóa đó
// trong FailureBackoff. Bộ nhớ có giới hạn: lần gọi xong thì bỏ khỏi inflight, khóa hết hạn chờ thì bị dọn.
type fetchGuard struct {
	mu       sync.Mutex
	now      func() time.Time
	inflight map[string]*flight
	failed   map[string]time.Time // khóa → hết thời gian chờ
}

func newFetchGuard(now func() time.Time) *fetchGuard {
	return &fetchGuard{now: now, inflight: map[string]*flight{}, failed: map[string]time.Time{}}
}

// guarded gọi fetch qua g: đang chờ sau lỗi thì trả errBackoff, đã có lần gọi cùng khóa đang chạy thì chờ và dùng
// chung kết quả.
func guarded[T any](ctx context.Context, g *fetchGuard, key string, fetch func() (T, error)) (T, error) {
	var zero T
	v, err := g.do(ctx, key, func() (any, error) { return fetch() })
	if err != nil {
		return zero, err
	}
	t, ok := v.(T)
	if !ok {
		return zero, errFetchAborted
	}
	return t, nil
}

func (g *fetchGuard) do(ctx context.Context, key string, fetch func() (any, error)) (any, error) {
	g.mu.Lock()
	now := g.now()
	g.pruneLocked(now)
	if until, ok := g.failed[key]; ok && now.Before(until) {
		g.mu.Unlock()
		return nil, errBackoff
	}
	if f, ok := g.inflight[key]; ok {
		f.waiters++
		g.mu.Unlock()
		select {
		case <-f.done:
			return f.val, f.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	f := &flight{done: make(chan struct{}), err: errFetchAborted}
	g.inflight[key] = f
	g.mu.Unlock()

	defer g.finish(ctx, key, f)
	f.val, f.err = fetch()
	return f.val, f.err
}

// finish bỏ lần gọi khỏi inflight, ghi thời gian chờ nếu lỗi rồi báo cho các yêu cầu đang chờ. Yêu cầu dẫn đầu bị
// hủy (người dùng đóng app) thì không tính là nguồn lỗi.
func (g *fetchGuard) finish(ctx context.Context, key string, f *flight) {
	g.mu.Lock()
	delete(g.inflight, key)
	switch {
	case f.err == nil:
		delete(g.failed, key)
	case ctx.Err() == nil:
		g.failed[key] = g.now().Add(FailureBackoff)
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
