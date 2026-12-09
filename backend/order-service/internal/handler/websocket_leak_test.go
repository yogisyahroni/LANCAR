package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"tembus/order-service/internal/middleware"
)

// RH-007 AC3: a driver phone that loses signal and reconnects repeatedly must
// not accumulate clients, rooms, or goroutines on the trading server. A leak here
// degrades every driver on the node, and it is exactly the failure mode a 2-5
// second GPS ingest with flaky mobile networks produces in the field.

// leakEventBus is a subscription stub whose channels the test owns, so the test
// can prove the handler does not spawn a sender goroutine per connection.
type leakEventBus struct {
	mu     sync.Mutex
	topics []string
	ch     chan string
}

func newLeakEventBus() *leakEventBus {
	return &leakEventBus{ch: make(chan string)}
}

func (b *leakEventBus) Publish(context.Context, string, interface{}) error { return nil }

func (b *leakEventBus) Subscribe(_ context.Context, topic string) (<-chan string, error) {
	b.mu.Lock()
	b.topics = append(b.topics, topic)
	b.mu.Unlock()
	return b.ch, nil
}

func (b *leakEventBus) subscribedTopics() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.topics...)
}

// waitFor polls until cond is true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (h *WSHandler) snapshotCounts() (clients, roomRefs int) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	clients = len(h.clients)
	for _, members := range h.rooms {
		roomRefs += len(members)
	}
	return clients, roomRefs
}

// TestWSHandlerRepeatedReconnectDoesNotLeak covers the reconnect loop: 40
// connect/disconnect cycles with one shared user. After the last close the
// handler must hold zero clients and zero room memberships, and the goroutine
// count must return to its starting value within a small tolerance.
//
// The tolerance exists because the Go runtime keeps finished goroutines around
// briefly and the websocket library runs its own per-connection reader. A leak
// grows linearly with the cycle count, so a fixed bound catches it while a
// passing run is not flaky.
func TestWSHandlerRepeatedReconnectDoesNotLeak(t *testing.T) {
	bus := newLeakEventBus()
	h := NewWSHandler(bus)

	const userID = "driver-reconnect-1"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), middleware.UserIDKey, userID)
		h.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http")

	// Warm up once so one-time allocations (dialer, server goroutine, TLS-free
	// plain socket setup) are not counted against the loop.
	openAndClose(t, wsURL)
	waitFor(t, "warm-up client to be released", func() bool {
		c, r := h.snapshotCounts()
		return c == 0 && r == 0
	})
	runtime.GC()
	time.Sleep(50 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	const cycles = 40
	for i := 0; i < cycles; i++ {
		openAndClose(t, wsURL)
	}

	waitFor(t, "all reconnect clients and room memberships to be released", func() bool {
		c, r := h.snapshotCounts()
		return c == 0 && r == 0
	})

	// Give the runtime a moment to reap the finished connection goroutines.
	var after int
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		after = runtime.NumGoroutine()
		if after <= baseline+5 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	if after > baseline+5 {
		t.Fatalf("goroutines after %d reconnects = %d, baseline = %d: per-connection goroutines are leaking",
			cycles, after, baseline)
	}

	// The event bus must be subscribed a fixed number of times at startup, not
	// once per connection. This is the other half of "no listener leak".
	if got := len(bus.subscribedTopics()); got != 3 {
		t.Fatalf("event bus subscriptions = %d after %d reconnects, want the 3 startup topics only",
			got, cycles)
	}

	c, r := h.snapshotCounts()
	if c != 0 || r != 0 {
		t.Fatalf("clients=%d roomRefs=%d after all connections closed, want 0/0", c, r)
	}
}

func openAndClose(t *testing.T, wsURL string) {
	t.Helper()
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	// Read one frame opportunity is not needed; closing from the client side
	// exercises the same unregister path a dropped mobile signal does.
	if err := conn.WriteMessage(websocket.TextMessage, []byte(`{"action":"join","room":"order:leak-1"}`)); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}
