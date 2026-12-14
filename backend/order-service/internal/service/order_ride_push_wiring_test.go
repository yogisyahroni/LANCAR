package service

import (
	"context"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-021 butir 3 (paket 04): pemetaan status ride ke push FCM customer.
//
// Test ini memakai fake RidePushNotifier supaya pemetaan status dan pemilihan
// order ride terbukti tanpa DB, HTTP, maupun FCM. Bentuk payload (tidak ada
// nomor telepon, tidak ada PIN) diuji terpisah di ride_push_payload_test.go.

type ridePushRecorder struct {
	driverFound        []string
	driverArrive       []string
	tripStarted        []string
	completed          []string
	cancelled          []string
	cancelReason       []string
	bookedForPassenger []string
	failWith           error
}

func (r *ridePushRecorder) NotifyDriverRideOffer(_ context.Context, _ *domain.Order, _ string, _ map[string]string) error {
	return r.failWith
}

func (r *ridePushRecorder) NotifyCustomerRideDriverFound(_ context.Context, orderID string) error {
	r.driverFound = append(r.driverFound, orderID)
	return r.failWith
}

func (r *ridePushRecorder) NotifyCustomerRideDriverArrived(_ context.Context, orderID string) error {
	r.driverArrive = append(r.driverArrive, orderID)
	return r.failWith
}

func (r *ridePushRecorder) NotifyCustomerRideTripStarted(_ context.Context, orderID string) error {
	r.tripStarted = append(r.tripStarted, orderID)
	return r.failWith
}

func (r *ridePushRecorder) NotifyCustomerRideCompleted(_ context.Context, orderID string) error {
	r.completed = append(r.completed, orderID)
	return r.failWith
}

func (r *ridePushRecorder) NotifyCustomerRideCancelled(_ context.Context, orderID string, reason string) error {
	r.cancelled = append(r.cancelled, orderID)
	r.cancelReason = append(r.cancelReason, reason)
	return r.failWith
}

// F6 menambah metode ini ke domain.RidePushNotifier. Tanpa implementasinya di
// sini, ridePushRecorder tidak lagi memenuhi antarmuka, type assertion di
// ridePush() gagal diam-diam, dan SEMUA push ride menjadi no-op — kegagalan yang
// terlihat seperti "pemetaan status rusak" padahal pemetaannya baik-baik saja.
func (r *ridePushRecorder) NotifyCustomerRideBookedForPassenger(_ context.Context, orderID string, _ map[string]string) error {
	r.bookedForPassenger = append(r.bookedForPassenger, orderID)
	return r.failWith
}

// Sisa metode domain.PushService: ridePushRecorder harus memenuhi kontrak
// push lama supaya bisa dipasang sebagai pushSvc. Semua no-op karena test ini
// hanya peduli event ride.
func (r *ridePushRecorder) NotifyMerchantNewOrder(context.Context, string) error { return nil }
func (r *ridePushRecorder) NotifyCustomerOrderCancelled(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyCustomerOrderUpdated(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyCustomerOrderScheduled(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyCustomerMerchantAccepted(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyCustomerDriverAssigned(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyCustomerPickedUp(context.Context, string, string) error { return nil }
func (r *ridePushRecorder) NotifyCustomerDelivered(context.Context, string, string) error {
	return nil
}
func (r *ridePushRecorder) NotifyMerchantPickedUp(context.Context, string, string) error { return nil }
func (r *ridePushRecorder) NotifyMerchantDelivered(context.Context, string, string) error {
	return nil
}

func newRidePushOrderServiceImpl(recorder *ridePushRecorder) *orderServiceImpl {
	return &orderServiceImpl{
		orderServicePlatformDeps: orderServicePlatformDeps{pushSvc: recorder},
	}
}

func TestNotifyCustomerRideStatusMapsEveryRideEvent(t *testing.T) {
	recorder := &ridePushRecorder{}
	svc := newRidePushOrderServiceImpl(recorder)
	order := &domain.Order{
		ID:              "order-ride-1",
		ServiceCategory: domain.CanonicalRideHailing,
	}

	cases := []struct {
		status domain.OrderStatus
		check  func() int
	}{
		{domain.StatusDriverArrived, func() int { return len(recorder.driverArrive) }},
		{domain.StatusOnTrip, func() int { return len(recorder.tripStarted) }},
		{domain.StatusCompleted, func() int { return len(recorder.completed) }},
		{domain.StatusCancelledByCustomer, func() int { return len(recorder.cancelled) }},
		{domain.StatusCancelledByDriver, func() int { return len(recorder.cancelled) }},
		{domain.StatusCancelledNoDriver, func() int { return len(recorder.cancelled) }},
		{domain.StatusCancelled, func() int { return len(recorder.cancelled) }},
	}

	for _, testCase := range cases {
		before := testCase.check()
		svc.notifyCustomerRideStatus(context.Background(), order, testCase.status, "customer_changed_mind", "corr-1")
		if got := testCase.check(); got != before+1 {
			t.Fatalf("status %s tidak memicu push event ride (sebelum %d, sesudah %d)", testCase.status, before, got)
		}
	}

	if len(recorder.cancelled) != 4 {
		t.Fatalf("semua status batal harus memicu satu push batal, dapat %d", len(recorder.cancelled))
	}
	for _, reason := range recorder.cancelReason {
		if reason != "customer_changed_mind" {
			t.Fatalf("alasan batal harus diteruskan apa adanya, dapat %q", reason)
		}
	}
}

func TestNotifyCustomerRideStatusIgnoresOtherVerticalsAndUnknownStatuses(t *testing.T) {
	recorder := &ridePushRecorder{}
	svc := newRidePushOrderServiceImpl(recorder)

	// Vertikal lain tidak boleh menerima push ride.
	packageOrder := &domain.Order{ID: "order-parcel-1", ServiceCategory: domain.CanonicalPackageOnDemand}
	svc.notifyCustomerRideStatus(context.Background(), packageOrder, domain.StatusDelivered, "", "corr-2")
	svc.notifyCustomerRideStatus(context.Background(), packageOrder, domain.StatusOnTrip, "", "corr-2")

	// Status yang tidak punya event push tidak boleh memicu apa pun.
	rideOrder := &domain.Order{ID: "order-ride-2", ServiceCategory: domain.CanonicalRideHailing}
	svc.notifyCustomerRideStatus(context.Background(), rideOrder, domain.StatusSearching, "", "corr-3")
	svc.notifyCustomerRideStatus(context.Background(), rideOrder, domain.StatusAccepted, "", "corr-3")

	total := len(recorder.driverFound) + len(recorder.driverArrive) + len(recorder.tripStarted) +
		len(recorder.completed) + len(recorder.cancelled)
	if total != 0 {
		t.Fatalf("tidak ada push yang diharapkan, dapat %d", total)
	}
}

func TestRidePushFailsClosedWithoutSupportingNotifier(t *testing.T) {
	// pushSvc nil → semua helper harus no-op tanpa panic.
	svc := &orderServiceImpl{}
	order := &domain.Order{ID: "order-ride-3", ServiceCategory: domain.CanonicalRideHailing}
	svc.notifyCustomerRideStatus(context.Background(), order, domain.StatusOnTrip, "", "corr-4")
	svc.notifyCustomerRideDriverFound(context.Background(), order, "corr-4")
	svc.notifyDriverRideOffer(context.Background(), order, "courier-1", "corr-4", nil)

	if svc.ridePush() != nil {
		t.Fatal("ridePush harus nil bila pushSvc tidak mendukung ride")
	}
}
