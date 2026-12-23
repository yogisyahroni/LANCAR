package service

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// These tests exercise the ePOD geofence policy itself, not merely the presence
// of a call inside ScanPackage. A distance branch that is never executed by any
// test is a branch nobody has proven works, which is exactly how the original
// gap (coordinates accepted from anywhere) survived.

// podGeofenceConfigStub serves integers and strings independently so a test can
// configure one key without the other.
type podGeofenceConfigStub struct {
	ints    map[string]int
	strings map[string]string
}

func (c podGeofenceConfigStub) GetConfig(context.Context, string) (*domain.SystemConfig, error) {
	return nil, errors.New("not implemented")
}

func (c podGeofenceConfigStub) GetFloatConfig(_ context.Context, _ string, fallback float64) float64 {
	return fallback
}

func (c podGeofenceConfigStub) GetIntConfig(_ context.Context, key string, fallback int) int {
	if v, ok := c.ints[key]; ok {
		return v
	}
	return fallback
}

func (c podGeofenceConfigStub) GetStringConfig(_ context.Context, key, fallback string) string {
	if v, ok := c.strings[key]; ok {
		return v
	}
	return fallback
}

// podGeofencePricingStub returns one product row, keyed by code.
type podGeofencePricingStub struct {
	products map[string]*domain.DeliveryServiceProduct
	err      error
}

func (p podGeofencePricingStub) GetActiveConfig(context.Context, string) (*domain.PricingConfig, error) {
	return nil, errors.New("not implemented")
}

func (p podGeofencePricingStub) GetDeliveryServiceByCode(_ context.Context, code string) (*domain.DeliveryServiceProduct, error) {
	if p.err != nil {
		return nil, p.err
	}
	if product, ok := p.products[code]; ok {
		return product, nil
	}
	return nil, errors.New("active delivery service not found for code " + code)
}

func (p podGeofencePricingStub) UpdateConfig(context.Context, *domain.PricingConfig) error {
	return errors.New("not implemented")
}

func (p podGeofencePricingStub) CheckCoverage(context.Context, float64, float64) (bool, error) {
	return true, nil
}

func intPtr(v int) *int { return &v }

// The agreed precedence is config first, then the per-product column, then the
// fallback. Getting this order wrong is a silent policy change: a per-product
// seed would start overriding an operator's emergency widening.
func TestPodGeofenceRadiusPrecedence(t *testing.T) {
	order := &domain.Order{ServiceCode: "food_delivery", Model: "food_delivery"}

	tests := []struct {
		name    string
		config  podGeofenceConfigStub
		pricing podGeofencePricingStub
		want    int
	}{
		{
			name:   "config wins over product",
			config: podGeofenceConfigStub{ints: map[string]int{podGeofenceRadiusConfigKey: 250}},
			pricing: podGeofencePricingStub{products: map[string]*domain.DeliveryServiceProduct{
				"food_delivery": {Code: "food_delivery", ProofGeofenceRadiusM: intPtr(15)},
			}},
			want: 250,
		},
		{
			name:   "product used when config absent",
			config: podGeofenceConfigStub{},
			pricing: podGeofencePricingStub{products: map[string]*domain.DeliveryServiceProduct{
				"food_delivery": {Code: "food_delivery", ProofGeofenceRadiusM: intPtr(15)},
			}},
			want: 15,
		},
		{
			name:   "fallback when neither is set",
			config: podGeofenceConfigStub{},
			pricing: podGeofencePricingStub{products: map[string]*domain.DeliveryServiceProduct{
				"food_delivery": {Code: "food_delivery"},
			}},
			want: podGeofenceFallbackRadiusM,
		},
		{
			name:   "zero config means not configured, not zero radius",
			config: podGeofenceConfigStub{ints: map[string]int{podGeofenceRadiusConfigKey: 0}},
			pricing: podGeofencePricingStub{products: map[string]*domain.DeliveryServiceProduct{
				"food_delivery": {Code: "food_delivery", ProofGeofenceRadiusM: intPtr(15)},
			}},
			want: 15,
		},
		{
			name:    "product lookup failure falls through to fallback",
			config:  podGeofenceConfigStub{},
			pricing: podGeofencePricingStub{err: errors.New("db down")},
			want:    podGeofenceFallbackRadiusM,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &orderServiceImpl{
				orderServiceRepoDeps: orderServiceRepoDeps{
					configRepo:  tc.config,
					pricingRepo: tc.pricing,
				},
			}
			if got := svc.podGeofenceRadius(context.Background(), order); got != tc.want {
				t.Errorf("podGeofenceRadius() = %d, want %d", got, tc.want)
			}
		})
	}
}

// Order rows carry either service_code or model depending on the vertical;
// falling back to model must not silently pick the wrong product.
func TestPodGeofenceRadiusFallsBackToModelCode(t *testing.T) {
	svc := &orderServiceImpl{
		orderServiceRepoDeps: orderServiceRepoDeps{
			configRepo: podGeofenceConfigStub{},
			pricingRepo: podGeofencePricingStub{products: map[string]*domain.DeliveryServiceProduct{
				"p2p": {Code: "p2p", ProofGeofenceRadiusM: intPtr(30)},
			}},
		},
	}
	order := &domain.Order{Model: "p2p"}
	if got := svc.podGeofenceRadius(context.Background(), order); got != 30 {
		t.Errorf("podGeofenceRadius() = %d, want 30 from the model-keyed product", got)
	}
}

// warn is the default on purpose: enforcing before the field GPS accuracy
// distribution is known would reject legitimate couriers. An unknown or typo'd
// mode must land on warn, never on off (would disable verification) and never on
// enforce (would start blocking live orders).
func TestPodGeofenceModeResolution(t *testing.T) {
	tests := []struct {
		name   string
		config domain.ConfigRepository
		want   string
	}{
		{name: "no config repo falls back to warn", config: nil, want: podGeofenceModeWarn},
		{name: "unset value is warn", config: podGeofenceConfigStub{}, want: podGeofenceModeWarn},
		{
			name:   "explicit enforce honoured",
			config: podGeofenceConfigStub{strings: map[string]string{podGeofenceModeConfigKey: "enforce"}},
			want:   podGeofenceModeEnforce,
		},
		{
			name:   "explicit off honoured",
			config: podGeofenceConfigStub{strings: map[string]string{podGeofenceModeConfigKey: "off"}},
			want:   podGeofenceModeOff,
		},
		{
			name:   "typo must not disable verification",
			config: podGeofenceConfigStub{strings: map[string]string{podGeofenceModeConfigKey: "enforse"}},
			want:   podGeofenceModeWarn,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			svc := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{configRepo: tc.config}}
			if got := svc.podGeofenceMode(context.Background()); got != tc.want {
				t.Errorf("podGeofenceMode() = %q, want %q", got, tc.want)
			}
		})
	}
}

// pickup is measured against the pickup point and delivered against the dropoff
// point. Swapping them would reject every correct delivery while accepting one
// made from the wrong end of the trip.
func TestPodGeofenceTargetSelectsCorrectPoint(t *testing.T) {
	order := &domain.Order{
		PickupLat: -6.2000, PickupLng: 106.8000,
		DropoffLat: -6.3000, DropoffLng: 106.9000,
	}

	lat, lng, label, ok := podGeofenceTarget(order, "pickup")
	if !ok || lat != order.PickupLat || lng != order.PickupLng || label != "pickup" {
		t.Errorf("pickup target = (%v,%v,%q,%v), want pickup coordinates", lat, lng, label, ok)
	}

	lat, lng, label, ok = podGeofenceTarget(order, "delivered")
	if !ok || lat != order.DropoffLat || lng != order.DropoffLng || label != "dropoff" {
		t.Errorf("delivered target = (%v,%v,%q,%v), want dropoff coordinates", lat, lng, label, ok)
	}

	// Hub and legacy scan types must not be geofenced against a customer address.
	for _, scanType := range []string{"inbound_origin", "outbound_origin", "inbound_destination", "outbound_destination", "out_for_delivery", "failed_delivery", "return_to_sender"} {
		if _, _, _, ok := podGeofenceTarget(order, scanType); ok {
			t.Errorf("podGeofenceTarget(%q) reported a target, want none for hub/legacy scans", scanType)
		}
	}
	if podGeofenceScans["inbound_origin"] {
		t.Error("hub scan inbound_origin must not be geofenced")
	}
	if !podGeofenceScans["pickup"] || !podGeofenceScans["delivered"] {
		t.Error("pickup and delivered must be geofenced")
	}
}

// The scan set is what gates the whole check inside ScanPackage. If a future
// scan type is added to it by accident, hub operations start failing in enforce
// mode, so the exact membership is pinned here.
func TestPodGeofenceScansExactMembership(t *testing.T) {
	want := map[string]bool{"pickup": true, "delivered": true}
	if len(podGeofenceScans) != len(want) {
		t.Fatalf("podGeofenceScans has %d entries, want %d: %v", len(podGeofenceScans), len(want), podGeofenceScans)
	}
	for key := range want {
		if !podGeofenceScans[key] {
			t.Errorf("podGeofenceScans missing %q", key)
		}
	}
}
