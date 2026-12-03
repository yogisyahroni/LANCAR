package service

import (
	"fmt"
	"math"
	"strings"
	"tembus/order-service/internal/domain"
	"time"
)

// validateFoodDeliveryDistance — FB-104: tolak order food kalau jarak
// merchant → dropoff melebihi radius maksimum kurir (20 km = batas atas
// dropdown radius kurir sepeda). Dipanggil di CreateFoodOrder SEBELUM
// customer bayar, supaya tidak ada order yang masuk searching lalu
// timeout tanpa kurir bersedia.
func validateFoodDeliveryDistance(distanceKM float64) error {
	const foodMaxRadiusKM = 20.0
	if distanceKM > foodMaxRadiusKM {
		return fmt.Errorf("jarak pengantaran %.1f km melebihi radius maksimum kurir (%.0f km) — pilih merchant yang lebih dekat atau alamat antar yang lain", distanceKM, foodMaxRadiusKM)
	}
	return nil
}

// validateFoodDestination — FOOD-2026-001: checkout food harus membawa
// pasangan alamat + pin tujuan yang sama. Discovery location tidak boleh
// menjadi fallback diam-diam karena ongkir/radius dihitung dari pin ini.
func validateFoodDestination(req domain.CreateFoodOrderRequest) error {
	if strings.TrimSpace(req.DropoffAddress) == "" {
		return fmt.Errorf("alamat pengantaran wajib diisi")
	}
	if math.IsNaN(req.DropoffLat) || math.IsInf(req.DropoffLat, 0) || req.DropoffLat < -90 || req.DropoffLat > 90 {
		return fmt.Errorf("latitude tujuan tidak valid")
	}
	if math.IsNaN(req.DropoffLng) || math.IsInf(req.DropoffLng, 0) || req.DropoffLng < -180 || req.DropoffLng > 180 {
		return fmt.Errorf("longitude tujuan tidak valid")
	}
	if req.DropoffLat == 0 && req.DropoffLng == 0 {
		return fmt.Errorf("pin lokasi tujuan wajib dipilih")
	}
	return nil
}

// validateItemCategory — TC-LOG-005: cegah order dengan kategori/deskripsi
// barang terlarang (gas, chemical, weapon, flammable, explosive, dll).
// Case-insensitive. Cek baik field `category` eksplisit maupun kata kunci
// berbahaya di `item_description` (defense-in-depth).
func validateItemCategory(category, description string) error {
	forbidden := []string{
		"gas", "gas lpg", "elpiji", "chemical", "kimia", "weapon", "senjata",
		"gun", "pistol", "flammable", "mudah terbakar", "explosive", "peledak",
		"bahan peledak", "radioactive", "radioaktif", "toxic", "beracun", "drugs", "narkoba",
	}
	hay := strings.ToLower(strings.TrimSpace(category)) + " " + strings.ToLower(strings.TrimSpace(description))
	for _, f := range forbidden {
		if strings.Contains(hay, f) {
			return domain.ErrForbiddenItem
		}
	}
	return nil
}

// validateScheduledAt — FB-123: aturan pesanan terjadwal yang dipakai
// CreateFoodOrder: wajib ada waktu, min lead 30 menit, same-day only,
// dalam jam operasional merchant (jam_buka/jam_tutup TIME "HH:MM[:SS]").
// AUDIT-FIX M1: perbandingan jam/tanggal memakai zona WIB eksplisit;
// AUDIT-FIX M3: dukung jam operasional lintas tengah malam (buka 18:00–02:00).
// Pure function (terima `now` eksplisit) — testable & tidak time-dependent.
func validateScheduledAt(sa *time.Time, jamBuka, jamTutup *string, now time.Time) error {
	return validateScheduledAtInLocation(sa, jamBuka, jamTutup, now, time.FixedZone("WIB", 7*60*60))
}

func validateScheduledAtForMerchant(sa *time.Time, jamBuka, jamTutup *string, timezone string, now time.Time) error {
	return validateScheduledAtInLocation(sa, jamBuka, jamTutup, now, foodMerchantTimezone(timezone))
}

func validateScheduledAtInLocation(sa *time.Time, jamBuka, jamTutup *string, now time.Time, location *time.Location) error {
	if sa == nil {
		return fmt.Errorf("waktu jadwal wajib diisi (scheduled_at)")
	}
	if sa.Before(now.Add(30 * time.Minute)) {
		return fmt.Errorf("waktu jadwal minimal 30 menit dari sekarang")
	}
	// Same-day only (V1): tanggal harus sama dengan hari ini (zona WIB).
	saJkt := sa.In(location)
	nowJkt := now.In(location)
	y1, m1, d1 := saJkt.Date()
	y2, m2, d2 := nowJkt.Date()
	if y1 != y2 || m1 != m2 || d1 != d2 {
		return fmt.Errorf("pesanan terjadwal hanya bisa untuk hari ini — pilih jam yang masih hari ini")
	}
	// Jam operasional merchant (jam_buka/jam_tutup TIME "HH:MM[:SS]").
	// Jam merchant diasumsikan zona WIB (operasi di Indonesia).
	if jamBuka != nil && jamTutup != nil {
		openH, openM, errO := parseHHMM(*jamBuka)
		closeH, closeM, errC := parseHHMM(*jamTutup)
		if errO == nil && errC == nil {
			targetMin := saJkt.Hour()*60 + saJkt.Minute()
			openMin := openH*60 + openM
			closeMin := closeH*60 + closeM
			// M3: rentang lintas tengah malam (tutup < buka, mis. 18:00–02:00):
			// valid kalau target >= buka ATAU target <= tutup.
			if closeMin < openMin {
				if targetMin < openMin && targetMin > closeMin {
					return fmt.Errorf("merchant buka jam %s–%s — pilih waktu di dalam jam operasional",
						*jamBuka, *jamTutup)
				}
			} else if targetMin < openMin || targetMin > closeMin {
				return fmt.Errorf("merchant buka jam %s–%s — pilih waktu di dalam jam operasional",
					*jamBuka, *jamTutup)
			}
		}
	}
	return nil
}

// parseHHMM — FB-123: parse jam operasional merchant (TIME "HH:MM" atau
// "HH:MM:SS") → jam + menit. Return error kalau format tidak dikenal.
func parseHHMM(s string) (int, int, error) {
	t, err := time.Parse("15:04:05", s)
	if err != nil {
		t, err = time.Parse("15:04", s)
	}
	if err != nil {
		return 0, 0, err
	}
	return t.Hour(), t.Minute(), nil
}
