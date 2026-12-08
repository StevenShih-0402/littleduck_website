// backend/internal/router/router.go
// Gin engine 組裝：掛載 middleware、註冊路由（health、公開 /api/v1、受保護 /api/v1）

package router

import (
	"errors"
	"time"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
	"go.uber.org/zap"
	"gorm.io/gorm"

	_ "littleduck-backend/docs"
	"littleduck-backend/internal/config"
	"littleduck-backend/internal/controller"
	"littleduck-backend/internal/middleware"
	"littleduck-backend/internal/pkg/ratelimit"
	"littleduck-backend/internal/repository"
	"littleduck-backend/internal/service"
	"littleduck-backend/internal/service/auth"
	"littleduck-backend/internal/service/payment"
	"littleduck-backend/internal/service/turnstile"
)

// gormPinger 將 *gorm.DB 適配為 controller.Pinger
type gormPinger struct {
	db *gorm.DB
}

// Ping 檢查底層資料庫連線
func (p gormPinger) Ping() error {
	if p.db == nil {
		return errors.New("資料庫未初始化")
	}
	sqlDB, err := p.db.DB()
	if err != nil {
		return err
	}
	return sqlDB.Ping()
}

// 公開寫入端點的限流（依用戶端 IP，固定視窗）
const (
	loginRateLimit    = 10
	loginRateWindow   = time.Minute
	commentRateLimit  = 5
	commentRateWindow = 10 * time.Minute
	paymentRateLimit  = 10
	paymentRateWindow = 10 * time.Minute
)

// deps 可注入的外部相依與時間來源，供 router 測試使用；零值代表使用正式實作
type deps struct {
	now      func() time.Time
	features service.FeatureService
	verifier turnstile.Verifier
	audit    service.AuditRecorder
}

// maxRecommendedJWTTTL release 模式建議的 JWT 效期上限，超過時啟動寫 warn
const maxRecommendedJWTTTL = 12 * time.Hour

// New 建立掛好 middleware 與路由的 Gin engine
func New(cfg *config.Config, log *zap.Logger, db *gorm.DB) *gin.Engine {
	return newEngine(cfg, log, db, deps{})
}

// newEngine 依注入的相依組裝 engine
func newEngine(cfg *config.Config, log *zap.Logger, db *gorm.DB, d deps) *gin.Engine {
	gin.SetMode(cfg.Server.GinMode)

	r := gin.New()
	// 只信任設定的反向代理提供的轉送標頭；清單已在 config.Load 驗證，這裡不會失敗
	if err := r.SetTrustedProxies(cfg.Security.TrustedProxies); err != nil {
		log.Error("設定信任代理失敗，改為不信任任何轉送標頭", zap.Error(err))
		_ = r.SetTrustedProxies(nil)
	}
	if cfg.Server.GinMode == gin.ReleaseMode && cfg.Security.CORSIsDefault {
		log.Warn("CORS_ALLOWED_ORIGINS 未設定，release 模式仍使用預設的 localhost 來源；前台跨網域 API 呼叫會被瀏覽器擋下")
	}

	if cfg.Server.GinMode == gin.ReleaseMode && cfg.Auth.JWTTTL > maxRecommendedJWTTTL {
		log.Warn("JWT_TTL 超過建議上限，release 模式建議縮短權杖有效期",
			zap.Duration("jwt_ttl", cfg.Auth.JWTTTL),
			zap.Duration("recommended_max", maxRecommendedJWTTTL))
	}

	r.Use(
		middleware.Recovery(log),
		middleware.RequestLogger(log),
		middleware.ErrorHandler(log),
		middleware.SecurityHeaders(),
		middleware.CORS(cfg.Security.CORSAllowedOrigins),
	)

	healthCtrl := controller.NewHealthController(gormPinger{db: db})
	r.GET("/health", healthCtrl.Check)

	// 各層組裝
	authSvc := auth.NewService(cfg.Auth)
	authCtrl := controller.NewAuthController(authSvc)
	articleCtrl := controller.NewArticleController(
		service.NewArticleService(repository.NewArticleRepository(db)),
	)
	featureSvc := d.features
	if featureSvc == nil {
		featureSvc = service.NewFeatureService(repository.NewFeatureRepository(db))
	}
	verifier := d.verifier
	if verifier == nil {
		verifier = turnstile.NewVerifier(cfg.Security.TurnstileSecret)
	}
	auditSvc := d.audit
	if auditSvc == nil {
		auditSvc = service.NewAuditService(repository.NewAuditRepository(db))
	}
	botCheck := middleware.Turnstile(verifier, featureSvc)
	featureCtrl := controller.NewFeatureController(featureSvc)
	commentCtrl := controller.NewCommentController(
		service.NewCommentService(repository.NewCommentRepository(db), featureSvc),
	)
	settingCtrl := controller.NewSettingController(
		service.NewSettingService(repository.NewSettingRepository(db)),
	)
	statCtrl := controller.NewStatController(
		service.NewStatService(repository.NewStatRepository(db)),
	)
	donationCtrl := controller.NewDonationController(
		service.NewDonationService(repository.NewDonationRepository(db)),
	)
	paymentCtrl := controller.NewPaymentController(service.NewPaymentService(
		repository.NewDonationRepository(db), featureSvc, payment.NewECPayService(cfg.ECPay), cfg.ECPay,
	))

	// 限流器：每個端點各自計數
	loginLimit := middleware.RateLimit(ratelimit.New(loginRateLimit, loginRateWindow, d.now))
	commentLimit := middleware.RateLimit(ratelimit.New(commentRateLimit, commentRateWindow, d.now))
	paymentLimit := middleware.RateLimit(ratelimit.New(paymentRateLimit, paymentRateWindow, d.now))
	loginGuard := middleware.LoginGuard(
		middleware.LoginGuardMaxFailures, middleware.LoginGuardWindow, middleware.LoginGuardBlock, d.now,
	)

	// 公開路由群組（免驗證）
	v1 := r.Group("/api/v1")
	{
		v1.POST("/auth/login", middleware.LoginAudit(auditSvc, log), loginLimit, loginGuard, botCheck, authCtrl.Login)

		v1.GET("/articles", articleCtrl.List)
		v1.GET("/articles/:id", articleCtrl.Get)

		v1.GET("/comments", commentCtrl.List)
		// 選用驗證：有效管理員權杖可略過功能開關（預覽），無效權杖視同訪客
		v1.POST("/comments", commentLimit, middleware.OptionalAuth(authSvc), botCheck, commentCtrl.Create)

		v1.GET("/features", featureCtrl.Public)

		v1.GET("/settings", settingCtrl.Get)

		v1.POST("/stats/pageview", statCtrl.RecordPageview)

		// 選用驗證：有效管理員權杖可略過功能開關（預覽），無效權杖視同訪客
		v1.POST("/payments", paymentLimit, middleware.OptionalAuth(authSvc), botCheck, paymentCtrl.Create)
		v1.POST("/payments/ecpay/callback", paymentCtrl.ECPayCallback)
		v1.GET("/payments/:trade_no", paymentCtrl.Status)
	}

	// 受保護路由群組（需管理員 JWT）
	admin := r.Group("/api/v1")
	// 稽核排在 Auth 前面，權杖無效被拒的寫入嘗試也記得到
	admin.Use(middleware.Audit(auditSvc, log), middleware.Auth(authSvc))
	{
		admin.GET("/admin/articles", articleCtrl.AdminList)
		admin.POST("/articles", articleCtrl.Create)
		admin.PUT("/articles/:id", articleCtrl.Update)
		admin.DELETE("/articles/:id", articleCtrl.Delete)

		admin.GET("/admin/comments", commentCtrl.AdminList)
		admin.PUT("/comments/:id/status", commentCtrl.UpdateStatus)
		admin.PUT("/comments/:id/reply", commentCtrl.Reply)

		admin.PUT("/settings", settingCtrl.Update)

		admin.GET("/admin/features", featureCtrl.AdminList)
		admin.PUT("/features/:key", featureCtrl.Update)

		admin.GET("/stats", statCtrl.Daily)

		admin.GET("/donations", donationCtrl.List)
	}

	// Swagger UI 依 SWAGGER_ENABLED 掛載；未掛載時 /swagger/* 落到預設 404
	if cfg.Server.SwaggerEnabled {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	return r
}
