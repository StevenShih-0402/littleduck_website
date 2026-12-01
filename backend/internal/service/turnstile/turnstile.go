// backend/internal/service/turnstile/turnstile.go
// Cloudflare Turnstile siteverify 用戶端：以 secret、token 與用戶端 IP 驗證前台元件產生的 token

package turnstile

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SiteverifyURL Cloudflare 官方驗證端點
const SiteverifyURL = "https://challenges.cloudflare.com/turnstile/v0/siteverify"

// DefaultTimeout 呼叫 siteverify 的逾時上限
const DefaultTimeout = 5 * time.Second

var (
	// ErrNotConfigured 伺服器端 secret 未設定
	ErrNotConfigured = errors.New("turnstile: secret 未設定")
	// ErrRejected siteverify 回應 success: false（token 無效、過期或已使用過）
	ErrRejected = errors.New("turnstile: token 驗證未通過")
)

// Verifier 驗證 Turnstile token。
// 回傳 nil＝通過；ErrRejected＝token 不通過；ErrNotConfigured 或其他錯誤（逾時、連線失敗、非 200、回應無法解析）
// 代表無法完成驗證。錯誤訊息與日誌 MUST NOT 含 secret 與 token。
type Verifier interface {
	Verify(ctx context.Context, token, remoteIP string) error
}

// siteverifyClient Verifier 的 HTTP 實作
type siteverifyClient struct {
	secret string
	url    string
	http   *http.Client
}

// NewVerifier 以 secret 建立驗證用戶端（正式端點、逾時 5 秒）
func NewVerifier(secret string) Verifier {
	return NewVerifierWith(secret, SiteverifyURL, DefaultTimeout)
}

// NewVerifierWith 可指定端點與逾時，供測試以 httptest 注入
func NewVerifierWith(secret, endpoint string, timeout time.Duration) Verifier {
	return &siteverifyClient{secret: secret, url: endpoint, http: &http.Client{Timeout: timeout}}
}

// siteverifyResponse siteverify 回應中本系統用到的欄位
type siteverifyResponse struct {
	Success bool `json:"success"`
}

// Verify 實作 Verifier
func (c *siteverifyClient) Verify(ctx context.Context, token, remoteIP string) error {
	if c.secret == "" {
		return ErrNotConfigured
	}

	form := url.Values{"secret": {c.secret}, "response": {token}}
	if remoteIP != "" {
		form.Set("remoteip", remoteIP)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("turnstile: 建立請求失敗")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.http.Do(req)
	if err != nil {
		// url.Error 只含 method 與 URL，不含 form body；仍只保留錯誤型別訊息避免任何外洩
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			return fmt.Errorf("turnstile: 呼叫 siteverify 失敗: %w", urlErr.Err)
		}
		return fmt.Errorf("turnstile: 呼叫 siteverify 失敗")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("turnstile: siteverify 回應 HTTP %d", resp.StatusCode)
	}
	var out siteverifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return fmt.Errorf("turnstile: siteverify 回應無法解析")
	}
	if !out.Success {
		return ErrRejected
	}
	return nil
}
