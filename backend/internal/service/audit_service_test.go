// backend/internal/service/audit_service_test.go
// audit service 單元測試：結果對應、欄位截斷、多位元組字元截斷不產生非法 UTF-8、寫入失敗回錯誤

package service

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	"littleduck-backend/internal/model"
	"littleduck-backend/internal/pkg/apperror"
)

// mockAuditRepo 測試用 AuditRepository
type mockAuditRepo struct {
	rows []model.AuditLog
	err  error
}

func (m *mockAuditRepo) Create(e *model.AuditLog) error {
	if m.err != nil {
		return m.err
	}
	m.rows = append(m.rows, *e)
	return nil
}

func TestAuditRecord_ResultMapping(t *testing.T) {
	cases := []struct {
		status int
		want   string
	}{
		{200, "success"}, {201, "success"}, {204, "success"}, {299, "success"},
		{429, "blocked"},
		{199, "failure"}, {300, "failure"}, {400, "failure"}, {401, "failure"}, {403, "failure"}, {500, "failure"}, {503, "failure"},
	}
	for _, tc := range cases {
		repo := &mockAuditRepo{}
		svc := NewAuditService(repo)

		if err := svc.Record(AuditEntry{Action: "x", StatusCode: tc.status}); err != nil {
			t.Fatalf("status %d 應成功: %v", tc.status, err)
		}

		if got := repo.rows[0].Result; got != tc.want {
			t.Errorf("status %d result = %q, want %q", tc.status, got, tc.want)
		}
		if repo.rows[0].StatusCode != tc.status {
			t.Errorf("應保存狀態碼 %d", tc.status)
		}
	}
}

func TestAuditRecord_CopiesFieldsUnderLimit(t *testing.T) {
	repo := &mockAuditRepo{}
	svc := NewAuditService(repo)

	_ = svc.Record(AuditEntry{Actor: "admin", Action: "article.update", Target: "a1", StatusCode: 200, IP: "203.0.113.7", UserAgent: "UA/1.0"})

	got := repo.rows[0]
	if got.Actor != "admin" || got.Action != "article.update" || got.Target != "a1" || got.IP != "203.0.113.7" || got.UserAgent != "UA/1.0" {
		t.Errorf("欄位應原樣保存: %+v", got)
	}
}

func TestAuditRecord_TruncatesToLimits(t *testing.T) {
	repo := &mockAuditRepo{}
	svc := NewAuditService(repo)

	_ = svc.Record(AuditEntry{
		Actor:     strings.Repeat("a", 100),
		Action:    strings.Repeat("b", 100),
		Target:    strings.Repeat("c", 200),
		IP:        strings.Repeat("d", 100),
		UserAgent: strings.Repeat("e", 1000),
	})

	got := repo.rows[0]
	for name, c := range map[string]struct {
		v    string
		want int
	}{
		"actor": {got.Actor, 64}, "action": {got.Action, 64}, "target": {got.Target, 128},
		"ip": {got.IP, 64}, "user_agent": {got.UserAgent, 512},
	} {
		if n := utf8.RuneCountInString(c.v); n != c.want {
			t.Errorf("%s 長度 = %d, want %d", name, n, c.want)
		}
	}
}

func TestAuditRecord_ExactlyAtLimitNotTruncated(t *testing.T) {
	repo := &mockAuditRepo{}
	svc := NewAuditService(repo)

	_ = svc.Record(AuditEntry{Actor: strings.Repeat("a", 64), UserAgent: strings.Repeat("u", 512)})

	if len(repo.rows[0].Actor) != 64 || len(repo.rows[0].UserAgent) != 512 {
		t.Error("剛好在上限不應被截斷")
	}
}

func TestAuditRecord_MultibyteTruncationKeepsValidUTF8(t *testing.T) {
	repo := &mockAuditRepo{}
	svc := NewAuditService(repo)

	_ = svc.Record(AuditEntry{
		Actor:     strings.Repeat("管", 70),
		Target:    strings.Repeat("😀", 200),
		UserAgent: strings.Repeat("é", 600),
	})

	got := repo.rows[0]
	for name, v := range map[string]string{"actor": got.Actor, "target": got.Target, "user_agent": got.UserAgent} {
		if !utf8.ValidString(v) {
			t.Errorf("%s 截斷後不是合法 UTF-8", name)
		}
	}
	if utf8.RuneCountInString(got.Actor) != 64 || utf8.RuneCountInString(got.Target) != 128 || utf8.RuneCountInString(got.UserAgent) != 512 {
		t.Errorf("應以字元計數截斷: %d %d %d", utf8.RuneCountInString(got.Actor), utf8.RuneCountInString(got.Target), utf8.RuneCountInString(got.UserAgent))
	}
}

func TestAuditRecord_SanitizesInvalidUTF8AndNUL(t *testing.T) {
	repo := &mockAuditRepo{}
	svc := NewAuditService(repo)

	_ = svc.Record(AuditEntry{Actor: "ad\x00min\xff", UserAgent: "ua\xc3\x28"})

	got := repo.rows[0]
	if !utf8.ValidString(got.Actor) || strings.ContainsRune(got.Actor, 0) || got.Actor != "admin" {
		t.Errorf("actor = %q", got.Actor)
	}
	if !utf8.ValidString(got.UserAgent) {
		t.Errorf("user_agent 應為合法 UTF-8: %q", got.UserAgent)
	}
}

func TestAuditRecord_RepoErrorReturns500AppError(t *testing.T) {
	svc := NewAuditService(&mockAuditRepo{err: errors.New("db down")})

	err := svc.Record(AuditEntry{Action: "x", StatusCode: 200})

	if appErr, ok := apperror.AsAppError(err); !ok || appErr.Status != http.StatusInternalServerError {
		t.Errorf("寫入失敗應回 500 AppError，得到 %v", err)
	}
}
