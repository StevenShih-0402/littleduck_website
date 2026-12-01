// backend/internal/middleware/ratelimit.go
// RateLimit middleware：以用戶端 IP 套用限流器，超過上限回 429 RATE_LIMITED 並帶 Retry-After

package middleware

import (
	"math"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/pkg/ratelimit"
)

// RateLimit 依 c.ClientIP() 限流；每個端點應使用各自的 limiter，計數才不會互相影響
func RateLimit(limiter ratelimit.Limiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ok, retryAfter := limiter.Allow(c.ClientIP()); !ok {
			abortRateLimited(c, retryAfter)
			return
		}
		c.Next()
	}
}

// abortRateLimited 設定 Retry-After（秒，至少 1）並以統一錯誤格式回 429
func abortRateLimited(c *gin.Context, retryAfter time.Duration) {
	secs := int(math.Ceil(retryAfter.Seconds()))
	if secs < 1 {
		secs = 1
	}
	c.Header("Retry-After", strconv.Itoa(secs))
	_ = c.Error(apperror.RateLimited("請求過於頻繁，請稍後再試"))
	c.Abort()
}
