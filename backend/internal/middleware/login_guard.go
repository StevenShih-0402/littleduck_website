// backend/internal/middleware/login_guard.go
// LoginGuard middleware：後台登入暴力破解防護，以用戶端 IP 計算 401 失敗次數，達門檻後封鎖一段時間

package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

// 登入防護預設值：15 分鐘內 5 次失敗就封鎖 15 分鐘
const (
	LoginGuardMaxFailures = 5
	LoginGuardWindow      = 15 * time.Minute
	LoginGuardBlock       = 15 * time.Minute
)

// failState 單一 IP 的失敗紀錄
type failState struct {
	first        time.Time // 本輪第一次失敗的時間
	count        int
	blockedUntil time.Time // 零值代表未封鎖
}

// LoginGuard 建立登入失敗封鎖 middleware。
// 封鎖期間回 429 RATE_LIMITED 且不執行後續 handler（不比對帳密）；
// 只有最終狀態為 401 的請求算一次失敗（400、403 Turnstile 不算）；2xx 清除該 IP 的紀錄。
// now 為 nil 時使用 time.Now（測試可注入）。
func LoginGuard(maxFailures int, window, block time.Duration, now func() time.Time) gin.HandlerFunc {
	if now == nil {
		now = time.Now
	}
	var (
		mu     sync.Mutex
		states = make(map[string]*failState)
		swept  = now()
	)

	// sweep 清除已無作用的紀錄（視窗已過且未封鎖），需持有鎖
	sweep := func(t time.Time) {
		if t.Sub(swept) < window {
			return
		}
		for ip, s := range states {
			if !t.Before(s.blockedUntil) && !t.Before(s.first.Add(window)) {
				delete(states, ip)
			}
		}
		swept = t
	}

	return func(c *gin.Context) {
		ip := c.ClientIP()

		mu.Lock()
		t := now()
		sweep(t)
		if s, ok := states[ip]; ok && t.Before(s.blockedUntil) {
			retry := s.blockedUntil.Sub(t)
			mu.Unlock()
			abortRateLimited(c, retry)
			return
		}
		mu.Unlock()

		c.Next()

		status := finalStatus(c)
		mu.Lock()
		defer mu.Unlock()
		t = now()
		switch {
		case status == http.StatusUnauthorized:
			s, ok := states[ip]
			if !ok || !t.Before(s.first.Add(window)) {
				s = &failState{first: t}
				states[ip] = s
			}
			s.count++
			if s.count >= maxFailures {
				s.blockedUntil = t.Add(block)
				s.count = 0
				s.first = t
			}
		case status >= 200 && status < 300:
			delete(states, ip)
		}
	}
}
