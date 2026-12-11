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
	failing := func() (MonthData, error) { calls.Add(1); return MonthData{}, upstream }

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
	want := MonthData{Source: "open-meteo"}
	got, err := guarded(ctx, g, "k", func() (MonthData, error) { calls.Add(1); return want, nil })
	if err != nil || got.Source != want.Source || calls.Load() != 3 {
		t.Fatalf("hết thời gian chờ phải gọi lại nguồn: %+v %v (%d lần)", got, err, calls.Load())
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(g.failed) != 0 || len(g.inflight) != 0 {
		t.Errorf("chưa dọn khóa: failed=%v inflight=%v", g.failed, g.inflight)
	}
}

func TestFetchGuardCanceledLeaderIsNotBackoff(t *testing.T) {
	g := newFetchGuard(time.Now)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := guarded(ctx, g, "k", func() (DayData, error) { return DayData{}, ctx.Err() }); !errors.Is(err, context.Canceled) {
		t.Fatalf("lỗi hủy: %v", err)
	}
	if _, err := guarded(context.Background(), g, "k", func() (DayData, error) { return DayData{}, nil }); err != nil {
		t.Fatalf("yêu cầu bị hủy không được tính là nguồn lỗi: %v", err)
	}
}

func TestFetchGuardDedupsConcurrentFetches(t *testing.T) {
	g := newFetchGuard(time.Now)
	const n = 8
	var calls atomic.Int32
	started, release := make(chan struct{}), make(chan struct{})
	fetch := func() (DayData, error) {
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
