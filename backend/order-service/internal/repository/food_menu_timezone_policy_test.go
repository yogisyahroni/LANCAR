package repository

import (
	"os"
	"strings"
	"testing"
)

// BUG-TIMEZONE-PARTITION-MULTIZONE-001 (business logic): kebijakan repo adalah
//
//	Partition = UTC.  Business logic = IANA timezone entitas.  Display = lokal.
//
// Jadwal menu (merchant_menu_item_schedules) adalah kalender BISNIS: jam 18:00
// sampai 02:00 milik merchant. Menilainya dengan satu zona global salah untuk
// tiga zona Indonesia - merchant Makassar (WITA) bergeser 1 jam, Jayapura (WIT)
// 2 jam - sehingga menu tampil tersedia/ditutup pada jam yang keliru, dan makin
// salah lagi begitu ada tenant Singapura atau London.
//
// Test ini menjaga sumbernya, bukan hasil query: satu literal zona yang
// ditanam kembali ke SQL akan lolos semua test fungsional yang berjalan di WIB,
// karena WIB adalah zona default repo. Karena itu invariannya ditegakkan pada
// berkas, supaya penolakan terjadi di sini alih-alih di produksi.
func TestMenuScheduleSQLMemakaiZonaMerchant(t *testing.T) {
	t.Helper()

	sumber, err := os.ReadFile("food_menu_repository.go")
	if err != nil {
		t.Fatalf("baca food_menu_repository.go: %v", err)
	}
	isi := string(sumber)

	// 1. Tidak boleh ada zona yang dipatok mati untuk logika bisnis.
	if strings.Contains(isi, "AT TIME ZONE 'Asia/Jakarta'") {
		t.Errorf("SQL jadwal menu masih memaku zona global: " +
			"AT TIME ZONE 'Asia/Jakarta' menilai jam buka merchant WITA/WIT dengan jam WIB")
	}

	// 2. Harus memakai resolver zona per merchant (pola yang sama dengan
	//    food_merchant_repository.go untuk jam operasional merchant).
	if !strings.Contains(isi, "timezone(COALESCE(NULLIF(") {
		t.Errorf("SQL jadwal menu tidak memakai timezone(COALESCE(NULLIF(<zona merchant>, ''), ...)); " +
			"zona bisnis harus berasal dari entitas merchant")
	}
	if !strings.Contains(isi, "operating_timezone") {
		t.Errorf("SQL jadwal menu tidak menyebut operating_timezone sama sekali")
	}
}
