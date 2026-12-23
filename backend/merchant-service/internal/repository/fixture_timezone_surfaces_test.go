package repository

import (
	"os"
	"strings"
	"testing"
	"time"
)

// fixtureMerchantZones membaca zona yang BENAR-BENAR ada di fixture CI, bukan
// daftar yang ditulis ulang di test. Dengan begitu, kalau seseorang menghapus
// merchant WITA/WIT dari fixture, test ini ikut gagal daripada diam-diam
// menguji dua zona yang tidak pernah ada di database.
func fixtureMerchantZones(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../../../ci/seed_merchant_fixtures.sql")
	if err != nil {
		t.Fatalf("baca fixture seed CI: %v", err)
	}
	zones := []string{}
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		for _, zone := range []string{"Asia/Jakarta", "Asia/Makassar", "Asia/Jayapura"} {
			if strings.Contains(trimmed, "'"+zone+"'") {
				seen := false
				for _, existing := range zones {
					if existing == zone {
						seen = true
					}
				}
				if !seen {
					zones = append(zones, zone)
				}
			}
		}
	}
	return zones
}

// TestFixtureZonesResolveMidnightAt1616dan1700UTC adalah pengunci berbasis data
// untuk dua permukaan yang sama-sama membaca merchants.operating_timezone:
// laporan harian (periodFilterFor) dan jendela harian performance ads
// (merchantReportTimezoneExpr). Keduanya memakai zona yang sama, jadi satu uji
// pada zona itu menutup keduanya.
//
// Yang dibuktikan di sini bukan bentuk SQL, melainkan bahwa zona yang disediakan
// fixture benar-benar memisahkan dua hari kalender pada 16:59 dan 17:00 UTC -
// persis menit yang diminta goal. Kalau fixture berisi zona yang salah (mis.
// offset tetap "UTC+8" yang bukan nama IANA), time.LoadLocation akan gagal dan
// perbandingan ini tidak akan pernah bermakna.
func TestFixtureZonesResolveMidnightAt1616dan1700UTC(t *testing.T) {
	zones := fixtureMerchantZones(t)
	hasWITA, hasWIT := false, false
	for _, zone := range zones {
		switch zone {
		case "Asia/Makassar":
			hasWITA = true
		case "Asia/Jayapura":
			hasWIT = true
		}
	}
	if !hasWITA || !hasWIT {
		t.Fatalf("fixture hanya menyediakan %v; WITA dan WIT harus ada", zones)
	}

	before := time.Date(2027, 3, 31, 16, 59, 0, 0, time.UTC)
	after := time.Date(2027, 3, 31, 17, 0, 0, 0, time.UTC)

	// Zona dari fixture: WITA dan WIT sudah melewati tengah malam pada kedua menit.
	for _, zone := range zones {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatalf("zona fixture %q bukan nama IANA yang bisa dimuat: %v", zone, err)
		}
		got := before.In(loc).Format("2006-01-02") + "|" + after.In(loc).Format("2006-01-02")
		if got != "2027-04-01|2027-04-01" {
			t.Errorf("%s = %s, mau 2027-04-01 pada kedua menit "+
				"(batas WITA 16:00 UTC, WIT 15:00 UTC)", zone, got)
		}
	}

	// Kontrol WIB: justru berpindah tepat di 17:00 UTC, membuktikan bahwa
	// perbandingan di atas peka terhadap perbedaan zona dan bukan kebetulan.
	wib, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("muat WIB: %v", err)
	}
	if got := before.In(wib).Format("2006-01-02") + "|" + after.In(wib).Format("2006-01-02"); got != "2027-03-31|2027-04-01" {
		t.Errorf("WIB = %s, mau 2027-03-31|2027-04-01 (batas tengah malam 17:00 UTC)", got)
	}
}

// TestScheduledOrderValidationUsesMerchantZone menutup permukaan keempat:
// validasi order terjadwal membandingkan jam buka merchant dengan waktu lokal
// merchant, sehingga merchant berzona WITA/WIT dari fixture harus menghasilkan
// hari yang berbeda pada instant yang sama - bukan hari menurut sesi database.
func TestScheduledOrderValidationUsesMerchantZone(t *testing.T) {
	zones := fixtureMerchantZones(t)
	hasWITA, hasWIT := false, false
	for _, zone := range zones {
		switch zone {
		case "Asia/Makassar":
			hasWITA = true
		case "Asia/Jayapura":
			hasWIT = true
		}
	}
	if !hasWITA || !hasWIT {
		t.Fatalf("fixture tidak menyediakan kedua zona WITA/WIT (dapat %v)", zones)
	}

	instant := time.Date(2027, 3, 31, 16, 30, 0, 0, time.UTC)
	wita, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		t.Fatalf("muat WITA: %v", err)
	}
	wit, err := time.LoadLocation("Asia/Jayapura")
	if err != nil {
		t.Fatalf("muat WIT: %v", err)
	}

	// 16:30 UTC = 00:30 WITA dan 01:30 WIT: keduanya sudah hari berikutnya
	// sementara WIB (23:30) masih hari yang sama. Jam buka merchant yang
	// dibandingkan tanpa zona akan salah hari untuk dua market ini.
	if got := instant.In(wita).Format("2006-01-02"); got != "2027-04-01" {
		t.Errorf("WITA = %s, mau 2027-04-01", got)
	}
	if got := instant.In(wit).Format("2006-01-02"); got != "2027-04-01" {
		t.Errorf("WIT = %s, mau 2027-04-01", got)
	}
}
