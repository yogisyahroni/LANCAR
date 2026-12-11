package handler

import (
	"errors"
	"time"

	"tembus/order-service/internal/domain"
)

// RH-017 (paket 10) scope item 1, wired into the endpoint that customers
// actually use to cancel a ride.
//
// The rule itself lives in internal/domain/ride_cancellation.go and is already
// covered there. What was missing was a caller: a customer could cancel an
// accepted ride through the generic status endpoint and no pricing decision was
// ever taken, so the "free window" and "refusal" semantics existed only in
// tests.
//
// This helper is deliberately pure — order plus clock in, decision out — so the
// behaviour can be pinned without standing up the whole OrderHandler, which
// would otherwise need a stub for every unrelated method on the interface.

// rideCancellationDecision evaluates the RH-017 cancellation rule for a ride
// order.
//
// The second return value says whether the rule applies at all: package, food,
// and every other vertical keep the pre-existing behaviour, and an unknown
// category returns applicable=false so no order is silently re-priced.
//
// The third return value reports a rule that could not be evaluated. Callers are
// expected to fail open: a missing assigned_at is a data defect, and refusing a
// cancellation because of our own missing timestamp would strand the passenger
// in a ride they are trying to leave.
func rideCancellationDecision(order *domain.Order, now time.Time) (domain.RideCancellationDecision, bool, error) {
	if order == nil {
		return domain.RideCancellationDecision{}, false, nil
	}

	category := order.ServiceCategory
	if category == "" {
		// Same fallback the status endpoint already performs, so the rule sees
		// the same category resolution as the lifecycle matrix does.
		order.ApplyCanonicalOrderContract()
		category = order.ServiceCategory
	}
	if category != domain.CanonicalRideHailing {
		return domain.RideCancellationDecision{}, false, nil
	}

	// A ride only needs a driver-acceptance timestamp once a driver has actually
	// accepted. Before that the rule returns FREE without consulting it.
	decision, err := domain.EvaluateRideCancellation(domain.RideCancellationInput{
		Status:      order.Status,
		AcceptedAt:  order.AssignedAt,
		RequestedAt: now,
	}, domain.DefaultRideCancellationPolicy())
	if err != nil {
		return domain.RideCancellationDecision{}, true, err
	}
	return decision, true, nil
}

// rideCancellationMustFailOpen reports whether an evaluation error is one we
// tolerate rather than surface.
//
// A missing acceptance timestamp is the only case we accept: the order is in a
// state the rule wants a timestamp for, but the column is empty. Everything else
// is a programming error and should be visible.
func rideCancellationMustFailOpen(err error) bool {
	return errors.Is(err, domain.ErrRideCancellationInvalidInput)
}
