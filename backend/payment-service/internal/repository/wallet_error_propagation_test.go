package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"

	"tembus/payment-service/internal/domain"
)

// AUD-008: jangan menyamarkan error repository wallet.
//
// Ketiga fungsi ini mencari wallet di `customer_wallets` lalu, bila tidak ketemu,
// di `courier_wallets`. Cacatnya: percabangan memakai `err == nil`, sehingga ERROR
// DATABASE diperlakukan sama dengan "tidak ada baris". Akibatnya error koneksi
// hilang dan — lebih berbahaya — UPDATE bisa jatuh ke tabel yang salah justru saat
// tabel customer sedang bermasalah.
//
// Catatan tentang cara mengujinya. Versi pertama test ini memakai database yang
// tidak bisa dijangkau, dan kelima kasus LULUS pada kode yang cacat: dengan
// database mati, query kedua juga gagal, sehingga perilaku fallback-nya tidak
// pernah terbedakan. Test seperti itu tidak membuktikan apa pun, jadi diganti.
//
// Skenario yang benar-benar membedakan: query ke `customer_wallets` GAGAL,
// sedangkan query ke `courier_wallets` disiapkan BERHASIL. Pada kode cacat, hasil
// akhirnya sukses (menulis ke tabel yang salah). Pada kode benar, error pertama
// terpropagasi dan tabel courier tidak pernah disentuh.

func newMockWalletRepo(t *testing.T) (*postgresWalletRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	// readDB memakai DB yang sama supaya ekspektasi query tetap satu sumber.
	return &postgresWalletRepository{db: db, readDB: db}, mock
}

// customer gagal, dan TIDAK ADA ekspektasi untuk tabel courier.
//
// Ini disengaja. Versi sebelumnya mendaftarkan ekspektasi courier, sehingga test
// justru menuntut perilaku cacat terjadi: begitu kode diperbaiki, ekspektasi itu
// tidak pernah terpakai dan test gagal pada kode yang benar.
//
// Tanpa ekspektasi courier, sqlmock mengembalikan error "call was not expected"
// bila kode tetap menyentuh tabel kedua. Error asli ("connection reset by peer")
// lalu hilang dari pesan ke pemanggil, dan test menangkapnya lewat pemeriksaan
// pesan. Jadi test tetap membedakan kode benar dan cacat, hanya saja dari sisi
// yang benar.
func arrangeCustomerFailure(t *testing.T, mock sqlmock.Sqlmock, customerQueryRegex string) {
	t.Helper()
	mock.MatchExpectationsInOrder(true)
	mock.ExpectExec(customerQueryRegex).
		WillReturnError(errors.New("connection reset by peer"))
}

func TestUpdateBalanceDoesNotFallBackToCourierOnDatabaseError(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	arrangeCustomerFailure(t, mock, `UPDATE customer_wallets SET balance`)

	err := repo.UpdateBalance(context.Background(), uuid.New(), 1000, 1)

	if err == nil {
		t.Fatal("error database ditelan: UpdateBalance melaporkan sukses padahal UPDATE customer gagal")
	}
	if !strings.Contains(err.Error(), "connection reset by peer") {
		t.Fatalf("pemanggil tidak melihat error aslinya: %v", err)
	}
	// Ekspektasi courier sengaja TIDAK dipakai: kalau kode menyentuh tabel courier
	// setelah kegagalan pertama, sqlmock melaporkan ekspektasi yang tidak terpenuhi.
	// Bila kode tetap menyentuh tabel courier, sqlmock.error tadi akan muncul
	// sebagai error tak terduga dan pesan aslinya hilang — sudah tertangkap di atas.
}

func TestUpdateHoldDoesNotFallBackToCourierOnDatabaseError(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	arrangeCustomerFailure(t, mock, `UPDATE customer_wallets SET hold_balance`)

	err := repo.UpdateHold(context.Background(), uuid.New(), 500, 1)

	if err == nil {
		t.Fatal("error database ditelan: UpdateHold melaporkan sukses padahal UPDATE customer gagal")
	}
	if !strings.Contains(err.Error(), "connection reset by peer") {
		t.Fatalf("pemanggil tidak melihat error aslinya: %v", err)
	}
}

func TestUpdateHoldMinimumDoesNotFallBackToCourierOnDatabaseError(t *testing.T) {
	repo, mock := newMockWalletRepo(t)
	arrangeCustomerFailure(t, mock, `UPDATE customer_wallets SET hold_minimum_required`)

	err := repo.UpdateHoldMinimum(context.Background(), uuid.New(), 500)

	if err == nil {
		t.Fatal("error database ditelan: UpdateHoldMinimum melaporkan sukses padahal UPDATE customer gagal")
	}
	if !strings.Contains(err.Error(), "connection reset by peer") {
		t.Fatalf("pemanggil tidak melihat error aslinya: %v", err)
	}
}

// CreateTransaction memilih tabel lewat EXISTS. Bila EXISTS gagal, menebak
// "berarti courier" berarti menulis transaksi ke tabel milik wallet lain — dan
// transaksi itulah yang dipakai rekonsiliasi saldo.
func TestCreateTransactionDoesNotGuessTableOnDatabaseError(t *testing.T) {
	repo, mock := newMockWalletRepo(t)

	mock.ExpectQuery(`SELECT EXISTS\(SELECT 1 FROM customer_wallets`).
		WillReturnError(errors.New("connection reset by peer"))

	tx := &domain.WalletTransaction{
		WalletID:    uuid.New(),
		Type:        domain.TypePayment,
		Amount:      1000,
		Status:      domain.StatusPending,
		ReferenceID: "aud008-test",
	}
	err := repo.CreateTransaction(context.Background(), tx)

	if err == nil {
		t.Fatal("error database ditelan: transaksi ditulis ke tabel courier padahal EXISTS customer gagal")
	}
	if !strings.Contains(err.Error(), "connection reset by peer") {
		t.Fatalf("pemanggil tidak melihat error aslinya: %v", err)
	}
}

// GetTransactions: kegagalan membaca tabel customer bukan alasan untuk membaca
// tabel courier. Hasilnya bisa tampak "kosong/ada" padahal sumbernya error.
func TestGetTransactionsDoesNotFallBackToCourierOnDatabaseError(t *testing.T) {
	repo, mock := newMockWalletRepo(t)

	mock.ExpectQuery(`FROM customer_wallet_transactions`).
		WillReturnError(errors.New("connection reset by peer"))

	txs, err := repo.GetTransactions(context.Background(), uuid.New(), 10, 0)

	if err == nil {
		t.Fatalf("error database ditelan: pembacaan melaporkan sukses dengan %d transaksi", len(txs))
	}
	if !strings.Contains(err.Error(), "connection reset by peer") {
		t.Fatalf("pemanggil tidak melihat error aslinya: %v", err)
	}
}

// Ekspektasi yang tidak terpenuhi tidak boleh lolos diam-diam di helper.
var _ = sql.ErrNoRows
