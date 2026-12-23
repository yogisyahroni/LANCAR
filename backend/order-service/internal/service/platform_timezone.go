package service

import (
	"log"
	"os"
	"sync"
	"time"
)

// ── Zona default platform ────────────────────────────────────────────────────
//
// Sebelum ini, fallback untuk "merchant tidak diketahui" dan "zona merchant
// tidak valid" adalah variabel bernama `jakartaLoc`, sehingga satu zona lokal
// bertindak sebagai kebenaran global di dalam service. Indonesia punya tiga
// zona (WIB/WITA/WIT) dan produk akan multi-negara, jadi nama zona tidak boleh
// menempel pada perilaku fallback (owner decision 2026-12-17, AGENTS.md §6.1).
//
// Zona default sekarang eksplisit dan bisa diatur tanpa deploy:
//
//	PLATFORM_DEFAULT_TIMEZONE  nama zona IANA, mis. "Asia/Jakarta"
//
// Nilainya HANYA dipakai ketika zona entitas tidak diketahui atau tidak valid.
// Zona entitas (merchant operating_timezone, market kurir) selalu menang.
const (
	// platformDefaultTimezoneEnv — variabel lingkungan yang mengatur zona default.
	platformDefaultTimezoneEnv = "PLATFORM_DEFAULT_TIMEZONE"

	// platformDefaultTimezoneName — fallback terakhir bila env tidak diset.
	// UNVERIFIED: dipilih karena mayoritas data merchant hari ini berzona WIB;
	// angka ini bukan hasil survei cakupan market dan harus diganti lewat env
	// begitu konfigurasi market tersedia.
	platformDefaultTimezoneName = "Asia/Jakarta"
)

var (
	platformDefaultOnce sync.Once
	platformDefaultLoc  *time.Location
	platformDefaultName string
)

// platformDefaultLocation — zona default platform yang sudah diresolusi.
// Env dibaca sekali; gunakan resetPlatformDefaultLocation di test.
func platformDefaultLocation() *time.Location {
	platformDefaultOnce.Do(resolvePlatformDefault)
	return platformDefaultLoc
}

func resolvePlatformDefault() {
	name := os.Getenv(platformDefaultTimezoneEnv)
	if name == "" {
		name = platformDefaultTimezoneName
	}

	loc, err := time.LoadLocation(name)
	if err != nil {
		// Zona dari env tidak dikenal: jangan menebak zona lain yang mungkin
		// lebih salah. Pakai default bernama, dan bila tzdata pun hilang baru
		// pakai offset tetap dengan penanda jelas.
		log.Printf("[timezone] %s=%q tidak valid (%v); memakai %q",
			platformDefaultTimezoneEnv, name, err, platformDefaultTimezoneName)
		name = platformDefaultTimezoneName
		if fallback, ferr := time.LoadLocation(platformDefaultTimezoneName); ferr == nil {
			loc = fallback
		} else {
			loc = time.FixedZone("PLATFORM_DEFAULT_UTC7", 7*60*60)
		}
	}

	platformDefaultLoc = loc
	platformDefaultName = name
}

// resetPlatformDefaultLocation — dipakai test untuk menguji pembacaan env ulang.
func resetPlatformDefaultLocation() {
	platformDefaultOnce = sync.Once{}
	platformDefaultLoc = nil
	platformDefaultName = ""
}
