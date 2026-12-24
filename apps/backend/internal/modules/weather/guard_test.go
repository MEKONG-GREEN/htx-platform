package weather

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeClock là đồng hồ chỉnh tay cho test.
type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func TestFetchGuardBackoffAfterFailure(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)}
	g := newFetchGuard(clock.now)
	ctx := context.Background()
	var calls atomic.Int32
	upstream := errors.New("Open-Meteo trả HTTP 429")
	failing := func(context.Context) (ForecastData, error) { calls.Add(1); return ForecastData{}, upstream }

	if _, err := guarded(ctx, g, "k", failing); !errors.Is(err, upstream) {
		t.Fatalf("lần đầu phải trả lỗi của nguồn: %v", err)
	}
	clock.add(FailureBackoff - time.Second)
	if _, err := guarded(ctx, g, "k", failing); !errors.Is(err, errBackoff) {
		t.Fatalf("trong thời gian chờ phải trả errBackoff: %v", err)
	}
	if n := calls.Load(); n != 1 {
		t.Fatalf("trong thời gian chờ không được gọi nguồn: %d lần", n)
	}
	// Khóa khác không bị ảnh hưởng.
	if _, err := guarded(ctx, g, "k2", failing); !errors.Is(err, upstream) {
		t.Fatalf("khóa khác vẫn gọi nguồn: %v", err)
	}

	clock.add(2 * FailureBackoff)
	want := ForecastData{Source: "open-meteo"}
	got, err := guarded(ctx, g, "k", func(context.Context) (ForecastData, error) { calls.Add(1); return want, nil })
	if err != nil || got.Source != want.Source || calls.Load() != 3 {
		t.Fatalf("hết thời gian chờ phải gọi lại nguồn: %+v %v (%d lần)", got, err, calls.Load())
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.failed) != 0 || len(g.inflight) != 0 {
		t.Errorf("chưa dọn khóa: failed=%v inflight=%v", g.failed, g.inflight)
	}
}

// Người mở đầu tiên đóng app: lần lấy vẫn chạy tiếp, người đang chờ cùng số liệu nhận được kết quả.
func TestFetchGuardCanceledLeaderKeepsWaiters(t *testing.T) {
	g := newFetchGuard(time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	started, release := make(chan struct{}), make(chan struct{})
	fetch := func(ctx context.Context) (DayData, error) {
		close(started)
		<-release
		return DayData{Summary: "Mưa rào"}, ctx.Err()
	}
	leader, waiter := make(chan error, 1), make(chan error, 1)
	go func() { _, err := guarded(ctx, g, "k", fetch); leader <- err }()
	<-started
	go func() {
		d, err := guarded(context.Background(), g, "k", fetch)
		if err == nil && d.Summary != "Mưa rào" {
			err = errors.New("sai kết quả")
		}
		waiter <- err
	}()
	waitFor(t, func() bool { g.mu.Lock(); defer g.mu.Unlock(); return g.inflight["k"].waiters == 1 })
	cancel()
	if err := <-leader; !errors.Is(err, context.Canceled) {
		t.Fatalf("người đóng app phải thoát ngay: %v", err)
	}
	close(release)
	if err := <-waiter; err != nil {
		t.Fatalf("người đang chờ phải nhận được kết quả: %v", err)
	}
}

func TestFetchGuardRecoversPanic(t *testing.T) {
	g := newFetchGuard(time.Now)
	_, err := guarded(context.Background(), g, "k", func(context.Context) (DayData, error) { panic("lỗi thử") })
	if !errors.Is(err, errFetchAborted) {
		t.Fatalf("panic phải thành lỗi: %v", err)
	}
}

// Quá hạn mức thì ngừng gọi nguồn cho mọi khóa, lâu theo loại hạn mức.
func TestFetchGuardRateLimitBlocksAllKeys(t *testing.T) {
	for _, c := range []struct {
		err  *StatusError
		want time.Duration
	}{
		{&StatusError{StatusCode: 429, Reason: "Minutely API request limit exceeded. Please try again in one minute."}, time.Minute},
		{&StatusError{StatusCode: 429, Reason: "Daily API request limit exceeded. Please try again tomorrow."}, time.Hour},
		{&StatusError{StatusCode: 429}, 5 * time.Minute},
		{&StatusError{StatusCode: 429, RetryAfter: 10 * time.Minute}, 10 * time.Minute},
		{&StatusError{StatusCode: 502}, 0},
	} {
		clock := &fakeClock{t: time.Date(2026, 12, 9, 1, 0, 0, 0, time.UTC)}
		g := newFetchGuard(clock.now)
		ctx := context.Background()
		_, _ = guarded(ctx, g, "a", func(context.Context) (DayData, error) { return DayData{}, c.err })
		ok := func(context.Context) (DayData, error) { return DayData{}, nil }
		if c.want > 0 {
			clock.add(c.want - time.Second)
			if _, err := guarded(ctx, g, "b", ok); !errors.Is(err, errBackoff) {
				t.Errorf("%v: khóa khác phải ngừng gọi: %v", c.err, err)
			}
			clock.add(time.Second)
		}
		if _, err := guarded(ctx, g, "b", ok); err != nil {
			t.Errorf("%v: hết thời gian chờ phải gọi lại: %v", c.err, err)
		}
	}
}

func TestFetchGuardDedupsConcurrentFetches(t *testing.T) {
	g := newFetchGuard(time.Now)
	const n = 8
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	fetch := func(context.Context) (DayData, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return DayData{Summary: "Mưa rào"}, nil
	}

	var wg sync.WaitGroup
	results := make(chan error, n)
	run := func() {
		defer wg.Done()
		d, err := guarded(context.Background(), g, "htx|day:2026-12-09", fetch)
		if err == nil && d.Summary != "Mưa rào" {
			err = errors.New("sai kết quả: " + d.Summary)
		}
		results <- err
	}
	wg.Add(1)
	go run()
	<-started
	for range n - 1 {
		wg.Add(1)
		go run()
	}
	waitFor(t, func() bool {
		g.mu.Lock()
		defer g.mu.Unlock()
		f := g.inflight["htx|day:2026-12-09"]
		return f != nil && f.waiters == n-1
	})
	close(release)
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Error(err)
		}
	}
	if c := calls.Load(); c != 1 {
		t.Errorf("%d yêu cầu đồng thời phải gọi nguồn 1 lần, gọi %d lần", n, c)
	}
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal("hết giờ chờ")
		}
		time.Sleep(time.Millisecond)
	}
}
