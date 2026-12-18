package domain

import (
	"testing"
)

// L14 / Perpres 27/2026 Pasal 6 huruf g — kebutuhan khusus penumpang.
//
// Sampai ronde ini, kendaraan bisa MENYATAKAN kemampuan aksesibilitas tetapi
// penumpang tidak punya cara menyatakan kebutuhannya. Akibatnya kemampuan itu
// tidak pernah dipakai untuk apa pun: katalognya benar dan teruji, tetapi tidak
// ada permintaan yang bisa dicocokkan dengannya.
//
// Test ini menguji jalur yang menghubungkan keduanya lewat metadata order, karena
// `BuildOrderServiceMetadata` sebelumnya TIDAK punya cabang untuk ride sama sekali
// — order ride menerima metadata kosong.

// Order ride membawa kebutuhan khusus penumpang di metadatanya.
func TestRideOrderMetadataCarriesAccessibilityNeeds(t *testing.T) {
	order := &Order{
		ServiceCategory:        CanonicalRideHailing,
		RideAccessibilityNeeds: []string{RideAccessibilityWheelchairRamp},
	}

	metadata := BuildOrderServiceMetadata(order)
	if metadata.Ride == nil {
		t.Fatal("order ride tidak menghasilkan blok metadata ride; kebutuhan khusus " +
			"penumpang tidak punya tempat untuk disimpan")
	}
	if len(metadata.Ride.AccessibilityNeeds) != 1 ||
		metadata.Ride.AccessibilityNeeds[0] != RideAccessibilityWheelchairRamp {
		t.Fatalf("kebutuhan tidak terbawa: %+v", metadata.Ride.AccessibilityNeeds)
	}
}

// Order ride TANPA kebutuhan khusus tidak memaksakan blok berisi nilai kosong
// yang menyesatkan, tetapi bloknya tetap ada agar klien bisa membedakan
// "tidak butuh apa-apa" dari "data tidak dikirim".
func TestRideOrderMetadataWithoutNeedsIsEmptyNotAbsent(t *testing.T) {
	order := &Order{ServiceCategory: CanonicalRideHailing}
	metadata := BuildOrderServiceMetadata(order)
	if metadata.Ride == nil {
		t.Fatal("order ride harus tetap punya blok metadata ride")
	}
	if len(metadata.Ride.AccessibilityNeeds) != 0 {
		t.Fatalf("kebutuhan kosong menjadi %+v", metadata.Ride.AccessibilityNeeds)
	}
}

// Vertikal lain tidak boleh ikut mendapat blok ride.
func TestNonRideOrderHasNoRideMetadata(t *testing.T) {
	for _, category := range []CanonicalServiceCategory{CanonicalFood, CanonicalPackageOnDemand, CanonicalTowing} {
		order := &Order{
			ServiceCategory:        category,
			RideAccessibilityNeeds: []string{RideAccessibilityChildSeat},
		}
		if metadata := BuildOrderServiceMetadata(order); metadata.Ride != nil {
			t.Fatalf("kategori %s mendapat blok ride: %+v", category, metadata.Ride)
		}
	}
}

// Kebutuhan khusus divalidasi terhadap katalog tertutup pada saat order dibuat.
// Menerima kode bebas berarti penumpang bisa meminta sesuatu yang tidak bisa
// dicocokkan oleh kendaraan mana pun, dan ia akan menunggu tanpa batas.
func TestValidateRideAccessibilityRequestRejectsUnknownNeed(t *testing.T) {
	if err := ValidateRideAccessibilityFeatures([]string{"kursi_terbang"}); err == nil {
		t.Fatal("kebutuhan tak dikenal diterima")
	}
}

// Permintaan sah dinormalkan sehingga tersimpan dalam bentuk yang bisa dicocokkan.
func TestNormalizeRideAccessibilityRequestIsMatchable(t *testing.T) {
	got, err := NormalizeRideAccessibilityFeatures([]string{" Wheelchair_Ramp ", "wheelchair_ramp"})
	if err != nil {
		t.Fatalf("kebutuhan sah ditolak: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("duplikat tidak dibuang: %v", got)
	}
	// Hasil normalisasi harus bisa dipakai mencocokkan kendaraan.
	if !RideVehicleSatisfiesAccessibility([]string{RideAccessibilityWheelchairRamp}, got) {
		t.Fatal("kendraaan yang menyatakan kemampuan kursi roda tidak cocok dengan kebutuhan yang dinormalkan")
	}
}
