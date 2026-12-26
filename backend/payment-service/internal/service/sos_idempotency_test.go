package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// Kenapa test ini ada.
//
// AUD-009 butir 2 menyisakan empat klien HTTP tanpa percobaan ulang, dan tiga di
// antaranya memindahkan uang. Alasan saya menolak menambahkan retry selama
// beberapa ronde adalah idempotensi di sisi penerima. Saat saya benar-benar
// memeriksa, ternyata jawabannya tidak seragam:
//
//   - DeductFromHold (wallet_service.go ~1010) memanggil
//     GetTransactionByReferenceID lebih dulu dan berhenti bila sudah pernah
//     diproses. Retry di sana aman.
//   - ProcessTip (~891) melakukan hal yang sama. Retry aman.
//   - DeductFakeSosPenalty (~772) dan CreditSosHelperReward (~823) TIDAK
//     memeriksa apa pun. Keduanya langsung mengubah saldo lalu menulis jurnal.
//
// Akibatnya berbeda dari yang sering dikira. Saldo tidak terpotong dua kali,
// karena ledger_journals.idempotency_key dijaga UNIQUE di database sehingga
// transaksi kedua di-rollback. Tetapi pemanggil menerima galat 500 — bukan
// sukses. Pemanggil yang menganggapnya gagal akan mencoba lagi, dan seterusnya:
// kegagalan permanen yang menyamar sebagai gangguan jaringan. Itu persis bentuk
// kerusakan yang membuat retry berbahaya, hanya saja sumbernya bukan retry.
type sosRepo struct {
	domain.WalletRepository

	existing        *domain.WalletTransaction
	balanceMoves    []int64
	journalsWritten int
	// walletID adalah dompet yang dikembalikan GetByUserID. Test replay memakai
	// id yang sama dengan baris tersimpan (replay nyata = dompet yang sama);
	// test lintas-dompet memakai id berbeda secara sengaja.
	walletID uuid.UUID
	// latestKey adalah idempotency key jurnal terakhir yang ditulis. Dipakai
	// untuk membuktikan bahwa reference_id KOSONG menghasilkan kunci yang sama
	// untuk semua insiden.
	latestKey string
}

func (r *sosRepo) GetTransactionByReferenceID(ctx context.Context, referenceID string) (*domain.WalletTransaction, error) {
	return r.existing, nil
}

// GetTransactionByReferenceIDScoped meniru perilaku query ber-scope: baris yang
// tersimpan hanya dikembalikan bila memang milik dompet yang ditanya. Inilah
// bedanya dengan versi tanpa scope, yang mengembalikan baris dompet lain dan
// membuat hadiah penolong dianggap "sudah dibayar".
func (r *sosRepo) GetTransactionByReferenceIDScoped(ctx context.Context, walletID uuid.UUID, referenceID string) (*domain.WalletTransaction, error) {
	if r.existing == nil {
		return nil, nil
	}
	if r.existing.WalletID != walletID {
		return nil, nil
	}
	return r.existing, nil
}

func (r *sosRepo) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

// walletService.GetBalance memanggil repo.GetByUserID (bukan GetBalance), jadi
// method itulah yang harus ditimpa. Menimpa method yang salah membuat test
// panic pada interface nil — kegagalan yang terlihat seperti bug produksi
// padahal kesalahan test.
func (r *sosRepo) GetByUserID(ctx context.Context, userID uuid.UUID) (*domain.Wallet, error) {
	id := r.walletID
	if id == uuid.Nil {
		id = uuid.New()
	}
	return &domain.Wallet{ID: id, UserID: userID, Balance: 100000, Version: 1}, nil
}

func (r *sosRepo) UpdateBalance(ctx context.Context, walletID uuid.UUID, amount int64, version int) error {
	r.balanceMoves = append(r.balanceMoves, amount)
	return nil
}

func (r *sosRepo) CreateTransaction(ctx context.Context, tx *domain.WalletTransaction) error {
	return nil
}

type sosLedgerRepo struct {
	domain.FinanceLedgerRepository
	written *[]string
}

func (r *sosLedgerRepo) CreateJournalWithEntries(ctx context.Context, journal *domain.LedgerJournal, entries []domain.LedgerEntry) error {
	*r.written = append(*r.written, journal.IdempotencyKey)
	return nil
}

func newSOSService(repo *sosRepo) (*walletService, *[]string) {
	written := &[]string{}
	svc := &walletService{repo: repo, ledgerRepo: &sosLedgerRepo{written: written}}
	return svc, written
}

// Penalti SOS yang dikirim ulang dengan reference_id yang sama tidak boleh
// menggerakkan saldo dua kali. Kalau test ini gagal, artinya pemanggil yang
// melakukan retry akan ditolak database dengan galat 500 alih-alih menerima
// sukses yang tidak berbuat apa-apa.
func TestSosPenaltyIsIdempotentByReferenceID(t *testing.T) {
	walletID := uuid.New()
	repo := &sosRepo{
		walletID: walletID,
		existing: &domain.WalletTransaction{WalletID: walletID, ReferenceID: "incident-1"},
	}
	svc, written := newSOSService(repo)

	if err := svc.DeductFakeSosPenalty(context.Background(), uuid.New(), 5000, "incident-1"); err != nil {
		// Idempoten berarti sukses tanpa efek, bukan galat: pemanggil yang
		// menerima galat akan mencoba lagi selamanya.
		t.Fatalf("kiriman ulang harus sukses tanpa efek, dapat galat: %v", err)
	}
	if len(repo.balanceMoves) != 0 {
		t.Fatalf("saldo digerakkan %d kali pada kiriman ulang, want 0", len(repo.balanceMoves))
	}
	if len(*written) != 0 {
		t.Fatalf("jurnal ditulis %d kali pada kiriman ulang, want 0", len(*written))
	}
}

// Hal yang sama untuk reward: mengirim ulang hadiah SOS tidak boleh menambah
// saldo dua kali.
func TestSosRewardIsIdempotentByReferenceID(t *testing.T) {
	walletID := uuid.New()
	repo := &sosRepo{
		walletID: walletID,
		existing: &domain.WalletTransaction{WalletID: walletID, ReferenceID: "incident-2"},
	}
	svc, written := newSOSService(repo)

	if err := svc.CreditSosHelperReward(context.Background(), uuid.New(), 3000, "incident-2"); err != nil {
		t.Fatalf("kiriman ulang harus sukses tanpa efek, dapat galat: %v", err)
	}
	if len(repo.balanceMoves) != 0 {
		t.Fatalf("saldo digerakkan %d kali pada kiriman ulang, want 0", len(repo.balanceMoves))
	}
	if len(*written) != 0 {
		t.Fatalf("jurnal ditulis %d kali pada kiriman ulang, want 0", len(*written))
	}
}

// reference_id kosong tidak boleh diterima diam-diam: seluruh penalti SOS akan
// berbagi kunci "LEDGER-SOS-PENALTY-" yang sama, sehingga insiden kedua ditolak
// database sebagai duplikat dari insiden pertama — penalti nyata tidak pernah
// tercatat, dan tidak ada yang tahu.
func TestSosPenaltyRejectsEmptyReferenceID(t *testing.T) {
	repo := &sosRepo{}
	svc, written := newSOSService(repo)

	if err := svc.DeductFakeSosPenalty(context.Background(), uuid.New(), 5000, "   "); err == nil {
		t.Fatal("reference_id kosong harus ditolak, bukan diterima lalu memakai kunci jurnal yang bertabrakan")
	}
	if len(repo.balanceMoves) != 0 || len(*written) != 0 {
		t.Fatalf("penolakan harus terjadi sebelum uang bergerak: balance=%d jurnal=%d", len(repo.balanceMoves), len(*written))
	}
}

func TestSosRewardRejectsEmptyReferenceID(t *testing.T) {
	repo := &sosRepo{}
	svc, written := newSOSService(repo)

	if err := svc.CreditSosHelperReward(context.Background(), uuid.New(), 3000, ""); err == nil {
		t.Fatal("reference_id kosong harus ditolak pada reward juga")
	}
	if len(repo.balanceMoves) != 0 || len(*written) != 0 {
		t.Fatalf("penolakan harus terjadi sebelum uang bergerak: balance=%d jurnal=%d", len(repo.balanceMoves), len(*written))
	}
}
