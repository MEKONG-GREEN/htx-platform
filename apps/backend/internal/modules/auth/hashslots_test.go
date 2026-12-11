package auth

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/gen/shared"
	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/apperr"
)

// H6: số lần băm mật khẩu chạy cùng lúc không vượt maxConcurrentHashes.
func TestVerifyPasswordBoundsConcurrentHashes(t *testing.T) {
	var running, peak atomic.Int32
	s := &service{
		hashSlots: make(chan struct{}, maxConcurrentHashes),
		verify: func(string, string) (bool, error) {
			n := running.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			running.Add(-1)
			return false, nil
		},
	}
	var wg sync.WaitGroup
	for range 4 * maxConcurrentHashes {
		wg.Go(func() {
			if _, err := s.verifyPassword(context.Background(), "h", "p"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if p := peak.Load(); p > maxConcurrentHashes {
		t.Errorf("băm cùng lúc %d, tối đa %d", p, maxConcurrentHashes)
	}
}

// Hết lượt băm mà client đã hủy thì trả RATE_LIMITED, không băm.
func TestVerifyPasswordReturnsRateLimitedWhenNoSlot(t *testing.T) {
	called := false
	s := &service{
		hashSlots: make(chan struct{}, 1),
		verify:    func(string, string) (bool, error) { called = true; return true, nil },
	}
	s.hashSlots <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.verifyPassword(ctx, "h", "p")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != shared.CodeRateLimited || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, muốn RATE_LIMITED bọc context.Canceled", err)
	}
	if called {
		t.Error("vẫn băm khi không có lượt")
	}
	if _, err := s.hashPassword(ctx, "p"); !errors.As(err, &ae) || ae.Code != shared.CodeRateLimited {
		t.Errorf("hashPassword err = %v", err)
	}
}

// M9: đăng nhập lấy lượt băm trước khi mở transaction; hết lượt thì trả RATE_LIMITED mà không mượn kết nối DB
// (repo không có pool: chạm tới DB là panic).
func TestCheckPasswordWaitsForHashSlotBeforeDB(t *testing.T) {
	s := &service{
		repo:      &repository{},
		hashSlots: make(chan struct{}, 1),
		now:       time.Now,
		verify:    func(string, string) (bool, error) { return true, nil },
	}
	s.hashSlots <- struct{}{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.checkPassword(ctx, uuid.Nil, "p")
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != shared.CodeRateLimited {
		t.Fatalf("err = %v, muốn RATE_LIMITED", err)
	}
	if len(s.hashSlots) != 1 {
		t.Errorf("lượt băm bị giữ hoặc trả thừa: %d", len(s.hashSlots))
	}
}
