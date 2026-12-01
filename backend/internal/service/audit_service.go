// backend/internal/service/audit_service.go
// Audit service：把請求結果整理成稽核紀錄（結果對應、欄位截斷）後寫入

package service

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"littleduck-backend/internal/model"
	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/repository"
)

// 稽核欄位長度上限（字元），與 model.AuditLog 的欄位大小一致
const (
	auditActorMax     = 64
	auditActionMax    = 64
	auditTargetMax    = 128
	auditIPMax        = 64
	auditUserAgentMax = 512
)

// AuditEntry 一筆待記錄的稽核事件；MUST NOT 放密碼、JWT、Turnstile token 或請求內文
type AuditEntry struct {
	Actor      string
	Action     string
	Target     string
	StatusCode int
	IP         string
	UserAgent  string
}

// AuditRecorder 只暴露「記錄一筆稽核」，供 middleware 注入
type AuditRecorder interface {
	// Record 寫入稽核紀錄；失敗回傳錯誤，由呼叫端決定是否只寫日誌
	Record(entry AuditEntry) error
}

// AuditService 稽核業務邏輯介面
type AuditService interface {
	AuditRecorder
}

// auditService AuditService 實作
type auditService struct {
	repo repository.AuditRepository
}

// NewAuditService 建立 AuditService
func NewAuditService(repo repository.AuditRepository) AuditService {
	return &auditService{repo: repo}
}

// Record 對應結果（2xx success、429 blocked、其他 failure）、截斷欄位後寫入
func (s *auditService) Record(entry AuditEntry) error {
	row := &model.AuditLog{
		Actor:      truncateRunes(entry.Actor, auditActorMax),
		Action:     truncateRunes(entry.Action, auditActionMax),
		Target:     truncateRunes(entry.Target, auditTargetMax),
		Result:     auditResult(entry.StatusCode),
		StatusCode: entry.StatusCode,
		IP:         truncateRunes(entry.IP, auditIPMax),
		UserAgent:  truncateRunes(entry.UserAgent, auditUserAgentMax),
	}
	if err := s.repo.Create(row); err != nil {
		return apperror.Internal(err, "寫入稽核紀錄失敗")
	}
	return nil
}

// auditResult 狀態碼對應結果
func auditResult(status int) string {
	switch {
	case status >= 200 && status < 300:
		return model.AuditResultSuccess
	case status == http.StatusTooManyRequests:
		return model.AuditResultBlocked
	default:
		return model.AuditResultFailure
	}
}

// truncateRunes 先清成合法 UTF-8（移除 NUL，PostgreSQL 不接受），再以字元為單位截斷，
// 不會在多位元組字元中間切斷
func truncateRunes(s string, max int) string {
	s = strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return string(r[:max])
}
