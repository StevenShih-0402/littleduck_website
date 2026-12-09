// backend/internal/service/payment_expiry_test.go
// PaymentExpirer 單元測試：cutoff 計算、錯誤不中止、ctx 取消返回

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"go.uber.org/zap"

	"littleduck-backend/internal/model"
)

// expiryRepo 記錄 ExpirePendingBefore 呼叫的 DonationRepository
type expiryRepo struct {
	*mockDonationRepo
	calls   atomic.Int32
	cutoff  atomic.Value // time.Time
	failing bool
}

func (r *expiryRepo) ExpirePendingBefore(cutoff time.Time) (int64, error) {
	r.calls.Add(1)
	r.cutoff.Store(cutoff)
	if r.failing {
		return 0, errors.New("db down")
	}
	return 1, nil
}

func newTestExpirer(repo *expiryRepo) *PaymentExpirer {
	e := NewPaymentExpirer(repo, zap.NewNop())
	e.now = func() time.Time { return payNow }
	return e
}

func TestPaymentExpirer_ExpireStaleUsesNowMinus24h(t *testing.T) {
	// Arrange
	repo := &expiryRepo{mockDonationRepo: newMockDonationRepo()}

	// Act
	n, err := newTestExpirer(repo).ExpireStale()

	// Assert
	if err != nil || n != 1 {
		t.Fatalf("得到 %d, %v", n, err)
	}
	if got := repo.cutoff.Load().(time.Time); !got.Equal(payNow.Add(-24 * time.Hour)) {
		t.Errorf("cutoff = %v, want %v", got, payNow.Add(-24*time.Hour))
	}
}

func TestPaymentExpirer_MockRepoOnlyExpiresOldPending(t *testing.T) {
	// Arrange：整合 mock 的條件語意
	old := model.Donation{ID: "A", Status: model.DonationStatusPending, CreatedAt: payNow.Add(-25 * time.Hour)}
	fresh := model.Donation{ID: "B", Status: model.DonationStatusPending, CreatedAt: payNow.Add(-23 * time.Hour)}
	paid := model.Donation{ID: "C", Status: model.DonationStatusPaid, CreatedAt: payNow.Add(-48 * time.Hour)}
	repo := newMockDonationRepo(old, fresh, paid)
	e := NewPaymentExpirer(repo, zap.NewNop())
	e.now = func() time.Time { return payNow }

	// Act
	n, _ := e.ExpireStale()

	// Assert
	if n != 1 || repo.rows["A"].Status != "expired" || repo.rows["B"].Status != "pending" || repo.rows["C"].Status != "paid" {
		t.Errorf("n=%d A=%s B=%s C=%s", n, repo.rows["A"].Status, repo.rows["B"].Status, repo.rows["C"].Status)
	}
}

func TestPaymentExpirer_RunSurvivesErrorsAndStopsOnCancel(t *testing.T) {
	// Arrange
	repo := &expiryRepo{mockDonationRepo: newMockDonationRepo(), failing: true}
	e := newTestExpirer(repo)
	e.interval = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	// Act
	go func() { e.Run(ctx); close(done) }()
	deadline := time.Now().Add(2 * time.Second)
	for repo.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(2 * time.Millisecond)
	}
	cancel()

	// Assert
	if repo.calls.Load() < 3 {
		t.Errorf("錯誤後下一輪仍應呼叫，calls = %d", repo.calls.Load())
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ctx 取消後 Run 應返回")
	}
}

func TestPaymentExpirer_RunExecutesImmediately(t *testing.T) {
	// Arrange：interval 很長，只有啟動即執行的那一次
	repo := &expiryRepo{mockDonationRepo: newMockDonationRepo()}
	e := newTestExpirer(repo)
	e.interval = time.Hour
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	// Act
	go func() { e.Run(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done

	// Assert
	if repo.calls.Load() != 1 {
		t.Errorf("calls = %d, want 1", repo.calls.Load())
	}
}
