// backend/internal/service/payment_expiry.go
// 待付款逾時：定期把超過時限仍為 pending 的贊助紀錄標為 expired（SDP-243）

package service

import (
	"context"
	"time"

	"go.uber.org/zap"

	"littleduck-backend/internal/repository"
)

const (
	// PaymentPendingTTL 待付款時限：建立後超過此時間仍為 pending 即轉 expired
	PaymentPendingTTL = 24 * time.Hour
	// paymentExpiryInterval 逾時檢查間隔
	paymentExpiryInterval = time.Hour
)

// PaymentExpirer 定期處理逾時的 pending 贊助紀錄
type PaymentExpirer struct {
	repo     repository.DonationRepository
	logger   *zap.Logger
	now      func() time.Time
	ttl      time.Duration
	interval time.Duration
}

// NewPaymentExpirer 建立 PaymentExpirer（時限 24 小時、每小時檢查一次）
func NewPaymentExpirer(repo repository.DonationRepository, logger *zap.Logger) *PaymentExpirer {
	return &PaymentExpirer{
		repo:     repo,
		logger:   logger,
		now:      time.Now,
		ttl:      PaymentPendingTTL,
		interval: paymentExpiryInterval,
	}
}

// ExpireStale 把建立時間早於 now-ttl 的 pending 紀錄標為 expired，回傳影響列數
func (e *PaymentExpirer) ExpireStale() (int64, error) {
	return e.repo.ExpirePendingBefore(e.now().Add(-e.ttl))
}

// Run 先執行一次，之後每個 interval 執行；ctx 取消即返回。錯誤只記 Warn，不中止
func (e *PaymentExpirer) Run(ctx context.Context) {
	e.runOnce()
	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.runOnce()
		}
	}
}

func (e *PaymentExpirer) runOnce() {
	n, err := e.ExpireStale()
	if err != nil {
		e.logger.Warn("待付款逾時處理失敗", zap.Error(err))
		return
	}
	if n > 0 {
		e.logger.Info("待付款逾時處理完成", zap.Int64("expired", n))
	}
}
