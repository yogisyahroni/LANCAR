package handler

import (
	"testing"
)

// Refund status handling, tested as behaviour rather than line coverage.
//
// The invariant that matters for money: once a refund reaches SUCCEEDED or
// FAILED it is terminal. Reviving it would let the same refund be credited
// twice, so these tests pin the terminal states, the idempotent replay, and the
// closed set of statuses the provider may send.

func TestValidRefundStatusAcceptsClosedSet(t *testing.T) {
	for _, status := range []string{"REQUESTED", "PROCESSING", "SUCCEEDED", "FAILED", "UNKNOWN"} {
		if !validRefundStatus(status) {
			t.Errorf("status %q must be accepted", status)
		}
	}
}

func TestValidRefundStatusRejectsUnknownAndSlop(t *testing.T) {
	// An unrecognised status must be refused, not coerced: coercing would let a
	// provider typo advance a refund's state.
	for _, status := range []string{"", "succeeded", "Succeed", "CANCELLED", "REFUNDED", " SUCCEEDED"} {
		if validRefundStatus(status) {
			t.Errorf("status %q must be refused", status)
		}
	}
}

func TestRefundReplayIsIdempotent(t *testing.T) {
	// Providers retry callbacks. Replaying the same status must be allowed,
	// otherwise a retried SUCCEEDED would look like an illegal transition and
	// the refund would be stuck.
	for _, status := range []string{"REQUESTED", "PROCESSING", "SUCCEEDED", "FAILED", "UNKNOWN"} {
		if !canTransitionRefund(status, status) {
			t.Errorf("replay %q -> %q must be allowed", status, status)
		}
	}
}

func TestTerminalRefundStatesCannotBeRevived(t *testing.T) {
	// This is the money invariant. A terminal refund must never move again.
	for _, terminal := range []string{"SUCCEEDED", "FAILED"} {
		for _, to := range []string{"REQUESTED", "PROCESSING", "UNKNOWN"} {
			if canTransitionRefund(terminal, to) {
				t.Errorf("terminal %q must not transition to %q", terminal, to)
			}
		}
	}
}

func TestRequestedRefundCanReachTerminalStates(t *testing.T) {
	// The happy direction must still work: a requested refund may progress.
	for _, to := range []string{"PROCESSING", "SUCCEEDED", "FAILED"} {
		if !canTransitionRefund("REQUESTED", to) {
			t.Errorf("REQUESTED -> %q must be allowed", to)
		}
	}
}

func TestProcessingAndUnknownCanSettleOrBeMarkedUnknown(t *testing.T) {
	// PROCESSING and UNKNOWN are non-terminal: a provider may later settle them
	// or report another unresolved state, but must not send them backwards.
	for _, from := range []string{"PROCESSING", "UNKNOWN"} {
		for _, to := range []string{"PROCESSING", "SUCCEEDED", "FAILED", "UNKNOWN"} {
			if !canTransitionRefund(from, to) {
				t.Errorf("%q -> %q must be allowed", from, to)
			}
		}
		if canTransitionRefund(from, "REQUESTED") {
			t.Errorf("%q -> REQUESTED must be refused (a refund does not rewind)", from)
		}
	}
}

func TestUnknownStatusCannotStartTransition(t *testing.T) {
	// An empty or unrecognised "from" has no legal transitions; allowing one
	// would create a path from nothing into a live refund state.
	for _, from := range []string{"", "CANCELLED", "succeeded"} {
		for _, to := range []string{"PROCESSING", "SUCCEEDED", "FAILED"} {
			if canTransitionRefund(from, to) {
				t.Errorf("%q -> %q must be refused", from, to)
			}
		}
	}
}
