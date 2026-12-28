package notification

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/pkg/resilience"
)

// TestDeliverBreakerOpensAndSkipsOutboundCalls proves the notification provider
// hop fails fast after repeated vendor failures and stops paying the provider
// timeout on every queued message, then recovers through half-open probes.
func TestDeliverBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
	var calls atomic.Int32
	var fail atomic.Bool
	fail.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	prev := breakerForChannel(domain.ChannelSMS)
	breakersMu.Lock()
	channelBreakers[domain.ChannelSMS] = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "notification_provider_sms", FailureThreshold: 2, SuccessThreshold: 2, OpenTimeout: 20 * time.Millisecond,
	})
	breakersMu.Unlock()
	t.Cleanup(func() {
		breakersMu.Lock()
		channelBreakers[domain.ChannelSMS] = prev
		breakersMu.Unlock()
	})

	notifID := uuid.New()
	provider := NewHTTPDeliveryProvider(&stubNotificationRepo{notification: domain.Notification{
		ID: notifID, UserID: uuid.New(), Title: "t", Body: "b", Type: "order",
	}})
	provider.endpoints[domain.ChannelSMS] = server.URL

	for i := 0; i < 2; i++ {
		if err := provider.Deliver(context.Background(), notifID, domain.ChannelSMS); err == nil {
			t.Fatalf("call %d: expected delivery failure", i)
		}
	}
	if state := breakerForChannel(domain.ChannelSMS).State(); state != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", state)
	}
	before := calls.Load()
	if err := provider.Deliver(context.Background(), notifID, domain.ChannelSMS); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while breaker open, calls %d -> %d", before, got)
	}

	fail.Store(false)
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if err := provider.Deliver(context.Background(), notifID, domain.ChannelSMS); err != nil {
			t.Fatalf("recovery call %d failed: %v", i, err)
		}
	}
	if state := breakerForChannel(domain.ChannelSMS).State(); state != "closed" {
		t.Fatalf("expected breaker closed after successful probes, got %s", state)
	}
}
