package service

import (
	"context"
	"log/slog"
	"tembus/order-service/internal/domain"
	"time"

	"github.com/google/uuid"
)

// saveOrderEvent menyimpan event order dan mencatat kegagalannya.
//
// Event order adalah riwayat perjalanan pesanan: ia yang dibaca layar customer
// dan kurir, dan yang menjadi jejak audit saat sengketa. Sebelas lokasi
// memakai `_ =` sehingga kegagalan penyimpanan tidak meninggalkan apa pun, dan
// riwayat pesanan bisa bolong tanpa ada yang tahu.
//
// Kegagalannya TIDAK menggagalkan operasi pemanggil, dan itu disengaja: pada
// semua lokasi ini event disimpan SETELAH operasi utamanya sukses (order sudah
// terbentuk, status sudah berubah, leg sudah difinalkan). Mengembalikan error di
// titik itu akan memberi klien kegagalan untuk pekerjaan yang sebenarnya
// berhasil, dan mendorong pengulangan yang justru menciptakan duplikat.
//
// Yang berubah: kegagalannya terlihat, dengan order id dan statusnya.
func saveOrderEvent(ctx context.Context, repo domain.OrderEventRepository, event domain.OrderEvent) {
	if repo == nil {
		return
	}
	if err := repo.SaveEvent(ctx, event); err != nil {
		slog.ErrorContext(ctx, "order event NOT persisted — order history is incomplete",
			"order_id", event.OrderID,
			"status", event.Status,
			"error", err)
	}
}

// publishOrderEventBus menerbitkan event ke bus dan mencatat kegagalannya.
//
// Berbeda dari penyimpanan, kegagalan publish TIDAK menghilangkan riwayat —
// event tetap tersimpan dan bisa dibaca ulang. Yang hilang hanya notifikasi
// real-time, sehingga klien yang sedang terbuka tidak tahu ada perubahan sampai
// ia memuat ulang. Itu tetap perlu terlihat, tetapi bobotnya lebih rendah.
func publishOrderEventBus(ctx context.Context, bus domain.EventBus, topic string, event domain.OrderEvent) {
	if bus == nil {
		return
	}
	if err := bus.Publish(ctx, topic, event); err != nil {
		slog.ErrorContext(ctx, "order event NOT published — clients will not see live update",
			"order_id", event.OrderID,
			"topic", topic,
			"status", event.Status,
			"error", err)
	}
}

// Auto-generated split of orderServiceImpl methods (god-file refactor).
func (s *orderServiceImpl) publishOrderEvent(ctx context.Context, orderID string, status domain.OrderStatus, message string) {
	// CORE-2026-007: stamp monotonic version + correlation id before saving
	// so clients can discard out-of-order/duplicate WS events.
	var version uint64
	if v, err := s.eventRepo.NextEventVersion(ctx, orderID); err == nil {
		version = v
	}
	event := domain.OrderEvent{
		ID:        uuid.NewString(),
		OrderID:   orderID,
		Status:    status,
		Message:   message,
		CreatedAt: time.Now(),
		Version:   version,
	}
	if order, err := s.orderRepo.GetByID(ctx, orderID); err == nil && order != nil {
		event.Version = uint64(order.StateVersion)
	}
	if event.Version == 0 && !event.CreatedAt.IsZero() {
		event.Version = uint64(event.CreatedAt.UnixNano())
	}
	saveOrderEvent(ctx, s.eventRepo, event)
	publishOrderEventBus(ctx, s.eventBus, "order.updates", event)
}
