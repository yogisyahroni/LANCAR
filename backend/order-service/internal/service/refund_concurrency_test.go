package service_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// P0 REFUND: dua bug uang yang tidak terlihat dari test fungsional biasa.
//
//  1. Dua pemroses mengambil refund pending yang SAMA lalu sama-sama memindahkan
//     uang. Penumpang menerima refund dua kali untuk satu catatan, dan tidak ada
//     yang menandainya karena keduanya "berhasil".
//  2. Satu order dengan DUA refund berbeda: reference ke provider memakai order ID,
//     sehingga refund kedua dianggap replay refund pertama. Refund kedua tidak
//     pernah dikreditkan, dan penumpang kehilangan uang yang menjadi haknya.
//
// Test di file ini menegakkan keduanya lewat perilaku, bukan lewat pembacaan kode.

// recordingRefundGateway mencatat setiap pemanggilan provider.
//
// Dikunci karena test konkurensi memanggilnya dari beberapa goroutine sekaligus.
// Tanpa kunci, race detector akan melaporkan data race di test ini sendiri dan
// menutupi perilaku yang sebenarnya ingin diuji.
type recordingRefundGateway struct {
	mu      sync.Mutex
	refs    []string // reference_id yang dikirim ke provider, berurutan
	amounts []int
}

func (g *recordingRefundGateway) ProcessRefund(ctx context.Context, referenceID string, paymentRef string, amount int, reason string) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refs = append(g.refs, referenceID)
	g.amounts = append(g.amounts, amount)
	return "wallet-ref-" + referenceID, nil
}

func (g *recordingRefundGateway) creditCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.refs)
}

func (g *recordingRefundGateway) recordedRefs() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]string, len(g.refs))
	copy(out, g.refs)
	return out
}

func seedPendingRefund(t *testing.T, repo *mockRefundRepo, orderID uuid.UUID, amount int) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if err := repo.CreateRefund(context.Background(), &domain.RefundRecord{
		ID:          id,
		OrderID:     orderID,
		AmountIDR:   amount,
		AmountMinor: int64(amount),
		Currency:    "IDR",
		Reason:      "uji konkurensi",
		Status:      domain.RefundStatusPending,
		CreatedAt:   time.Now().UTC(),
		UpdatedAt:   time.Now().UTC(),
	}); err != nil {
		t.Fatalf("seed refund: %v", err)
	}
	return id
}

// N goroutine memproses bersamaan; hanya SATU yang boleh memindahkan uang.
func TestProcessPendingRefundsConcurrentProcessorsCreditExactlyOnce(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	gateway := &recordingRefundGateway{}
	orderID := uuid.New()
	refundID := seedPendingRefund(t, refundRepo, orderID, 25_000)

	paymentRepo := &mockPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrderID: orderID.String(), AmountIDR: 50_000, Status: domain.PaymentStatusPaid, Currency: "IDR"},
	}}
	svc := service.NewRefundService(refundRepo, nil, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	const processors = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var errs []error
	start := make(chan struct{})
	for i := 0; i < processors; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start // lepaskan bersamaan supaya benar-benar berbarengan
			if err := svc.ProcessPendingRefunds(ctx); err != nil {
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}()
	}
	close(start)
	wg.Wait()

	if len(errs) > 0 {
		t.Fatalf("%d pemroses melaporkan error, contoh: %v", len(errs), errs[0])
	}
	if got := gateway.creditCount(); got != 1 {
		t.Fatalf("uang dikreditkan %d kali untuk SATU refund, mau tepat 1 — ini duplikasi pembayaran", got)
	}
	for _, ref := range gateway.recordedRefs() {
		if ref != refundID.String() {
			t.Fatalf("reference ke provider = %q, mau refund id %q", ref, refundID.String())
		}
	}

	// Status akhir harus processed, bukan tertahan processing.
	final := refundRepo.refunds[refundID]
	if final.Status != domain.RefundStatusProcessed {
		t.Fatalf("status akhir = %q, mau processed", final.Status)
	}
}

// Dua refund BERBEDA pada SATU order harus sama-sama dikreditkan.
//
// Inilah bug yang tidak tertangkap test fungsional: secara tampilan semuanya
// "berhasil", tetapi refund kedua tidak pernah sampai ke penumpang karena
// provider menganggapnya replay.
func TestProcessPendingRefundsCreditsTwoRefundsOnOneOrderSeparately(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	gateway := &recordingRefundGateway{}
	orderID := uuid.New()
	firstRefund := seedPendingRefund(t, refundRepo, orderID, 10_000)
	secondRefund := seedPendingRefund(t, refundRepo, orderID, 15_000)

	paymentRepo := &mockPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrderID: orderID.String(), AmountIDR: 50_000, Status: domain.PaymentStatusPaid, Currency: "IDR"},
	}}
	svc := service.NewRefundService(refundRepo, nil, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	if err := svc.ProcessPendingRefunds(ctx); err != nil {
		t.Fatalf("proses refund: %v", err)
	}

	if got := gateway.creditCount(); got != 2 {
		t.Fatalf("dua refund pada satu order menghasilkan %d kredit, mau 2 — refund kedua tidak sampai ke penumpang", got)
	}

	refs := gateway.recordedRefs()
	seen := map[string]bool{}
	for _, ref := range refs {
		if seen[ref] {
			t.Fatalf("reference %q dipakai dua kali; refund berbeda harus punya reference berbeda", ref)
		}
		seen[ref] = true
	}
	if !seen[firstRefund.String()] || !seen[secondRefund.String()] {
		t.Fatalf("reference yang dikirim %v, mau berisi kedua refund id %s dan %s",
			refs, firstRefund.String(), secondRefund.String())
	}

	if refundRepo.refunds[firstRefund].Status != domain.RefundStatusProcessed ||
		refundRepo.refunds[secondRefund].Status != domain.RefundStatusProcessed {
		t.Fatal("kedua refund harus berstatus processed")
	}
}

// Refund yang sudah diproses tidak boleh diproses lagi pada putaran berikutnya.
func TestProcessPendingRefundsIsIdempotentAcrossRuns(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	gateway := &recordingRefundGateway{}
	orderID := uuid.New()
	seedPendingRefund(t, refundRepo, orderID, 20_000)

	paymentRepo := &mockPaymentRepo{payments: map[string]*domain.Payment{
		"pay-1": {ID: "pay-1", OrderID: orderID.String(), AmountIDR: 50_000, Status: domain.PaymentStatusPaid, Currency: "IDR"},
	}}
	svc := service.NewRefundService(refundRepo, nil, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	for run := 0; run < 3; run++ {
		if err := svc.ProcessPendingRefunds(ctx); err != nil {
			t.Fatalf("putaran %d: %v", run, err)
		}
	}

	if got := gateway.creditCount(); got != 1 {
		t.Fatalf("tiga putaran memproses menghasilkan %d kredit, mau 1", got)
	}
}
