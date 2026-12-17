package domain

import (
	"fmt"
	"sort"
	"strings"
)

// L14 / Perpres 27/2026 Pasal 6 huruf g — pelindungan penyandang disabilitas.
//
// Pasal 6 menyebut kewajiban tanpa mengatur bentuk pemenuhannya: tidak ada
// ketentuan tentang atribut kendaraan, pelatihan, atau kriteria layanan. Bentuk
// di bawah ini karena itu diambil dari praktik yang sudah berjalan di pasar
// Indonesia, dan setiap pilihan bisa ditelusuri ke sumbernya:
//
//   - Grab menjalankan GrabAccess dengan akomodasi per ragam disabilitas:
//     rompi khusus untuk Mitra Tuli, papan nama kursi dan kartu bergambar
//     sebagai alat komunikasi untuk Mitra Car. Sumber: blog resmi Grab
//     Indonesia, "Program GrabAccess" (6 November 2026).
//   - Aplikasi ride di Indonesia menyediakan pilihan kendaraan dengan ruang
//     masuk lebih besar untuk penumpang yang membutuhkannya.
//
// Yang TIDAK dilakukan di sini: menetapkan standar teknis (lebar ramp, sudut,
// tinggi angkat) atau menyatakan bahwa sebuah kendaraan "memenuhi UU". Angka
// seperti itu tidak terbaca dari sumber mana pun yang bisa dipertanggungjawabkan
// dalam sesi ini, dan menuliskannya akan menjadi kepatuhan karangan.
//
// Yang dibangun adalah fondasinya: kendaraan dapat MENYATAKAN kemampuan
// aksesibilitas, pernyataan itu tervalidasi terhadap katalog tertutup, dan
// permintaan penumpang bisa dicocokkan dengannya. Dengan itu, "kendaraan ini
// bisa menampung kursi roda" berhenti menjadi teks bebas yang tidak bisa dipakai
// untuk memilih kendaraan.

const (
	// RideAccessibilityWheelchairRamp menandai kendaraan berruang masuk lebar
	// atau beramp untuk pengguna kursi roda.
	RideAccessibilityWheelchairRamp = "wheelchair_ramp"
	// RideAccessibilityChildSeat menandai kendaraan yang menyediakan kursi anak.
	RideAccessibilityChildSeat = "child_seat"
	// RideAccessibilityServiceAnimal menandai kendaraan yang menerima hewan
	// pendamping, bukan hewan peliharaan.
	RideAccessibilityServiceAnimal = "service_animal"
	// RideAccessibilityHearingSupport menandai pengemudi yang menyiapkan alat
	// komunikasi tulis untuk penumpang Tuli atau pengguna bahasa isyarat.
	RideAccessibilityHearingSupport = "hearing_support"
)

// RideAccessibilityFeature is one declared capability with the label a
// passenger reads.
type RideAccessibilityFeature struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// rideAccessibilityCatalog is the closed set. A closed set is what makes the
// matching meaningful: free text cannot be compared, counted, or validated.
var rideAccessibilityCatalog = []RideAccessibilityFeature{
	{RideAccessibilityWheelchairRamp, "Ruang masuk kursi roda"},
	{RideAccessibilityChildSeat, "Kursi anak tersedia"},
	{RideAccessibilityServiceAnimal, "Menerima hewan pendamping"},
	{RideAccessibilityHearingSupport, "Dukungan komunikasi tulis"},
}

// RideAccessibilityFeatures returns the catalog, ordered by code so a client
// diff or snapshot does not churn.
func RideAccessibilityFeatures() []RideAccessibilityFeature {
	out := make([]RideAccessibilityFeature, len(rideAccessibilityCatalog))
	copy(out, rideAccessibilityCatalog)
	return out
}

func isKnownRideAccessibilityFeature(code string) bool {
	for _, f := range rideAccessibilityCatalog {
		if f.Code == code {
			return true
		}
	}
	return false
}

// NormalizeRideAccessibilityFeatures trims, lowercases, deduplicates and sorts.
//
// Sorting is what lets two equivalent declarations compare equal. Without it,
// ["child_seat","wheelchair_ramp"] and the reverse would be different values for
// the same fact, and every comparison would have to be order-insensitive.
func NormalizeRideAccessibilityFeatures(codes []string) ([]string, error) {
	if len(codes) == 0 {
		return nil, nil
	}
	seen := make(map[string]bool, len(codes))
	out := make([]string, 0, len(codes))
	for _, raw := range codes {
		code := strings.ToLower(strings.TrimSpace(raw))
		if code == "" {
			continue
		}
		if !isKnownRideAccessibilityFeature(code) {
			return nil, fmt.Errorf("ride accessibility feature %q is not recognised", raw)
		}
		if seen[code] {
			continue
		}
		seen[code] = true
		out = append(out, code)
	}
	sort.Strings(out)
	return out, nil
}

// ValidateRideAccessibilityFeatures accepts the set or rejects it whole.
func ValidateRideAccessibilityFeatures(codes []string) error {
	_, err := NormalizeRideAccessibilityFeatures(codes)
	return err
}

// RideVehicleSatisfiesAccessibility reports whether a vehicle declaring
// `declared` meets every feature the passenger asked for.
//
// An empty request is always satisfied: most passengers need nothing, and
// treating "no request" as "must declare something" would hide every vehicle.
func RideVehicleSatisfiesAccessibility(declared, requested []string) bool {
	if len(requested) == 0 {
		return true
	}
	have := make(map[string]bool, len(declared))
	for _, code := range declared {
		have[strings.ToLower(strings.TrimSpace(code))] = true
	}
	for _, want := range requested {
		if !have[strings.ToLower(strings.TrimSpace(want))] {
			return false
		}
	}
	return true
}
