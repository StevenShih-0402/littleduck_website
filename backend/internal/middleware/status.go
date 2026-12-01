// backend/internal/middleware/status.go
// finalStatus：在 c.Next() 之後推算請求最終的 HTTP 狀態碼（稽核與登入封鎖共用）

package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"littleduck-backend/internal/pkg/apperror"
)

// finalStatus 回傳請求最終的狀態碼。
// 錯誤回應由外層 ErrorHandler 在 c.Next() 之後才寫出，內層 middleware 此時讀 c.Writer.Status()
// 只會拿到預設的 200，所以：已寫出回應就用實際狀態；否則依最後一個 c.Errors 推算
// （AppError 取其 Status，其他錯誤視為 500）；兩者都沒有時用 c.Writer.Status()。
func finalStatus(c *gin.Context) int {
	if c.Writer.Written() {
		return c.Writer.Status()
	}
	if len(c.Errors) > 0 {
		if appErr, ok := apperror.AsAppError(c.Errors.Last().Err); ok {
			return appErr.Status
		}
		return http.StatusInternalServerError
	}
	return c.Writer.Status()
}
