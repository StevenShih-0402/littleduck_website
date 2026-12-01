// backend/internal/middleware/audit_test.go
// Audit 與 LoginAudit 單元測試：對照 specs/audit-log 的每個 Scenario

package middleware

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/service"
)

// recorderStub 收集稽核事件
type recorderStub struct {
	entries []service.AuditEntry
	err     error
}

func (r *recorderStub) Record(e service.AuditEntry) error {
	r.entries = append(r.entries, e)
	return r.err
}

// adminEngine 模擬 router 的管理員群組：Recovery、ErrorHandler → Audit → Auth → 各路由
func adminEngine(rec service.AuditRecorder, log *zap.Logger) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Recovery(log), ErrorHandler(log))
	g := r.Group("/api/v1")
	g.Use(Audit(rec, log), Auth(&stubAuthService{valid: "good", subject: "admin"}))
	ok := func(c *gin.Context) { c.Status(http.StatusOK) }
	g.GET("/admin/comments", ok)
	g.POST("/articles", func(c *gin.Context) { c.Status(http.StatusCreated) })
	g.PUT("/articles/:id", ok)
	g.DELETE("/articles/:id", ok)
	g.PUT("/comments/:id/status", ok)
	g.PUT("/comments/:id/reply", ok)
	g.PUT("/settings", ok)
	g.PUT("/features/:key", ok)
	g.POST("/works", ok)
	g.PUT("/boom/:id", func(c *gin.Context) { panic("boom") })
	g.PUT("/fail/:id", func(c *gin.Context) { _ = c.Error(apperror.NotFound("nope")) })
	return r
}

func doAdmin(r *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(`{"password":"hunter2"}`))
	req.RemoteAddr = "203.0.113.7:55"
	req.Header.Set("User-Agent", "TestAgent/1.0")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	r.ServeHTTP(rec, req)
	return rec
}

func TestAudit_RecordsFieldsForAdminWrite(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	doAdmin(r, http.MethodPut, "/api/v1/articles/a1", "good")

	if len(rec.entries) != 1 {
		t.Fatalf("應有 1 筆紀錄，得到 %d", len(rec.entries))
	}
	want := service.AuditEntry{
		Actor: "admin", Action: "article.update", Target: "a1", StatusCode: 200,
		IP: "203.0.113.7", UserAgent: "TestAgent/1.0",
	}
	if rec.entries[0] != want {
		t.Errorf("entry = %+v\nwant   %+v", rec.entries[0], want)
	}
}

func TestAudit_ActionNamingTable(t *testing.T) {
	cases := []struct {
		method, path, action, target string
	}{
		{http.MethodPost, "/api/v1/articles", "article.create", ""},
		{http.MethodPut, "/api/v1/articles/a1", "article.update", "a1"},
		{http.MethodDelete, "/api/v1/articles/a1", "article.delete", "a1"},
		{http.MethodPut, "/api/v1/comments/c9/status", "comment.status", "c9"},
		{http.MethodPut, "/api/v1/comments/c9/reply", "comment.reply", "c9"},
		{http.MethodPut, "/api/v1/settings", "setting.update", ""},
		{http.MethodPut, "/api/v1/features/turnstile", "feature.update", "turnstile"},
		{http.MethodPost, "/api/v1/works", "POST /api/v1/works", ""},
	}
	for _, tc := range cases {
		rec := &recorderStub{}
		r := adminEngine(rec, zap.NewNop())

		doAdmin(r, tc.method, tc.path, "good")

		if len(rec.entries) != 1 || rec.entries[0].Action != tc.action || rec.entries[0].Target != tc.target {
			t.Errorf("%s %s → %+v, want action=%q target=%q", tc.method, tc.path, rec.entries, tc.action, tc.target)
		}
	}
}

func TestAudit_CreatedStatusIsSuccessStatusCode(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	doAdmin(r, http.MethodPost, "/api/v1/articles", "good")

	if rec.entries[0].StatusCode != http.StatusCreated {
		t.Errorf("StatusCode = %d, want 201", rec.entries[0].StatusCode)
	}
}

func TestAudit_InvalidTokenIsRecordedAs401WithoutActor(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	resp := doAdmin(r, http.MethodPut, "/api/v1/settings", "expired")

	if resp.Code != http.StatusUnauthorized {
		t.Fatalf("回應應仍為 401，得到 %d", resp.Code)
	}
	if len(rec.entries) != 1 {
		t.Fatalf("應記錄 401 嘗試，得到 %d 筆", len(rec.entries))
	}
	got := rec.entries[0]
	if got.Action != "setting.update" || got.Actor != "" || got.StatusCode != http.StatusUnauthorized {
		t.Errorf("entry = %+v", got)
	}
}

func TestAudit_MissingTokenIsRecorded(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	doAdmin(r, http.MethodDelete, "/api/v1/articles/a1", "")

	if len(rec.entries) != 1 || rec.entries[0].StatusCode != http.StatusUnauthorized || rec.entries[0].Target != "a1" {
		t.Errorf("entries = %+v", rec.entries)
	}
}

func TestAudit_GETIsNotRecorded(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	resp := doAdmin(r, http.MethodGet, "/api/v1/admin/comments", "good")

	if resp.Code != http.StatusOK || len(rec.entries) != 0 {
		t.Errorf("GET 不應記錄：status=%d entries=%d", resp.Code, len(rec.entries))
	}
}

func TestAudit_HandlerErrorStatusIsRecorded(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	doAdmin(r, http.MethodPut, "/api/v1/fail/x1", "good")

	if len(rec.entries) != 1 || rec.entries[0].StatusCode != http.StatusNotFound {
		t.Errorf("應記錄最終 404：%+v", rec.entries)
	}
}

func TestAudit_PanicIsRecordedAs500AndStillRecovered(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())

	resp := doAdmin(r, http.MethodPut, "/api/v1/boom/x1", "good")

	if resp.Code != http.StatusInternalServerError {
		t.Errorf("Recovery 仍應回 500，得到 %d", resp.Code)
	}
	if len(rec.entries) != 1 || rec.entries[0].StatusCode != http.StatusInternalServerError || rec.entries[0].Actor != "admin" {
		t.Errorf("panic 應記為 500：%+v", rec.entries)
	}
}

func TestAudit_WriteFailureOnlyLogsAndKeepsResponse(t *testing.T) {
	log, logs := newObservedLogger()
	rec := &recorderStub{err: errors.New("db down")}
	r := adminEngine(rec, log)

	resp := doAdmin(r, http.MethodPut, "/api/v1/settings", "good")

	if resp.Code != http.StatusOK {
		t.Errorf("稽核寫入失敗不應改變回應，得到 %d", resp.Code)
	}
	if logs.FilterMessageSnippet("稽核紀錄寫入失敗").Len() != 1 {
		t.Errorf("應有 1 筆稽核寫入失敗的錯誤日誌，得到 %d", logs.Len())
	}
}

func TestAudit_NeverRecordsSecrets(t *testing.T) {
	rec := &recorderStub{}
	r := adminEngine(rec, zap.NewNop())
	httpReq := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{"password":"hunter2"}`))
	httpReq.Header.Set("Authorization", "Bearer SECRETJWTVALUE")
	httpReq.Header.Set("X-Turnstile-Token", "SECRETTURNSTILE")
	r.ServeHTTP(httptest.NewRecorder(), httpReq)

	dump := fmt.Sprintf("%+v", rec.entries)

	for _, secret := range []string{"hunter2", "SECRETJWTVALUE", "SECRETTURNSTILE", "Bearer"} {
		if strings.Contains(dump, secret) {
			t.Errorf("稽核紀錄不應含 %q：%s", secret, dump)
		}
	}
}

// loginAuditEngine 模擬 login 路由：LoginAudit 最外層 → RateLimit 之類的內層 → handler
func loginAuditEngine(rec service.AuditRecorder, log *zap.Logger, inner ...gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(Recovery(log), ErrorHandler(log))
	handlers := append([]gin.HandlerFunc{LoginAudit(rec, log)}, inner...)
	handlers = append(handlers, func(c *gin.Context) {
		// 模擬 controller：綁定後放入帳號，再依 ?r= 決定結果
		if c.Query("r") != "400" {
			c.Set(ContextKeyAuditActor, c.Query("u"))
		}
		switch c.Query("r") {
		case "ok":
			c.Status(http.StatusOK)
		case "bad":
			_ = c.Error(apperror.Unauthorized("帳號或密碼錯誤"))
		default:
			_ = c.Error(apperror.BadRequest("請提供帳號與密碼"))
		}
	})
	r.POST("/login", handlers...)
	return r
}

func doLogin(r *gin.Engine, query string) {
	req := httptest.NewRequest(http.MethodPost, "/login?"+query, strings.NewReader(`{"password":"hunter2"}`))
	req.RemoteAddr = "203.0.113.7:55"
	req.Header.Set("User-Agent", "LoginAgent/2")
	r.ServeHTTP(httptest.NewRecorder(), req)
}

func TestLoginAudit_SuccessAndFailure(t *testing.T) {
	rec := &recorderStub{}
	r := loginAuditEngine(rec, zap.NewNop())

	doLogin(r, "r=ok&u=admin")
	doLogin(r, "r=bad&u=admin")

	want := []service.AuditEntry{
		{Actor: "admin", Action: "auth.login", StatusCode: 200, IP: "203.0.113.7", UserAgent: "LoginAgent/2"},
		{Actor: "admin", Action: "auth.login", StatusCode: 401, IP: "203.0.113.7", UserAgent: "LoginAgent/2"},
	}
	if len(rec.entries) != 2 || rec.entries[0] != want[0] || rec.entries[1] != want[1] {
		t.Errorf("entries = %+v\nwant    %+v", rec.entries, want)
	}
}

func TestLoginAudit_BlockedByGuardIsRecorded429(t *testing.T) {
	clk := newClock()
	rec := &recorderStub{}
	r := loginAuditEngine(rec, zap.NewNop(), LoginGuard(LoginGuardMaxFailures, LoginGuardWindow, LoginGuardBlock, clk.now))
	for i := 0; i < 5; i++ {
		doLogin(r, "r=bad&u=admin")
	}

	doLogin(r, "r=ok&u=admin")

	if len(rec.entries) != 6 {
		t.Fatalf("應有 6 筆，得到 %d", len(rec.entries))
	}
	last := rec.entries[5]
	if last.StatusCode != http.StatusTooManyRequests || last.Action != "auth.login" {
		t.Errorf("第 6 筆應為 429 封鎖: %+v", last)
	}
	if last.Actor != "" {
		t.Errorf("封鎖發生在讀取帳號前，操作者應為空字串，得到 %q", last.Actor)
	}
}

func TestLoginAudit_EarlyRejectHasEmptyActor(t *testing.T) {
	rec := &recorderStub{}
	r := loginAuditEngine(rec, zap.NewNop())

	doLogin(r, "r=400")

	if len(rec.entries) != 1 || rec.entries[0].Actor != "" || rec.entries[0].StatusCode != http.StatusBadRequest {
		t.Errorf("entries = %+v", rec.entries)
	}
}

func TestLoginAudit_TurnstileRejectionIsRecorded(t *testing.T) {
	rec := &recorderStub{}
	rejecting := Turnstile(&stubVerifier{}, &stubFlags{enabled: true}) // 啟用且沒帶 token → 403
	r := loginAuditEngine(rec, zap.NewNop(), rejecting)

	doLogin(r, "r=ok&u=admin")

	if len(rec.entries) != 1 || rec.entries[0].StatusCode != http.StatusForbidden {
		t.Errorf("Turnstile 擋下的登入也要記錄：%+v", rec.entries)
	}
}

func TestLoginAudit_WriteFailureKeepsResponseAndLogs(t *testing.T) {
	log, logs := newObservedLogger()
	rec := &recorderStub{err: errors.New("db down")}
	r := loginAuditEngine(rec, log)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login?r=ok&u=admin", nil)

	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK || logs.FilterMessageSnippet("稽核紀錄寫入失敗").Len() != 1 {
		t.Errorf("status=%d logs=%d", w.Code, logs.Len())
	}
}

func TestLoginAudit_NeverRecordsPasswordOrTokens(t *testing.T) {
	rec := &recorderStub{}
	r := loginAuditEngine(rec, zap.NewNop())
	req := httptest.NewRequest(http.MethodPost, "/login?r=bad&u=admin", strings.NewReader(`{"password":"hunter2"}`))
	req.Header.Set("X-Turnstile-Token", "SECRETTURNSTILE")
	req.Header.Set("Authorization", "Bearer SECRETJWT")
	r.ServeHTTP(httptest.NewRecorder(), req)

	dump := fmt.Sprintf("%+v", rec.entries)

	for _, secret := range []string{"hunter2", "SECRETTURNSTILE", "SECRETJWT"} {
		if strings.Contains(dump, secret) {
			t.Errorf("稽核紀錄不應含 %q：%s", secret, dump)
		}
	}
}
