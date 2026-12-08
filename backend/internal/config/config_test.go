// backend/internal/config/config_test.go
// config 套件單元測試：驗證環境變數載入、預設值與必要變數 fail-fast

package config

import (
	"strings"
	"testing"
	"time"
)

// setRequiredEnv 設定全部必要環境變數，作為各測試的共用 Arrange 基礎
func setRequiredEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DB_HOST", "localhost")
	t.Setenv("DB_USER", "duck")
	t.Setenv("DB_PASSWORD", "secret")
	t.Setenv("DB_NAME", "littleduck")
	t.Setenv("ADMIN_USERNAME", "admin")
	t.Setenv("ADMIN_PASSWORD", "admin-pass")
	t.Setenv("JWT_SECRET", "test-secret")
	t.Setenv("JWT_TTL", "24h")
}

func TestLoad_ReadsAllEnvironmentVariables(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("PORT", "9000")
	t.Setenv("GIN_MODE", "release")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_SSLMODE", "require")
	t.Setenv("LOG_LEVEL", "warn")
	t.Setenv("ECPAY_MERCHANT_ID", "2000132")
	t.Setenv("ECPAY_HASH_KEY", "key")
	t.Setenv("ECPAY_HASH_IV", "iv")
	t.Setenv("ECPAY_ENV", "production")
	t.Setenv("ECPAY_RETURN_URL", "https://api.example.com/cb")
	t.Setenv("ECPAY_CLIENT_BACK_URL", "https://www.example.com/sponsor/result")

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatalf("Load() 應成功，卻回傳錯誤: %v", err)
	}
	if cfg.Server.Port != "9000" || cfg.Server.GinMode != "release" {
		t.Errorf("Server 組態錯誤: %+v", cfg.Server)
	}
	if cfg.DB.Host != "localhost" || cfg.DB.Port != "5433" || cfg.DB.User != "duck" ||
		cfg.DB.Password != "secret" || cfg.DB.Name != "littleduck" || cfg.DB.SSLMode != "require" {
		t.Errorf("DB 組態錯誤: %+v", cfg.DB)
	}
	if cfg.Log.Level != "warn" {
		t.Errorf("Log 組態錯誤: %+v", cfg.Log)
	}
	if cfg.ECPay.MerchantID != "2000132" || cfg.ECPay.HashKey != "key" ||
		cfg.ECPay.HashIV != "iv" || cfg.ECPay.Env != "production" ||
		cfg.ECPay.ReturnURL != "https://api.example.com/cb" ||
		cfg.ECPay.ClientBackURL != "https://www.example.com/sponsor/result" {
		t.Errorf("ECPay 組態錯誤: %+v", cfg.ECPay)
	}
	if cfg.Auth.AdminUsername != "admin" || cfg.Auth.AdminPassword != "admin-pass" ||
		cfg.Auth.JWTSecret != "test-secret" || cfg.Auth.JWTTTL != 24*time.Hour {
		t.Errorf("Auth 組態錯誤: %+v", cfg.Auth)
	}
}

func TestLoad_ParsesJWTTTLAsSecondsWhenBareInteger(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("JWT_TTL", "3600")

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatalf("Load() 應成功，卻回傳錯誤: %v", err)
	}
	if cfg.Auth.JWTTTL != time.Hour {
		t.Errorf("JWT_TTL=3600 應解析為 1h，得到 %v", cfg.Auth.JWTTTL)
	}
}

func TestLoad_FailsWhenJWTTTLInvalid(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("JWT_TTL", "not-a-duration")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("JWT_TTL 格式錯誤時 Load() 應回傳錯誤")
	}
	if !strings.Contains(err.Error(), "JWT_TTL") {
		t.Errorf("錯誤訊息應提及 JWT_TTL，得到 %q", err.Error())
	}
}

func TestLoad_FailsFastWhenAuthVariableMissing(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("JWT_SECRET", "")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("缺少 JWT_SECRET 時 Load() 應回傳錯誤")
	}
	if !strings.Contains(err.Error(), "JWT_SECRET") {
		t.Errorf("錯誤訊息應指出缺少 JWT_SECRET，得到 %q", err.Error())
	}
}

func TestLoad_AppliesDefaultsForOptionalVariables(t *testing.T) {
	// Arrange：只設必要變數，選填變數清空以觸發預設值
	setRequiredEnv(t)
	t.Setenv("PORT", "")
	t.Setenv("GIN_MODE", "")
	t.Setenv("DB_PORT", "")
	t.Setenv("DB_SSLMODE", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("ECPAY_ENV", "")

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatalf("Load() 應成功，卻回傳錯誤: %v", err)
	}
	if cfg.Server.Port != "8080" {
		t.Errorf("PORT 預設值應為 8080，得到 %q", cfg.Server.Port)
	}
	if cfg.Server.GinMode != "debug" {
		t.Errorf("GIN_MODE 預設值應為 debug，得到 %q", cfg.Server.GinMode)
	}
	if cfg.DB.Port != "5432" {
		t.Errorf("DB_PORT 預設值應為 5432，得到 %q", cfg.DB.Port)
	}
	if cfg.DB.SSLMode != "disable" {
		t.Errorf("DB_SSLMODE 預設值應為 disable，得到 %q", cfg.DB.SSLMode)
	}
	if cfg.Log.Level != "info" {
		t.Errorf("LOG_LEVEL 預設值應為 info，得到 %q", cfg.Log.Level)
	}
	if cfg.ECPay.Env != "stage" {
		t.Errorf("ECPAY_ENV 預設值應為 stage，得到 %q", cfg.ECPay.Env)
	}
}

func TestLoad_FailsFastWhenRequiredVariableMissing(t *testing.T) {
	// Arrange：設好必要變數後清空 DB_HOST 模擬缺漏
	setRequiredEnv(t)
	t.Setenv("DB_HOST", "")

	// Act
	cfg, err := Load()

	// Assert
	if err == nil {
		t.Fatal("缺少 DB_HOST 時 Load() 應回傳錯誤")
	}
	if cfg != nil {
		t.Errorf("失敗時不應回傳 config，得到 %+v", cfg)
	}
	if !strings.Contains(err.Error(), "DB_HOST") {
		t.Errorf("錯誤訊息應指出缺少的變數名稱，得到 %q", err.Error())
	}
}

func TestLoad_ReportsAllMissingRequiredVariables(t *testing.T) {
	// Arrange：全部必要變數皆缺漏
	t.Setenv("DB_HOST", "")
	t.Setenv("DB_USER", "")
	t.Setenv("DB_PASSWORD", "")
	t.Setenv("DB_NAME", "")

	// Act
	_, err := Load()

	// Assert
	if err == nil {
		t.Fatal("缺少全部必要變數時 Load() 應回傳錯誤")
	}
	for _, name := range []string{"DB_HOST", "DB_USER", "DB_PASSWORD", "DB_NAME"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("錯誤訊息應包含 %s，得到 %q", name, err.Error())
		}
	}
}

func TestDBConfig_DSNComposesConnectionString(t *testing.T) {
	// Arrange
	db := DBConfig{
		Host: "db", Port: "5432", User: "duck",
		Password: "secret", Name: "littleduck", SSLMode: "disable",
	}

	// Act
	dsn := db.DSN()

	// Assert
	want := "host=db port=5432 user=duck password=secret dbname=littleduck sslmode=disable"
	if dsn != want {
		t.Errorf("DSN() = %q, want %q", dsn, want)
	}
}

func TestECPayConfig_Configured(t *testing.T) {
	full := ECPayConfig{MerchantID: "m", HashKey: "k", HashIV: "i", ReturnURL: "r", ClientBackURL: "c"}
	tests := []struct {
		name   string
		mutate func(c *ECPayConfig)
		want   bool
	}{
		{"全部設定", func(c *ECPayConfig) {}, true},
		{"缺 MerchantID", func(c *ECPayConfig) { c.MerchantID = "" }, false},
		{"缺 HashKey", func(c *ECPayConfig) { c.HashKey = "" }, false},
		{"缺 HashIV", func(c *ECPayConfig) { c.HashIV = "" }, false},
		{"缺 ReturnURL", func(c *ECPayConfig) { c.ReturnURL = "" }, false},
		{"缺 ClientBackURL", func(c *ECPayConfig) { c.ClientBackURL = "" }, false},
		{"全空", func(c *ECPayConfig) { *c = ECPayConfig{} }, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := full
			tc.mutate(&c)
			if got := c.Configured(); got != tc.want {
				t.Errorf("Configured() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLoad_SecurityDefaults(t *testing.T) {
	// Arrange
	setRequiredEnv(t)

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatalf("Load() 應成功: %v", err)
	}
	got := strings.Join(cfg.Security.CORSAllowedOrigins, ",")
	if got != "http://localhost:3000,http://localhost:3100" || !cfg.Security.CORSIsDefault {
		t.Errorf("CORS 預設值錯誤: %q default=%v", got, cfg.Security.CORSIsDefault)
	}
	if len(cfg.Security.TrustedProxies) != 5 || cfg.Security.TrustedProxies[0] != "127.0.0.1/8" {
		t.Errorf("TrustedProxies 預設值錯誤: %v", cfg.Security.TrustedProxies)
	}
	if cfg.Security.TurnstileSecret != "" {
		t.Errorf("TurnstileSecret 預設應為空")
	}
}

func TestLoad_SecurityCustomValues(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("CORS_ALLOWED_ORIGINS", " https://www.example.com/ , https://example.com ,")
	t.Setenv("TRUSTED_PROXIES", "10.1.2.3, 192.168.0.0/16")
	t.Setenv("TURNSTILE_SECRET_KEY", "s3cret")

	// Act
	cfg, err := Load()

	// Assert
	if err != nil {
		t.Fatalf("Load() 應成功: %v", err)
	}
	if got := strings.Join(cfg.Security.CORSAllowedOrigins, "|"); got != "https://www.example.com|https://example.com" {
		t.Errorf("CORS 應去空白與結尾斜線: %q", got)
	}
	if cfg.Security.CORSIsDefault {
		t.Error("自訂清單不應標為預設")
	}
	if got := strings.Join(cfg.Security.TrustedProxies, "|"); got != "10.1.2.3|192.168.0.0/16" {
		t.Errorf("TrustedProxies 錯誤: %q", got)
	}
	if cfg.Security.TurnstileSecret != "s3cret" {
		t.Errorf("TurnstileSecret 錯誤")
	}
}

func TestLoad_InvalidTrustedProxiesFailsFast(t *testing.T) {
	// Arrange
	setRequiredEnv(t)
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8,not-an-ip")

	// Act
	cfg, err := Load()

	// Assert
	if err == nil || cfg != nil {
		t.Fatal("無效 TRUSTED_PROXIES 應讓 Load 回傳錯誤")
	}
	if !strings.Contains(err.Error(), "not-an-ip") {
		t.Errorf("錯誤應指出無效項目: %v", err)
	}
}

func TestLoad_SwaggerEnabled(t *testing.T) {
	cases := []struct {
		name string
		mode string
		raw  string
		want bool
	}{
		{"debug 未設定", "debug", "", true},
		{"release 未設定", "release", "", false},
		{"release 設 true", "release", "true", true},
		{"debug 設 false", "debug", "false", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setRequiredEnv(t)
			t.Setenv("GIN_MODE", tc.mode)
			t.Setenv("SWAGGER_ENABLED", tc.raw)

			cfg, err := Load()

			if err != nil {
				t.Fatalf("Load 不應失敗：%v", err)
			}
			if cfg.Server.SwaggerEnabled != tc.want {
				t.Errorf("SwaggerEnabled = %v, want %v", cfg.Server.SwaggerEnabled, tc.want)
			}
		})
	}
}

func TestLoad_SwaggerEnabledInvalidValueFails(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("SWAGGER_ENABLED", "yes")

	_, err := Load()

	if err == nil || !strings.Contains(err.Error(), "SWAGGER_ENABLED") || !strings.Contains(err.Error(), "true") {
		t.Fatalf("應回含 SWAGGER_ENABLED 與允許值的錯誤，得到 %v", err)
	}
}
