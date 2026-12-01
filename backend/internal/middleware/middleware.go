// backend/internal/middleware/middleware.go
// Gin middleware 集合：request logger、panic recovery、統一 error handler、CORS 白名單與安全標頭

package middleware

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/pkg/response"
)

// RequestLogger 記錄每個請求的 method、path、status、latency 與 client IP
func RequestLogger(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		c.Next()

		log.Info("request",
			zap.String("method", c.Request.Method),
			zap.String("path", c.Request.URL.Path),
			zap.Int("status", c.Writer.Status()),
			zap.Duration("latency", time.Since(start)),
			zap.String("client_ip", c.ClientIP()),
		)
	}
}

// Recovery 攔截 handler panic：記錄 stack trace 後回應 500，伺服器繼續服務
func Recovery(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.Error("panic recovered",
					zap.Any("panic", r),
					zap.String("path", c.Request.URL.Path),
					zap.Stack("stack"),
				)
				response.Error(c, apperror.New(
					apperror.CodeInternal, http.StatusInternalServerError, "internal server error",
				))
				c.Abort()
			}
		}()
		c.Next()
	}
}

// ErrorHandler 統一轉換 handler 掛入 c.Errors 的錯誤：
// AppError 依其狀態碼回應，未知錯誤一律 500 且不洩漏內部細節
func ErrorHandler(log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()

		if len(c.Errors) == 0 {
			return
		}

		err := c.Errors.Last().Err
		if appErr, ok := apperror.AsAppError(err); ok {
			if appErr.Err != nil {
				log.Error("app error", zap.String("code", appErr.Code), zap.Error(appErr.Err))
			}
			response.Error(c, appErr)
			return
		}

		log.Error("unhandled error", zap.Error(err))
		response.Error(c, apperror.New(
			apperror.CodeInternal, http.StatusInternalServerError, "internal server error",
		))
	}
}

// CORS 只對白名單內的 Origin 回傳 CORS 標頭（回該 Origin 本身並帶 Vary: Origin，不回 *）；
// OPTIONS 預檢一律 204；沒有 Origin 的請求（伺服器對伺服器、curl）照常處理
func CORS(allowedOrigins []string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = struct{}{}
	}
	return func(c *gin.Context) {
		c.Writer.Header().Add("Vary", "Origin")
		if origin := c.GetHeader("Origin"); origin != "" {
			if _, ok := allowed[origin]; ok {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Turnstile-Token")
			}
		}

		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// SecurityHeaders 對所有回應加安全標頭；/swagger/ 以外另加限制性 CSP（Swagger UI 需要載入腳本）
func SecurityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.Writer.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("Strict-Transport-Security", "max-age=31536000")
		if !strings.HasPrefix(c.Request.URL.Path, "/swagger/") {
			h.Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		}
		c.Next()
	}
}
