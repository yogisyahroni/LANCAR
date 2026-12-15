package repository

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// F5: uang tunggu yang sudah dibayar penumpang di muka HARUS sampai ke driver.
//
// Ini bukan soal tampilan. Snapshot penawaran ditulis jauh sebelum penumpang bisa
// membeli blok tunggu, jadi payout di snapshot tidak pernah memuatnya. Kalau
// angka snapshot dipakai apa adanya, penumpang membayar untuk menunggu, driver
// menjalankannya, dan uangnya tertahan di tengah tanpa pemilik.
//
// Test ini membuktikan aritmetika jalurnya tanpa database: payout efektif dan
// baris jurnal. Bukti terhadap Postgres ada di test integrasi.

func TestRideSettlementDriverPayoutIncludesWaitingFee(t *testing.T) {
	// fare 50.000, komisi 5.000, payout snapshot 45.000, biaya tunggu 5.000.
	snapshot := rideSettlementSnapshot{
		FareIDR:            50_000,
		CommissionIDR:      5_000,
		DriverNetPayoutIDR: 45_000,
		WaitingFeeIDR:      5_000,
	}

	if got := snapshot.driverPayoutTotalIDR(); got != 50_000 {
		t.Fatalf("payout efektif = %d, mau 50000 (45.000 fare + 5.000 tunggu)", got)
	}
}

func TestRideSettlementWithoutWaitingFeeIsUnchanged(t *testing.T) {
	// Jalur lama harus persis sama: nol tidak boleh menggeser apa pun.
	snapshot := rideSettlementSnapshot{
		FareIDR:            50_000,
		CommissionIDR:      5_000,
		DriverNetPayoutIDR: 45_000,
		WaitingFeeIDR:      0,
	}
	if got := snapshot.driverPayoutTotalIDR(); got != 45_000 {
		t.Fatalf("payout tanpa kontrak = %d, mau 45000", got)
	}

	entries, err := buildRideSettlementLedgerEntries(50_000, 5_000, 45_000, 0, 0, 0, true, "IDR", 0)
	if err != nil {
		t.Fatalf("jurnal tanpa uang tunggu: %v", err)
	}
	if _, ok := legByAccount(entries, "unearned_revenue"); !ok {
		t.Fatal("leg unearned_revenue harus tetap ada")
	}
}

// Biaya tunggu masuk jurnal sebagai debit tersendiri ke unearned_revenue, supaya
// rekonsiliasi dapat melihat berapa yang dibayar penumpang untuk menunggu.
func TestRideSettlementBooksWaitingFeeAsItsOwnLeg(t *testing.T) {
	// fare 50.000, komisi 5.000, payout 50.000 (45.000 + 5.000 tunggu).
	entries, err := buildRideSettlementLedgerEntries(50_000, 5_000, 50_000, 0, 0, 5_000, true, "IDR", 0)
	if err != nil {
		t.Fatalf("jurnal dengan uang tunggu: %v", err)
	}

	var unearnedDebit int64
	for _, e := range entries {
		if e.AccountName == "unearned_revenue" {
			unearnedDebit += e.DebitIDR
		}
	}
	if unearnedDebit != 55_000 {
		t.Fatalf("debit unearned = %d, mau 55000 (50.000 fare + 5.000 tunggu)", unearnedDebit)
	}

	payout, ok := legByAccount(entries, "courier_payable")
	if !ok {
		t.Fatal("leg courier_payable harus ada")
	}
	if payout.CreditIDR != 50_000 {
		t.Fatalf("kredit driver = %d, mau 50000 (termasuk 5.000 uang tunggu)", payout.CreditIDR)
	}

	// Uang tunggu TIDAK boleh masuk platform_fee_revenue: itu biaya jasa
	// transportasi yang jadi hak driver, bukan fee aplikasi.
	platform, ok := legByAccount(entries, "platform_fee_revenue")
	if !ok {
		t.Fatal("leg platform_fee_revenue harus ada")
	}
	if platform.CreditIDR != 5_000 {
		t.Fatalf("platform fee = %d, mau 5000 (komisi saja, bukan komisi + tunggu)", platform.CreditIDR)
	}

	if err := domain.ValidateLedgerEntries(entries); err != nil {
		t.Fatalf("jurnal harus seimbang: %v", err)
	}
}

// Payout yang tidak konsisten ditolak, bukan dipaksa seimbang: kalau pembagiannya
// salah, lebih baik gagal keras daripada menulis jurnal yang tampak benar.
func TestRideSettlementRefusesInconsistentWaitingPayout(t *testing.T) {
	// Payout 45.000 padahal fare 50.000 + tunggu 5.000 - komisi 5.000 = 50.000.
	if _, err := buildRideSettlementLedgerEntries(50_000, 5_000, 45_000, 0, 0, 5_000, true, "IDR", 0); err == nil {
		t.Fatal("payout yang mengabaikan uang tunggu diterima, mau ditolak")
	}
}

func TestRideSettlementRefusesNegativeWaitingFee(t *testing.T) {
	// Biaya tunggu negatif berarti platform berutang ke penumpang; tidak ada
	// operator yang bermaksud mengonfigurasi itu.
	if _, err := buildRideSettlementLedgerEntries(50_000, 5_000, 45_000, 0, 0, -1, true, "IDR", 0); err == nil {
		t.Fatal("biaya tunggu negatif diterima, mau ditolak")
	}
}
