package service_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
	"tembus/order-service/internal/service"
)

// Lock yang gagal dirilis akan memblokir pekerjaan berikutnya untuk objek yang sama.
//
// `CalculateAndTriggerRefund` memegang lock Redis per order selama proses refund,
// lalu merilisnya di `defer` dengan `_ =`. Bila rilis gagal, lock itu TERTAHAN
// sampai TTL 30 detik habis — dan selama itu setiap refund untuk order yang sama
// ditolak dengan "refund process is already running", padahal tidak ada yang
// berjalan.
//
// Dampaknya bukan pada refund yang sedang berjalan, melainkan pada percobaan
// berikutnya: admin yang mengulang klik akan melihat pesan "sudah berjalan"
// alih-alih menjalankan refund yang sebenarnya belum terjadi.

type failingReleaseRedis struct {
	*MockRedisRepo
	releaseErr   error
	releaseCalls int
}

func (r *failingReleaseRedis) ReleaseLock(context.Context, string) error {
	r.releaseCalls++
	return r.releaseErr
}

type recordingHandler struct{ buf *bytes.Buffer }

func (h recordingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingHandler) Handle(_ context.Context, rec slog.Record) error {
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
func (h recordingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingHandler) WithGroup(string) slog.Handler      { return h }

func captureLockLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

// Helper bersama: bangun refundService dengan Redis yang rilisnya bisa gagal.
func newRefundSvcWithRedis(t *testing.T, redis domain.RedisRepository) domain.RefundService {
	t.Helper()
	orderID := uuid.New().String()
	orderRepo := &stubRefundOrderRepo{order: &domain.Order{
		ID:              orderID,
		CustomerID:      uuid.New().String(),
		Status:          domain.StatusCancelled,
		ServiceCategory: "ride_hailing",
		TotalPriceIDR:   30000,
	}}
	return service.NewRefundService(
		&stubRefundRepo{}, orderRepo, &stubRefundPaymentRepo{}, &stubRefundGateway{}, redis, nil, nil, nil,
	)
}

// --- stub minimal untuk dependency refundService ---

type stubRefundRepo struct {
	domain.RefundRepository
}

func (s *stubRefundRepo) CreateRefund(context.Context, *domain.RefundRecord) error { return nil }
func (s *stubRefundRepo) GetByOrderID(context.Context, uuid.UUID) ([]*domain.RefundRecord, error) {
	return nil, nil
}

type stubRefundOrderRepo struct {
	domain.OrderRepository
	order *domain.Order
}

func (s *stubRefundOrderRepo) GetByID(context.Context, string) (*domain.Order, error) {
	return s.order, nil
}

type stubRefundPaymentRepo struct {
	domain.PaymentRepository
}

func (s *stubRefundPaymentRepo) GetByOrderID(context.Context, string) (*domain.Payment, error) {
	// Sengaja error: test ini menguji pelepasan lock, bukan perhitungan refund.
	// Alur keluar lebih awal lewat jalur error, dan `defer` tetap harus melepas
	// lock — justru itu yang diperiksa.
	return nil, errors.New("payment lookup not part of this test")
}

type stubRefundGateway struct {
	domain.RefundGateway
}

func (s *stubRefundGateway) ProcessRefund(context.Context, string, string, int, string) (string, error) {
	return "ref", nil
}

// Rilis lock gagal -> kegagalan itu harus terlihat.
func TestRefundLockReleaseFailureIsLogged(t *testing.T) {
	logs := captureLockLogs(t)
	redis := &failingReleaseRedis{
		MockRedisRepo: &MockRedisRepo{},
		releaseErr:    errors.New("redis unavailable"),
	}
	svc := newRefundSvcWithRedis(t, redis)

	orderID := uuid.New()
	_, _ = svc.CalculateAndTriggerRefund(context.Background(), orderID, "user_cancelled", domain.RefundOptions{})

	if redis.releaseCalls == 0 {
		t.Fatal("ReleaseLock tidak pernah dipanggil; lock tidak dilepas sama sekali")
	}
	out := strings.ToLower(logs.String())
	if !strings.Contains(out, "lock") {
		t.Fatalf("kegagalan melepas lock tidak tercatat; refund berikutnya untuk order "+
			"yang sama akan ditolak sebagai 'sudah berjalan' sampai TTL habis. log: %q", logs.String())
	}
	if !strings.Contains(out, "redis unavailable") {
		t.Fatalf("log tidak memuat penyebabnya: %q", logs.String())
	}
}
