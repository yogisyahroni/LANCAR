package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"tembus/order-service/internal/domain"
)

// Event order yang gagal tersimpan tidak boleh hilang diam-diam.
//
// Sebelas lokasi memakai `_ = eventRepo.SaveEvent(...)`. Event order adalah
// riwayat perjalanan pesanan: ia yang dibaca layar customer dan kurir, dan yang
// menjadi jejak saat sengketa. Penyimpanan yang gagal tanpa jejak berarti
// riwayat pesanan bolong sementara alur tetap berjalan.
//
// Helper-nya sengaja TIDAK menggagalkan operasi pemanggil: pada semua lokasi itu
// event disimpan setelah operasi utamanya sukses, sehingga mengembalikan error
// akan memberi klien kegagalan untuk pekerjaan yang berhasil. Yang ditegakkan di
// sini adalah kebalikannya — kegagalannya harus TERLIHAT.

type orderEventRepoFake struct {
	domain.OrderEventRepository
	saveErr error
	saved   []domain.OrderEvent
}

func (f *orderEventRepoFake) SaveEvent(_ context.Context, event domain.OrderEvent) error {
	f.saved = append(f.saved, event)
	return f.saveErr
}

type eventBusFake struct {
	domain.EventBus
	publishErr error
	published  []domain.OrderEvent
}

func (f *eventBusFake) Publish(_ context.Context, _ string, payload interface{}) error {
	if event, ok := payload.(domain.OrderEvent); ok {
		f.published = append(f.published, event)
	}
	return f.publishErr
}

type recordingOrderHandler struct{ buf *bytes.Buffer }

func (h recordingOrderHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingOrderHandler) Handle(_ context.Context, rec slog.Record) error {
	h.buf.WriteString(rec.Level.String())
	h.buf.WriteString(" ")
	h.buf.WriteString(rec.Message)
	rec.Attrs(func(a slog.Attr) bool {
		h.buf.WriteString(" ")
		h.buf.WriteString(a.Key)
		h.buf.WriteString("=")
		h.buf.WriteString(a.Value.String())
		return true
	})
	h.buf.WriteString("\n")
	return nil
}
func (h recordingOrderHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingOrderHandler) WithGroup(string) slog.Handler      { return h }

func captureOrderLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingOrderHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func sampleOrderEvent() domain.OrderEvent {
	return domain.OrderEvent{
		OrderID:   "order-1",
		UserID:    "user-1",
		Status:    domain.StatusDelivered,
		Message:   "Order status updated",
		CreatedAt: time.Now(),
	}
}

func TestSaveOrderEventLogsPersistenceFailure(t *testing.T) {
	logs := captureOrderLogs(t)
	repo := &orderEventRepoFake{saveErr: errors.New("db down")}

	// Tidak boleh panik dan tidak boleh mengembalikan apa pun — yang diuji adalah
	// jejaknya, bukan alur pemanggil.
	saveOrderEvent(context.Background(), repo, sampleOrderEvent())

	if len(repo.saved) != 1 {
		t.Fatalf("SaveEvent dipanggil %d kali, want 1", len(repo.saved))
	}
	out := logs.String()
	if !strings.Contains(out, "order event NOT persisted") {
		t.Fatalf("kegagalan menyimpan event order tidak tercatat: %q", out)
	}
	for _, want := range []string{"order-1", "db down"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log tidak memuat %q sehingga tidak dapat ditindaklanjuti: %q", want, out)
		}
	}
}

func TestSaveOrderEventSuccessDoesNotLogFailure(t *testing.T) {
	logs := captureOrderLogs(t)
	repo := &orderEventRepoFake{}

	saveOrderEvent(context.Background(), repo, sampleOrderEvent())

	if strings.Contains(logs.String(), "NOT persisted") {
		t.Fatalf("penyimpanan berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}

func TestPublishOrderEventBusLogsFailure(t *testing.T) {
	logs := captureOrderLogs(t)
	bus := &eventBusFake{publishErr: errors.New("bus unavailable")}

	publishOrderEventBus(context.Background(), bus, "order.updates", sampleOrderEvent())

	if len(bus.published) != 1 {
		t.Fatalf("Publish dipanggil %d kali, want 1", len(bus.published))
	}
	if !strings.Contains(logs.String(), "NOT published") {
		t.Fatalf("kegagalan publish tidak tercatat: %q", logs.String())
	}
}

// Repo/bus nil tidak boleh panik: beberapa jalur memanggilnya secara kondisional.
func TestSaveOrderEventToleratesNilDependencies(t *testing.T) {
	saveOrderEvent(context.Background(), nil, sampleOrderEvent())
	publishOrderEventBus(context.Background(), nil, "order.updates", sampleOrderEvent())
}
