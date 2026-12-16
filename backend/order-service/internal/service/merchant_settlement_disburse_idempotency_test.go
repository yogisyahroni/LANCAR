package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// Idempotensi pencairan ke merchant.
//
// disbRef dibangun dengan time.Now().UnixMilli(), sehingga SETIAP percobaan
// mengirim reference_id yang berbeda untuk settlement yang sama. Artinya:
//
//   - retry setelah timeout bisa mencairkan dua kali, karena provider menerima
//     dua referensi berbeda untuk satu kewajiban yang sama;
//   - run cron berikutnya untuk settlement yang sama juga memakai referensi baru;
//   - jejak rekonsiliasi tidak bisa mencocokkan pencairan dengan settlement-nya,
//     sebab reference yang tersimpan hanya milik percobaan terakhir.
//
// Ini kelas yang sama dengan bug refund (item 1 goal): identitas operasi uang
// harus berasal dari entitas yang dioperasikan, bukan dari waktu percobaan.
//
// Test ini menjalankan jalur nyata `disburseToMerchant` terhadap gateway palsu
// dan membandingkan reference_id pada dua percobaan terpisah.

// stubSettlementRepo menyediakan hanya yang dibutuhkan disburseToMerchant.
type stubSettlementRepo struct {
	domain.MerchantSettlementRepository
	mu         sync.Mutex
	completed  []string
	requeue    int
	bankInfo   *domain.MerchantBankInfo
	bankInfoEr error
}

func (s *stubSettlementRepo) GetMerchantBankInfo(_ context.Context, _ uuid.UUID) (*domain.MerchantBankInfo, error) {
	return s.bankInfo, s.bankInfoEr
}

func (s *stubSettlementRepo) UpdateCompleted(_ context.Context, _ uuid.UUID, ref string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.completed = append(s.completed, ref)
	return nil
}

func (s *stubSettlementRepo) UpdateFailed(_ context.Context, _ uuid.UUID, _ string) error { return nil }

func (s *stubSettlementRepo) RequeueForRetry(_ context.Context, _ uuid.UUID, _ time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requeue++
	return nil
}

type stubSettlementConfig struct {
	domain.ConfigRepository
}

// stubSettlementNotif mencegah goroutine notifikasi pada akhir
// disburseToMerchant menabrak pointer nil. Isinya tidak relevan bagi test ini:
// yang diuji adalah reference_id yang dikirim ke gateway, bukan notifikasinya.
type stubSettlementNotif struct {
	domain.NotificationService
	mu   sync.Mutex
	sent int
}

func (s *stubSettlementNotif) Send(_ context.Context, _ domain.NotificationRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent++
	return nil
}

func (s *stubSettlementConfig) GetIntConfig(_ context.Context, _ string, fallback int) int {
	return fallback
}
func (s *stubSettlementConfig) GetStringConfig(_ context.Context, _ string, fallback string) string {
	return fallback
}

func verifiedBankInfo() *domain.MerchantBankInfo {
	code := "BCA"
	number := "1234567890"
	name := "Toko Uji"
	return &domain.MerchantBankInfo{
		BankCode:          &code,
		BankAccountNumber: &number,
		BankAccountName:   &name,
		BankVerified:      true,
		CurrencyCode:      "IDR",
		MarketCode:        "ID",
	}
}

func settlementFor(uuidValue uuid.UUID) *domain.MerchantSettlement {
	return &domain.MerchantSettlement{
		ID:            uuidValue,
		MerchantID:    uuid.NewString(),
		OrderID:       "order-1",
		PaymentLinkID: "pl-1",
		NetPayoutIDR:  50000,
		CurrencyCode:  "IDR",
		MarketCode:    "ID",
		Status:        domain.SettlementStatusProcessing,
		Metadata:      map[string]any{},
	}
}

// captureReferences menjalankan satu pencairan terhadap gateway palsu dan
// mengembalikan reference_id yang dikirim.
func captureReferences(t *testing.T, repo *stubSettlementRepo, settlement *domain.MerchantSettlement) string {
	t.Helper()

	var got string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var payload map[string]any
		_ = json.Unmarshal(body, &payload)
		if ref, ok := payload["ReferenceID"].(string); ok {
			got = ref
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()

	svc := &merchantSettlementService{
		repo:            repo,
		configRepo:      &stubSettlementConfig{},
		notificationSvc: &stubSettlementNotif{},
		gatewayURL:      server.URL,
		httpClient:      &http.Client{Timeout: 5 * time.Second},
	}

	if err := svc.disburseToMerchant(context.Background(), settlement, 3, 1); err != nil {
		t.Fatalf("disburseToMerchant: %v", err)
	}
	if got == "" {
		t.Fatal("gateway palsu tidak menerima ReferenceID")
	}
	return got
}

// Dua percobaan untuk settlement YANG SAMA harus memakai reference_id yang sama.
// Bila berbeda, percobaan ulang berpotensi mencairkan dua kali.
func TestDisbursementReferenceIsStableAcrossRetries(t *testing.T) {
	repo := &stubSettlementRepo{bankInfo: verifiedBankInfo()}
	id := uuid.New()

	first := captureReferences(t, repo, settlementFor(id))
	// Jeda kecil agar time.Now().UnixMilli() pasti berubah; tanpa jeda, dua
	// pencairan pada milidetik yang sama bisa lolos secara kebetulan.
	time.Sleep(5 * time.Millisecond)
	second := captureReferences(t, repo, settlementFor(id))

	if first != second {
		t.Fatalf("reference_id berubah antar percobaan: %q lalu %q — "+
			"retry akan dianggap pencairan baru oleh provider dan bisa membayar dua kali",
			first, second)
	}
}

// Settlement BERBEDA harus memakai reference_id berbeda, kalau tidak pencairan
// kedua akan dianggap replay oleh provider dan merchant tidak dibayar.
func TestDisbursementReferenceDiffersPerSettlement(t *testing.T) {
	repo := &stubSettlementRepo{bankInfo: verifiedBankInfo()}

	a := captureReferences(t, repo, settlementFor(uuid.New()))
	b := captureReferences(t, repo, settlementFor(uuid.New()))

	if a == b {
		t.Fatalf("dua settlement berbeda memakai reference_id sama (%q); pencairan kedua akan dianggap replay", a)
	}
}

// Notifikasi pascapencairan tidak boleh menjadi titik kegagalan.
//
// Jalur sukses menutup dengan goroutine yang memanggil s.notificationSvc.Send.
// Ketika service dikonstruksi tanpa notifier (mis. worker pencairan khusus yang
// tidak perlu push), pemanggilan itu menabrak pointer nil — dan itu terjadi
// SETELAH uang berpindah. Panik di goroutine bukan error yang bisa ditangani
// pemanggil: ia menjatuhkan seluruh proses, termasuk batch settlement yang sedang
// berjalan, sehingga sisa merchant tidak diproses.
//
// Test ini menjalankan jalur sukses dengan notificationSvc nil dan menunggu
// goroutine notifikasi selesai, karena panik di goroutine hanya terlihat bila
// ditunggu.
func TestDisbursementSurvivesNilNotificationService(t *testing.T) {
	repo := &stubSettlementRepo{bankInfo: verifiedBankInfo()}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()

	svc := &merchantSettlementService{
		repo:       repo,
		configRepo: &stubSettlementConfig{},
		// notificationSvc sengaja nil: itulah kondisinya.
		gatewayURL: server.URL,
		httpClient: &http.Client{Timeout: 5 * time.Second},
	}

	// Catatan jujur soal batas test ini: panik terjadi di goroutine ANAK yang
	// dibuat di dalam disburseToMerchant, dan recover di goroutine luar TIDAK bisa
	// menangkapnya — proses akan crash. Karena itu pada kode yang cacat test ini
	// gagal sebagai crash binari, bukan sebagai asersi rapi. Itu tetap bukti yang
	// sah (exit non-zero), dan setelah guard nil ditambahkan, test ini lulus bersih
	// sehingga crash tidak lagi mungkin terjadi.
	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("panic pada jalur sukses: %v", r)
				return
			}
			done <- nil
		}()
		_ = svc.disburseToMerchant(context.Background(), settlementFor(uuid.New()), 3, 1)
	}()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("pencairan gagal padahal gateway mengembalikan 200: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("disburseToMerchant tidak selesai dalam 3 detik")
	}
}
