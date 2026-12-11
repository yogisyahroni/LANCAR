package domain

// RH-009: single source of truth for "may this actor touch this order".
//
// The rule was previously written out three times in parcel_handler.go — once
// for the detail read, once for courier lifecycle statuses, once for
// cancellation — with the comparison spelled slightly differently each time.
// Three copies of an authorization check is three chances for one of them to
// drift, and a drifted copy is a silent privilege escalation, so the rule lives
// here where a test can pin it.
//
// The comparison domains matter and are easy to get wrong: order.CustomerID and
// order.CourierID are both users.id (the same value the JWT carries), NOT
// courier_profiles.id. An earlier fix (AUDIT-FIX m5) already recorded that
// resolving the courier id through the profile produced false ERR_FORBIDDEN.

// OrderOwnership answers the ownership questions the handlers ask. It is a pure
// value derived from one order and one caller; it holds no database handle so a
// unit test can exercise every branch.
type OrderOwnership struct {
	CustomerID string
	// CourierID is nil until a courier is assigned. A nil courier must never be
	// read as "matches nobody in particular", which is why every accessor takes
	// the nil case explicitly rather than dereferencing.
	CourierID *string
}

// OwnershipOf extracts the ownership facts from an order. A nil order yields a
// zero value, which owns nothing to nobody — the safe answer when the row could
// not be loaded.
func OwnershipOf(order *Order) OrderOwnership {
	if order == nil {
		return OrderOwnership{}
	}
	return OrderOwnership{CustomerID: order.CustomerID, CourierID: order.CourierID}
}

// IsCustomerOwner reports whether the user placed the order.
func (o OrderOwnership) IsCustomerOwner(userID string) bool {
	if userID == "" || o.CustomerID == "" {
		return false
	}
	return o.CustomerID == userID
}

// IsAssignedCourier reports whether the user is the courier assigned to the
// order. An unassigned order returns false for every caller, including the
// empty user id.
func (o OrderOwnership) IsAssignedCourier(userID string) bool {
	if userID == "" || o.CourierID == nil {
		return false
	}
	return *o.CourierID == userID
}

// IsAdminRole reports whether the role bypasses ownership entirely.
func IsAdminRole(role string) bool {
	return role == "admin" || role == "super_admin"
}

// MayRead reports whether the caller may load the order detail.
//
// Admins bypass. Everyone else must either have placed the order or be the
// courier assigned to it. Note that a customer who is not the owner gets false
// even if they are also a courier on a different order: the two facts are
// checked against the same user id, not against each other.
func (o OrderOwnership) MayRead(userID, role string) bool {
	if IsAdminRole(role) {
		return true
	}
	return o.IsCustomerOwner(userID) || o.IsAssignedCourier(userID)
}

// MaySetCourierLifecycleStatus reports whether the caller may move the order
// along the delivery or trip lifecycle.
//
// This is the control that stops a customer from marking their own parcel or
// ride as delivered/completed and thereby releasing money. Only a courier
// assigned to the order and an admin may do it; a customer never may, even for
// their own order.
func (o OrderOwnership) MaySetCourierLifecycleStatus(userID, role string) bool {
	if IsAdminRole(role) {
		return true
	}
	if role != "courier" {
		return false
	}
	return o.IsAssignedCourier(userID)
}

// MayCancel reports whether the caller may cancel the order.
//
// Cancellation is allowed to the customer who owns the order and to the courier
// assigned to it, plus admins. Whether the order is still in a cancellable
// state is a separate question and deliberately not folded in here: mixing
// "who" with "when" makes the failure message ambiguous and was how a completed
// order could previously be refused with the wrong reason.
func (o OrderOwnership) MayCancel(userID, role string) bool {
	if IsAdminRole(role) {
		return true
	}
	switch role {
	case "customer":
		return o.IsCustomerOwner(userID)
	case "courier":
		return o.IsAssignedCourier(userID)
	default:
		return false
	}
}
