package service

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// RH-005/F9: finalizeRideOffer must translate the JWT user id into the courier
// profile id, because offer snapshots and chained reservations are keyed by
// courier_profiles.id. Without the translation the UPDATE matches zero rows and
// the snapshot stays "offered", so no receipt can be issued.

type finalizeOrderRepoStub struct {
	domain.OrderRepository
	profileID string
	err       error
}

func (s *finalizeOrderRepoStub) GetCourierIDByUserID(context.Context, string) (string, error) {
	return s.profileID, s.err
}

type finalizeDispatchStub struct {
	domain.RideDispatchService
	finalizeCalls   int
	releaseCalls    int
	finalizedOrder  uuid.UUID
	finalizedDriver uuid.UUID
	releasedDriver  uuid.UUID
	releasedExcept  uuid.UUID
}

func (s *finalizeDispatchStub) FinalizeOfferSnapshot(_ context.Context, orderID, driverID uuid.UUID) (*domain.RideOfferSnapshot, error) {
	s.finalizeCalls++
	s.finalizedOrder = orderID
	s.finalizedDriver = driverID
	return &domain.RideOfferSnapshot{}, nil
}

func (s *finalizeDispatchStub) ReleaseChainedReservations(_ context.Context, driverID, exceptOrderID uuid.UUID, _ string) (int64, error) {
	s.releaseCalls++
	s.releasedDriver = driverID
	s.releasedExcept = exceptOrderID
	return 0, nil
}

func newFinalizeTestService(repo domain.OrderRepository, dispatch domain.RideDispatchService) *orderServiceImpl {
	return &orderServiceImpl{
		orderServiceRepoDeps:   orderServiceRepoDeps{orderRepo: repo},
		orderServiceDomainDeps: orderServiceDomainDeps{rideDispatchSvc: dispatch},
	}
}

func TestFinalizeRideOfferResolvesCourierProfileID(t *testing.T) {
	const userID = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	const profileID = "aab30fb0-15ba-4a86-8bb0-6d819aa2f5b7"
	const orderID = "b67c69b8-0000-4000-8000-000000000000"

	dispatch := &finalizeDispatchStub{}
	svc := newFinalizeTestService(&finalizeOrderRepoStub{profileID: profileID}, dispatch)

	svc.finalizeRideOffer(context.Background(), &domain.Order{ID: orderID}, userID, "corr-1")

	if dispatch.finalizeCalls != 1 || dispatch.releaseCalls != 1 {
		t.Fatalf("want one finalize and one release, got finalize=%d release=%d", dispatch.finalizeCalls, dispatch.releaseCalls)
	}
	if got := dispatch.finalizedDriver.String(); got != profileID {
		t.Fatalf("finalize must use courier profile id %s, got %s", profileID, got)
	}
	if got := dispatch.releasedDriver.String(); got != profileID {
		t.Fatalf("release must use courier profile id %s, got %s", profileID, got)
	}
	if got := dispatch.finalizedOrder.String(); got != orderID {
		t.Fatalf("finalize order id = %s, want %s", got, orderID)
	}
	if got := dispatch.releasedExcept.String(); got != orderID {
		t.Fatalf("release except order id = %s, want %s", got, orderID)
	}
}

func TestFinalizeRideOfferSkipsWhenCourierProfileMissing(t *testing.T) {
	dispatch := &finalizeDispatchStub{}
	svc := newFinalizeTestService(&finalizeOrderRepoStub{}, dispatch)

	svc.finalizeRideOffer(context.Background(), &domain.Order{ID: "b67c69b8-0000-4000-8000-000000000000"}, "9d1e822e-9142-4f00-bf37-f1482e806ca2", "corr-2")

	if dispatch.finalizeCalls != 0 || dispatch.releaseCalls != 0 {
		t.Fatalf("missing profile must not touch snapshots, got finalize=%d release=%d", dispatch.finalizeCalls, dispatch.releaseCalls)
	}
}

func TestFinalizeRideOfferSkipsWhenLookupFails(t *testing.T) {
	dispatch := &finalizeDispatchStub{}
	svc := newFinalizeTestService(&finalizeOrderRepoStub{err: errors.New("db down")}, dispatch)

	svc.finalizeRideOffer(context.Background(), &domain.Order{ID: "b67c69b8-0000-4000-8000-000000000000"}, "9d1e822e-9142-4f00-bf37-f1482e806ca2", "corr-3")

	if dispatch.finalizeCalls != 0 || dispatch.releaseCalls != 0 {
		t.Fatalf("lookup failure must not touch snapshots, got finalize=%d release=%d", dispatch.finalizeCalls, dispatch.releaseCalls)
	}
}
