//go:build e2e

package consumer

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LANCAR/datalake-worker/internal/domain"
	"github.com/LANCAR/datalake-worker/internal/service"
	"github.com/LANCAR/datalake-worker/internal/sink"
	amqp "github.com/rabbitmq/amqp091-go"
)

// TestCanonicalEventFlowEndToEnd publishes a real governed event to the broker
// and proves it survives the full path: exchange -> bound queue -> delivery ->
// envelope validation -> durable JSONL spool.
//
// It uses its own exclusive queue instead of CanonicalEventQueue so it can run
// against a live broker without competing with a running datalake worker.
func TestCanonicalEventFlowEndToEnd(t *testing.T) {
	url := os.Getenv("RABBITMQ_URL")
	if url == "" {
		url = "amqp://guest:guest@127.0.0.1:5672/"
	}
	conn, err := amqp.Dial(url)
	if err != nil {
		t.Skipf("rabbitmq unavailable at %s: %v", url, err)
	}
	defer conn.Close()
	ch, err := conn.Channel()
	if err != nil {
		t.Fatalf("open channel: %v", err)
	}
	defer ch.Close()

	if err := ch.ExchangeDeclare(CanonicalEventExchange, "topic", true, false, false, false, nil); err != nil {
		t.Fatalf("declare exchange: %v", err)
	}
	queue, err := ch.QueueDeclare("", false, true, true, false, nil)
	if err != nil {
		t.Fatalf("declare e2e queue: %v", err)
	}
	if err := ch.QueueBind(queue.Name, "order.completed", CanonicalEventExchange, false, nil); err != nil {
		t.Fatalf("bind e2e queue: %v", err)
	}
	deliveries, err := ch.Consume(queue.Name, "", true, true, false, false, nil)
	if err != nil {
		t.Fatalf("consume e2e queue: %v", err)
	}

	spoolDir := t.TempDir()
	spool, err := sink.NewEventSpool(spoolDir)
	if err != nil {
		t.Fatalf("init spool: %v", err)
	}

	event := domain.EventEnvelope{
		EventID:                "e2e-7f65f5f8-49bb-4b57-9eb6-4e07b35be4b0",
		EventType:              "order.completed",
		SchemaVersion:          1,
		OccurredAt:             time.Now().UTC().Format(time.RFC3339),
		ProducedAt:             time.Now().UTC().Format(time.RFC3339),
		Market:                 "id-jk",
		Service:                "order-service",
		ActorPseudonymousID:    "actor_0123456789abcdef",
		EntityID:               "order-e2e-1",
		CorrelationID:          "corr-e2e-1",
		TraceID:                "trace-e2e-1",
		PIIClassification:      domain.PIIRestricted,
		FieldPIIClassification: map[string]string{"order_total_minor": "confidential"},
		RetentionClass:         domain.RetentionFinancial,
		DedupeKey:              "order.completed:order-e2e-1:1",
		Data:                   json.RawMessage(`{"order_total_minor":25000,"currency":"IDR"}`),
	}
	body, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	if err := ch.PublishWithContext(context.Background(), CanonicalEventExchange, "order.completed", false, false, amqp.Publishing{
		ContentType: "application/json",
		Body:        body,
	}); err != nil {
		t.Fatalf("publish event: %v", err)
	}

	var delivery amqp.Delivery
	select {
	case delivery = <-deliveries:
	case <-time.After(10 * time.Second):
		t.Fatal("event did not arrive through the broker")
	}

	var received domain.EventEnvelope
	if err := json.Unmarshal(delivery.Body, &received); err != nil {
		t.Fatalf("unmarshal delivered event: %v", err)
	}
	if err := service.NewEventValidator().Validate(received); err != nil {
		t.Fatalf("delivered event failed governance validation: %v", err)
	}
	duplicate, err := spool.Write(context.Background(), received)
	if err != nil {
		t.Fatalf("spool write: %v", err)
	}
	if duplicate {
		t.Fatal("first write must not be reported as a duplicate")
	}

	files, err := filepath.Glob(filepath.Join(spoolDir, "events-*.jsonl"))
	if err != nil || len(files) != 1 {
		t.Fatalf("expected one spool file, got %v (err %v)", files, err)
	}
	content, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatalf("read spool file: %v", err)
	}
	if !strings.Contains(string(content), event.EventID) {
		t.Fatalf("spool file does not contain the published event id:\n%s", content)
	}

	if duplicate, err := spool.Write(context.Background(), received); err != nil || !duplicate {
		t.Fatalf("redelivery should be deduped, got duplicate=%v err=%v", duplicate, err)
	}
}
