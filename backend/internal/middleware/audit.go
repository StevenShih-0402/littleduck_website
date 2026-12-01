// backend/internal/middleware/audit.go
// 稽核 middleware：Audit 記錄管理員群組的非 GET 請求，LoginAudit 記錄每一次登入嘗試。
// 紀錄只含操作者、動作、目標、結果、狀態碼、IP 與 User-Agent，不含密碼、JWT、Turnstile token 或請求內文。

package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"littleduck-backend/internal/service"
)

// ContextKeyAuditActor 由 controller 放入 gin.Context 的「嘗試登入的帳號」，LoginAudit 於請求結束後讀取
const ContextKeyAuditActor = "audit_actor"

// ActionLogin 登入嘗試的稽核動作
const ActionLogin = "auth.login"

// auditActions 「HTTP method + 路由樣板」對應的稽核動作；不在表內的寫入路由以 method + " " + 樣板命名
var auditActions = map[string]string{
	"POST /api/v1/articles":           "article.create",
	"PUT /api/v1/articles/:id":        "article.update",
	"DELETE /api/v1/articles/:id":     "article.delete",
	"PUT /api/v1/comments/:id/status": "comment.status",
	"PUT /api/v1/comments/:id/reply":  "comment.reply",
	"PUT /api/v1/settings":            "setting.update",
	"PUT /api/v1/features/:key":       "feature.update",
}

// auditAction 查動作名稱，查不到時用「method 樣板」
func auditAction(method, fullPath string) string {
	key := method + " " + fullPath
	if action, ok := auditActions[key]; ok {
		return action
	}
	return key
}

// Audit 記錄非 GET 請求（含權杖無效被拒的 401）。需排在 Auth 前面，才記得到被 Auth 擋下的嘗試。
// 寫入失敗只寫錯誤日誌，不改變回應；handler panic 時以 500 記錄後再把 panic 交回 Recovery。
func Audit(rec service.AuditRecorder, log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodGet {
			c.Next()
			return
		}
		defer recordOnPanic(c, rec, log, func() service.AuditEntry {
			return adminEntry(c, http.StatusInternalServerError)
		})
		c.Next()
		record(rec, log, adminEntry(c, finalStatus(c)))
	}
}

// LoginAudit 記錄每一次 POST /auth/login，不論成功、失敗、被限流或 Turnstile 擋下。
// 需排在登入路由最外層；操作者取自 controller 設定的 ContextKeyAuditActor（綁定前被擋下時為空字串）。
func LoginAudit(rec service.AuditRecorder, log *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		entry := func(status int) service.AuditEntry {
			return service.AuditEntry{
				Actor:      c.GetString(ContextKeyAuditActor),
				Action:     ActionLogin,
				StatusCode: status,
				IP:         c.ClientIP(),
				UserAgent:  c.Request.UserAgent(),
			}
		}
		defer recordOnPanic(c, rec, log, func() service.AuditEntry { return entry(http.StatusInternalServerError) })
		c.Next()
		record(rec, log, entry(finalStatus(c)))
	}
}

// adminEntry 組出管理員寫入請求的稽核事件
func adminEntry(c *gin.Context, status int) service.AuditEntry {
	actor, _ := c.Get(ContextKeyAdmin)
	actorName, _ := actor.(string)
	target := c.Param("id")
	if target == "" {
		target = c.Param("key")
	}
	return service.AuditEntry{
		Actor:      actorName,
		Action:     auditAction(c.Request.Method, c.FullPath()),
		Target:     target,
		StatusCode: status,
		IP:         c.ClientIP(),
		UserAgent:  c.Request.UserAgent(),
	}
}

// record 寫入稽核；失敗只記 zap 錯誤日誌（不含請求內容）
func record(rec service.AuditRecorder, log *zap.Logger, entry service.AuditEntry) {
	if err := rec.Record(entry); err != nil {
		log.Error("稽核紀錄寫入失敗",
			zap.String("action", entry.Action),
			zap.Int("status", entry.StatusCode),
			zap.Error(err),
		)
	}
}

// recordOnPanic 供 defer 使用：handler panic 時補記一筆 500 並把 panic 交回外層 Recovery
func recordOnPanic(_ *gin.Context, rec service.AuditRecorder, log *zap.Logger, build func() service.AuditEntry) {
	if r := recover(); r != nil {
		record(rec, log, build())
		panic(r)
	}
}
