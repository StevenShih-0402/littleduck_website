// backend/internal/pkg/ratelimit/ratelimit_test.go
// 固定視窗計數器單元測試：邊界、視窗恢復、key 獨立、過期清除、併發

package ratelimit

import (
	"sync"
	"testing"
	"time"
)

// fakeClock 可手動前進的時鐘
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newClock() *fakeClock { return &fakeClock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)} }

func TestAllow_ExactlyAtLimitIsAllowed(t *testing.T) {
	clk := newClock()
	l := New(3, time.Minute, clk.now)

	for i := 1; i <= 3; i++ {
		if ok, _ := l.Allow("ip"); !ok {
			t.Fatalf("第 %d 次應允許（上限 3）", i)
		}
	}
}

func TestAllow_OverLimitDeniedWithRetryAfter(t *testing.T) {
	clk := newClock()
	l := New(2, 10*time.Minute, clk.now)
	l.Allow("ip")
	l.Allow("ip")
	clk.advance(4 * time.Minute)

	ok, retry := l.Allow("ip")

	if ok {
		t.Fatal("第 3 次應被拒絕")
	}
	if retry != 6*time.Minute {
		t.Errorf("retryAfter = %v, want 6m（視窗剩餘時間）", retry)
	}
}

func TestAllow_DeniedRequestsDoNotExtendWindow(t *testing.T) {
	clk := newClock()
	l := New(1, time.Minute, clk.now)
	l.Allow("ip")
	clk.advance(30 * time.Second)
	l.Allow("ip") // 被拒絕
	clk.advance(31 * time.Second)

	if ok, _ := l.Allow("ip"); !ok {
		t.Error("視窗自第一次請求起算，過後應恢復")
	}
}

func TestAllow_RecoversAfterWindowBoundary(t *testing.T) {
	clk := newClock()
	l := New(1, time.Minute, clk.now)
	l.Allow("ip")

	clk.advance(time.Minute - time.Nanosecond)
	if ok, _ := l.Allow("ip"); ok {
		t.Error("視窗結束前一刻仍應拒絕")
	}
	clk.advance(time.Nanosecond)
	if ok, _ := l.Allow("ip"); !ok {
		t.Error("剛好滿一個視窗應恢復")
	}
}

func TestAllow_KeysAreIndependent(t *testing.T) {
	clk := newClock()
	l := New(1, time.Minute, clk.now)
	l.Allow("a")

	if ok, _ := l.Allow("a"); ok {
		t.Error("a 第 2 次應拒絕")
	}
	if ok, _ := l.Allow("b"); !ok {
		t.Error("b 不受 a 影響")
	}
}

func TestAllow_ExpiredKeysAreSwept(t *testing.T) {
	clk := newClock()
	l := New(5, time.Minute, clk.now)
	for _, k := range []string{"a", "b", "c"} {
		l.Allow(k)
	}
	if l.size() != 3 {
		t.Fatalf("size = %d, want 3", l.size())
	}

	clk.advance(2 * time.Minute)
	l.Allow("d")

	if l.size() != 1 {
		t.Errorf("過期 key 應被清除，size = %d, want 1", l.size())
	}
}

func TestAllow_SweepKeepsActiveKeys(t *testing.T) {
	clk := newClock()
	l := New(5, time.Minute, clk.now)
	l.Allow("old")
	clk.advance(50 * time.Second)
	l.Allow("fresh")
	clk.advance(20 * time.Second) // old 已過期，fresh 還在視窗內，且已超過一個視窗未清除

	l.Allow("trigger")

	if l.size() != 2 {
		t.Errorf("size = %d, want 2（fresh、trigger）", l.size())
	}
}

func TestAllow_ConcurrentCallsNeverExceedLimit(t *testing.T) {
	clk := newClock()
	l := New(10, time.Minute, clk.now)
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, _ := l.Allow("ip"); ok {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()

	if allowed != 10 {
		t.Errorf("allowed = %d, want 10", allowed)
	}
}

func TestNew_NilClockUsesRealTime(t *testing.T) {
	l := New(1, time.Minute, nil)

	if ok, _ := l.Allow("x"); !ok {
		t.Error("首次請求應允許")
	}
}

func TestAllow_NonPositiveLimitDeniesEverything(t *testing.T) {
	l := New(0, time.Minute, newClock().now)

	ok, retry := l.Allow("ip")

	if ok || retry != time.Minute {
		t.Errorf("ok=%v retry=%v, want false / 1m", ok, retry)
	}
}
