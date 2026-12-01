// backend/internal/pkg/ratelimit/ratelimit.go
// 記憶體內固定視窗限流計數器：以 key（用戶端 IP）計算「視窗內第幾次」，重啟後歸零

package ratelimit

import (
	"sync"
	"time"
)

// Limiter 限流器介面；之後要換成 Redis 等共享實作時只改實作
type Limiter interface {
	// Allow 登記 key 的一次請求；超過上限回 false 與需等待的時間（視窗剩餘時間）
	Allow(key string) (ok bool, retryAfter time.Duration)
}

// window 單一 key 的視窗起點與已用次數
type window struct {
	start time.Time
	count int
}

// FixedWindow 固定視窗計數器：每個 key 自第一次請求起算一個視窗，視窗內最多 limit 次
type FixedWindow struct {
	limit  int
	span   time.Duration
	now    func() time.Time
	mu     sync.Mutex
	hits   map[string]*window
	swept  time.Time // 上一次清除過期 key 的時間
	inited bool
}

// New 建立固定視窗計數器；now 為 nil 時使用 time.Now（測試可注入）
func New(limit int, span time.Duration, now func() time.Time) *FixedWindow {
	if now == nil {
		now = time.Now
	}
	return &FixedWindow{limit: limit, span: span, now: now, hits: make(map[string]*window)}
}

// Allow 實作 Limiter
func (f *FixedWindow) Allow(key string) (bool, time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()

	now := f.now()
	f.sweep(now)

	w, ok := f.hits[key]
	if !ok || !now.Before(w.start.Add(f.span)) {
		if f.limit < 1 {
			return false, f.span
		}
		f.hits[key] = &window{start: now, count: 1}
		return true, 0
	}
	if w.count >= f.limit {
		return false, w.start.Add(f.span).Sub(now)
	}
	w.count++
	return true, 0
}

// sweep 每過一個視窗清除已過期的 key，避免記憶體無限成長（呼叫時需持有鎖）
func (f *FixedWindow) sweep(now time.Time) {
	if !f.inited {
		f.inited = true
		f.swept = now
		return
	}
	if now.Sub(f.swept) < f.span {
		return
	}
	for k, w := range f.hits {
		if !now.Before(w.start.Add(f.span)) {
			delete(f.hits, k)
		}
	}
	f.swept = now
}

// size 目前保存的 key 數（測試用）
func (f *FixedWindow) size() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.hits)
}
