package service

import (
	"log/slog"
	"time"

	"tembus/pkg/resilience"
)

// gatewayBreaker guards the payment-service -> integration-gateway hop used by
// wallet top-ups and payouts. Both calls are money paths: an open breaker turns
// a dead gateway into a fast, explicit error instead of a 15s stall per
// request, and the caller decides whether to surface a retry to the user.
var gatewayBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
	Name:             "payment_gateway",
	FailureThreshold: 5,
	SuccessThreshold: 2,
	OpenTimeout:      30 * time.Second,
})

func recordGatewayOutcome(err error) {
	if err != nil {
		gatewayBreaker.RecordFailure()
	} else {
		gatewayBreaker.RecordSuccess()
	}
	if gatewayBreaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "payment_gateway", "breaker", gatewayBreaker.Name(), "state", gatewayBreaker.State())
	}
}
