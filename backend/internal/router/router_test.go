// backend/internal/router/router_test.go
// router 單元測試：驗證路由掛載（health、api/v1、swagger）與未初始化 DB 時的健康檢查

package router

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"littleduck-backend/internal/config"
	"littleduck-backend/internal/service"
	"littleduck-backend/internal/service/turnstile"
)

// newTestRouter 以測試組態建立 router（db 為 nil，模擬未初始化）
func newTestRouter() http.Handler {
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Server.SwaggerEnabled = true
	return newEngine(cfg, zap.NewNop(), nil, testDeps(deps{features: &stubFeatures{}}))
}

// stubAudit 測試用稽核記錄器：記下收到的事件，不碰資料庫
type stubAudit struct {
	mu      sync.Mutex
	entries []service.AuditEntry
	err     error
}

func (s *stubAudit) Record(e service.AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entries = append(s.entries, e)
	return s.err
}

// testDeps 補上不碰資料庫的預設相依（功能開關全部停用、稽核只記在記憶體）
func testDeps(d deps) deps {
	if d.features == nil {
		d.features = &stubFeatures{}
	}
	if d.audit == nil {
		d.audit = &stubAudit{}
	}
	return d
}

// stubFeatures 測試用功能開關：不碰資料庫，全部以 enabled 回應（零值＝全部停用）
type stubFeatures struct {
	service.FeatureService
	enabled bool
	err     error
}

func (s *stubFeatures) IsEnabled(string) (bool, error) { return s.enabled, s.err }

// stubVerifier 測試用 Turnstile 驗證器
type stubVerifier struct {
	result error
	calls  int
}

func (s *stubVerifier) Verify(context.Context, string, string) error {
	s.calls++
	return s.result
}

func TestNew_MountsHealthRoute(t *testing.T) {
	// Arrange
	r := newTestRouter()
	rec := httptest.NewRecorder()

	// Act：db 未初始化，健康檢查應回報 DB 異常
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	// Assert
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("/health（無 DB）status = %d, want 503", rec.Code)
	}
}

func TestNew_MountsSwaggerRoute(t *testing.T) {
	// Arrange
	r := newTestRouter()
	rec := httptest.NewRecorder()

	// Act
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))

	// Assert
	if rec.Code != http.StatusOK {
		t.Errorf("/swagger/index.html status = %d, want 200", rec.Code)
	}
}

func TestNew_MountsAPIV1Routes(t *testing.T) {
	// Arrange
	r := newTestRouter()

	// Act & Assert：路由存在（非 404）即代表已掛載
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/articles"},
		{http.MethodPost, "/api/v1/payments"},
		{http.MethodPost, "/api/v1/payments/ecpay/callback"},
		{http.MethodGet, "/api/v1/payments/LD261117153012ZZZZZZ"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code == http.StatusNotFound {
			t.Errorf("%s %s 未掛載（404）", tc.method, tc.path)
		}
	}
}

func TestNew_MountsFeatureRoutes(t *testing.T) {
	// Arrange
	r := newTestRouter()

	// Act & Assert：公開對照表與後台路由皆已掛載（非 404）
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/features"},
		{http.MethodGet, "/api/v1/admin/features"},
		{http.MethodPut, "/api/v1/features/guestbook"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
		if rec.Code == http.StatusNotFound {
			t.Errorf("%s %s 未掛載（404）", tc.method, tc.path)
		}
	}
}

func TestNew_FeatureAdminRoutesRequireAuth(t *testing.T) {
	// Arrange
	r := newTestRouter()

	// Act & Assert：未帶權杖一律 401
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/admin/features"},
		{http.MethodPut, "/api/v1/features/guestbook"},
	} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, strings.NewReader(`{"enabled":false}`)))
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s 未帶權杖 status = %d, want 401", tc.method, tc.path, rec.Code)
		}
	}
}

func TestNew_PostCommentWithInvalidTokenIsNot401(t *testing.T) {
	// Arrange
	r := newTestRouter()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comments", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer invalid.token.value")

	// Act：空內容在驗證階段即回 400（不會碰資料庫）
	r.ServeHTTP(rec, req)

	// Assert：無效權杖視同訪客，不得被 middleware 擋成 401
	if rec.Code == http.StatusUnauthorized {
		t.Errorf("POST /comments 帶無效權杖不應回 401，得到 %d", rec.Code)
	}
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestNew_PostPaymentWithInvalidTokenIsNot401(t *testing.T) {
	// Arrange
	r := newTestRouter()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/payments", strings.NewReader(`{"amount":0}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer invalid.token.value")

	// Act：金額不合法在驗證階段即回 400（不會碰資料庫或開關）
	r.ServeHTTP(rec, req)

	// Assert：路由掛了 OptionalAuth，無效權杖視同訪客，不得回 401
	if rec.Code != http.StatusBadRequest {
		t.Errorf("POST /payments 帶無效權杖 status = %d, want 400", rec.Code)
	}
}

func TestNew_CORSUsesConfiguredWhitelist(t *testing.T) {
	// Arrange
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Security.CORSAllowedOrigins = []string{"https://www.example.com"}
	r := New(cfg, zap.NewNop(), nil)

	// Act
	allowed := httptest.NewRecorder()
	reqA := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqA.Header.Set("Origin", "https://www.example.com")
	r.ServeHTTP(allowed, reqA)
	denied := httptest.NewRecorder()
	reqB := httptest.NewRequest(http.MethodGet, "/health", nil)
	reqB.Header.Set("Origin", "https://evil.example")
	r.ServeHTTP(denied, reqB)

	// Assert
	if got := allowed.Header().Get("Access-Control-Allow-Origin"); got != "https://www.example.com" {
		t.Errorf("白名單內 Allow-Origin = %q", got)
	}
	if got := denied.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("白名單外不應有 Allow-Origin，got %q", got)
	}
}

func TestNew_SecurityHeadersOnAPIButNotStrictCSPOnSwagger(t *testing.T) {
	// Arrange
	r := newTestRouter()

	// Act
	api := httptest.NewRecorder()
	r.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/health", nil))
	swagger := httptest.NewRecorder()
	r.ServeHTTP(swagger, httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil))

	// Assert
	if !strings.Contains(api.Header().Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Error("API 回應應帶 CSP")
	}
	if api.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("API 回應應帶 nosniff")
	}
	if swagger.Header().Get("Content-Security-Policy") != "" {
		t.Error("swagger 不應帶嚴格 CSP")
	}
}

func TestNew_WarnsWhenReleaseUsesDefaultCORS(t *testing.T) {
	cases := []struct {
		name      string
		mode      string
		isDefault bool
		wantWarn  bool
	}{
		{"release 且預設清單", "release", true, true},
		{"release 且自訂清單", "release", false, false},
		{"test 模式預設清單", "test", true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zap.WarnLevel)
			cfg := &config.Config{}
			cfg.Server.GinMode = tc.mode
			cfg.Security.CORSIsDefault = tc.isDefault

			New(cfg, zap.New(core), nil)

			if got := logs.FilterMessageSnippet("CORS_ALLOWED_ORIGINS").Len() > 0; got != tc.wantWarn {
				t.Errorf("warn = %v, want %v", got, tc.wantWarn)
			}
		})
	}
}

// clientIPVia 以指定直接連線端與標頭取得 router 解析出的用戶端 IP
func clientIPVia(t *testing.T, trusted []string, remoteAddr, xff string) string {
	t.Helper()
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Security.TrustedProxies = trusted
	r := New(cfg, zap.NewNop(), nil)
	r.GET("/__ip", func(c *gin.Context) { c.String(http.StatusOK, c.ClientIP()) })

	req := httptest.NewRequest(http.MethodGet, "/__ip", nil)
	req.RemoteAddr = remoteAddr
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Body.String()
}

func TestNew_UntrustedPeerCannotSpoofClientIP(t *testing.T) {
	got := clientIPVia(t, []string{"10.0.0.0/8"}, "198.51.100.9:4321", "1.2.3.4")

	if got != "198.51.100.9" {
		t.Errorf("ClientIP = %q, want 直接連線端 198.51.100.9", got)
	}
}

func TestNew_TrustedProxyUsesRightmostUntrustedForwardedFor(t *testing.T) {
	// 用戶端自己塞的 9.9.9.9 在最左側，信任代理 10.0.0.2 在右側，應取 203.0.113.7
	got := clientIPVia(t, []string{"10.0.0.0/8"}, "10.0.0.5:4321", "9.9.9.9, 203.0.113.7, 10.0.0.2")

	if got != "203.0.113.7" {
		t.Errorf("ClientIP = %q, want 203.0.113.7", got)
	}
}

func TestNew_EmptyTrustedProxiesTrustsNothing(t *testing.T) {
	got := clientIPVia(t, nil, "10.0.0.5:4321", "203.0.113.7")

	if got != "10.0.0.5" {
		t.Errorf("ClientIP = %q, want 10.0.0.5", got)
	}
}

// postJSON 以指定來源 IP 對 router 發送 JSON POST
func postJSON(h http.Handler, path, body, ip string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":1234"
	h.ServeHTTP(rec, req)
	return rec
}

func TestNew_CommentRateLimitReturns429OnSixth(t *testing.T) {
	// Arrange
	r := newTestRouter()

	// Act：空內容在驗證階段回 400（不碰資料庫），但每次都計入限流
	var codes []int
	var last *httptest.ResponseRecorder
	for i := 0; i < 6; i++ {
		last = postJSON(r, "/api/v1/comments", `{}`, "203.0.113.1")
		codes = append(codes, last.Code)
	}

	// Assert
	for i := 0; i < 5; i++ {
		if codes[i] != http.StatusBadRequest {
			t.Errorf("第 %d 次 status = %d, want 400", i+1, codes[i])
		}
	}
	if codes[5] != http.StatusTooManyRequests {
		t.Fatalf("第 6 次 status = %d, want 429", codes[5])
	}
	if last.Header().Get("Retry-After") == "" || !strings.Contains(last.Body.String(), "RATE_LIMITED") {
		t.Errorf("429 應帶 Retry-After 與 RATE_LIMITED: %v %s", last.Header(), last.Body.String())
	}
}

func TestNew_RateLimitCountersAreIndependentPerEndpointAndIP(t *testing.T) {
	// Arrange
	r := newTestRouter()
	for i := 0; i < 6; i++ {
		postJSON(r, "/api/v1/comments", `{}`, "203.0.113.1")
	}

	// Act & Assert：同 IP 的付款端點、不同 IP 的留言端點都不受影響
	if rec := postJSON(r, "/api/v1/payments", `{"amount":0}`, "203.0.113.1"); rec.Code != http.StatusBadRequest {
		t.Errorf("同 IP 付款 status = %d, want 400", rec.Code)
	}
	if rec := postJSON(r, "/api/v1/comments", `{}`, "203.0.113.2"); rec.Code != http.StatusBadRequest {
		t.Errorf("不同 IP 留言 status = %d, want 400", rec.Code)
	}
}

func TestNew_RateLimitWindowRecovers(t *testing.T) {
	// Arrange
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	r := newEngine(cfg, zap.NewNop(), nil, testDeps(deps{now: func() time.Time { return now }, features: &stubFeatures{}}))
	for i := 0; i < 6; i++ {
		postJSON(r, "/api/v1/comments", `{}`, "203.0.113.1")
	}

	// Act
	now = now.Add(10 * time.Minute)
	rec := postJSON(r, "/api/v1/comments", `{}`, "203.0.113.1")

	// Assert
	if rec.Code != http.StatusBadRequest {
		t.Errorf("視窗過後 status = %d, want 400", rec.Code)
	}
}

func TestNew_LoginRateLimitIsTenPerMinute(t *testing.T) {
	// Arrange：空 body 回 400（不計入登入失敗），只消耗限流次數
	r := newTestRouter()

	// Act
	var last int
	for i := 0; i < 11; i++ {
		last = postJSON(r, "/api/v1/auth/login", `{}`, "203.0.113.1").Code
		if i < 10 && last != http.StatusBadRequest {
			t.Fatalf("第 %d 次 status = %d, want 400", i+1, last)
		}
	}

	// Assert
	if last != http.StatusTooManyRequests {
		t.Errorf("第 11 次 status = %d, want 429", last)
	}
}

func TestNew_LoginBlockedAfterFiveFailures(t *testing.T) {
	// Arrange
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Auth.AdminUsername = "admin"
	cfg.Auth.AdminPassword = "right"
	cfg.Auth.JWTSecret = "s"
	cfg.Auth.JWTTTL = time.Hour
	r := newEngine(cfg, zap.NewNop(), nil, testDeps(deps{features: &stubFeatures{}}))

	// Act
	for i := 0; i < 5; i++ {
		if rec := postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"wrong"}`, "203.0.113.1"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次 status = %d, want 401", i+1, rec.Code)
		}
	}
	blocked := postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "203.0.113.1")
	other := postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "203.0.113.2")

	// Assert
	if blocked.Code != http.StatusTooManyRequests || blocked.Header().Get("Retry-After") == "" {
		t.Errorf("第 6 次 status = %d, want 429 且帶 Retry-After", blocked.Code)
	}
	if other.Code != http.StatusOK {
		t.Errorf("其他 IP 登入 status = %d, want 200", other.Code)
	}
}

// turnstileRouter 建立開關啟用、可注入驗證器的 router
func turnstileRouter(features *stubFeatures, v *stubVerifier) http.Handler {
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Auth.AdminUsername = "admin"
	cfg.Auth.AdminPassword = "right"
	cfg.Auth.JWTSecret = "s"
	cfg.Auth.JWTTTL = time.Hour
	return newEngine(cfg, zap.NewNop(), nil, testDeps(deps{features: features, verifier: v}))
}

func postWithToken(h http.Handler, path, body, token string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Turnstile-Token", token)
	}
	h.ServeHTTP(rec, req)
	return rec
}

func TestNew_TurnstileGuardsLoginCommentsPayments(t *testing.T) {
	// 開關啟用且缺 token：三個端點都回 403 TURNSTILE_FAILED，且不進 controller（不比對帳密）
	cases := []struct{ path, body string }{
		{"/api/v1/auth/login", `{"username":"admin","password":"right"}`},
		{"/api/v1/comments", `{"name":"a","text":"b"}`},
		{"/api/v1/payments", `{"amount":100}`},
	}
	for _, tc := range cases {
		r := turnstileRouter(&stubFeatures{enabled: true}, &stubVerifier{})

		rec := postWithToken(r, tc.path, tc.body, "")

		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "TURNSTILE_FAILED") {
			t.Errorf("%s 缺 token：status=%d body=%s", tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestNew_TurnstileLoginVerifiedBeforeCredentials(t *testing.T) {
	v := &stubVerifier{result: turnstile.ErrRejected}
	r := turnstileRouter(&stubFeatures{enabled: true}, v)

	rec := postWithToken(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "bad")

	if rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "expires_at") {
		t.Errorf("token 驗證失敗不應簽發權杖：%d %s", rec.Code, rec.Body.String())
	}
	if v.calls != 1 {
		t.Errorf("應呼叫驗證器一次，calls = %d", v.calls)
	}
}

func TestNew_TurnstileLoginSuccessWhenVerified(t *testing.T) {
	r := turnstileRouter(&stubFeatures{enabled: true}, &stubVerifier{})

	rec := postWithToken(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "good")

	if rec.Code != http.StatusOK {
		t.Errorf("驗證通過且帳密正確應 200：%d %s", rec.Code, rec.Body.String())
	}
}

func TestNew_TurnstileFailuresDoNotCountTowardLoginBlock(t *testing.T) {
	// 5 次 TURNSTILE_FAILED（403）不算登入失敗，之後帶有效 token 仍可登入
	v := &stubVerifier{}
	r := turnstileRouter(&stubFeatures{enabled: true}, v)
	for i := 0; i < 5; i++ {
		postWithToken(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "")
	}

	rec := postWithToken(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "good")

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestNew_TurnstileDisabledDoesNotCallVerifier(t *testing.T) {
	v := &stubVerifier{}
	r := turnstileRouter(&stubFeatures{enabled: false}, v)

	rec := postWithToken(r, "/api/v1/comments", `{}`, "")

	if rec.Code != http.StatusBadRequest || v.calls != 0 {
		t.Errorf("停用時照常處理：status=%d calls=%d", rec.Code, v.calls)
	}
}

func TestNew_TurnstileAdminPreviewVerifiesWhenDisabled(t *testing.T) {
	v := &stubVerifier{result: turnstile.ErrRejected}
	r := turnstileRouter(&stubFeatures{enabled: false}, v)
	login := postWithToken(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "")
	var env struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(login.Body.Bytes(), &env)
	if env.Data.Token == "" {
		t.Fatalf("取不到管理員權杖：%s", login.Body.String())
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/comments", strings.NewReader(`{"name":"a","text":"b"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+env.Data.Token)
	req.Header.Set("X-Turnstile-Token", "bad")
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden || v.calls != 1 {
		t.Errorf("管理員預覽應驗證 token：status=%d calls=%d", rec.Code, v.calls)
	}
}

func TestNew_TurnstileUnavailableAndFlagErrors(t *testing.T) {
	unavailable := turnstileRouter(&stubFeatures{enabled: true}, &stubVerifier{result: turnstile.ErrNotConfigured})
	if rec := postWithToken(unavailable, "/api/v1/comments", `{}`, "tok"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("secret 未設定 status = %d, want 503", rec.Code)
	}

	flagErr := turnstileRouter(&stubFeatures{err: errors.New("db down")}, &stubVerifier{})
	if rec := postWithToken(flagErr, "/api/v1/comments", `{}`, "tok"); rec.Code != http.StatusInternalServerError {
		t.Errorf("讀取開關失敗 status = %d, want 500", rec.Code)
	}
}

func TestNew_RateLimitRunsBeforeTurnstile(t *testing.T) {
	// 超過上限時不應再呼叫 siteverify
	v := &stubVerifier{}
	r := turnstileRouter(&stubFeatures{enabled: true}, v)
	for i := 0; i < 5; i++ {
		postWithToken(r, "/api/v1/comments", `{}`, "tok")
	}
	before := v.calls

	rec := postWithToken(r, "/api/v1/comments", `{}`, "tok")

	if rec.Code != http.StatusTooManyRequests || v.calls != before {
		t.Errorf("status=%d calls %d→%d", rec.Code, before, v.calls)
	}
}

// auditRouter 建立可檢視稽核事件的 router
func auditRouter(audit *stubAudit) http.Handler {
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Auth.AdminUsername = "admin"
	cfg.Auth.AdminPassword = "right"
	cfg.Auth.JWTSecret = "s"
	cfg.Auth.JWTTTL = time.Hour
	return newEngine(cfg, zap.NewNop(), nil, testDeps(deps{audit: audit}))
}

func TestNew_LoginAttemptsAreAudited(t *testing.T) {
	audit := &stubAudit{}
	r := auditRouter(audit)

	postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"wrong"}`, "203.0.113.1")
	postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "203.0.113.1")
	postJSON(r, "/api/v1/auth/login", `{}`, "203.0.113.1")

	if len(audit.entries) != 3 {
		t.Fatalf("應有 3 筆，得到 %d", len(audit.entries))
	}
	wantStatus := []int{401, 200, 400}
	wantActor := []string{"admin", "admin", ""}
	for i, e := range audit.entries {
		if e.Action != "auth.login" || e.StatusCode != wantStatus[i] || e.Actor != wantActor[i] || e.IP != "203.0.113.1" {
			t.Errorf("第 %d 筆 = %+v", i+1, e)
		}
	}
	if dump := fmt.Sprintf("%+v", audit.entries); strings.Contains(dump, "wrong") || strings.Contains(dump, "right") {
		t.Errorf("稽核不應含密碼：%s", dump)
	}
}

func TestNew_LoginBlockedAndRateLimitedAreAudited(t *testing.T) {
	audit := &stubAudit{}
	r := auditRouter(audit)
	for i := 0; i < 5; i++ {
		postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"wrong"}`, "203.0.113.1")
	}

	postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "203.0.113.1")

	last := audit.entries[len(audit.entries)-1]
	if last.StatusCode != http.StatusTooManyRequests || last.Action != "auth.login" {
		t.Errorf("封鎖應記為 429：%+v", last)
	}
}

func TestNew_AdminWritesAreAuditedIncludingRejected401(t *testing.T) {
	audit := &stubAudit{}
	r := auditRouter(audit)

	// 權杖無效的寫入嘗試
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/api/v1/settings", strings.NewReader(`{}`))
	req.Header.Set("Authorization", "Bearer expired.token.value")
	req.RemoteAddr = "203.0.113.9:1"
	r.ServeHTTP(rec, req)
	// GET 不記錄
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/admin/comments", nil)
	r.ServeHTTP(httptest.NewRecorder(), getReq)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("回應應仍為 401，得到 %d", rec.Code)
	}
	if len(audit.entries) != 1 {
		t.Fatalf("應只有寫入嘗試 1 筆，得到 %+v", audit.entries)
	}
	e := audit.entries[0]
	if e.Action != "setting.update" || e.Actor != "" || e.StatusCode != 401 || e.IP != "203.0.113.9" {
		t.Errorf("entry = %+v", e)
	}
	if strings.Contains(fmt.Sprintf("%+v", e), "expired.token") {
		t.Error("稽核不應含 Authorization 值")
	}
}

func TestNew_AuditWriteFailureKeepsResponse(t *testing.T) {
	audit := &stubAudit{err: errors.New("db down")}
	r := auditRouter(audit)

	rec := postJSON(r, "/api/v1/auth/login", `{"username":"admin","password":"right"}`, "203.0.113.1")

	if rec.Code != http.StatusOK {
		t.Errorf("稽核寫入失敗不應影響登入，status = %d", rec.Code)
	}
}

func TestNew_SwaggerNotMountedWhenDisabled(t *testing.T) {
	// Arrange
	cfg := &config.Config{}
	cfg.Server.GinMode = "test"
	cfg.Server.SwaggerEnabled = false
	r := newEngine(cfg, zap.NewNop(), nil, testDeps(deps{features: &stubFeatures{}}))

	// Act / Assert
	for _, path := range []string{"/swagger/index.html", "/swagger/doc.json"} {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s status = %d, want 404", path, rec.Code)
		}
	}
	health := httptest.NewRecorder()
	r.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/health", nil))
	if health.Code == http.StatusNotFound {
		t.Error("/health 應照常掛載")
	}
}

func TestNew_SwaggerDocJSONServedWhenEnabled(t *testing.T) {
	r := newTestRouter()
	rec := httptest.NewRecorder()

	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil))

	if rec.Code != http.StatusOK {
		t.Errorf("/swagger/doc.json status = %d, want 200", rec.Code)
	}
}

func TestNew_WarnsWhenReleaseJWTTTLTooLong(t *testing.T) {
	cases := []struct {
		name     string
		mode     string
		ttl      time.Duration
		wantWarn bool
	}{
		{"release 且 24h", "release", 24 * time.Hour, true},
		{"release 且 12h", "release", 12 * time.Hour, false},
		{"release 且 2h", "release", 2 * time.Hour, false},
		{"debug 且 24h", "debug", 24 * time.Hour, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			core, logs := observer.New(zap.WarnLevel)
			cfg := &config.Config{}
			cfg.Server.GinMode = tc.mode
			cfg.Auth.JWTTTL = tc.ttl

			New(cfg, zap.New(core), nil)

			entries := logs.FilterField(zap.Duration("jwt_ttl", tc.ttl)).Len()
			if got := entries == 1; got != tc.wantWarn {
				t.Errorf("jwt_ttl warn 筆數 = %d, wantWarn %v", entries, tc.wantWarn)
			}
		})
	}
}
