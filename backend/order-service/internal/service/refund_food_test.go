package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// FB-080: partial refund per item — refund = Σ(snapshot item_price × qty),
// ongkir TIDAK direfund kecuali IncludeDeliveryFee.
func TestRefundService_CalculateItemRefund_ItemsOnly(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}
	foodRepo := &mockFoodRepo{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, foodRepo, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusDelivered,
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		DistanceFeeIDR: 10000,
		SurgeFeeIDR:    0,
		PlatformFeeIDR: 5000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 55000,
		Status:    domain.PaymentStatusPaid,
	}
	foodRepo.items = []domain.FoodOrderItem{
		{ID: "item-1", OrderID: orderID.String(), MenuItemID: "menu-1", ItemName: "Nasi Goreng", ItemPrice: 20000, Quantity: 2, Subtotal: 40000},
		{ID: "item-2", OrderID: orderID.String(), MenuItemID: "menu-2", ItemName: "Es Teh", ItemPrice: 5000, Quantity: 1, Subtotal: 5000},
	}

	// Refund 1x Nasi Goreng (20000), tanpa ongkir
	rec, err := svc.CalculateItemRefund(ctx, orderID, []domain.ItemRefundRequest{
		{MenuItemID: "menu-1", Quantity: 1, Reason: "makanan_tidak_sesuai"},
	}, domain.RefundItemOptions{IncludeDeliveryFee: false})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 20000 {
		t.Errorf("expected item refund 20000, got %d", rec.AmountIDR)
	}
}

// FB-080: IncludeDeliveryFee=true (kesalahan driver) → ongkir ikut direfund.
func TestRefundService_CalculateItemRefund_IncludeDeliveryFee(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}
	foodRepo := &mockFoodRepo{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, foodRepo, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusDelivered,
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
		DistanceFeeIDR: 10000,
		SurgeFeeIDR:    0,
		PlatformFeeIDR: 5000,
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 55000,
		Status:    domain.PaymentStatusPaid,
	}
	foodRepo.items = []domain.FoodOrderItem{
		{ID: "item-1", OrderID: orderID.String(), MenuItemID: "menu-1", ItemName: "Nasi Goreng", ItemPrice: 20000, Quantity: 2, Subtotal: 40000},
	}

	// Refund 1x Nasi Goreng + ongkir 10000 = 30000
	rec, err := svc.CalculateItemRefund(ctx, orderID, []domain.ItemRefundRequest{
		{MenuItemID: "menu-1", Quantity: 1, Reason: "kesalahan_driver"},
	}, domain.RefundItemOptions{IncludeDeliveryFee: true})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 30000 {
		t.Errorf("expected refund 30000 (item 20000 + ongkir 10000), got %d", rec.AmountIDR)
	}
}

// FB-080: quantity refund melebihi pesanan → ditolak.
func TestRefundService_CalculateItemRefund_QtyExceeds(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}
	foodRepo := &mockFoodRepo{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, foodRepo, nil)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusDelivered,
		ServiceSubType: "food_delivery",
		MerchantID:     ptrString("merchant-1"),
	}
	paymentRepo.payments["pay-1"] = &domain.Payment{
		ID:        "pay-1",
		OrderID:   orderID.String(),
		AmountIDR: 55000,
		Status:    domain.PaymentStatusPaid,
	}
	foodRepo.items = []domain.FoodOrderItem{
		{ID: "item-1", OrderID: orderID.String(), MenuItemID: "menu-1", ItemName: "Nasi Goreng", ItemPrice: 20000, Quantity: 2, Subtotal: 40000},
	}

	_, err := svc.CalculateItemRefund(ctx, orderID, []domain.ItemRefundRequest{
		{MenuItemID: "menu-1", Quantity: 3}, // melebihi 2
	}, domain.RefundItemOptions{})
	if err == nil {
		t.Fatal("expected error for qty exceeding order, got nil")
	}
}

// ─── Mock MerchantCancellationFeeRepository (FB-082) ─────────────────────────

type mockCancelFeeRepo struct {
	created []*domain.MerchantCancellationFee
}

func (m *mockCancelFeeRepo) Create(ctx context.Context, fee *domain.MerchantCancellationFee) error {
	m.created = append(m.created, fee)
	return nil
}

func (m *mockCancelFeeRepo) GetOutstandingByMerchant(ctx context.Context, merchantID string) ([]*domain.MerchantCancellationFee, error) {
	return nil, nil
}

func (m *mockCancelFeeRepo) MarkDeducted(ctx context.Context, id uuid.UUID, settlementID uuid.UUID) error {
	return nil
}

// FB-082: merchant reject/timeout (original_status=pending_merchant) →
// customer refund 100%, fee TIDAK direversal (platform tidak rugi),
// piutang fee merchant dicatat.
func TestRefundService_FoodMerchantFault_FullRefund_ChargeFeeToMerchant(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}
	cancelFeeRepo := &mockCancelFeeRepo{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, cancelFeeRepo)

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

	// Kesalahan merchant (reject / timeout pending_merchant) → fee charge ke merchant
	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Merchant reject", domain.RefundOptions{
		OriginalStatus:          domain.StatusPendingMerchant,
		ChargeCancellationFeeTo: "merchant",
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	// Customer refund penuh 100% (50000) — kesalahan merchant
	if rec.AmountIDR != 50000 {
		t.Errorf("expected full refund 50000 (merchant fault), got %d", rec.AmountIDR)
	}
	// Fee (5000) tidak direversal → platform tidak rugi
	if rec.PlatformFeeReversalIDR != 0 {
		t.Errorf("expected fee reversal 0 (charged to merchant), got %d", rec.PlatformFeeReversalIDR)
	}
	// Piutang fee merchant tercatat (UNIQUE per order → idempotent)
	if len(cancelFeeRepo.created) != 1 {
		t.Fatalf("expected 1 merchant cancellation fee recorded, got %d", len(cancelFeeRepo.created))
	}
	fee := cancelFeeRepo.created[0]
	if fee.MerchantID != "merchant-1" {
		t.Errorf("expected fee merchant_id merchant-1, got %s", fee.MerchantID)
	}
	if fee.OrderID != orderID.String() {
		t.Errorf("expected fee order_id %s, got %s", orderID.String(), fee.OrderID)
	}
	if fee.AmountIDR != 5000 {
		t.Errorf("expected fee amount 5000 (platform fee), got %d", fee.AmountIDR)
	}
	if fee.Status != domain.CancellationFeePending {
		t.Errorf("expected fee status PENDING, got %s", fee.Status)
	}
}

// FB-082: pembanding — customer fault di window berbayar (accepted) tetap
// charge ke customer (perilaku FB-079 tidak berubah).
func TestRefundService_FoodCustomerFault_WithholdServiceFee_NoMerchantFee(t *testing.T) {
	ctx := context.Background()
	refundRepo := newMockRefundRepo()
	orderRepo := &mockOrderRepo{}
	paymentRepo := &mockPaymentRepo{payments: make(map[string]*domain.Payment)}
	gateway := &mockRefundGateway{}
	cancelFeeRepo := &mockCancelFeeRepo{}

	svc := service.NewRefundService(refundRepo, orderRepo, paymentRepo, gateway, &MockRedisRepo{}, nil, nil, cancelFeeRepo)

	orderID := uuid.New()
	orderRepo.order = &domain.Order{
		ID:             orderID.String(),
		CustomerID:     "cust-1",
		Status:         domain.StatusCancelled,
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

	// Tanpa flag → default customer fault: refund dikurangi biaya layanan
	rec, err := svc.CalculateAndTriggerRefund(ctx, orderID, "Customer cancelled", domain.RefundOptions{
		OriginalStatus: domain.StatusAccepted,
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if rec == nil {
		t.Fatal("expected refund record, got nil")
	}
	if rec.AmountIDR != 45000 { // 50000 - 5000 fee
		t.Errorf("expected refund 45000 (fee ditahan), got %d", rec.AmountIDR)
	}
	if len(cancelFeeRepo.created) != 0 {
		t.Errorf("expected NO merchant fee recorded for customer fault, got %d", len(cancelFeeRepo.created))
	}
}
