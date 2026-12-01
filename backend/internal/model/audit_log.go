// backend/internal/model/audit_log.go
// AuditLog model：稽核紀錄（登入嘗試與管理員寫入）；只新增、不更新、不軟刪除（SDP-190）

package model

import "time"

// 稽核結果常數
const (
	AuditResultSuccess = "success" // 2xx
	AuditResultFailure = "failure" // 其他
	AuditResultBlocked = "blocked" // 429
)

// AuditLog 稽核紀錄 model
//
// 刻意不嵌 Base：沒有 updated_at、deleted_at。欄位不得保存密碼、JWT、Turnstile token、
// Authorization 標頭或請求內文。
type AuditLog struct {
	ID         uint      `gorm:"primaryKey" json:"id"`
	CreatedAt  time.Time `gorm:"index" json:"created_at"`
	Actor      string    `gorm:"size:64" json:"actor"`        // 操作者；登入為嘗試的帳號，可為空字串
	Action     string    `gorm:"size:64;index" json:"action"` // 動作，如 auth.login、article.update
	Target     string    `gorm:"size:128" json:"target"`      // 目標（路徑參數 id 或 key），可為空字串
	Result     string    `gorm:"size:16" json:"result"`       // success / failure / blocked
	StatusCode int       `json:"status_code"`
	IP         string    `gorm:"size:64" json:"ip"`
	UserAgent  string    `gorm:"size:512" json:"user_agent"`
}

func init() {
	Register(&AuditLog{})
}
