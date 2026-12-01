// backend/internal/middleware/login_guard_test.go
// RateLimit 與 LoginGuard 單元測試：對照 specs/request-protection 的 Scenario

package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/pkg/ratelimit"
)

// clock 可手動前進的時鐘
type clock struct{ t time.Time }

func (c *clock) now() time.Time          { return c.t }
func (c *clock) advance(d time.Duration) { c.t = c.t.Add(d) }
func newClock() *clock                   { return &clock{t: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)} }

// loginEngine 掛上 ErrorHandler 與 LoginGuard；handler 依 ?r= 決定結果：ok／bad(401)／400／403／500
func loginEngine(guard gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ErrorHandler(zap.NewNop()))
	r.POST("/login", guard, func(c *gin.Context) {
		switch c.Query("r") {
		case "ok":
			c.JSON(http.StatusOK, gin.H{"code": "SUCCESS"})
		case "bad":
			_ = c.Error(apperror.Unauthorized("帳號或密碼錯誤"))
		case "400":
			_ = c.Error(apperror.BadRequest("x"))
		case "403":
			_ = c.Error(apperror.TurnstileFailed("x"))
		default:
			_ = c.Error(apperror.Internal(nil, "boom"))
		}
	})
	return r
}

// post 以指定來源 IP 發送登入請求
func post(r *gin.Engine, ip, result string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/login?r="+result, nil)
	req.RemoteAddr = ip + ":1234"
	r.ServeHTTP(rec, req)
	return rec
}

func errCode(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var body struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return body.Code
}

func guardAt(clk *clock) gin.HandlerFunc {
	return LoginGuard(LoginGuardMaxFailures, LoginGuardWindow, LoginGuardBlock, clk.now)
}

func TestLoginGuard_BlocksAfterFiveFailures(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 1; i <= 5; i++ {
		if rec := post(r, "1.1.1.1", "bad"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("第 %d 次失敗 status = %d, want 401", i, rec.Code)
		}
	}

	rec := post(r, "1.1.1.1", "ok") // 即使帳密正確也要封鎖

	if rec.Code != http.StatusTooManyRequests || errCode(t, rec) != "RATE_LIMITED" {
		t.Errorf("status=%d code=%q, want 429 RATE_LIMITED", rec.Code, errCode(t, rec))
	}
	if ra, _ := strconv.Atoi(rec.Header().Get("Retry-After")); ra != 900 {
		t.Errorf("Retry-After = %q, want 900", rec.Header().Get("Retry-After"))
	}
}

func TestLoginGuard_FourFailuresNotBlocked(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 0; i < 4; i++ {
		post(r, "1.1.1.1", "bad")
	}

	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("第 5 次（正確）status = %d, want 200", rec.Code)
	}
}

func TestLoginGuard_SuccessClearsCounter(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 0; i < 4; i++ {
		post(r, "1.1.1.1", "bad")
	}
	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Fatalf("成功登入 status = %d", rec.Code)
	}

	for i := 0; i < 4; i++ {
		if rec := post(r, "1.1.1.1", "bad"); rec.Code != http.StatusUnauthorized {
			t.Fatalf("清除後第 %d 次失敗 status = %d, want 401", i+1, rec.Code)
		}
	}
	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("清除後再失敗 4 次仍不應封鎖，status = %d", rec.Code)
	}
}

func TestLoginGuard_UnblocksAfterBlockPeriod(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 0; i < 5; i++ {
		post(r, "1.1.1.1", "bad")
	}

	clk.advance(LoginGuardBlock - time.Second)
	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusTooManyRequests {
		t.Errorf("封鎖期未滿 status = %d, want 429", rec.Code)
	}
	clk.advance(time.Second)
	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("封鎖期滿 status = %d, want 200", rec.Code)
	}
}

func TestLoginGuard_FailuresOutsideWindowDoNotAccumulate(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 0; i < 4; i++ {
		post(r, "1.1.1.1", "bad")
	}
	clk.advance(LoginGuardWindow) // 第一次失敗起算滿 15 分鐘，視窗重開

	for i := 0; i < 4; i++ {
		post(r, "1.1.1.1", "bad")
	}

	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("跨視窗的失敗不應累計，status = %d, want 200", rec.Code)
	}
}

func TestLoginGuard_OnlyCounts401(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for _, result := range []string{"400", "403", "500", "400", "403", "500", "400"} {
		post(r, "1.1.1.1", result)
	}

	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("非 401 不計入失敗，status = %d, want 200", rec.Code)
	}
}

func TestLoginGuard_IPsAreIndependent(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	for i := 0; i < 5; i++ {
		post(r, "1.1.1.1", "bad")
	}

	if rec := post(r, "2.2.2.2", "ok"); rec.Code != http.StatusOK {
		t.Errorf("其他 IP status = %d, want 200", rec.Code)
	}
}

func TestLoginGuard_BlockedRequestSkipsHandler(t *testing.T) {
	clk := newClock()
	calls := 0
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ErrorHandler(zap.NewNop()))
	r.POST("/login", guardAt(clk), func(c *gin.Context) {
		calls++
		_ = c.Error(apperror.Unauthorized("x"))
	})
	for i := 0; i < 8; i++ {
		req := httptest.NewRequest(http.MethodPost, "/login", nil)
		req.RemoteAddr = "1.1.1.1:1"
		r.ServeHTTP(httptest.NewRecorder(), req)
	}

	if calls != 5 {
		t.Errorf("handler 呼叫 %d 次，want 5（封鎖後不再比對帳密）", calls)
	}
}

func TestLoginGuard_SweepsStaleEntries(t *testing.T) {
	clk := newClock()
	r := loginEngine(guardAt(clk))
	post(r, "1.1.1.1", "bad")
	clk.advance(2 * LoginGuardWindow)

	// 觸發清除後，舊 IP 回到全新狀態：再失敗 4 次仍不封鎖
	post(r, "2.2.2.2", "bad")
	for i := 0; i < 4; i++ {
		post(r, "1.1.1.1", "bad")
	}
	if rec := post(r, "1.1.1.1", "ok"); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestRateLimit_BlocksOverLimitWithRetryAfter(t *testing.T) {
	clk := newClock()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ErrorHandler(zap.NewNop()))
	r.POST("/c", RateLimit(ratelimit.New(5, 10*time.Minute, clk.now)), func(c *gin.Context) { c.Status(http.StatusCreated) })
	send := func(ip string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/c", nil)
		req.RemoteAddr = ip + ":1"
		r.ServeHTTP(rec, req)
		return rec
	}
	for i := 0; i < 5; i++ {
		if rec := send("1.1.1.1"); rec.Code != http.StatusCreated {
			t.Fatalf("第 %d 次 status = %d", i+1, rec.Code)
		}
	}

	rec := send("1.1.1.1")

	if rec.Code != http.StatusTooManyRequests || errCode(t, rec) != "RATE_LIMITED" {
		t.Errorf("第 6 次 status=%d code=%q", rec.Code, errCode(t, rec))
	}
	if rec.Header().Get("Retry-After") != "600" {
		t.Errorf("Retry-After = %q, want 600", rec.Header().Get("Retry-After"))
	}
	if other := send("2.2.2.2"); other.Code != http.StatusCreated {
		t.Errorf("不同 IP 應各自計數，status = %d", other.Code)
	}
	clk.advance(10 * time.Minute)
	if again := send("1.1.1.1"); again.Code != http.StatusCreated {
		t.Errorf("視窗過後應恢復，status = %d", again.Code)
	}
}
