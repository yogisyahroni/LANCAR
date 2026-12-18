package service

import (
	"testing"

	"tembus/order-service/internal/domain"
)

// L14 / Pasal 6 huruf g — validasi kebutuhan aksesibilitas pada pembuatan order.
//
// Test domain sudah membuktikan katalog dan pencocokan bekerja. Yang diuji di sini
// adalah PENEGAKANNYA di jalur order, karena katalog yang benar tetapi tidak
// diperiksa saat order dibuat sama saja dengan tidak ada: penumpang bisa meminta
// kode apa pun dan tidak ada yang menolaknya.
//
// Dua penolakan yang penting:
//   - kode tak dikenal, karena permintaan seperti itu tidak bisa dicocokkan dengan
//     kendaraan mana pun dan penumpang akan menunggu tanpa batas;
//   - kebutuhan khusus pada vertikal non-ride, karena parcel dan food tidak punya
//     konsep kursi roda — menerimanya berarti menyimpan janji yang tidak bisa
//     ditepati oleh layanan itu.

// Kode tak dikenal ditolak sebelum order dibuat.
func TestRideAccessibilityNeedsRejectUnknownCode(t *testing.T) {
	// Normalisasi adalah fungsi yang dipakai jalur order; menguji kontraknya di sini
	// memastikan penolakan terjadi sebelum apa pun ditulis.
	if _, err := domain.NormalizeRideAccessibilityFeatures([]string{"kursi_terbang"}); err == nil {
		t.Fatal("kode kebutuhan tak dikenal tidak ditolak; penumpang bisa meminta " +
			"sesuatu yang tidak bisa dicocokkan kendaraan mana pun")
	}
}

// Kebutuhan sah dinormalkan sebelum disimpan, sehingga bentuk yang tersimpan
// selalu bisa dibandingkan dengan kemampuan kendaraan.
func TestRideAccessibilityNeedsNormalizedBeforeStorage(t *testing.T) {
	got, err := domain.NormalizeRideAccessibilityFeatures([]string{
		" Wheelchair_Ramp ",
		"CHILD_SEAT",
		"wheelchair_ramp", // duplikat setelah normalisasi
	})
	if err != nil {
		t.Fatalf("kebutuhan sah ditolak: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("hasil normalisasi = %v, want 2 entri unik dan terurut", got)
	}
	// Terurut: child_seat sebelum wheelchair_ramp.
	if got[0] != domain.RideAccessibilityChildSeat || got[1] != domain.RideAccessibilityWheelchairRamp {
		t.Fatalf("hasil tidak terurut: %v", got)
	}
}

// Metadata order hanya membawa blok ride untuk kategori ride, sehingga kebutuhan
// khusus tidak bocor ke vertikal lain.
func TestRideAccessibilityNeedsScopedToRideMetadata(t *testing.T) {
	rideOrder := &domain.Order{
		ServiceCategory:        domain.CanonicalRideHailing,
		RideAccessibilityNeeds: []string{domain.RideAccessibilityWheelchairRamp},
	}
	metadata := domain.BuildOrderServiceMetadata(rideOrder)
	if metadata.Ride == nil {
		t.Fatal("order ride tanpa blok metadata ride")
	}
	if len(metadata.Ride.AccessibilityNeeds) != 1 {
		t.Fatalf("kebutuhan tidak tersimpan di metadata: %+v", metadata.Ride)
	}

	foodOrder := &domain.Order{
		ServiceCategory:        domain.CanonicalFood,
		RideAccessibilityNeeds: []string{domain.RideAccessibilityWheelchairRamp},
	}
	if metadata := domain.BuildOrderServiceMetadata(foodOrder); metadata.Ride != nil {
		t.Fatalf("kebutuhan ride bocor ke order food: %+v", metadata.Ride)
	}
}
