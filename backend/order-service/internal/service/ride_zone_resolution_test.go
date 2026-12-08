package service

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// rideZoneRepo proves the precedence rule: a ride quote must resolve its zone
// inside the set of zones that can actually price a ride, and must fall back to
// the delivery zone resolver only when the repository cannot do that.
type rideZoneRepo struct {
	domain.PricingRepository
	rideZone string
	rideErr  error
	plain    string
}

func (r *rideZoneRepo) ResolveZoneCode(_ context.Context, _, _ float64) (string, error) {
	return r.plain, nil
}

func (r *rideZoneRepo) ResolveRideZoneCode(_ context.Context, _, _ float64) (string, error) {
	if r.rideErr != nil {
		return "", r.rideErr
	}
	return r.rideZone, nil
}

type plainZoneRepo struct {
	domain.PricingRepository
	plain string
}

func (r *plainZoneRepo) ResolveZoneCode(_ context.Context, _, _ float64) (string, error) {
	return r.plain, nil
}

func TestResolveRideZoneCodePrefersRideZone(t *testing.T) {
	repo := &rideZoneRepo{rideZone: "JKT-SEL", plain: "CGK005"}
	got, err := resolveRideZoneCode(context.Background(), repo, -6.2615, 106.8106)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "JKT-SEL" {
		t.Fatalf("want JKT-SEL (zone with ride tariff band), got %q", got)
	}
}

func TestResolveRideZoneCodeFallsBackWhenRepositoryCannotResolveRideZone(t *testing.T) {
	repo := &plainZoneRepo{plain: "CGK005"}
	got, err := resolveRideZoneCode(context.Background(), repo, -6.2615, 106.8106)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "CGK005" {
		t.Fatalf("fallback must keep delivery behaviour, got %q", got)
	}
}

func TestResolveRideZoneCodeGlobalWhenNoRideZoneCoversPoint(t *testing.T) {
	repo := &rideZoneRepo{rideZone: "", plain: "CGK005"}
	got, err := resolveRideZoneCode(context.Background(), repo, -6.2615, 106.8106)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "global" {
		t.Fatalf("want global when no ride zone covers the point, got %q", got)
	}
}

func TestResolveRideZoneCodePropagatesRepositoryError(t *testing.T) {
	repo := &rideZoneRepo{rideErr: errors.New("db down")}
	if _, err := resolveRideZoneCode(context.Background(), repo, -6.2615, 106.8106); err == nil {
		t.Fatal("expected error to propagate so the quote fails closed")
	}
}
