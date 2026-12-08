// backend/internal/config/config.go
// 以 os.Getenv() 集中讀取全部環境變數組態，缺少必要變數時回傳錯誤以達成啟動 fail-fast

package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// ServerConfig HTTP 伺服器相關組態
type ServerConfig struct {
	Port    string // PORT，預設 8080
	GinMode string // GIN_MODE：debug / release / test，預設 debug

	SwaggerEnabled bool // SWAGGER_ENABLED：true / false；未設定時 release 為 false，其餘為 true
}

// DBConfig PostgreSQL 連線組態
type DBConfig struct {
	Host     string // DB_HOST（必要）
	Port     string // DB_PORT，預設 5432
	User     string // DB_USER（必要）
	Password string // DB_PASSWORD（必要）
	Name     string // DB_NAME（必要）
	SSLMode  string // DB_SSLMODE，預設 disable
}

// DSN 組成 GORM postgres driver 使用的連線字串
func (d DBConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode,
	)
}

// LogConfig 日誌組態
type LogConfig struct {
	Level string // LOG_LEVEL：debug / info / warn / error，預設 info
}

// AuthConfig 後台管理員驗證組態（全部必要）
type AuthConfig struct {
	AdminUsername string        // ADMIN_USERNAME（必要）：唯一管理員帳號
	AdminPassword string        // ADMIN_PASSWORD（必要）：唯一管理員密碼
	JWTSecret     string        // JWT_SECRET（必要）：HS256 簽章秘鑰
	JWTTTL        time.Duration // JWT_TTL（必要）：權杖有效期（Go duration，如 24h）
}

// ECPayConfig 綠界金流組態（允許留空；設定不完整時建立付款回 503，不影響服務啟動）
type ECPayConfig struct {
	MerchantID    string // ECPAY_MERCHANT_ID
	HashKey       string // ECPAY_HASH_KEY
	HashIV        string // ECPAY_HASH_IV
	Env           string // ECPAY_ENV：stage / production，預設 stage
	ReturnURL     string // ECPAY_RETURN_URL：綠界 server-to-server 付款結果通知網址
	ClientBackURL string // ECPAY_CLIENT_BACK_URL：付款後導回前台的網址
}

// Configured 回傳建立付款所需的設定是否齊全（MerchantID、HashKey、HashIV、ReturnURL、ClientBackURL 皆非空）
func (c ECPayConfig) Configured() bool {
	return c.MerchantID != "" && c.HashKey != "" && c.HashIV != "" &&
		c.ReturnURL != "" && c.ClientBackURL != ""
}

// 安全相關預設值
var (
	// defaultCORSOrigins 未設定 CORS_ALLOWED_ORIGINS 時的本機開發來源
	defaultCORSOrigins = []string{"http://localhost:3000", "http://localhost:3100"}
	// defaultTrustedProxies 未設定 TRUSTED_PROXIES 時信任的私有網段（容器不對外開埠，只有同主機網路能連到）
	defaultTrustedProxies = []string{"127.0.0.1/8", "::1/128", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
)

// SecurityConfig 資安相關組態
type SecurityConfig struct {
	CORSAllowedOrigins []string // CORS_ALLOWED_ORIGINS：逗號分隔，未設時為本機開發來源
	CORSIsDefault      bool     // 是否使用預設來源清單（供 release 模式啟動警告）
	TrustedProxies     []string // TRUSTED_PROXIES：逗號分隔 IP／CIDR，未設時為私有網段
	TurnstileSecret    string   // TURNSTILE_SECRET_KEY（選填）：Cloudflare Turnstile 伺服器端 secret
}

// Config 全部組態的彙總 struct，於啟動時載入一次後注入各層
type Config struct {
	Server ServerConfig
	DB     DBConfig
	Log    LogConfig
	Auth   AuthConfig
	ECPay  ECPayConfig

	Security SecurityConfig
}

// requiredVars 啟動時必須存在的環境變數
var requiredVars = []string{
	"DB_HOST", "DB_USER", "DB_PASSWORD", "DB_NAME",
	"ADMIN_USERNAME", "ADMIN_PASSWORD", "JWT_SECRET", "JWT_TTL",
}

// Load 讀取環境變數組成 Config；必要變數缺漏時回傳列出全部缺漏項的錯誤
func Load() (*Config, error) {
	if err := validateRequired(); err != nil {
		return nil, err
	}

	ttl, err := parseJWTTTL(os.Getenv("JWT_TTL"))
	if err != nil {
		return nil, err
	}

	security, err := loadSecurity()
	if err != nil {
		return nil, err
	}

	ginMode := getEnv("GIN_MODE", "debug")
	swaggerEnabled, err := parseSwaggerEnabled(os.Getenv("SWAGGER_ENABLED"), ginMode)
	if err != nil {
		return nil, err
	}

	return &Config{
		Security: security,
		Server: ServerConfig{
			Port:           getEnv("PORT", "8080"),
			GinMode:        ginMode,
			SwaggerEnabled: swaggerEnabled,
		},
		DB: DBConfig{
			Host:     os.Getenv("DB_HOST"),
			Port:     getEnv("DB_PORT", "5432"),
			User:     os.Getenv("DB_USER"),
			Password: os.Getenv("DB_PASSWORD"),
			Name:     os.Getenv("DB_NAME"),
			SSLMode:  getEnv("DB_SSLMODE", "disable"),
		},
		Log: LogConfig{
			Level: getEnv("LOG_LEVEL", "info"),
		},
		Auth: AuthConfig{
			AdminUsername: os.Getenv("ADMIN_USERNAME"),
			AdminPassword: os.Getenv("ADMIN_PASSWORD"),
			JWTSecret:     os.Getenv("JWT_SECRET"),
			JWTTTL:        ttl,
		},
		ECPay: ECPayConfig{
			MerchantID: os.Getenv("ECPAY_MERCHANT_ID"),
			HashKey:    os.Getenv("ECPAY_HASH_KEY"),
			HashIV:     os.Getenv("ECPAY_HASH_IV"),
			Env:        getEnv("ECPAY_ENV", "stage"),

			ReturnURL:     os.Getenv("ECPAY_RETURN_URL"),
			ClientBackURL: os.Getenv("ECPAY_CLIENT_BACK_URL"),
		},
	}, nil
}

// loadSecurity 讀取資安組態；TRUSTED_PROXIES 含無法解析的項目時回傳錯誤（fail-fast）
func loadSecurity() (SecurityConfig, error) {
	origins := splitList(os.Getenv("CORS_ALLOWED_ORIGINS"))
	for i, o := range origins {
		origins[i] = strings.TrimRight(o, "/")
	}
	isDefault := len(origins) == 0
	if isDefault {
		origins = append([]string(nil), defaultCORSOrigins...)
	}

	proxies := splitList(os.Getenv("TRUSTED_PROXIES"))
	if len(proxies) == 0 {
		proxies = append([]string(nil), defaultTrustedProxies...)
	}
	for _, p := range proxies {
		if err := validateIPOrCIDR(p); err != nil {
			return SecurityConfig{}, fmt.Errorf("TRUSTED_PROXIES 含無法解析的項目 %q（需為 IP 或 CIDR）", p)
		}
	}

	return SecurityConfig{
		CORSAllowedOrigins: origins,
		CORSIsDefault:      isDefault,
		TrustedProxies:     proxies,
		TurnstileSecret:    os.Getenv("TURNSTILE_SECRET_KEY"),
	}, nil
}

// splitList 以逗號切分並去除空白與空項目
func splitList(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// validateIPOrCIDR 檢查字串是否為合法 IP 或 CIDR
func validateIPOrCIDR(v string) error {
	if _, _, err := net.ParseCIDR(v); err == nil {
		return nil
	}
	if net.ParseIP(v) != nil {
		return nil
	}
	return fmt.Errorf("invalid")
}

// validateRequired 檢查必要變數，一次回報全部缺漏項
func validateRequired() error {
	var missing []string
	for _, name := range requiredVars {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("缺少必要環境變數: %s", strings.Join(missing, ", "))
	}
	return nil
}

// parseJWTTTL 解析 JWT_TTL：支援 Go duration 字面（如 24h、30m），
// 或純數字時視為秒；解析失敗或非正值回傳錯誤以達成啟動 fail-fast。
func parseJWTTTL(raw string) (time.Duration, error) {
	if secs, err := strconv.Atoi(raw); err == nil {
		raw = fmt.Sprintf("%ds", secs)
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("JWT_TTL 格式錯誤（需為 Go duration 如 24h 或秒數）: %q", raw)
	}
	if d <= 0 {
		return 0, fmt.Errorf("JWT_TTL 必須為正值，得到 %q", raw)
	}
	return d, nil
}

// parseSwaggerEnabled 解析 SWAGGER_ENABLED：空值時 release 模式為 false、其他模式為 true；
// 只接受 "true" 與 "false"，其他值回傳錯誤以達成啟動 fail-fast。
func parseSwaggerEnabled(raw, ginMode string) (bool, error) {
	switch raw {
	case "":
		return ginMode != "release", nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("SWAGGER_ENABLED 只接受 true 或 false，得到 %q", raw)
}

// getEnv 讀取環境變數，空值時回傳預設值
func getEnv(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
