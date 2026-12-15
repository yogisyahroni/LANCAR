package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// F7: badge verifikasi penumpang.
//
// Dua double sempit: pembaca order dan pembaca bukti telepon. Yang diuji di sini
// bukan HTTP, melainkan urutan aturan: siapa boleh melihat lebih dulu, baru
// seberapa kuat bukti yang boleh ditampilkan.

type passengerVerificationOrderStub struct {
	order *domain.Order
	err   error
}

func (s *passengerVerificationOrderStub) GetByID(context.Context, string) (*domain.Order, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.order, nil
}

type passengerPhoneStub struct {
	at     time.Time
	err    error
	calls  int
	userID string
}

func (s *passengerPhoneStub) PassengerPhoneVerifiedAt(_ context.Context, userID string) (time.Time, error) {
	s.calls++
	s.userID = userID
	return s.at, s.err
}

const (
	verificationCourierID  = "9d1e822e-9142-4f00-bf37-f1482e806ca2"
	verificationCustomerID = "f567a612-8272-4c04-b42b-8f1f80817018"
	verificationOrderID    = "b67c69b8-0000-4000-8000-000000000002"
)

func rideOrderForCourier() *domain.Order {
	courier := verificationCourierID
	return &domain.Order{
		ID:         verificationOrderID,
		Model:      "can_ride",
		Status:     domain.StatusOnTrip,
		CustomerID: verificationCustomerID,
		CourierID:  &courier,
	}
}

func newVerificationService(order *domain.Order, phone *passengerPhoneStub, now time.Time) *RidePassengerVerificationService {
	svc := NewRidePassengerVerificationService(&passengerVerificationOrderStub{order: order}, phone)
	svc.now = func() time.Time { return now }
	return svc
}

func TestGetPassengerVerificationReportsFreshPhoneProof(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	phone := &passengerPhoneStub{at: now.Add(-30 * 24 * time.Hour)}
	svc := newVerificationService(rideOrderForCourier(), phone, now)

	got, err := svc.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != PassengerVerificationPhoneVerified {
		t.Fatalf("status = %q, want %q", got.Status, PassengerVerificationPhoneVerified)
	}
	if got.Badge != "Nomor penumpang terverifikasi" {
		t.Fatalf("badge = %q, want label telepon", got.Badge)
	}
	// Bukti dibaca untuk penumpang pada order itu, bukan untuk pemanggil.
	if phone.userID != verificationCustomerID {
		t.Fatalf("bukti dibaca untuk %q, want %q", phone.userID, verificationCustomerID)
	}
}

func TestGetPassengerVerificationWithoutEvidenceClaimsNothing(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	svc := newVerificationService(rideOrderForCourier(), &passengerPhoneStub{}, now)

	got, err := svc.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status != PassengerVerificationUnverified {
		t.Fatalf("status = %q, want %q", got.Status, PassengerVerificationUnverified)
	}
	if got.Badge != "" {
		t.Fatalf("badge = %q, want kosong", got.Badge)
	}
}

func TestGetPassengerVerificationDropsExpiredAndFutureProof(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	cases := map[string]time.Time{
		"kedaluwarsa": now.Add(-DefaultPassengerBadgePolicy.PhoneValidity - time.Hour),
		"masa depan":  now.Add(time.Hour),
	}
	for name, at := range cases {
		t.Run(name, func(t *testing.T) {
			svc := newVerificationService(rideOrderForCourier(), &passengerPhoneStub{at: at}, now)

			got, err := svc.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Status != PassengerVerificationUnverified || got.Badge != "" {
				t.Fatalf("bukti %s tetap menampilkan badge: %+v", name, got)
			}
		})
	}
}

func TestGetPassengerVerificationNeverClaimsIdentity(t *testing.T) {
	// order-service tidak punya sumber bukti dokumen untuk customer. Bukti
	// telepon sekuat apa pun tidak boleh naik menjadi ID_VERIFIED.
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	svc := newVerificationService(rideOrderForCourier(), &passengerPhoneStub{at: now.Add(-time.Hour)}, now)

	got, err := svc.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Status == PassengerVerificationIDVerified {
		t.Fatalf("status = %q padahal tidak ada bukti dokumen", got.Status)
	}
	if strings.Contains(got.Badge, "Identitas") {
		t.Fatalf("badge = %q mengklaim identitas tanpa bukti", got.Badge)
	}
}

func TestGetPassengerVerificationAuthorizesBeforeReadingEvidence(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	phone := &passengerPhoneStub{at: now.Add(-time.Hour)}
	svc := newVerificationService(rideOrderForCourier(), phone, now)

	_, err := svc.GetPassengerVerification(context.Background(), verificationCustomerID, verificationOrderID)
	if !errors.Is(err, ErrRidePassengerVerificationNotAssignedCourier) {
		t.Fatalf("error = %v, want ErrRidePassengerVerificationNotAssignedCourier", err)
	}
	if phone.calls != 0 {
		t.Fatalf("bukti penumpang dibaca %d kali padahal pemanggil bukan kurir", phone.calls)
	}
}

func TestGetPassengerVerificationRefusesUnassignedOrderAndNonRide(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	unassigned := rideOrderForCourier()
	unassigned.CourierID = nil
	parcel := &domain.Order{ID: verificationOrderID, Model: "can_send", Status: domain.StatusPending, CustomerID: verificationCustomerID}

	cases := []struct {
		name  string
		order *domain.Order
		want  error
	}{
		{"order tanpa kurir", unassigned, ErrRidePassengerVerificationNotAssignedCourier},
		{"bukan ride", parcel, ErrRidePassengerVerificationNotRide},
		{"order tidak ketemu", nil, ErrRidePassengerVerificationOrderNotFound},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			phone := &passengerPhoneStub{at: now.Add(-time.Hour)}
			svc := newVerificationService(tc.order, phone, now)

			_, err := svc.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
			if phone.calls != 0 {
				t.Fatalf("bukti dibaca padahal permintaan ditolak: %d", phone.calls)
			}
		})
	}
}

func TestGetPassengerVerificationPropagatesLookupAndEvidenceErrors(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)

	lookupFailed := NewRidePassengerVerificationService(
		&passengerVerificationOrderStub{err: errors.New("db down")},
		&passengerPhoneStub{at: now},
	)
	if _, err := lookupFailed.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID); !errors.Is(err, ErrRidePassengerVerificationOrderNotFound) {
		t.Fatalf("error = %v, want order not found", err)
	}

	evidenceFailed := newVerificationService(rideOrderForCourier(), &passengerPhoneStub{err: errors.New("db down")}, now)
	if _, err := evidenceFailed.GetPassengerVerification(context.Background(), verificationCourierID, verificationOrderID); err == nil {
		t.Fatal("kesalahan pembacaan bukti ditelan")
	}
}

func TestDefaultPassengerBadgePolicyIsValid(t *testing.T) {
	if err := DefaultPassengerBadgePolicy.Validate(); err != nil {
		t.Fatalf("policy default tidak sah: %v", err)
	}
}
