package handler

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tembus/integration-gateway/internal/domain"
)

// Status gagal yang tidak tersimpan membuat rekonsiliasi berbohong.
//
// Saat provider tidak tersedia, handler menulis "failed" ke baris delivery lalu
// mengirim 503 — tetapi penulisannya memakai `_ =`. Bila gagal:
//
//   - baris tetap `pending` di database, sementara klien sudah diberi tahu gagal;
//   - Job rekonsiliasi membaca STATUS BARIS, bukan respons HTTP, sehingga order
//     itu tampak masih menunggu acknowledgment;
//   - setelah lease 2 menit habis, delivery diklaim ulang dan DIKIRIM LAGI ke
//     provider — padahal kita sudah memutuskan gagal.
//
// Jadi ini bukan "macet selamanya" (lease mencegahnya), melainkan keputusan yang
// tidak pernah tercatat: pengiriman ulang ke provider yang sudah dinyatakan mati.

type posRepoFinishFailStub struct {
	posRepoStub
	finishErr     error
	finishCalls   int
	lastStatus    string
	lastErrorText string
}

// posHealthStub memaksa status kesehatan provider, sehingga jalur
// "provider tidak tersedia" bisa diuji tanpa bergantung pada jaringan.
type posHealthStub struct {
	state string
}

func (s posHealthStub) CheckHealth(context.Context) domain.POSHealth {
	return domain.POSHealth{State: s.state}
}

type recordingPOSHandler struct{ buf *bytes.Buffer }

func (h recordingPOSHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h recordingPOSHandler) Handle(_ context.Context, rec slog.Record) error {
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
func (h recordingPOSHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h recordingPOSHandler) WithGroup(string) slog.Handler      { return h }

func capturePOSLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	buf := &bytes.Buffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(recordingPOSHandler{buf: buf}))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return buf
}

func (s *posRepoFinishFailStub) FinishOrderDelivery(_ context.Context, _, status, _, lastError string) error {
	s.finishCalls++
	s.lastStatus = status
	s.lastErrorText = lastError
	return s.finishErr
}

func (s *posRepoFinishFailStub) FinishSyncOperation(context.Context, string, string, string, string) error {
	return s.finishErr
}

// Provider tidak tersedia + penyimpanan status gagal -> kegagalan itu WAJIB
// terlihat, bukan dianggap berhasil.
func TestReceiveOrderReportsWhenFailedStatusCannotBePersisted(t *testing.T) {
	logs := capturePOSLogs(t)
	repo := &posRepoFinishFailStub{finishErr: errors.New("db down")}
	h := NewPOSHandler(posRegistryStub{registration: domain.POSProviderRegistration{
		Descriptor: domain.POSProviderDescriptor{Code: "sandbox", Name: "Sandbox"},
		Order:      &posReceiverStub{},
		// Health tidak tersedia -> providerAvailable false.
		Health: posHealthStub{state: "unavailable"},
	}}, repo)

	recorder := httptest.NewRecorder()
	h.ReceiveOrder(recorder, newPOSOrderRequest(t, "pos-order-key-persist-001"))

	if repo.finishCalls == 0 {
		t.Fatal("FinishOrderDelivery tidak dipanggil; status gagal tidak pernah dicoba disimpan")
	}
	if repo.lastStatus != "failed" {
		t.Fatalf("status dicoba disimpan sebagai %q, want failed", repo.lastStatus)
	}

	// Klien tetap harus diberi tahu provider tidak tersedia. Yang diuji adalah
	// jejaknya: tanpa log, baris tetap `pending` sementara rekonsiliasi membaca
	// status baris dan akan mengirim ulang ke provider yang sudah dinyatakan mati.
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status HTTP = %d, want 503", recorder.Code)
	}
	out := logs.String()
	if !strings.Contains(out, "NOT persisted") {
		t.Fatalf("kegagalan menyimpan status POS tidak tercatat; rekonsiliasi akan "+
			"menganggap order masih menunggu dan mengirimnya ulang. log: %q", out)
	}
	if !strings.Contains(out, "db down") {
		t.Fatalf("log tidak memuat penyebabnya: %q", out)
	}
}

// Jalur sukses tidak boleh menghasilkan alarm palsu.
func TestReceiveOrderPersistsFailedStatusWithoutError(t *testing.T) {
	logs := capturePOSLogs(t)
	repo := &posRepoFinishFailStub{}
	h := NewPOSHandler(posRegistryStub{registration: domain.POSProviderRegistration{
		Descriptor: domain.POSProviderDescriptor{Code: "sandbox", Name: "Sandbox"},
		Order:      &posReceiverStub{},
		Health:     posHealthStub{state: "unavailable"},
	}}, repo)

	recorder := httptest.NewRecorder()
	h.ReceiveOrder(recorder, newPOSOrderRequest(t, "pos-order-key-persist-002"))

	if repo.finishCalls == 0 || repo.lastStatus != "failed" {
		t.Fatalf("status gagal tidak disimpan: calls=%d status=%q", repo.finishCalls, repo.lastStatus)
	}
	if strings.Contains(logs.String(), "NOT persisted") {
		t.Fatalf("penyimpanan berhasil tetapi dilaporkan gagal: %q", logs.String())
	}
}
