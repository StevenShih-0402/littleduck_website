// backend/internal/middleware/turnstile.go
// Turnstile middleware：依功能開關 turnstile 與管理員預覽決定是否向 Cloudflare 驗證 X-Turnstile-Token

package middleware

import (
	"errors"

	"github.com/gin-gonic/gin"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/service"
	"littleduck-backend/internal/service/turnstile"
)

// TurnstileHeader 前台帶 token 的請求標頭
const TurnstileHeader = "X-Turnstile-Token"

// Turnstile 建立機器人驗證 middleware。判斷順序：
//  1. 讀取開關失敗 → 500（fail-closed，不放行）
//  2. 開關啟用：沒帶 token → 403 TURNSTILE_FAILED；帶了 → 驗證
//  3. 開關停用：有效管理員（ContextKeyAdmin）且帶 token → 驗證（預覽）；其他情況放行
//
// 驗證結果：通過放行；token 不通過 → 403 TURNSTILE_FAILED；secret 未設定、逾時、連線失敗 → 503
// TURNSTILE_UNAVAILABLE。需排在 OptionalAuth 之後才能辨識管理員；login 路由沒掛 OptionalAuth，
// 因此只依開關判斷。
func Turnstile(verifier turnstile.Verifier, features service.FeatureChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		enabled, err := features.IsEnabled(service.FeatureTurnstile)
		if err != nil {
			if _, ok := apperror.AsAppError(err); !ok {
				err = apperror.Internal(err, "取得功能開關失敗")
			}
			_ = c.Error(err)
			c.Abort()
			return
		}

		token := c.GetHeader(TurnstileHeader)
		_, isAdmin := c.Get(ContextKeyAdmin)

		if enabled {
			if token == "" {
				abortTurnstile(c, apperror.TurnstileFailed("請先完成機器人驗證"))
				return
			}
		} else if !(isAdmin && token != "") {
			c.Next()
			return
		}

		switch err := verifier.Verify(c.Request.Context(), token, c.ClientIP()); {
		case err == nil:
			c.Next()
		case errors.Is(err, turnstile.ErrRejected):
			abortTurnstile(c, apperror.TurnstileFailed("機器人驗證未通過，請重新驗證"))
		default:
			abortTurnstile(c, apperror.TurnstileUnavailable(err, "機器人驗證暫時無法使用，請稍後再試"))
		}
	}
}

// abortTurnstile 以統一錯誤格式回應並中止
func abortTurnstile(c *gin.Context, appErr *apperror.AppError) {
	_ = c.Error(appErr)
	c.Abort()
}
