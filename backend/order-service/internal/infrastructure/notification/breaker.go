package notification

import (
	"log/slog"
	"sync"
	"time"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"
)

// channelBreakers keeps one circuit breaker per notification channel. Push,
// SMS, WhatsApp and email normally terminate at different vendor endpoints, so
// a dead email provider must not stop push notifications from being delivered.
var (
	breakersMu      sync.Mutex
	channelBreakers = map[domain.NotificationChannel]*resilience.CircuitBreaker{}
)

func breakerForChannel(channel domain.NotificationChannel) *resilience.CircuitBreaker {
	breakersMu.Lock()
	defer breakersMu.Unlock()
	if breaker, ok := channelBreakers[channel]; ok {
		return breaker
	}
	breaker := resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name:             "notification_provider_" + string(channel),
		FailureThreshold: 5,
		SuccessThreshold: 2,
		OpenTimeout:      30 * time.Second,
	})
	channelBreakers[channel] = breaker
	return breaker
}

func recordDeliveryOutcome(channel domain.NotificationChannel, err error) {
	breaker := breakerForChannel(channel)
	if err != nil {
		breaker.RecordFailure()
	} else {
		breaker.RecordSuccess()
	}
	if breaker.State() == "open" {
		slog.Warn("provider_circuit_open", "provider", "notification", "channel", string(channel), "breaker", breaker.Name(), "state", breaker.State())
	}
}
