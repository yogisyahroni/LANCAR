package handler

import (
	"errors"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 1: the cancellation rule now has a caller.
//
// These tests pin the seam between the endpoint and the rule, not the rule
// itself (ride_cancellation_test.go already owns that). What matters here:
//
//   - the rule is consulted for ride orders and only ride orders, so no other
//     vertical is silently re-priced;
//   - the free window is measured from driver acceptance (assigned_at), because
//     billing a passenger for the platform's own matching latency is the exact
//     failure this rule exists to prevent;
//   - a ride already under way is refused rather than charged.

func rideOrder(status domain.OrderStatus, assignedAt *time.Time) *domain.Order {
	category := domain.CanonicalRideHailing
	return &domain.Order{
		ID:              "ride-1",
		Status:          status,
		ServiceCategory: category,
		AssignedAt:      assignedAt,
	}
}

// Package, food and every other vertical keep their existing behaviour. Returning
// applicable=false is what stops the ride rule leaking into them.
func TestRideCancelPolicyIgnoresNonRideOrders(t *testing.T) {
	for _, category := range []domain.CanonicalServiceCategory{
		domain.CanonicalPackageOnDemand,
		domain.CanonicalFood,
		domain.CanonicalGrocery,
		domain.CanonicalTowing,
	} {
		order := &domain.Order{ID: "x", Status: domain.StatusSearching, ServiceCategory: category}
		if _, applicable, err := rideCancellationDecision(order, time.Now()); applicable || err != nil {
			t.Fatalf("category %q: applicable=%v err=%v, want not applicable and no error",
				category, applicable, err)
		}
	}
}

func TestRideCancelPolicyIgnoresNilOrder(t *testing.T) {
	_, applicable, err := rideCancellationDecision(nil, time.Now())
	if applicable || err != nil {
		t.Fatalf("applicable=%v err=%v, want not applicable and no error", applicable, err)
	}
}

// Before a driver accepts there is nobody to compensate, so cancelling is free
// and the acceptance timestamp is irrelevant.
func TestRideCancelPolicySearchingIsFreeWithoutTimestamp(t *testing.T) {
	decision, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusSearching, nil), time.Now())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if decision.Outcome != domain.RideCancelFree {
		t.Fatalf("outcome = %q, want FREE", decision.Outcome)
	}
	if decision.FeeIDR != 0 {
		t.Fatalf("fee = %d, want 0", decision.FeeIDR)
	}
}

// Cancelling moments after acceptance must not cost anything: the free window
// starts at acceptance, not at order creation.
func TestRideCancelPolicyInsideFreeWindowIsFree(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	accepted := now.Add(-10 * time.Second)

	decision, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusAccepted, &accepted), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if decision.Outcome != domain.RideCancelFree {
		t.Fatalf("outcome = %q, want FREE inside the free window", decision.Outcome)
	}
	if decision.PolicyVersion == "" {
		t.Fatal("every decision must carry the policy version that produced it")
	}
}

// Past the free window the shipped default still charges nothing, because the
// nominal is undecided (brief §2.9). This is the assertion that catches someone
// shipping a fee by accident.
func TestRideCancelPolicyAfterWindowChargesNothingByDefault(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	accepted := now.Add(-10 * time.Minute)

	decision, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusAccepted, &accepted), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if decision.FeeIDR != 0 {
		t.Fatalf("fee = %d, want 0 until the nominal is configured", decision.FeeIDR)
	}
	if decision.RequiresDriverCompensation {
		t.Fatal("no fee means nothing is owed to the driver")
	}
}

// A trip already in progress is refused, not charged: the passenger is in the
// car and only support can unwind that.
func TestRideCancelPolicyRefusesRideInProgress(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	accepted := now.Add(-10 * time.Minute)

	decision, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusOnTrip, &accepted), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if decision.Outcome != domain.RideCancelRefused {
		t.Fatalf("outcome = %q, want REFUSED while on trip", decision.Outcome)
	}
}

// Arrived-but-not-boarded is also a refusal: the driver is standing there and the
// no-show flow owns that state.
func TestRideCancelPolicyRefusesAfterDriverArrived(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	accepted := now.Add(-5 * time.Minute)

	decision, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusDriverArrived, &accepted), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if decision.Outcome != domain.RideCancelRefused {
		t.Fatalf("outcome = %q, want REFUSED once the driver has arrived", decision.Outcome)
	}
}

// A ride whose status says a driver accepted but whose assigned_at is empty is a
// data defect. The helper reports it as a tolerated error so the caller can fail
// open: refusing the cancellation over our own missing timestamp would strand the
// passenger in a ride they are trying to leave.
func TestRideCancelPolicyReportsMissingAcceptanceTimestamp(t *testing.T) {
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)

	_, applicable, err := rideCancellationDecision(
		rideOrder(domain.StatusAccepted, nil), now)
	if !applicable {
		t.Fatal("the rule must apply to a ride order")
	}
	if err == nil {
		t.Fatal("expected an error for a missing acceptance timestamp")
	}
	if !rideCancellationMustFailOpen(err) {
		t.Fatalf("err = %v, want a fail-open error", err)
	}
	if !errors.Is(err, domain.ErrRideCancellationInvalidInput) {
		t.Fatalf("err = %v, want it to wrap ErrRideCancellationInvalidInput", err)
	}
}
