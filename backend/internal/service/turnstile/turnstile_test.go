// backend/internal/service/turnstile/turnstile_test.go
// siteverify 用戶端單元測試：以 httptest 涵蓋 success true／false、逾時、非 200、secret 為空

package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestVerify_SuccessSendsFormWithSecretTokenAndIP(t *testing.T) {
	var gotForm map[string]string
	var gotMethod, gotType string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		gotMethod, gotType = r.Method, r.Header.Get("Content-Type")
		gotForm = map[string]string{
			"secret": r.PostForm.Get("secret"), "response": r.PostForm.Get("response"), "remoteip": r.PostForm.Get("remoteip"),
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	v := NewVerifierWith("sec", srv.URL, time.Second)

	err := v.Verify(context.Background(), "tok", "203.0.113.7")

	if err != nil {
		t.Fatalf("success true 應通過: %v", err)
	}
	if gotMethod != http.MethodPost || !strings.HasPrefix(gotType, "application/x-www-form-urlencoded") {
		t.Errorf("應以 form POST：%s %s", gotMethod, gotType)
	}
	if gotForm["secret"] != "sec" || gotForm["response"] != "tok" || gotForm["remoteip"] != "203.0.113.7" {
		t.Errorf("form 內容錯誤: %v", gotForm)
	}
}

func TestVerify_SuccessFalseIsRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
	}))
	defer srv.Close()

	err := NewVerifierWith("sec", srv.URL, time.Second).Verify(context.Background(), "bad", "")

	if !errors.Is(err, ErrRejected) {
		t.Errorf("err = %v, want ErrRejected", err)
	}
}

func TestVerify_TimeoutIsNotRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond):
		case <-r.Context().Done():
		}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	err := NewVerifierWith("sec", srv.URL, 50*time.Millisecond).Verify(context.Background(), "tok", "")

	if err == nil || errors.Is(err, ErrRejected) || errors.Is(err, ErrNotConfigured) {
		t.Errorf("逾時應為一般錯誤（無法驗證），得到 %v", err)
	}
}

func TestVerify_Non200IsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	err := NewVerifierWith("sec", srv.URL, time.Second).Verify(context.Background(), "tok", "")

	if err == nil || errors.Is(err, ErrRejected) {
		t.Errorf("非 200 應為無法驗證，得到 %v", err)
	}
}

func TestVerify_MalformedBodyIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<html>`))
	}))
	defer srv.Close()

	err := NewVerifierWith("sec", srv.URL, time.Second).Verify(context.Background(), "tok", "")

	if err == nil || errors.Is(err, ErrRejected) {
		t.Errorf("無法解析的回應應為無法驗證，得到 %v", err)
	}
}

func TestVerify_EmptySecretIsNotConfiguredAndMakesNoCall(t *testing.T) {
	called := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer srv.Close()

	err := NewVerifierWith("", srv.URL, time.Second).Verify(context.Background(), "tok", "")

	if !errors.Is(err, ErrNotConfigured) {
		t.Errorf("err = %v, want ErrNotConfigured", err)
	}
	if called {
		t.Error("secret 為空不應呼叫 siteverify")
	}
}

func TestVerify_ErrorsNeverContainSecretOrToken(t *testing.T) {
	cases := map[string]http.HandlerFunc{
		"500":       func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(500) },
		"malformed": func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("x")) },
	}
	for name, h := range cases {
		srv := httptest.NewServer(h)
		err := NewVerifierWith("TOPSECRET", srv.URL, time.Second).Verify(context.Background(), "SECRETTOKEN", "")
		srv.Close()
		if err == nil || strings.Contains(err.Error(), "TOPSECRET") || strings.Contains(err.Error(), "SECRETTOKEN") {
			t.Errorf("%s: 錯誤不應含 secret 或 token: %v", name, err)
		}
	}
	// 連線失敗（伺服器已關閉）
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := srv.URL
	srv.Close()
	err := NewVerifierWith("TOPSECRET", url, time.Second).Verify(context.Background(), "SECRETTOKEN", "")
	if err == nil || strings.Contains(err.Error(), "TOPSECRET") || strings.Contains(err.Error(), "SECRETTOKEN") {
		t.Errorf("連線失敗: 錯誤不應含 secret 或 token: %v", err)
	}
}

func TestNewVerifier_UsesOfficialEndpointAndTimeout(t *testing.T) {
	c := NewVerifier("s").(*siteverifyClient)

	if c.url != SiteverifyURL || c.http.Timeout != 5*time.Second {
		t.Errorf("url=%q timeout=%v", c.url, c.http.Timeout)
	}
}
