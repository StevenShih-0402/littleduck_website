// backend/internal/middleware/turnstile_test.go
// Turnstile middleware 單元測試：對照 specs/bot-verification「後端驗證 Turnstile token」的每個 Scenario

package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"littleduck-backend/internal/pkg/apperror"
	"littleduck-backend/internal/service/turnstile"
)

// stubFlags 回傳固定的 turnstile 開關狀態
type stubFlags struct {
	enabled bool
	err     error
	keys    []string
}

func (s *stubFlags) IsEnabled(key string) (bool, error) {
	s.keys = append(s.keys, key)
	return s.enabled, s.err
}

// stubVerifier 記錄呼叫並回傳固定結果
type stubVerifier struct {
	result error
	calls  int
	token  string
	ip     string
}

func (s *stubVerifier) Verify(_ context.Context, token, ip string) error {
	s.calls++
	s.token, s.ip = token, ip
	return s.result
}

// runTurnstile 以指定標頭送出請求；admin 為 true 時模擬 OptionalAuth 已設定管理員
func runTurnstile(flags *stubFlags, v *stubVerifier, admin bool, token string) (*httptest.ResponseRecorder, *bool) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(ErrorHandler(zap.NewNop()))
	reached := false
	r.POST("/x", func(c *gin.Context) {
		if admin {
			c.Set(ContextKeyAdmin, "admin")
		}
	}, Turnstile(v, flags), func(c *gin.Context) {
		reached = true
		c.Status(http.StatusCreated)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req.RemoteAddr = "203.0.113.7:99"
	if token != "" {
		req.Header.Set(TurnstileHeader, token)
	}
	r.ServeHTTP(rec, req)
	return rec, &reached
}

func codeOf(rec *httptest.ResponseRecorder) string {
	var b struct{ Code string }
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	return b.Code
}

func TestTurnstile_DisabledGuestPassesWithoutVerify(t *testing.T) {
	for _, token := range []string{"", "whatever"} {
		v := &stubVerifier{}
		rec, reached := runTurnstile(&stubFlags{enabled: false}, v, false, token)

		if rec.Code != http.StatusCreated || !*reached {
			t.Errorf("token=%q 停用時應放行，status = %d", token, rec.Code)
		}
		if v.calls != 0 {
			t.Errorf("token=%q 停用時不應呼叫 siteverify", token)
		}
	}
}

func TestTurnstile_DisabledAdminWithoutTokenPasses(t *testing.T) {
	v := &stubVerifier{}

	rec, reached := runTurnstile(&stubFlags{enabled: false}, v, true, "")

	if rec.Code != http.StatusCreated || !*reached || v.calls != 0 {
		t.Errorf("管理員未帶 token 停用時應放行且不驗證：status=%d calls=%d", rec.Code, v.calls)
	}
}

func TestTurnstile_DisabledAdminWithTokenIsVerified(t *testing.T) {
	v := &stubVerifier{result: turnstile.ErrRejected}

	rec, reached := runTurnstile(&stubFlags{enabled: false}, v, true, "bad")

	if v.calls != 1 || v.token != "bad" {
		t.Fatalf("管理員預覽應向 siteverify 驗證：calls=%d token=%q", v.calls, v.token)
	}
	if rec.Code != http.StatusForbidden || codeOf(rec) != "TURNSTILE_FAILED" || *reached {
		t.Errorf("驗證失敗應 403 TURNSTILE_FAILED 且不進 handler：%d %s", rec.Code, codeOf(rec))
	}
}

func TestTurnstile_DisabledAdminValidTokenPasses(t *testing.T) {
	v := &stubVerifier{}

	rec, reached := runTurnstile(&stubFlags{enabled: false}, v, true, "good")

	if rec.Code != http.StatusCreated || !*reached || v.calls != 1 {
		t.Errorf("預覽 token 有效應放行：status=%d calls=%d", rec.Code, v.calls)
	}
}

func TestTurnstile_EnabledWithoutTokenIs403EvenForAdmin(t *testing.T) {
	for _, admin := range []bool{false, true} {
		v := &stubVerifier{}
		rec, reached := runTurnstile(&stubFlags{enabled: true}, v, admin, "")

		if rec.Code != http.StatusForbidden || codeOf(rec) != "TURNSTILE_FAILED" || *reached {
			t.Errorf("admin=%v 缺 token：status=%d code=%s", admin, rec.Code, codeOf(rec))
		}
		if v.calls != 0 {
			t.Errorf("缺 token 不應呼叫 siteverify")
		}
	}
}

func TestTurnstile_EnabledVerifiesWithClientIP(t *testing.T) {
	v := &stubVerifier{}

	rec, reached := runTurnstile(&stubFlags{enabled: true}, v, false, "tok")

	if rec.Code != http.StatusCreated || !*reached {
		t.Errorf("驗證通過應放行：status=%d", rec.Code)
	}
	if v.calls != 1 || v.token != "tok" || v.ip != "203.0.113.7" {
		t.Errorf("應以 token 與用戶端 IP 驗證：%+v", v)
	}
}

func TestTurnstile_EnabledRejectedIs403(t *testing.T) {
	v := &stubVerifier{result: turnstile.ErrRejected}

	rec, reached := runTurnstile(&stubFlags{enabled: true}, v, false, "bad")

	if rec.Code != http.StatusForbidden || codeOf(rec) != "TURNSTILE_FAILED" || *reached {
		t.Errorf("status=%d code=%s", rec.Code, codeOf(rec))
	}
}

func TestTurnstile_UnavailableCasesAre503(t *testing.T) {
	cases := map[string]error{
		"secret 未設定": turnstile.ErrNotConfigured,
		"逾時或連線失敗":    errors.New("context deadline exceeded"),
	}
	for name, verr := range cases {
		rec, reached := runTurnstile(&stubFlags{enabled: true}, &stubVerifier{result: verr}, false, "tok")

		if rec.Code != http.StatusServiceUnavailable || codeOf(rec) != "TURNSTILE_UNAVAILABLE" || *reached {
			t.Errorf("%s：status=%d code=%s", name, rec.Code, codeOf(rec))
		}
	}
}

func TestTurnstile_FlagReadErrorIs500AndNeverVerifies(t *testing.T) {
	for _, admin := range []bool{false, true} {
		for _, flagErr := range []error{errors.New("db down"), apperror.Internal(errors.New("db"), "取得功能開關失敗")} {
			v := &stubVerifier{}
			rec, reached := runTurnstile(&stubFlags{err: flagErr}, v, admin, "tok")

			if rec.Code != http.StatusInternalServerError || *reached || v.calls != 0 {
				t.Errorf("讀取開關失敗應 500 且不放行：status=%d calls=%d", rec.Code, v.calls)
			}
		}
	}
}

func TestTurnstile_QueriesTurnstileFlag(t *testing.T) {
	flags := &stubFlags{}

	runTurnstile(flags, &stubVerifier{}, false, "")

	if len(flags.keys) != 1 || flags.keys[0] != "turnstile" {
		t.Errorf("應查詢 turnstile 開關，得到 %v", flags.keys)
	}
}
