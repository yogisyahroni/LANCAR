package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// CreateTopUp menanyakan "sudah pernah dibuat?" dengan reference yang
// deterministik, TOPUP-<idempotency key>. Dulu pertanyaannya dijawab lookup
// tanpa scope, lalu dompetnya dibandingkan SETELAH baris terbaca. Dua hal salah
// di sana: keputusan idempotensi bergantung pada pemeriksaan yang mudah
// terlupa, dan baris milik dompet lain bisa membuat permintaan yang sah
// ditolak sebagai "idempotency key dipakai ulang dengan payload berbeda".
//
// Test ini menjaga sisi yang benar: hanya baris MILIK DOMPET INI yang boleh
// dianggap replay. Referensi sama pada dompet lain adalah kebetulan, bukan
// riwayat permintaan pengguna ini.

// topUpRepo adalah repository in-memory untuk CreateTopUp. Ia sengaja
// mengimplementasikan KEDUA lookup: yang ber-scope dipakai kode, yang tanpa
// scope dipertahankan supaya test bisa membuktikan mana yang sebenarnya
// dipanggil.
type topUpRepo struct {
	domain.WalletRepository

	wallet *domain.Wallet
	// stored adalah baris yang ada di database untuk referensi ini.
	stored *domain.WalletTransaction

	scopedCalls int
	unscoped    int
	created     int
}

func (r *topUpRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	return r.wallet, nil
}

func (r *topUpRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	r.unscoped++
	return r.stored, nil
}

func (r *topUpRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	r.scopedCalls++
	if r.stored == nil {
		return nil, nil
	}
	if r.stored.WalletID != walletID {
		// Baris dompet lain: bukan riwayat permintaan dompet ini.
		return nil, nil
	}
	return r.stored, nil
}

func (r *topUpRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	r.created++
	return nil
}

// topUpSettings menyediakan dua setting yang dibaca CreateTopUp sebelum lookup.
type topUpSettings struct{}

func (topUpSettings) GetSetting(ctx context.Context, key string) (string, error) {
	return "0", nil
}

func (topUpSettings) GetFee(ctx context.Context, role string) (int64, error) { return 0, nil }

func newTopUpService(repo *topUpRepo) *walletService {
	return &walletService{repo: repo, settingsRepo: topUpSettings{}}
}

// fakeGateway mengarahkan createInvoiceViaGateway ke httptest, supaya test ini
// tidak pernah menyentuh jaringan dan tidak bergantung pada integrasi-gateway.
func fakeGateway(t *testing.T) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"snap-token-1","invoice_url":"https://example.invalid/pay/1"}`))
	}))
	t.Cleanup(srv.Close)
	t.Setenv("INTEGRATION_GATEWAY_URL", srv.URL)
}

// TestCreateTopUpIgnoresAnotherWalletsReference: baris dengan reference yang
// sama tetapi wallet berbeda BUKAN replay. Dulu permintaan yang sah ditolak
// dengan "top up idempotency key was reused with a different request".
func TestCreateTopUpIgnoresAnotherWalletsReference(t *testing.T) {
	fakeGateway(t)
	userID := uuid.New()
	repo := &topUpRepo{
		wallet: &domain.Wallet{ID: uuid.New(), UserID: userID, Balance: 0, Version: 1},
		stored: &domain.WalletTransaction{
			// Milik dompet lain, jumlah berbeda pula: kalau lookup-nya tidak
			// ber-scope, kode akan menyimpulkan konflik.
			WalletID:    uuid.New(),
			Type:        domain.TypeDeposit,
			Amount:      99999,
			ReferenceID: "TOPUP-key-1",
		},
	}
	svc := newTopUpService(repo)

	session, err := svc.CreateTopUp(context.Background(), userID, 50000, "key-1")
	if err != nil {
		t.Fatalf("referensi milik dompet lain diperlakukan sebagai replay dompet ini: %v", err)
	}
	if repo.scopedCalls == 0 {
		t.Fatalf("CreateTopUp tidak memakai lookup ber-scope sama sekali")
	}
	if repo.unscoped != 0 {
		t.Fatalf("CreateTopUp masih memakai lookup tanpa scope (%d kali)", repo.unscoped)
	}
	if repo.created != 1 {
		t.Fatalf("pembuatan sesi top-up baru harus menulis 1 transaksi, dapat %d", repo.created)
	}
	if session.ReferenceID != "TOPUP-key-1" {
		t.Fatalf("reference sesi salah: %q", session.ReferenceID)
	}
}
