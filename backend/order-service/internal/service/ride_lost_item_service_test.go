package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 4: the authorization and eligibility rules for a
// lost-item report.
//
// These are the branches that decide whether a case gets written at all, so they
// are pinned against fakes rather than a database: a wrongly-allowed report is a
// privacy leak (someone files against a stranger's trip) and a wrongly-refused
// one strands a passenger with no way to report a lost item.

type fakeLostItemOrderReader struct {
	order *domain.Order
	err   error
}

func (f *fakeLostItemOrderReader) GetByID(context.Context, string) (*domain.Order, error) {
	return f.order, f.err
}

type fakeLostItemRepository struct {
	created  []domain.RideLostItemCase
	returnID string
	err      error
}

func (f *fakeLostItemRepository) CreateRideLostItemCase(_ context.Context, item domain.RideLostItemCase) (string, error) {
	f.created = append(f.created, item)
	return f.returnID, f.err
}

const (
	lostItemTestOrderID    = "11111111-1111-1111-1111-111111111111"
	lostItemTestCustomerID = "22222222-2222-2222-2222-222222222222"
	lostItemTestStrangerID = "33333333-3333-3333-3333-333333333333"
)

func lostItemOrder(status domain.OrderStatus) *domain.Order {
	return &domain.Order{
		ID:         lostItemTestOrderID,
		CustomerID: lostItemTestCustomerID,
		Status:     status,
	}
}

func newLostItemService(order *domain.Order, readErr error) (*RideLostItemService, *fakeLostItemRepository) {
	repo := &fakeLostItemRepository{returnID: "44444444-4444-4444-4444-444444444444"}
	svc := NewRideLostItemService(&fakeLostItemOrderReader{order: order, err: readErr}, repo)
	return svc, repo
}

// The passenger who owns a completed ride can file, and the reporter identity
// comes from the authenticated caller, never from the submitted report.
func TestReportLostItemFilesForOwnerOfCompletedRide(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCompleted), nil)

	id, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		// Deliberately wrong values: the service must override both.
		OrderID:     "99999999-9999-9999-9999-999999999999",
		OpenedBy:    lostItemTestStrangerID,
		Description: "Tas hitam tertinggal di jok belakang.",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("id = %q, want the repository's id", id)
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want exactly 1", len(repo.created))
	}

	got := repo.created[0]
	if got.OrderID != lostItemTestOrderID {
		t.Fatalf("order_id = %q, want the path order id", got.OrderID)
	}
	if got.OpenedBy != lostItemTestCustomerID {
		t.Fatalf("opened_by = %q, want the authenticated caller", got.OpenedBy)
	}
	if got.Category != domain.RideLostItemCategory {
		t.Fatalf("category = %q, want %q", got.Category, domain.RideLostItemCategory)
	}
	if got.Status != domain.RideLostItemOpenStatus {
		t.Fatalf("status = %q, want %q", got.Status, domain.RideLostItemOpenStatus)
	}
}

// Filing somebody else's trip must be refused before anything is written.
func TestReportLostItemRejectsNonOwner(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCompleted), nil)

	_, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestStrangerID, domain.RideLostItemReport{
		Description: "Bukan pesanan saya.",
	})
	if !errors.Is(err, ErrRideLostItemNotOwner) {
		t.Fatalf("err = %v, want ErrRideLostItemNotOwner", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0 for a non-owner", len(repo.created))
	}
}

// An item cannot have been left behind on a trip that is still running.
func TestReportLostItemRejectsUnfinishedRide(t *testing.T) {
	for _, status := range []domain.OrderStatus{
		domain.StatusPending,
		domain.StatusSearching,
		domain.StatusAccepted,
		domain.StatusOnTrip,
	} {
		t.Run(string(status), func(t *testing.T) {
			svc, repo := newLostItemService(lostItemOrder(status), nil)

			_, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
				Description: "Tas ketinggalan.",
			})
			if !errors.Is(err, ErrRideLostItemRideNotFinished) {
				t.Fatalf("err = %v, want ErrRideLostItemRideNotFinished", err)
			}
			if len(repo.created) != 0 {
				t.Fatalf("wrote %d cases, want 0 for an unfinished ride", len(repo.created))
			}
		})
	}
}

// A cancelled ride is still finished: the item may have been left in the
// vehicle before the trip was called off, so reporting stays open.
func TestReportLostItemAllowsCancelledRide(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCancelled), nil)

	if _, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Jaket tertinggal.",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
}

func TestReportLostItemRejectsUnknownOrder(t *testing.T) {
	svc, repo := newLostItemService(nil, errors.New("sql: no rows in result set"))

	_, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas.",
	})
	if !errors.Is(err, ErrRideLostItemOrderNotFound) {
		t.Fatalf("err = %v, want ErrRideLostItemOrderNotFound", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0 when the order does not resolve", len(repo.created))
	}
}

// A nil order with no error is also "not found" rather than a panic.
func TestReportLostItemRejectsNilOrder(t *testing.T) {
	svc, repo := newLostItemService(nil, nil)

	_, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas.",
	})
	if !errors.Is(err, ErrRideLostItemOrderNotFound) {
		t.Fatalf("err = %v, want ErrRideLostItemOrderNotFound", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

// The builder's own validation must still gate this path: a blank description
// never reaches the store.
func TestReportLostItemPropagatesBuilderValidation(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCompleted), nil)

	_, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "   ",
	})
	if !errors.Is(err, domain.ErrRideLostItemDescriptionRequired) {
		t.Fatalf("err = %v, want ErrRideLostItemDescriptionRequired", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("wrote %d cases, want 0", len(repo.created))
	}
}

// Masking must survive the trip through the service, not just the builder: the
// description the store receives is already redacted.
func TestReportLostItemStoresMaskedDescription(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCompleted), nil)

	if _, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas hitam. Hubungi 0812 3456 7890.",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
	desc := repo.created[0].Description
	if strings.Contains(desc, "0812") {
		t.Fatalf("phone number survived into the stored case: %q", desc)
	}
	if !strings.Contains(desc, "Tas hitam") {
		t.Fatalf("masking destroyed the item description: %q", desc)
	}
}

// fakeLostItemNotifier records the notification so the tests can assert on the
// arguments rather than merely that "something happened".
type fakeLostItemNotifier struct {
	calls     int
	orderID   string
	courierID string
	disputeID string
	err       error
}

func (f *fakeLostItemNotifier) NotifyDriverLostItemCase(_ context.Context, order *domain.Order, courierID, disputeID string) error {
	f.calls++
	if order != nil {
		f.orderID = order.ID
	}
	f.courierID = courierID
	f.disputeID = disputeID
	return f.err
}

func lostItemOrderWithCourier(courierID string) *domain.Order {
	order := lostItemOrder(domain.StatusCompleted)
	order.CourierID = &courierID
	return order
}

// The driver must be told which case was opened against their trip, and told
// only after the case exists — a notification that points at a dispute id the
// database never stored would send the driver looking for nothing.
func TestReportLostItemNotifiesDriverAfterPersist(t *testing.T) {
	svc, _ := newLostItemService(lostItemOrderWithCourier("courier-9"), nil)
	notifier := &fakeLostItemNotifier{}
	svc.SetDriverNotifier(notifier)

	if _, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas hitam tertinggal.",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if notifier.calls != 1 {
		t.Fatalf("notified %d times, want exactly 1", notifier.calls)
	}
	if notifier.courierID != "courier-9" {
		t.Fatalf("courier id = %q, want the order's courier", notifier.courierID)
	}
	if notifier.disputeID != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("dispute id = %q, want the id the repository returned", notifier.disputeID)
	}
	if notifier.orderID != lostItemTestOrderID {
		t.Fatalf("order id = %q, want the reported order", notifier.orderID)
	}
}

// A push implementation that cannot reach a courier must leave the report
// working: notification is a capability, not a precondition.
func TestReportLostItemSucceedsWithoutNotifier(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrderWithCourier("courier-9"), nil)

	id, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas hitam.",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if id == "" {
		t.Fatal("expected a dispute id even with no notifier wired")
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
}

// A ride cancelled before assignment has no courier, so there is nobody to
// notify; the report must still be filed.
func TestReportLostItemSkipsNotificationWithoutCourier(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrder(domain.StatusCancelled), nil)
	notifier := &fakeLostItemNotifier{}
	svc.SetDriverNotifier(notifier)

	if _, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Jaket tertinggal.",
	}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if notifier.calls != 0 {
		t.Fatalf("notified %d times for an unassigned ride, want 0", notifier.calls)
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
}

// A transient FCM failure must not turn a stored case into an error response:
// the operator queue already has the case, and a 500 would tell the passenger
// their report was lost when it was not.
func TestReportLostItemIgnoresNotificationFailure(t *testing.T) {
	svc, repo := newLostItemService(lostItemOrderWithCourier("courier-9"), nil)
	notifier := &fakeLostItemNotifier{err: errors.New("fcm: upstream unavailable")}
	svc.SetDriverNotifier(notifier)

	id, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas hitam.",
	})
	if err != nil {
		t.Fatalf("a push failure must not fail the report: %v", err)
	}
	if id != "44444444-4444-4444-4444-444444444444" {
		t.Fatalf("id = %q, want the repository's id", id)
	}
	if notifier.calls != 1 {
		t.Fatalf("notified %d times, want 1 even though it failed", notifier.calls)
	}
	if len(repo.created) != 1 {
		t.Fatalf("wrote %d cases, want 1", len(repo.created))
	}
}

// If the insert fails there is no case, so the driver must not be told about a
// dispute id that does not exist.
func TestReportLostItemDoesNotNotifyWhenPersistFails(t *testing.T) {
	svc, _ := newLostItemService(lostItemOrderWithCourier("courier-9"), nil)
	notifier := &fakeLostItemNotifier{}
	svc.SetDriverNotifier(notifier)

	// Replace the repository with one that refuses the write.
	svc.lostItem = &fakeLostItemRepository{err: errors.New("insert failed")}

	if _, err := svc.ReportLostItem(context.Background(), lostItemTestOrderID, lostItemTestCustomerID, domain.RideLostItemReport{
		Description: "Tas hitam.",
	}); err == nil {
		t.Fatal("expected the persist error to surface")
	}
	if notifier.calls != 0 {
		t.Fatalf("notified %d times with no stored case, want 0", notifier.calls)
	}
}
