package service

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// Butir 4 goal: apakah turunan `batch_date` yang baru bisa menggeser order di
// sekitar tengah malam ke batch yang berbeda dari turunan lama, dan apakah
// pergeseran itu menabrak kunci idempotency atau unique constraint?
//
// Jawaban yang dikunci di sini, berbasis kode dan migrasi:
//
//  1. Kunci idempotency settlement TIDAK memuat batch_date. Bentuknya
//     "settle-order-<orderID>" dan "LEDGER-DELIVERED-<orderID>", keduanya
//     berakar pada ID order. Jadi mengganti cara menghitung tanggal batch tidak
//     mengubah identitas transaksi apa pun - sebuah order tetap diproses sekali.
//  2. Tidak ada UNIQUE constraint/index yang memuat batch_date. Satu-satunya
//     indeks berbasis tanggal batch adalah idx_payout_batch pada
//     payout_records(batch_date DESC), dan itu indeks non-unik untuk pembacaan.
//  3. Konsekuensi yang sah: order di sekitar tengah malam memang BISA masuk
//     batch yang berbeda dari sebelumnya (itulah tujuan perbaikan zona), tetapi
//     ia tidak bisa diproses dua kali dan tidak bisa menabrak baris lain.
//
// Guard membaca sumber dan migrasi, bukan menjalankan SQL, karena yang dijaga
// adalah bentuk kontrak (kunci dan constraint), bukan hasil satu query.

func TestSettlementIdempotencyKeyDoesNotCarryBatchDate(t *testing.T) {
	// Berkas yang membentuk kunci idempotency settlement.
	files := []string{
		"merchant_settlement_food_service.go",
		"merchant_settlement_admin_service.go",
		"order_consolidation.go",
	}

	keyFormat := regexp.MustCompile(`fmt\.Sprintf\("([^"]*)",\s*([^)]*)\)`)
	found := 0

	for _, name := range files {
		raw, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("baca %s: %v", name, err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			for _, match := range keyFormat.FindAllStringSubmatch(trimmed, -1) {
				format := match[1]
				if !strings.Contains(format, "settle-order-") && !strings.Contains(format, "LEDGER-DELIVERED-") {
					continue
				}
				found++
				if strings.Contains(strings.ToLower(format), "batch") ||
					strings.Contains(strings.ToLower(match[2]), "batchdate") {
					t.Errorf("%s: kunci idempotency %q memuat batch_date (%s); "+
						"cutover batch_date akan membuat order yang sama diproses dua kali",
						name, format, match[2])
				}
			}
		}
	}

	if found == 0 {
		t.Fatalf("tidak menemukan pembentuk kunci idempotency settlement sama sekali; " +
			"guard ini tidak memeriksa apa pun (vacuous)")
	}
}

func TestNoUniqueConstraintIncludesBatchDate(t *testing.T) {
	// backend/order-service/internal/service -> repo root, lalu database/.
	entries, err := os.ReadDir("../../../../database/migrations")
	if err != nil {
		t.Fatalf("baca direktori migrasi: %v", err)
	}

	uniqueWithBatch := regexp.MustCompile(`(?i)(unique[^;\n]*batch_date|batch_date[^;\n]*unique)`)
	checked := 0

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		raw, err := os.ReadFile("../../../../database/migrations/" + entry.Name())
		if err != nil {
			t.Fatalf("baca %s: %v", entry.Name(), err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "--") || !strings.Contains(strings.ToLower(trimmed), "batch_date") {
				continue
			}
			checked++
			if uniqueWithBatch.MatchString(trimmed) {
				t.Errorf("%s: %q menyatakan UNIQUE atas batch_date; pergeseran batch "+
					"saat cutover akan bertabrakan dengan baris lama", entry.Name(), trimmed)
			}
		}
	}

	if checked == 0 {
		t.Fatalf("tidak ada satu pun baris batch_date di migrasi; guard ini vacuous")
	}
}
