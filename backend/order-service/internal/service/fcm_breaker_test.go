package service

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"tembus/order-service/internal/pkg/resilience"
)

// TestFCMPushBreakerOpensAndSkipsOutboundCalls proves that repeated push
// provider failures open the breaker and that an open breaker stops outbound
// calls instead of paying the 8s timeout on every device token.
func TestFCMPushBreakerOpensAndSkipsOutboundCalls(t *testing.T) {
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

	t.Setenv("NOTIFICATION_PUSH_PROVIDER_URL", server.URL)
	prev := fcmPushBreaker
	fcmPushBreaker = resilience.NewCircuitBreaker(resilience.BreakerOptions{
		Name: "fcm_push_provider", FailureThreshold: 2, SuccessThreshold: 2, OpenTimeout: 20 * time.Millisecond,
	})
	t.Cleanup(func() { fcmPushBreaker = prev })

	data := map[string]string{"type": "sos"}
	for i := 0; i < 2; i++ {
		if err := sendFCMPushNotification("tok", data); err == nil {
			t.Fatalf("call %d: expected failure", i)
		}
	}
	if fcmPushBreaker.State() != "open" {
		t.Fatalf("expected breaker open after 2 failures, got %s", fcmPushBreaker.State())
	}
	before := calls.Load()
	if err := sendFCMPushNotification("tok", data); err == nil {
		t.Fatal("expected circuit-open error")
	}
	if got := calls.Load(); got != before {
		t.Fatalf("expected no outbound call while breaker open, calls %d -> %d", before, got)
	}

	fail.Store(false)
	time.Sleep(30 * time.Millisecond)
	for i := 0; i < 2; i++ {
		if err := sendFCMPushNotification("tok", data); err != nil {
			t.Fatalf("recovery call %d failed: %v", i, err)
		}
	}
	if fcmPushBreaker.State() != "closed" {
		t.Fatalf("expected breaker closed after successful probes, got %s", fcmPushBreaker.State())
	}
}
