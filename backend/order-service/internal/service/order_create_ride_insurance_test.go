package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

type rideInsuranceConfig struct {
	domain.ConfigRepository
	values map[string]int
}

func (c rideInsuranceConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if v, ok := c.values[key]; ok {
		return v
	}
	return fallback
}

// RH-015: ride order creation offers passenger insurance only when the product
// is configured. An unset declared value is legal saying "not decided yet", so
// it must create no policy, and non-ride verticals are never touched.
func TestEnsureRidePassengerInsuranceOnlyForConfiguredRide(t *testing.T) {
	repo := &fakeInsuranceRepo{}
	cfg := rideInsuranceConfig{values: map[string]int{}}
	svc := &orderServiceImpl{
		orderServiceRepoDeps:   orderServiceRepoDeps{configRepo: cfg},
		orderServiceDomainDeps: orderServiceDomainDeps{insuranceSvc: newInsuranceClaimService(repo)},
	}
	ctx := context.Background()
	orderID := uuid.New()

	svc.ensureRidePassengerInsurance(ctx, "food", orderID.String())
	if repo.insurance != nil {
		t.Fatalf("food order must not create passenger insurance: %+v", repo.insurance)
	}

	svc.ensureRidePassengerInsurance(ctx, "can_ride", orderID.String())
	if repo.insurance != nil {
		t.Fatalf("unset declared value must not insure anyone: %+v", repo.insurance)
	}

	cfg.values[domain.RidePassengerInsuranceDeclaredValueConfigKey] = 200_000
	svc.ensureRidePassengerInsurance(ctx, "can_ride", orderID.String())
	if repo.insurance == nil {
		t.Fatal("configured ride must create the passenger policy")
	}
	if repo.insurance.OrderID != orderID || repo.insurance.DeclaredValue != 200_000 {
		t.Fatalf("policy = %+v, want order %s declared 200000", repo.insurance, orderID)
	}
}
