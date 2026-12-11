package domain

import "testing"

// RH-009 §2.1: the handler used to spell the ownership rule out three times with
// slightly different comparisons. These tests pin the rule once, including the
// branches that are easy to get wrong: an order with no courier yet, a caller
// whose id is empty, and a non-owner who happens to be a courier.

// strPtr and intPtr live in ride_vehicle_test.go for this package.

func ownershipFixture() OrderOwnership {
	return OrderOwnership{CustomerID: "customer-1", CourierID: strPtr("courier-1")}
}

func TestOwnershipOfNilOrderOwnsNothing(t *testing.T) {
	got := OwnershipOf(nil)
	if got.CustomerID != "" || got.CourierID != nil {
		t.Fatalf("nil order must yield zero ownership, got %+v", got)
	}
	// A nil order must not be readable by anybody, including an admin-looking
	// caller with no role: the safe answer when the row could not be loaded.
	if got.MayRead("customer-1", "customer") {
		t.Fatal("zero ownership must not grant read access")
	}
	if got.MayCancel("customer-1", "customer") {
		t.Fatal("zero ownership must not grant cancel access")
	}
}

func TestOwnershipOfCopiesIdentifiers(t *testing.T) {
	order := &Order{ID: "o-1", CustomerID: "customer-1", CourierID: strPtr("courier-1")}
	got := OwnershipOf(order)
	if got.CustomerID != "customer-1" {
		t.Fatalf("CustomerID = %q, want customer-1", got.CustomerID)
	}
	if got.CourierID == nil || *got.CourierID != "courier-1" {
		t.Fatalf("CourierID not carried over: %+v", got.CourierID)
	}
}

func TestIsCustomerOwner(t *testing.T) {
	o := ownershipFixture()
	cases := map[string]struct {
		userID string
		want   bool
	}{
		"owner matches":            {"customer-1", true},
		"another customer":         {"customer-2", false},
		"the courier is not owner": {"courier-1", false},
		"empty caller id":          {"", false},
	}
	for name, tc := range cases {
		if got := o.IsCustomerOwner(tc.userID); got != tc.want {
			t.Errorf("%s: IsCustomerOwner(%q) = %v, want %v", name, tc.userID, got, tc.want)
		}
	}
}

func TestIsCustomerOwnerRejectsOrderWithoutCustomer(t *testing.T) {
	o := OrderOwnership{CustomerID: ""}
	// An empty caller id must not equal an empty owner id. Otherwise a request
	// that failed to authenticate would match an order with no customer set.
	if o.IsCustomerOwner("") {
		t.Fatal("empty caller must not match an order with no customer")
	}
}

func TestIsAssignedCourier(t *testing.T) {
	o := ownershipFixture()
	cases := map[string]struct {
		userID string
		want   bool
	}{
		"assigned courier":          {"courier-1", true},
		"different courier":         {"courier-2", false},
		"the customer is not a courier": {"customer-1", false},
		"empty caller id":           {"", false},
	}
	for name, tc := range cases {
		if got := o.IsAssignedCourier(tc.userID); got != tc.want {
			t.Errorf("%s: IsAssignedCourier(%q) = %v, want %v", name, tc.userID, got, tc.want)
		}
	}
}

func TestIsAssignedCourierFailsClosedWithoutAssignment(t *testing.T) {
	// The order exists but nobody has accepted it yet. Every caller must be
	// refused, and in particular a nil pointer must not be dereferenced.
	o := OrderOwnership{CustomerID: "customer-1", CourierID: nil}
	for _, userID := range []string{"courier-1", "customer-1", ""} {
		if o.IsAssignedCourier(userID) {
			t.Fatalf("unassigned order must not report %q as the courier", userID)
		}
	}
}

func TestMayRead(t *testing.T) {
	o := ownershipFixture()
	cases := map[string]struct {
		userID string
		role   string
		want   bool
	}{
		"owner reads own order":        {"customer-1", "customer", true},
		"assigned courier reads":       {"courier-1", "courier", true},
		"other customer refused":       {"customer-2", "customer", false},
		"other courier refused":        {"courier-2", "courier", false},
		"admin bypasses ownership":     {"admin-9", "admin", true},
		"super admin bypasses":         {"admin-9", "super_admin", true},
		"merchant is not an owner":     {"merchant-1", "merchant", false},
		"unknown role refused":         {"ghost", "unknown", false},
		"empty caller refused":         {"", "customer", false},
	}
	for name, tc := range cases {
		if got := o.MayRead(tc.userID, tc.role); got != tc.want {
			t.Errorf("%s: MayRead(%q, %q) = %v, want %v", name, tc.userID, tc.role, got, tc.want)
		}
	}
}

func TestMaySetCourierLifecycleStatusRefusesTheCustomer(t *testing.T) {
	o := ownershipFixture()
	// This is the control that stops a customer from marking their own order as
	// delivered and releasing money. Ownership must not imply this right.
	if o.MaySetCourierLifecycleStatus("customer-1", "customer") {
		t.Fatal("the owning customer must never set a courier lifecycle status")
	}
	if !o.MaySetCourierLifecycleStatus("courier-1", "courier") {
		t.Fatal("the assigned courier must be allowed")
	}
	if o.MaySetCourierLifecycleStatus("courier-2", "courier") {
		t.Fatal("a different courier must be refused")
	}
	if !o.MaySetCourierLifecycleStatus("admin-9", "admin") {
		t.Fatal("admin must bypass")
	}
	if o.MaySetCourierLifecycleStatus("merchant-1", "merchant") {
		t.Fatal("merchant must be refused")
	}
}

func TestMayCancel(t *testing.T) {
	o := ownershipFixture()
	cases := map[string]struct {
		userID string
		role   string
		want   bool
	}{
		"owner cancels":            {"customer-1", "customer", true},
		"other customer refused":   {"customer-2", "customer", false},
		"assigned courier cancels": {"courier-1", "courier", true},
		"other courier refused":    {"courier-2", "courier", false},
		"admin cancels":            {"admin-9", "admin", true},
		"merchant refused":         {"merchant-1", "merchant", false},
		"empty caller refused":     {"", "customer", false},
	}
	for name, tc := range cases {
		if got := o.MayCancel(tc.userID, tc.role); got != tc.want {
			t.Errorf("%s: MayCancel(%q, %q) = %v, want %v", name, tc.userID, tc.role, got, tc.want)
		}
	}
}

func TestIsAdminRole(t *testing.T) {
	for _, role := range []string{"admin", "super_admin"} {
		if !IsAdminRole(role) {
			t.Errorf("%q must be treated as admin", role)
		}
	}
	for _, role := range []string{"customer", "courier", "merchant", "", "Admin", "superadmin"} {
		if IsAdminRole(role) {
			t.Errorf("%q must not be treated as admin", role)
		}
	}
}
