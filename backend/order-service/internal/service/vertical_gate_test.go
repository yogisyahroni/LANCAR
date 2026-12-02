package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// PARITY-2026-008: grocery rides the food order pipeline. These tests pin the
// two service-level guarantees the domain tests cannot see: the per-market /
// per-vertical kill switch blocks checkout, and a valid grocery order keeps its
// own category + subtype instead of collapsing into food.

func newGroceryHarness() (domain.OrderService, *clFoodRepo, *clRedisRepo) {
	foodRepo := &clFoodRepo{
		merchant: groceryMerchant(),
		item: &domain.FoodMenuItemInfo{
			ID: "item-1", MerchantID: "m-1", Name: "Bayam 250g", Price: 25000,
			IsAvailable: true, StockQuantity: ip(10),
			TemperatureClass: domain.TemperatureAmbient, WeightGrams: ip(250),
		},
	}
	redisRepo := &clRedisRepo{MockRedisRepo: &MockRedisRepo{}}
	svc := service.NewOrderService(&clOrderRepo{}, &stubEventRepo{}, redisRepo,
		&MockPricingRepo{Config: &domain.PricingConfig{BaseFare: 5000, PricePerKM: 1000}},
		&stubRelay{}, &stubEventBus{}, &stubQueue{}, &stubFlags{}, &stubNotification{},
		&MockConfigRepo{}, &stubLedger{}, &stubTax{})
	svc.SetFoodRepository(foodRepo)
	return svc, foodRepo, redisRepo
}

func groceryMerchant() *domain.FoodMerchantInfo {
	return &domain.FoodMerchantInfo{
		ID: "m-1", Name: "Grocery Segar", Vertical: domain.VerticalGrocery,
		Address: "Jl Test", Lat: -6.2, Lng: 106.8, IsOpen: true,
		OperatingState: domain.OperatingStateOpen, VerificationStatus: "approved",
	}
}

func groceryRequest() domain.CreateFoodOrderRequest {
	req := domain.CreateFoodOrderRequest{
		MerchantID: "m-1",
		Items: []domain.FoodOrderItemRequest{{
			MenuID: "item-1", Quantity: 1, AllowSubstitute: boolp(true),
		}},
		DropoffLat: -6.21, DropoffLng: 106.81,
		DropoffAddress: "Jl Dropoff Test, Jakarta", DropoffCity: "Jakarta",
		DropoffZipCode: "12345", ReceiverName: "Test", ReceiverPhone: "62811",
		Market: "ID-JK", QuoteID: "quote-grocery-1",
	}
	fp := req
	fp.QuoteID = ""
	fp.QuoteInputFingerprint = ""
	fp.ReceiverName = ""
	fp.ReceiverPhone = ""
	fp.OrderNotes = ""
	fp.Contactless = false
	req.QuoteInputFingerprint = service.ExportTestFoodQuoteInputFingerprint(fp)
	return req
}

func estimateFor(req domain.CreateFoodOrderRequest, category string) *domain.PricingEstimateResponse {
	return &domain.PricingEstimateResponse{
		ServiceCategory: category, EstimateID: req.QuoteID, QuoteID: req.QuoteID,
		InputFingerprint: req.QuoteInputFingerprint, ExpiresAt: time.Now().Add(5 * time.Minute),
		DistanceFeeIDR: 5000, BasePriceIDR: 25000, DynamicPriceIDR: 25000,
		PlatformFeeIDR: 2500, TotalPriceIDR: 32500,
		PriceComponents: map[string]int64{
			"food_subtotal_idr": 25000, "delivery_fee_idr": 5000,
			"platform_fee_idr": 2500, "total_price_idr": 32500,
		},
	}
}

func TestCreateGroceryOrderRejectsDisabledVertical(t *testing.T) {
	ctx := context.Background()
	_, foodRepo, redisRepo := newGroceryHarness()
	req := groceryRequest()
	redisRepo.estimate = estimateFor(req, "grocery")

	configRepo := &MockConfigRepo{Configs: map[string]interface{}{
		domain.VerticalConfigKeyDisabledVerticals: "grocery",
	}}
	gated := service.NewOrderService(&clOrderRepo{}, &stubEventRepo{}, redisRepo,
		&MockPricingRepo{Config: &domain.PricingConfig{BaseFare: 5000, PricePerKM: 1000}},
		&stubRelay{}, &stubEventBus{}, &stubQueue{}, &stubFlags{}, &stubNotification{},
		configRepo, &stubLedger{}, &stubTax{})
	gated.SetFoodRepository(foodRepo)

	if _, err := gated.CreateFoodOrder(ctx, "customer-1", req); !errors.Is(err, domain.ErrVerticalDisabled) {
		t.Fatalf("grocery checkout must fail with ErrVerticalDisabled, got %v", err)
	}

	configRepo.Configs = map[string]interface{}{
		domain.VerticalConfigKeyDisabledMarkets: "id-jk",
	}
	if _, err := gated.CreateFoodOrder(ctx, "customer-1", req); !errors.Is(err, domain.ErrVerticalDisabled) {
		t.Fatalf("grocery checkout in disabled market must fail with ErrVerticalDisabled, got %v", err)
	}
}

func TestCreateGroceryOrderPersistsGroceryCategory(t *testing.T) {
	ctx := context.Background()
	svc, _, redisRepo := newGroceryHarness()
	req := groceryRequest()
	redisRepo.estimate = estimateFor(req, "grocery")

	order, err := svc.CreateFoodOrder(ctx, "customer-1", req)
	if err != nil {
		t.Fatalf("CreateFoodOrder grocery err: %v", err)
	}
	if order.ServiceSubType != "grocery_delivery" {
		t.Errorf("grocery delivery subtype = %q, want grocery_delivery", order.ServiceSubType)
	}
	// The repository applies the canonical contract before INSERT.
	order.ApplyCanonicalOrderContract()
	if order.ServiceCategory != domain.CanonicalGrocery {
		t.Errorf("service category = %q, want grocery", order.ServiceCategory)
	}
}

func TestCreateGroceryOrderRejectsCrossVerticalQuote(t *testing.T) {
	ctx := context.Background()
	svc, _, redisRepo := newGroceryHarness()
	req := groceryRequest()
	redisRepo.estimate = estimateFor(req, "food")

	if _, err := svc.CreateFoodOrder(ctx, "customer-1", req); err == nil {
		t.Fatal("a food quote must not be reusable for a grocery checkout")
	}
}

func TestCreateGroceryOrderRequiresSubstituteDecision(t *testing.T) {
	ctx := context.Background()
	svc, _, redisRepo := newGroceryHarness()
	req := groceryRequest()
	req.Items[0].AllowSubstitute = nil
	redisRepo.estimate = estimateFor(req, "grocery")

	if _, err := svc.CreateFoodOrder(ctx, "customer-1", req); err == nil {
		t.Fatal("grocery item without allow_substitute decision must be rejected")
	}
}
