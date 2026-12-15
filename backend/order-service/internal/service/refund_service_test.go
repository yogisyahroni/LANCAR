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

type mockRefundRepo struct {
	refunds map[uuid.UUID]*domain.RefundRecord
	// mu melindungi map dan status baris. Test konkurensi menjalankan beberapa
	// pemroses sekaligus terhadap repo ini, dan tanpa kunci map Go akan panik
	// (concurrent map writes) — panic itu akan menyamarkan bug yang ingin diuji.
	mu sync.Mutex
}

func newMockRefundRepo() *mockRefundRepo {
	return &mockRefundRepo{refunds: make(map[uuid.UUID]*domain.RefundRecord)}
}

func (m *mockRefundRepo) CreateRefund(ctx context.Context, record *domain.RefundRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.refunds[record.ID] = record
	return nil
}

func (m *mockRefundRepo) UpdateRefundStatus(ctx context.Context, id uuid.UUID, status domain.RefundStatus, ref *string, errReason *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.refunds[id]; ok {
		r.Status = status
		r.GatewayRef = ref
		r.FailureReason = errReason
	}
	return nil
}

func (m *mockRefundRepo) GetRefundsByOrder(ctx context.Context, orderID uuid.UUID) ([]domain.RefundRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var res []domain.RefundRecord
	for _, r := range m.refunds {
		if r.OrderID == orderID {
			res = append(res, *r)
		}
	}
	return res, nil
}

func (m *mockRefundRepo) GetPendingRefunds(ctx context.Context) ([]domain.RefundRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var res []domain.RefundRecord
	for _, r := range m.refunds {
		if r.Status == domain.RefundStatusPending {
			res = append(res, *r)
		}
	}
	return res, nil
}

// ClaimPendingRefunds meniru kontrak database: baris pending diklaim SEKALI.
//
// Ini penting untuk test konkurensi. Kalau mock di sini hanya membaca (seperti
// GetPendingRefunds), dua pemroses akan sama-sama mendapat baris yang sama dan
// test tetap lulus meski produksi mencetak uang dua kali. Klaim harus benar-benar
// mengubah status di dalam kunci.
func (m *mockRefundRepo) ClaimPendingRefunds(ctx context.Context, limit int) ([]domain.RefundRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 50
	}
	var res []domain.RefundRecord
	for _, r := range m.refunds {
		if len(res) >= limit {
			break
		}
		if r.Status == domain.RefundStatusPending {
			r.Status = domain.RefundStatusProcessing
			res = append(res, *r)
		}
	}
	return res, nil
}

func (m *mockRefundRepo) RequeueRefund(ctx context.Context, id uuid.UUID, reason string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.refunds[id]; ok && r.Status == domain.RefundStatusProcessing {
		r.Status = domain.RefundStatusPending
	}
	return nil
}

func TestRefundService_ReconcileRefundRequiresTerminalGatewayAndLedgerProof(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	svc := service.NewRefundService(refundRepo, nil, nil, nil, &MockRedisRepo{}, nil, nil, nil)
	orderID := uuid.New()
	refundID := uuid.New()
	ledgerID := uuid.New()
	gatewayRef := "wallet-ref-123"
	refundRepo.refunds[refundID] = &domain.RefundRecord{
		ID: refundID, OrderID: orderID, AmountIDR: 42000,
		Status: domain.RefundStatusProcessed, LedgerJournalID: &ledgerID, GatewayRef: &gatewayRef,
	}

	proof, err := svc.(domain.RefundReconciliationService).ReconcileRefund(ctx, orderID, refundID, intPtr(42000))
	if err != nil {
		t.Fatalf("expected reconciliation lookup to succeed, got %v", err)
	}
	if !proof.Reconciled || !proof.LedgerJournalPresent || !proof.GatewayReferencePresent {
		t.Fatalf("expected complete reconciliation proof, got %+v", proof)
	}

	wrongAmount := 41000
	mismatch, err := svc.(domain.RefundReconciliationService).ReconcileRefund(ctx, orderID, refundID, &wrongAmount)
	if err != nil {
		t.Fatalf("expected mismatch to be returned as a proof result, got %v", err)
	}
	if mismatch.Reconciled || mismatch.Reason == "" {
		t.Fatalf("expected amount mismatch to fail proof, got %+v", mismatch)
	}
}

type mockRefundGateway struct {
	processedCount int
	// lastReferenceID adalah reference yang dikirim ke provider. Namanya sengaja
	// bukan "orderID": setelah perbaikan BUG-REFUND-002, reference adalah REFUND id,
	// dan nama lama akan menyesatkan pembaca berikutnya.
	lastReferenceID string
	lastAmount      int
}

func (m *mockRefundGateway) ProcessRefund(ctx context.Context, referenceID string, paymentRef string, amount int, reason string) (string, error) {
	m.processedCount++
	m.lastReferenceID = referenceID
	m.lastAmount = amount
	return "wallet-ref-" + referenceID, nil
}

func TestRefundService_CalculateAndTriggerRefund_WalletPayment(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:         orderID.String(),
		CustomerID: "cust-123",
		Status:     domain.StatusPending,
	}

	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 50000,
		Status:    domain.PaymentStatusPaid,
		// ProviderReference is nil for Wallet payment
	}

	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled", domain.RefundOptions{})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 50000 {
		t.Errorf("expected 100%% refund amount 50000, got %d", rec.AmountIDR)
	}

	// Verify gateway was called and status updated to processed
	if gateway.processedCount != 1 {
		t.Errorf("expected gateway called once, got %d", gateway.processedCount)
	}
	// Reference ke provider HARUS refund ID, bukan order ID.
	//
	// Satu order dapat memiliki beberapa refund. Memakai order ID membuat provider
	// menganggap refund kedua sebagai replay refund pertama, sehingga uangnya tidak
	// pernah berpindah padahal statusnya "processed". Test ini dulu menegaskan
	// order ID — yaitu mengunci bug tersebut sebagai perilaku yang benar.
	if gateway.lastReferenceID != rec.ID.String() {
		t.Errorf("expected gateway reference to be refund id %s, got %s", rec.ID.String(), gateway.lastReferenceID)
	}
	if gateway.lastReferenceID == orderID.String() {
		t.Error("gateway dipanggil dengan order id; refund kedua pada order yang sama akan dianggap replay")
	}
	if rec.Status != domain.RefundStatusProcessed {
		t.Errorf("expected status processed, got %s", rec.Status)
	}
}

func TestRefundService_CalculateAndTriggerRefund_AcceptedStatus_80Percent(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:         orderID.String(),
		CustomerID: "cust-123",
		Status:     domain.StatusAccepted, // Courier assigned, 80% refund
	}

	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 100000,
		Status:    domain.PaymentStatusPaid,
	}

	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled after accept", domain.RefundOptions{})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 80000 { // 80% of 100000
		t.Errorf("expected 80%% refund amount 80000, got %d", rec.AmountIDR)
	}
}

// FB-079: food preparing → refund penuh (sebelum ada driver)
func TestRefundService_FoodPreparing_FullRefund(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusCancelled, // sudah di-cancel saat refund diproses
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		PlatformFeeIDR: 5000,
		PPNIDR:         1000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 50000,
		Status:    domain.PaymentStatusPaid,
	}

	// OriginalStatus = preparing (status sebelum cancel) → 100% refund
	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled (preparing)", domain.RefundOptions{
		OriginalStatus: domain.StatusPreparing,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 50000 {
		t.Errorf("expected full refund 50000, got %d", rec.AmountIDR)
	}
}

// FB-079: food accepted (driver assigned) → refund dikurangi biaya layanan
func TestRefundService_FoodAccepted_WithholdServiceFee(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	courierID := "courier-1"
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusCancelled,
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		CourierID:      &courierID,
		PlatformFeeIDR: 5000,
		PPNIDR:         1000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 50000,
		Status:    domain.PaymentStatusPaid,
	}

	// OriginalStatus = accepted → kena biaya layanan: refund = 50000 - 5000
	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled (accepted)", domain.RefundOptions{
		OriginalStatus: domain.StatusAccepted,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 45000 {
		t.Errorf("expected refund 45000 (50000 - 5000 fee), got %d", rec.AmountIDR)
	}
	if rec.PlatformFeeReversalIDR != 0 {
		t.Errorf("expected platform fee reversal 0 (fee ditahan), got %d", rec.PlatformFeeReversalIDR)
	}
	if int64(rec.AmountIDR)+rec.CancellationFeeIDR != int64(paymentRepo.payments["pay-1"].AmountIDR) {
		t.Errorf("cancellation economics do not reconcile: refund=%d fee=%d payment=%d", rec.AmountIDR, rec.CancellationFeeIDR, paymentRepo.payments["pay-1"].AmountIDR)
	}
}

// FB-081: merchant reject / auto-cancel timeout → original_status=pending_merchant
// (free window) → refund 100% penuh, tanpa potongan.
func TestRefundService_FoodPendingMerchant_FullRefund(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusCancelled, // DB sudah cancelled saat refund diproses
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		PlatformFeeIDR: 5000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 50000,
		Status:    domain.PaymentStatusPaid,
	}

	// Merchant menolak: order di-DB cancelled, tapi original_status dikirim
	// eksplisit = pending_merchant → refund penuh 50000 (bukan 0%).
	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Pesanan ditolak merchant", domain.RefundOptions{
		OriginalStatus: domain.StatusPendingMerchant,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 50000 {
		t.Errorf("expected full refund 50000 utk pending_merchant, got %d", rec.AmountIDR)
	}
	if rec.PlatformFeeReversalIDR != 5000 {
		t.Errorf("expected platform fee reversal 5000 (refund penuh), got %d", rec.PlatformFeeReversalIDR)
	}
}

// FB-079: food picked_up → 0% refund (harusnya ditolak di handler → dispute)
func TestRefundService_FoodPickedUp_NoRefund(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusCancelled,
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		PlatformFeeIDR: 5000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 50000,
		Status:    domain.PaymentStatusPaid,
	}

	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled (picked up)", domain.RefundOptions{
		OriginalStatus: domain.StatusPickedUp,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec != nil {
		t.Errorf("expected nil refund for picked_up, got %+v", rec)
	}
}

func ptrString(s string) *string {
	return &s
}

// mockFoodRepo minimal untuk test partial refund (FB-080).
// Method lain di-stub (tidak dipakai test refund).
type mockFoodRepo struct {
	items []domain.FoodOrderItem
}

func (m *mockFoodRepo) GetFoodOrderItems(ctx context.Context, orderID string) ([]domain.FoodOrderItem, error) {
	return m.items, nil
}
func (m *mockFoodRepo) GetFoodMerchant(ctx context.Context, merchantID string) (*domain.FoodMerchantInfo, error) {
	return nil, nil
}
func (m *mockFoodRepo) GetFoodMenuItems(ctx context.Context, menuIDs []string) ([]domain.FoodMenuItemInfo, error) {
	return nil, nil
}
func (m *mockFoodRepo) GetMenuItemVariants(ctx context.Context, menuIDs []string) (map[string][]domain.MenuItemVariant, error) {
	return map[string][]domain.MenuItemVariant{}, nil
}
func (m *mockFoodRepo) CreateFoodOrderWithItems(ctx context.Context, order *domain.Order, items []domain.FoodOrderItem) error {
	return nil
}
func (m *mockFoodRepo) GetFoodOrderForMerchant(ctx context.Context, orderID, merchantID string) (*domain.Order, error) {
	return nil, nil
}
func (m *mockFoodRepo) AcceptFoodOrder(ctx context.Context, orderID string, prepMinutes int) error {
	return nil
}
func (m *mockFoodRepo) RejectFoodOrder(ctx context.Context, orderID, reason string) error {
	return nil
}
func (m *mockFoodRepo) GetPreparingFoodOrders(ctx context.Context) ([]*domain.Order, error) {
	return nil, nil
}
func (m *mockFoodRepo) GetPendingMerchantFoodOrders(ctx context.Context, timeout time.Duration) ([]*domain.Order, error) {
	return nil, nil
}
func (m *mockFoodRepo) ListFoodMerchants(ctx context.Context, lat, lng float64, search, halal string, limit int) ([]domain.FoodMerchantInfo, error) {
	return nil, nil
}
func (m *mockFoodRepo) GetFoodMerchantMenu(ctx context.Context, merchantID string) ([]domain.FoodMenuItemInfo, error) {
	return nil, nil
}

// ── FB-088: stub batching (mock food repo) ──
func (m *mockFoodRepo) GetSearchingFoodOrdersForBatch(ctx context.Context) ([]*domain.Order, error) {
	return nil, nil
}
func (m *mockFoodRepo) FindBatchCandidate(ctx context.Context, orderID string, maxRadiusKM float64) (*domain.Order, float64, error) {
	return nil, 0, nil
}
func (m *mockFoodRepo) CreateFoodBatch(ctx context.Context, batch *domain.FoodBatch, orderAID, orderBID string) error {
	return nil
}
func (m *mockFoodRepo) GetFoodBatchByOrderID(ctx context.Context, orderID string) (*domain.FoodBatch, error) {
	return nil, nil
}
func (m *mockFoodRepo) UpdateFoodBatchCourier(ctx context.Context, batchID, courierID string) error {
	return nil
}

// ── FB-123: scheduled order ──
func (m *mockFoodRepo) GetScheduledFoodOrdersDue(ctx context.Context) ([]domain.ScheduledFoodOrder, error) {
	return nil, nil
}
func (m *mockFoodRepo) CancelScheduledFoodOrder(ctx context.Context, orderID, reason string) error {
	return nil
}
func (m *mockFoodRepo) ActivateScheduledFoodOrder(ctx context.Context, orderID string) error {
	return nil
}

// ── FOOD-BIKE-070: Favorite Merchants (C3) ──
func (m *mockFoodRepo) AddFavoriteMerchant(ctx context.Context, customerID, merchantID string) error {
	return nil
}
func (m *mockFoodRepo) RemoveFavoriteMerchant(ctx context.Context, customerID, merchantID string) error {
	return nil
}
func (m *mockFoodRepo) ListFavoriteMerchants(ctx context.Context, customerID string) ([]domain.FoodMerchantInfo, error) {
	return nil, nil
}
func (m *mockFoodRepo) CheckIsFavoriteMerchant(ctx context.Context, customerID, merchantID string) (bool, error) {
	return false, nil
}

// ── FOOD-2026-007: item unavailable + substitution (mock stubs) ─────

func (m *mockFoodRepo) ReportFoodItemUnavailable(ctx context.Context, req domain.FoodItemUnavailable) error {
	return nil
}
func (m *mockFoodRepo) CreateFoodSubstitutionProposal(ctx context.Context, req domain.FoodSubstitutionProposal) (*domain.FoodSubstitutionProposal, error) {
	return &req, nil
}
func (m *mockFoodRepo) GetPendingSubstitutionProposals(ctx context.Context, orderID string) ([]*domain.FoodSubstitutionProposal, error) {
	return nil, nil
}
func (m *mockFoodRepo) GetSubstitutionProposalByID(ctx context.Context, proposalID string) (*domain.FoodSubstitutionProposal, error) {
	return nil, nil
}
func (m *mockFoodRepo) ResolveFoodSubstitution(ctx context.Context, proposalID, decision string) error {
	return nil
}
func (m *mockFoodRepo) UpdateFoodOrderItemPrice(ctx context.Context, orderID, menuItemID string, newPrice int64) error {
	return nil
}
