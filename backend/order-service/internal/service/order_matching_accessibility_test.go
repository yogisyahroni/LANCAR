package service

import (
	"context"
	"errors"
	"testing"

	"tembus/order-service/internal/domain"
)

// L14 butir 1. Sebelum ini kebutuhan aksesibilitas penumpang dicatat, tetapi
// tidak pernah dipakai memilih kendaraan: `filterEligibleDispatchCouriers`
// hanya menyaring berdasarkan capability dan status ketersediaan. Penumpang
// pengguna kursi roda tetap ditawari kendaraan yang tidak menyatakannya.
//
// Dua lapis yang sudah ada sebelumnya — kemampuan kendaraan tersimpan di
// katalog, dan `RideVehicleSatisfiesAccessibility` sudah beruji — tidak
// berguna sampai jalur kandidat benar-benar memanggilnya. Itu yang dikunci di
// sini.
type rideAccessibilityStub struct {
	declared map[string][]string
	err      error
	calls    int
}

func (s *rideAccessibilityStub) DeclaredAccessibilityForCouriers(_ context.Context, courierIDs []string) (map[string][]string, error) {
	s.calls++
	if s.err != nil {
		return nil, s.err
	}
	out := make(map[string][]string, len(courierIDs))
	for _, id := range courierIDs {
		out[id] = s.declared[id]
	}
	return out, nil
}

func rideAccessibilityOrder() *domain.Order {
	return &domain.Order{
		ID:              "order-ride-l14",
		ServiceCategory: domain.CanonicalRideHailing,
		Model:           "ride_hailing",
		Status:          "searching",
		PickupLat:       -6.2,
		PickupLng:       106.8,
	}
}

// Kebutuhan kursi roda harus menyingkirkan kendaraan yang tidak menyatakannya,
// dan mempertahankan yang menyatakannya. Tanpa ini seluruh pencatatan kebutuhan
// hanya menjadi catatan.
func TestFilterEligibleDispatchCouriers_FiltersByAccessibilityNeed(t *testing.T) {
	order := rideAccessibilityOrder()
	order.RideAccessibilityNeeds = []string{domain.RideAccessibilityWheelchairRamp}

	stub := &matchingAvailabilityStub{
		capable:       []*domain.NearbyCourier{{CourierID: "with-ramp"}, {CourierID: "without-ramp"}},
		state:         &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateIdle},
		distanceKM:    1.2,
		remainingMins: 20,
	}
	accessibility := &rideAccessibilityStub{declared: map[string][]string{
		"with-ramp":    {domain.RideAccessibilityWheelchairRamp},
		"without-ramp": nil,
	}}

	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	service.SetRideVehicleAccessibilityReader(accessibility)

	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"with-ramp", "without-ramp"}, 3)
	if len(got) != 1 || got[0] != "with-ramp" {
		t.Fatalf("eligible couriers = %v, want [with-ramp]", got)
	}
}

// Tanpa kebutuhan, tidak ada yang boleh disaring: sebagian besar penumpang
// tidak membutuhkan apa pun, dan menyaring di situ akan menyembunyikan
// kendaraan tanpa alasan.
func TestFilterEligibleDispatchCouriers_NoNeedDoesNotFilter(t *testing.T) {
	order := rideAccessibilityOrder()

	stub := &matchingAvailabilityStub{
		capable:       []*domain.NearbyCourier{{CourierID: "a"}, {CourierID: "b"}},
		state:         &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateIdle},
		distanceKM:    1.2,
		remainingMins: 20,
	}
	accessibility := &rideAccessibilityStub{declared: map[string][]string{}}

	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	service.SetRideVehicleAccessibilityReader(accessibility)

	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"a", "b"}, 3)
	if len(got) != 2 {
		t.Fatalf("eligible couriers = %v, want kedua kendaraan lolos", got)
	}
	if accessibility.calls != 0 {
		t.Fatalf("pembacaan kemampuan dipanggil %d kali padahal tidak ada kebutuhan", accessibility.calls)
	}
}

// Kegagalan membaca kemampuan harus gagal-TERTUTUP, sejalan dengan gate
// ketersediaan: tanpa bukti bahwa kendaraan memenuhi kebutuhan, menawarkannya
// berarti mengklaim kebutuhan penumpang terpenuhi padahal tidak diketahui.
func TestFilterEligibleDispatchCouriers_AccessibilityReadFailureFailsClosed(t *testing.T) {
	order := rideAccessibilityOrder()
	order.RideAccessibilityNeeds = []string{domain.RideAccessibilityChildSeat}

	stub := &matchingAvailabilityStub{
		capable:       []*domain.NearbyCourier{{CourierID: "a"}},
		state:         &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateIdle},
		distanceKM:    1.2,
		remainingMins: 20,
	}
	accessibility := &rideAccessibilityStub{err: errors.New("database unavailable")}

	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	service.SetRideVehicleAccessibilityReader(accessibility)

	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"a"}, 3)
	if len(got) != 0 {
		t.Fatalf("eligible couriers = %v, want kosong saat pembacaan kemampuan gagal", got)
	}
}

// Order non-ride tidak boleh tersaring oleh kebutuhan aksesibilitas meskipun
// field-nya terisi: data itu tidak berlaku untuk pengiriman makanan atau paket.
func TestFilterEligibleDispatchCouriers_IgnoresNeedForNonRide(t *testing.T) {
	order := &domain.Order{
		ID:                     "order-food",
		ServiceCategory:        domain.CanonicalFood,
		ServiceSubType:         "food_delivery",
		Status:                 "searching",
		PickupLat:              -6.2,
		PickupLng:              106.8,
		RideAccessibilityNeeds: []string{domain.RideAccessibilityWheelchairRamp},
	}

	stub := &matchingAvailabilityStub{
		capable:       []*domain.NearbyCourier{{CourierID: "a"}},
		state:         &domain.CourierAvailabilityState{CurrentState: domain.AvailabilityStateIdle},
		distanceKM:    1.2,
		remainingMins: 20,
	}
	accessibility := &rideAccessibilityStub{declared: map[string][]string{}}

	service := &orderServiceImpl{orderServiceRepoDeps: orderServiceRepoDeps{availabilityRepo: stub}}
	service.SetRideVehicleAccessibilityReader(accessibility)

	got := service.filterEligibleDispatchCouriers(context.Background(), order, []string{"a"}, 3)
	if len(got) != 1 {
		t.Fatalf("eligible couriers = %v, want [a]", got)
	}
	if accessibility.calls != 0 {
		t.Fatalf("pembacaan kemampuan dipanggil untuk order non-ride")
	}
}
