package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// P1 ERROR DITELAN — jalur retry disbursement settlement merchant.
//
// Dua cacat di markFailed, keduanya di jalur yang menentukan apakah uang merchant
// dicoba kirim lagi atau hilang:
//
//  1. RequeueForRetry dipanggil DUA kali untuk satu kegagalan: sekali dengan error
//     yang ditangani (baris 244), lalu sekali lagi dengan `_ =` (baris 251).
//     Panggilan kedua tidak menambah nilai apa pun, dan bila retryAt-nya berbeda
//     ia menimpa jadwal yang sudah benar.
//  2. UpdateFailed ditelan (`_ = s.repo.UpdateFailed(...)`). Bila pencatatan
//     gagal, alasan kegagalan tidak tersimpan dan retry_count tidak bertambah,
//     tetapi alur berjalan seolah semuanya tercatat.
//
// Test ini berada di dalam paket service karena markFailed tidak diekspor dan
// sengaja tidak diekspor: mengekspornya hanya demi test akan memperluas API
// produksi untuk kebutuhan pengujian.

// retryTrackingRepo melacak panggilan yang menyentuh status settlement.
type retryTrackingRepo struct {
	domain.MerchantSettlementRepository

	requeueCalls []time.Time
	updateFails  []string

	requeueErr error
	updateErr  error
}

func (m *retryTrackingRepo) RequeueForRetry(ctx context.Context, id uuid.UUID, retryAt time.Time) error {
	m.requeueCalls = append(m.requeueCalls, retryAt)
	return m.requeueErr
}

func (m *retryTrackingRepo) UpdateFailed(ctx context.Context, id uuid.UUID, reason string) error {
	m.updateFails = append(m.updateFails, reason)
	return m.updateErr
}

func newServiceForRetryTest(t *testing.T, repo *retryTrackingRepo) *merchantSettlementService {
	t.Helper()
	svc, ok := NewMerchantSettlementService(repo, nil, nil, nil, nil, nil).(*merchantSettlementService)
	if !ok {
		t.Fatal("konstruktor mengembalikan tipe tak terduga")
	}
	return svc
}

func pendingSettlementForTest() *domain.MerchantSettlement {
	return &domain.MerchantSettlement{
		ID:         uuid.New(),
		MerchantID: uuid.NewString(),
		Status:     domain.SettlementStatusProcessing,
		RetryCount: 1,
	}
}

// Satu kegagalan harus menghasilkan TEPAT SATU requeue.
func TestMarkFailedRequeuesOncePerFailure(t *testing.T) {
	repo := &retryTrackingRepo{}
	svc := newServiceForRetryTest(t, repo)

	err := svc.markFailed(context.Background(), pendingSettlementForTest(), "bank menolak", 3, 2)
	if err == nil {
		t.Fatal("kegagalan disbursement harus dilaporkan sebagai error, bukan sukses")
	}

	if got := len(repo.requeueCalls); got != 1 {
		t.Fatalf("RequeueForRetry dipanggil %d kali untuk satu kegagalan, mau 1 — retry ganda menimpa jadwal yang sudah benar", got)
	}
	if got := len(repo.updateFails); got != 1 {
		t.Fatalf("UpdateFailed dipanggil %d kali, mau 1", got)
	}
}

// Kegagalan mencatat alasan tidak boleh hilang: pemanggil harus melihatnya.
func TestMarkFailedSurfacesUpdateFailure(t *testing.T) {
	repo := &retryTrackingRepo{updateErr: errors.New("database sibuk")}
	svc := newServiceForRetryTest(t, repo)

	err := svc.markFailed(context.Background(), pendingSettlementForTest(), "bank menolak", 3, 2)
	if err == nil {
		t.Fatal("kegagalan disbursement harus dilaporkan")
	}
	if !strings.Contains(err.Error(), "database sibuk") {
		t.Fatalf("kegagalan UpdateFailed tidak terlihat oleh pemanggil: %v", err)
	}
}

// Kegagalan requeue juga tidak boleh hilang.
func TestMarkFailedSurfacesRequeueFailure(t *testing.T) {
	repo := &retryTrackingRepo{requeueErr: errors.New("lock timeout")}
	svc := newServiceForRetryTest(t, repo)

	err := svc.markFailed(context.Background(), pendingSettlementForTest(), "bank menolak", 3, 2)
	if err == nil {
		t.Fatal("kegagalan disbursement harus dilaporkan")
	}
	if !strings.Contains(err.Error(), "lock timeout") {
		t.Fatalf("kegagalan RequeueForRetry tidak terlihat oleh pemanggil: %v", err)
	}
}

// Retry yang habis harus menandai FAILED permanen, dan kegagalan pencatatannya
// juga tidak boleh ditelan.
func TestMarkFailedPermanentFailureSurfacesUpdateError(t *testing.T) {
	repo := &retryTrackingRepo{updateErr: errors.New("constraint violation")}
	svc := newServiceForRetryTest(t, repo)

	settlement := pendingSettlementForTest()
	settlement.RetryCount = 5 // sudah melewati maxRetry=3

	err := svc.markFailed(context.Background(), settlement, "bank menolak", 3, 2)
	if err == nil {
		t.Fatal("kegagalan permanen harus dilaporkan")
	}
	if !strings.Contains(err.Error(), "constraint violation") {
		t.Fatalf("kegagalan UpdateFailed permanen tidak terlihat oleh pemanggil: %v", err)
	}
	if len(repo.requeueCalls) != 0 {
		t.Fatalf("settlement yang retry-nya habis tidak boleh di-requeue, tetapi dipanggil %d kali", len(repo.requeueCalls))
	}
}
