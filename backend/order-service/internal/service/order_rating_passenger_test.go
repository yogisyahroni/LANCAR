package service

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"tembus/order-service/internal/domain"
)

// F1: SubmitPassengerRating. The stub embeds the repository interface so only
// the two methods this flow touches need a body.
type passengerRatingRepoStub struct {
	domain.OrderRepository
	order   *domain.Order
	getErr  error
	saveErr error

	saves         int
	savedOrderID  string
	savedDriverID string
	savedCustomer string
	savedScore    int
	savedComment  string
	savedTags     []string
}

func (s *passengerRatingRepoStub) GetByID(context.Context, string) (*domain.Order, error) {
	if s.getErr != nil {
		return nil, s.getErr
	}
	return s.order, nil
}

func (s *passengerRatingRepoStub) SavePassengerRating(_ context.Context, orderID, driverID, customerID string, score int, comment string, tags []string) error {
	s.saves++
	s.savedOrderID = orderID
	s.savedDriverID = driverID
	s.savedCustomer = customerID
	s.savedScore = score
	s.savedComment = comment
	s.savedTags = tags
	return s.saveErr
}

const (
	ratingDriverUserID = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	ratingCustomerID   = "f567a612-8272-4c04-b42b-8f1f80817018"
	ratingOrderID      = "b67c69b8-0000-4000-8000-000000000001"
)

func completedRideOrder() *domain.Order {
	driver := ratingDriverUserID
	return &domain.Order{
		ID:         ratingOrderID,
		Model:      "can_ride",
		Status:     domain.StatusCompleted,
		CustomerID: ratingCustomerID,
		CourierID:  &driver,
	}
}

func newPassengerRatingTestService(repo domain.OrderRepository) *orderServiceImpl {
	return &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{orderRepo: repo}}
}

func TestSubmitPassengerRatingRecordsForAssignedDriver(t *testing.T) {
	repo := &passengerRatingRepoStub{order: completedRideOrder()}
	svc := newPassengerRatingTestService(repo)

	err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{
		Score:   2,
		Comment: "  Menunggu cukup lama di titik jemput  ",
		Tags:    []string{"late_at_pickup", "late_at_pickup", "rude"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.saves != 1 {
		t.Fatalf("want one save, got %d", repo.saves)
	}
	if repo.savedDriverID != ratingDriverUserID || repo.savedCustomer != ratingCustomerID {
		t.Fatalf("saved parties = %s/%s, want %s/%s", repo.savedDriverID, repo.savedCustomer, ratingDriverUserID, ratingCustomerID)
	}
	if repo.savedScore != 2 {
		t.Fatalf("saved score = %d, want 2", repo.savedScore)
	}
	// Trimmed, and duplicates collapsed because tags are a set.
	if repo.savedComment != "Menunggu cukup lama di titik jemput" {
		t.Fatalf("saved comment = %q", repo.savedComment)
	}
	if len(repo.savedTags) != 2 || repo.savedTags[0] != "late_at_pickup" || repo.savedTags[1] != "rude" {
		t.Fatalf("saved tags = %v", repo.savedTags)
	}
}

func TestSubmitPassengerRatingRejectsAnotherDriversRide(t *testing.T) {
	repo := &passengerRatingRepoStub{order: completedRideOrder()}
	svc := newPassengerRatingTestService(repo)

	err := svc.SubmitPassengerRating(context.Background(), "00000000-0000-4000-8000-000000000000", ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
	if repo.saves != 0 {
		t.Fatalf("foreign driver must not write, saves = %d", repo.saves)
	}
}

func TestSubmitPassengerRatingRejectsUnassignedOrder(t *testing.T) {
	order := completedRideOrder()
	order.CourierID = nil
	svc := newPassengerRatingTestService(&passengerRatingRepoStub{order: order})

	err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("want ErrForbidden, got %v", err)
	}
}

func TestSubmitPassengerRatingRejectsMissingAndNonRideOrder(t *testing.T) {
	svc := newPassengerRatingTestService(&passengerRatingRepoStub{getErr: errors.New("db down")})
	if err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("lookup failure must be ErrNotFound, got %v", err)
	}

	parcel := completedRideOrder()
	parcel.Model = "DELIVERY"
	svc = newPassengerRatingTestService(&passengerRatingRepoStub{order: parcel})
	if err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("non-ride order must be ErrNotFound, got %v", err)
	}
}

func TestSubmitPassengerRatingRejectsIncompleteRide(t *testing.T) {
	order := completedRideOrder()
	order.Status = domain.StatusOnTrip
	repo := &passengerRatingRepoStub{order: order}
	svc := newPassengerRatingTestService(repo)

	err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5})
	if !errors.Is(err, domain.ErrRideRatingInvalidInput) {
		t.Fatalf("want ErrRideRatingInvalidInput, got %v", err)
	}
	if repo.saves != 0 {
		t.Fatalf("incomplete ride must not write, saves = %d", repo.saves)
	}
}

func TestSubmitPassengerRatingRejectsBadValues(t *testing.T) {
	cases := []struct {
		name string
		req  domain.SubmitPassengerRatingRequest
	}{
		{"score nil", domain.SubmitPassengerRatingRequest{Score: 0}},
		{"score six", domain.SubmitPassengerRatingRequest{Score: 6}},
		{"short comment", domain.SubmitPassengerRatingRequest{Score: 4, Comment: "pendek"}},
		{"unknown tag", domain.SubmitPassengerRatingRequest{Score: 4, Tags: []string{"bau"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &passengerRatingRepoStub{order: completedRideOrder()}
			svc := newPassengerRatingTestService(repo)
			err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, tc.req)
			if !errors.Is(err, domain.ErrRideRatingInvalidInput) {
				t.Fatalf("want ErrRideRatingInvalidInput, got %v", err)
			}
			if repo.saves != 0 {
				t.Fatalf("invalid input must not write, saves = %d", repo.saves)
			}
		})
	}
}

func TestSubmitPassengerRatingPropagatesDuplicateAsConflict(t *testing.T) {
	repo := &passengerRatingRepoStub{
		order:   completedRideOrder(),
		saveErr: fmt.Errorf("%w: penumpang sudah dinilai untuk order ini", domain.ErrConflict),
	}
	svc := newPassengerRatingTestService(repo)

	err := svc.SubmitPassengerRating(context.Background(), ratingDriverUserID, ratingOrderID, domain.SubmitPassengerRatingRequest{Score: 5})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("want ErrConflict, got %v", err)
	}
}
