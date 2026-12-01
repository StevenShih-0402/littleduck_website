// backend/internal/middleware/middleware_test.go
// middleware 套件單元測試：驗證 request logger、recovery、error handler 與 CORS 行為

package middleware

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"

	"littleduck-backend/internal/pkg/apperror"
)

// newObservedLogger 建立可檢視輸出紀錄的測試 logger
func newObservedLogger() (*zap.Logger, *observer.ObservedLogs) {
	core, logs := observer.New(zap.InfoLevel)
	return zap.New(core), logs
}

// perform 建立掛好 middleware 的 gin engine 並發送請求
func perform(handlers []gin.HandlerFunc, register func(*gin.Engine), method, path string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(handlers...)
	register(r)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	r.ServeHTTP(rec, req)
	return rec
}

func TestRequestLogger_LogsMethodPathStatusLatency(t *testing.T) {
	// Arrange
	log, logs := newObservedLogger()
	register := func(r *gin.Engine) {
		r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	}

	// Act
	perform([]gin.HandlerFunc{RequestLogger(log)}, register, http.MethodGet, "/ping")

	// Assert
	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("應輸出 1 筆請求日誌，得到 %d 筆", len(entries))
	}
	fields := entries[0].ContextMap()
	if fields["method"] != http.MethodGet || fields["path"] != "/ping" || fields["status"] != int64(http.StatusOK) {
		t.Errorf("日誌欄位錯誤: %+v", fields)
	}
	if _, ok := fields["latency"]; !ok {
		t.Error("日誌應包含 latency 欄位")
	}
}

func TestRecovery_PanicReturns500AndLogsStack(t *testing.T) {
	// Arrange
	log, logs := newObservedLogger()
	register := func(r *gin.Engine) {
		r.GET("/boom", func(c *gin.Context) { panic("kaboom") })
		r.GET("/ok", func(c *gin.Context) { c.Status(http.StatusOK) })
	}
	handlers := []gin.HandlerFunc{Recovery(log)}

	// Act
	recBoom := perform(handlers, register, http.MethodGet, "/boom")
	recOK := perform(handlers, register, http.MethodGet, "/ok")

	// Assert
	if recBoom.Code != http.StatusInternalServerError {
		t.Errorf("panic 請求 status = %d, want 500", recBoom.Code)
	}
	if strings.Contains(recBoom.Body.String(), "kaboom") {
		t.Error("回應不應洩漏 panic 內容")
	}
	entries := logs.All()
	if len(entries) != 1 {
		t.Fatalf("應輸出 1 筆 panic 日誌，得到 %d 筆", len(entries))
	}
	if _, ok := entries[0].ContextMap()["stack"]; !ok {
		t.Error("panic 日誌應包含 stack 欄位")
	}
	if recOK.Code != http.StatusOK {
		t.Errorf("panic 後續請求 status = %d, want 200", recOK.Code)
	}
}

func TestErrorHandler_AppErrorMapsToHTTPResponse(t *testing.T) {
	// Arrange
	log, _ := newObservedLogger()
	register := func(r *gin.Engine) {
		r.GET("/missing", func(c *gin.Context) {
			_ = c.Error(apperror.NotFound("文章不存在"))
		})
	}

	// Act
	rec := perform([]gin.HandlerFunc{ErrorHandler(log)}, register, http.MethodGet, "/missing")

	// Assert
	if rec.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("回應不是合法 JSON: %v", err)
	}
	if body["code"] != apperror.CodeNotFound || body["message"] != "文章不存在" {
		t.Errorf("envelope 錯誤: %+v", body)
	}
}

func TestErrorHandler_UnknownErrorReturns500WithoutDetails(t *testing.T) {
	// Arrange
	log, logs := newObservedLogger()
	register := func(r *gin.Engine) {
		r.GET("/fail", func(c *gin.Context) {
			_ = c.Error(errors.New("password=hunter2 leaked detail"))
		})
	}

	// Act
	rec := perform([]gin.HandlerFunc{ErrorHandler(log)}, register, http.MethodGet, "/fail")

	// Assert
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "hunter2") {
		t.Error("回應不應洩漏內部錯誤細節")
	}
	if logs.Len() == 0 {
		t.Error("完整錯誤應寫入日誌")
	}
}

// performWith 以自訂標頭與 method 發送請求
func performWith(handlers []gin.HandlerFunc, register func(*gin.Engine), method, path string, headers map[string]string) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(handlers...)
	register(r)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	r.ServeHTTP(rec, req)
	return rec
}

func pingRoutes(r *gin.Engine) {
	r.Any("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/swagger/index.html", func(c *gin.Context) { c.Status(http.StatusOK) })
}

func TestCORS_AllowedOriginEchoed(t *testing.T) {
	handlers := []gin.HandlerFunc{CORS([]string{"https://a.example", "https://b.example"})}

	rec := performWith(handlers, pingRoutes, http.MethodGet, "/ping", map[string]string{"Origin": "https://b.example"})

	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://b.example" {
		t.Errorf("Allow-Origin = %q, want https://b.example", got)
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Origin") {
		t.Error("應帶 Vary: Origin")
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Headers"), "X-Turnstile-Token") {
		t.Error("Allow-Headers 應含 X-Turnstile-Token")
	}
}

func TestCORS_DisallowedOriginGetsNoCORSHeaders(t *testing.T) {
	handlers := []gin.HandlerFunc{CORS([]string{"https://a.example"})}

	for _, origin := range []string{"https://evil.example", "https://a.example.evil.com", "http://a.example"} {
		rec := performWith(handlers, pingRoutes, http.MethodGet, "/ping", map[string]string{"Origin": origin})
		for k := range rec.Header() {
			if strings.HasPrefix(k, "Access-Control-Allow") {
				t.Errorf("Origin %q 不應有 %s", origin, k)
			}
		}
		if rec.Code != http.StatusOK {
			t.Errorf("白名單外的請求仍照常處理，status = %d", rec.Code)
		}
	}
}

func TestCORS_NoOriginProceedsWithoutWildcard(t *testing.T) {
	handlers := []gin.HandlerFunc{CORS([]string{"https://a.example"})}

	rec := performWith(handlers, pingRoutes, http.MethodGet, "/ping", nil)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("沒有 Origin 不應回 Allow-Origin（更不可為 *）")
	}
}

func TestCORS_PreflightAlways204(t *testing.T) {
	handlers := []gin.HandlerFunc{CORS([]string{"https://a.example"})}

	allowed := performWith(handlers, pingRoutes, http.MethodOptions, "/ping", map[string]string{"Origin": "https://a.example"})
	denied := performWith(handlers, pingRoutes, http.MethodOptions, "/ping", map[string]string{"Origin": "https://evil.example"})

	if allowed.Code != http.StatusNoContent || denied.Code != http.StatusNoContent {
		t.Errorf("preflight status = %d / %d, want 204", allowed.Code, denied.Code)
	}
	if allowed.Header().Get("Access-Control-Allow-Origin") != "https://a.example" {
		t.Error("白名單內的預檢應帶 Allow-Origin")
	}
	if denied.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("白名單外的預檢不應帶 Allow-Origin")
	}
}

func TestCORS_EmptyWhitelistAllowsNoOrigin(t *testing.T) {
	handlers := []gin.HandlerFunc{CORS(nil)}

	rec := performWith(handlers, pingRoutes, http.MethodGet, "/ping", map[string]string{"Origin": "https://a.example"})

	if rec.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Error("空白名單不應放行任何 Origin")
	}
}

func TestSecurityHeaders_APIResponse(t *testing.T) {
	handlers := []gin.HandlerFunc{SecurityHeaders()}

	rec := performWith(handlers, pingRoutes, http.MethodGet, "/ping", nil)

	want := map[string]string{
		"X-Content-Type-Options":    "nosniff",
		"X-Frame-Options":           "DENY",
		"Referrer-Policy":           "strict-origin-when-cross-origin",
		"Strict-Transport-Security": "max-age=31536000",
		"Content-Security-Policy":   "default-src 'none'; frame-ancestors 'none'",
	}
	for k, v := range want {
		if got := rec.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestSecurityHeaders_SwaggerHasNoStrictCSP(t *testing.T) {
	handlers := []gin.HandlerFunc{SecurityHeaders()}

	rec := performWith(handlers, pingRoutes, http.MethodGet, "/swagger/index.html", nil)

	if got := rec.Header().Get("Content-Security-Policy"); got != "" {
		t.Errorf("swagger 路徑不應帶 CSP，got %q", got)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("swagger 仍應帶其他安全標頭")
	}
}
