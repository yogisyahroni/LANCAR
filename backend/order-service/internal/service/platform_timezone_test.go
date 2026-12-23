package service

import (
	"testing"
	"time"
)

// Test 1: env PLATFORM_DEFAULT_TIMEZONE mengatur fallback tanpa deploy.
// Sebelum diperbaiki, fallback terkunci pada Asia/Jakarta sehingga env ini
// diabaikan sama sekali (test MERAH, bukan sekadar tidak teruji).
func TestPlatformDefaultTimezoneFollowsEnv(t *testing.T) {
	t.Setenv(platformDefaultTimezoneEnv, "Asia/Makassar")
	resetPlatformDefaultLocation()
	t.Cleanup(resetPlatformDefaultLocation)

	loc := platformDefaultLocation()
	if loc.String() != "Asia/Makassar" {
		t.Fatalf("zona default platform = %q, ingin Asia/Makassar", loc.String())
	}

	// 2027-04-01T00:30 WITA == 2027-03-31T16:30Z. Kalau fallback masih WIB,
	// jam lokalnya akan 23:30 bukan 00:30 — pergeseran hari yang nyata.
	instant := time.Date(2027, 3, 31, 16, 30, 0, 0, time.UTC)
	local := instant.In(platformDefaultLocation())
	if local.Day() != 1 || local.Hour() != 0 {
		t.Fatalf("instant %s -> lokal %s, ingin 2027-04-01 00:30 WITA", instant, local.Format(time.RFC3339))
	}
}

// Test 2: zona dari env yang tidak valid tidak boleh diam-diam menjadi UTC
// atau membuat proses panik; harus jatuh ke default bernama.
func TestPlatformDefaultTimezoneInvalidFallsBack(t *testing.T) {
	t.Setenv(platformDefaultTimezoneEnv, "Mars/Olympus_Mons")
	resetPlatformDefaultLocation()
	t.Cleanup(resetPlatformDefaultLocation)

	loc := platformDefaultLocation()
	if loc == nil {
		t.Fatal("zona default platform nil untuk zona tidak valid")
	}
	if loc.String() != platformDefaultTimezoneName {
		t.Fatalf("zona tidak valid -> %q, ingin fallback %q", loc.String(), platformDefaultTimezoneName)
	}
	// Jangan jatuh ke UTC: itu gejalanya bug LoadLocation("") yang pernah
	// terjadi di service ini.
	if loc.String() == "UTC" {
		t.Fatal("zona tidak valid jatuh ke UTC, bukan ke default bernama")
	}
}

// Test 3: merchant dengan zona kosong memakai zona default platform, bukan
// zona yang menempel pada nama variabel lama.
func TestFoodMerchantTimezoneEmptyUsesPlatformDefault(t *testing.T) {
	t.Setenv(platformDefaultTimezoneEnv, "Asia/Jayapura")
	resetPlatformDefaultLocation()
	t.Cleanup(resetPlatformDefaultLocation)

	// Kosong dan eksplisit sama-sama harus jatuh ke zona default platform.
	for _, name := range []string{"", "   "} {
		loc := foodMerchantTimezone(name)
		if loc.String() != "Asia/Jayapura" {
			t.Fatalf("foodMerchantTimezone(%q) = %q, ingin Asia/Jayapura", name, loc.String())
		}
	}
}

// Test 4: zona merchant yang valid SELALU menang atas zona default platform.
// Ini penjaga agar fallback tidak pernah menimpa data entitas.
func TestFoodMerchantTimezoneValidBeatsPlatformDefault(t *testing.T) {
	t.Setenv(platformDefaultTimezoneEnv, "Asia/Jakarta")
	resetPlatformDefaultLocation()
	t.Cleanup(resetPlatformDefaultLocation)

	loc := foodMerchantTimezone("Asia/Makassar")
	if loc.String() != "Asia/Makassar" {
		t.Fatalf("zona merchant valid ditimpa jadi %q", loc.String())
	}

	// dan zona tidak valid kembali ke default platform
	locInvalid := foodMerchantTimezone("Bukan/Zona")
	if locInvalid.String() != "Asia/Jakarta" {
		t.Fatalf("zona merchant tidak valid -> %q, ingin default platform Asia/Jakarta", locInvalid.String())
	}
}
