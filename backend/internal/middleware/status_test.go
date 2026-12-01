// backend/internal/middleware/status_test.go
// finalStatus 單元測試：已寫出回應、AppError、非 AppError、無錯誤四種情況

package middleware

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"littleduck-backend/internal/pkg/apperror"
)

// runFinalStatus 讓 handler 先執行，再於其後讀取 finalStatus
func runFinalStatus(t *testing.T, handler gin.HandlerFunc) int {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	got := -1
	r.Use(func(c *gin.Context) {
		c.Next()
		got = finalStatus(c)
	})
	r.GET("/x", handler)
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/x", nil))
	return got
}

func TestFinalStatus_WrittenResponseWins(t *testing.T) {
	got := runFinalStatus(t, func(c *gin.Context) {
		_ = c.Error(apperror.Unauthorized("x")) // 即使有錯誤，已寫出的回應為準
		c.Status(http.StatusCreated)
		c.Writer.WriteHeaderNow()
	})

	if got != http.StatusCreated {
		t.Errorf("finalStatus = %d, want 201", got)
	}
}

func TestFinalStatus_AppErrorUsesItsStatus(t *testing.T) {
	got := runFinalStatus(t, func(c *gin.Context) {
		_ = c.Error(apperror.RateLimited("slow"))
		c.Abort()
	})

	if got != http.StatusTooManyRequests {
		t.Errorf("finalStatus = %d, want 429", got)
	}
}

func TestFinalStatus_LastErrorWins(t *testing.T) {
	got := runFinalStatus(t, func(c *gin.Context) {
		_ = c.Error(apperror.Unauthorized("first"))
		_ = c.Error(apperror.NotFound("last"))
	})

	if got != http.StatusNotFound {
		t.Errorf("finalStatus = %d, want 404", got)
	}
}

func TestFinalStatus_NonAppErrorIs500(t *testing.T) {
	got := runFinalStatus(t, func(c *gin.Context) {
		_ = c.Error(errors.New("boom"))
	})

	if got != http.StatusInternalServerError {
		t.Errorf("finalStatus = %d, want 500", got)
	}
}

func TestFinalStatus_NoErrorNoWriteIs200(t *testing.T) {
	got := runFinalStatus(t, func(c *gin.Context) {})

	if got != http.StatusOK {
		t.Errorf("finalStatus = %d, want 200", got)
	}
}
