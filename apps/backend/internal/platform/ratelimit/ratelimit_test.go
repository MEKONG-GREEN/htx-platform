package ratelimit

import (
	"sync"
	"testing"
	"time"
)

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *fakeClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

func newTestLimiter(limit int, window time.Duration) (*Limiter, *fakeClock) {
	clock := &fakeClock{t: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	return New(limit, window, WithClock(clock.now)), clock
}

func TestAllowsUpToLimitThenDenies(t *testing.T) {
	l, _ := newTestLimiter(3, time.Minute)
	for i := range 3 {
		if ok, _ := l.Allow("a"); !ok {
			t.Fatalf("lần %d bị chặn, muốn cho qua", i+1)
		}
	}
	ok, retry := l.Allow("a")
	if ok {
		t.Fatal("lần 4 được cho qua, muốn chặn")
	}
	// 3 lượt mỗi phút: hồi một lượt sau 20 giây.
	if retry != 20*time.Second {
		t.Errorf("retryAfter = %v, muốn 20s", retry)
	}
}

func TestKeysAreIndependent(t *testing.T) {
	l, _ := newTestLimiter(1, time.Minute)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("a lần 1 bị chặn")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Fatal("b bị chặn vì a")
	}
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("a lần 2 được cho qua")
	}
}

func TestRefillsOverTime(t *testing.T) {
	l, clock := newTestLimiter(2, time.Minute)
	l.Allow("a")
	l.Allow("a")
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("hết lượt mà vẫn cho qua")
	}
	clock.advance(29 * time.Second)
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("chưa đủ 30 giây đã hồi lượt")
	}
	clock.advance(time.Second)
	if ok, _ := l.Allow("a"); !ok {
		t.Fatal("đủ 30 giây mà chưa hồi lượt")
	}
	// Để lâu không vượt quá sức chứa: sau 10 phút vẫn chỉ có 2 lượt.
	clock.advance(10 * time.Minute)
	l.Allow("a")
	l.Allow("a")
	if ok, _ := l.Allow("a"); ok {
		t.Fatal("tích lượt quá sức chứa")
	}
}

func TestCleanupDropsIdleKeys(t *testing.T) {
	l, clock := newTestLimiter(2, time.Minute)
	l.Allow("a")
	l.Allow("b")
	if n := l.size(); n != 2 {
		t.Fatalf("size = %d, muốn 2", n)
	}
	// Sau một cửa sổ, khóa đã hồi đầy lượt bị dọn ở lần gọi kế tiếp.
	clock.advance(time.Minute)
	l.Allow("c")
	if n := l.size(); n != 1 {
		t.Fatalf("size sau dọn = %d, muốn 1 (chỉ còn c)", n)
	}
}

func TestCleanupKeepsKeysStillThrottled(t *testing.T) {
	l, clock := newTestLimiter(2, time.Minute)
	l.Allow("a")
	l.Allow("a")
	clock.advance(time.Minute - time.Second)
	l.Allow("b") // chưa tới hạn dọn
	clock.advance(2 * time.Second)
	l.Allow("c") // dọn: a đã hồi đầy, b chưa
	if n := l.size(); n != 2 {
		t.Fatalf("size = %d, muốn 2 (b và c)", n)
	}
}

func TestConcurrentAllowIsSafe(t *testing.T) {
	l, _ := newTestLimiter(50, time.Minute)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for range 200 {
		wg.Go(func() {
			if ok, _ := l.Allow("a"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if allowed != 50 {
		t.Errorf("cho qua %d, muốn đúng 50", allowed)
	}
}

func TestNewPanicsOnInvalidPolicy(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("limit 0 không panic")
		}
	}()
	New(0, time.Minute)
}
