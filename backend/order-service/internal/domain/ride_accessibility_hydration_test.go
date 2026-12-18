package domain

import "testing"

// L14 butir 1. `Order.RideAccessibilityNeeds` bertanda `db:"-"`: nilainya tidak
// pernah datang dari kolom, melainkan ditulis ke `service_metadata` saat order
// dibuat (BuildOrderServiceMetadata) dan dibaca kembali dari kolom JSON itu.
//
// Yang hilang adalah arah sebaliknya. `ApplyCanonicalOrderContract` hanya
// membangun metadata ketika SEMUA blok kosong, dan tidak pernah mengisi
// `RideAccessibilityNeeds` dari metadata yang baru dibaca. Akibatnya order ride
// yang dimuat dari database kehilangan kebutuhan penumpangnya, sehingga
// penyaringan kendaraan di jalur dispatch selalu melihat daftar kosong —
// filter apa pun di sana akan tampak benar sekaligus tidak pernah menyaring.
//
// Test ini mengunci arah baca itu: setelah metadata dipulihkan dari penyimpanan,
// kontrak harus mengembalikan kebutuhan ke field yang dibaca dispatch.
func TestApplyCanonicalOrderContractHydratesAccessibilityNeedsFromMetadata(t *testing.T) {
	order := &Order{
		ID:              "order-l14",
		ServiceCategory: CanonicalRideHailing,
		Model:           "ride_hailing",
		Status:          "searching",
	}
	// Ini keadaan setelah json.Unmarshal kolom service_metadata, seperti yang
	// dilakukan GetByID: kebutuhan ada di metadata, field datar masih kosong.
	order.ServiceMetadata = OrderServiceMetadata{
		Ride: &RideFacts{AccessibilityNeeds: []string{RideAccessibilityWheelchairRamp}},
	}

	if len(order.RideAccessibilityNeeds) != 0 {
		t.Fatalf("prasyarat test salah: field datar seharusnya masih kosong")
	}

	order.ApplyCanonicalOrderContract()

	if len(order.RideAccessibilityNeeds) != 1 ||
		order.RideAccessibilityNeeds[0] != RideAccessibilityWheelchairRamp {
		t.Fatalf("kebutuhan aksesibilitas tidak dipulihkan dari metadata: %v",
			order.RideAccessibilityNeeds)
	}
}

// Order tanpa kebutuhan tidak boleh mendapat nilai karangan: metadata ride yang
// ada tetapi kosong berarti "tidak butuh apa-apa", bukan "tidak diketahui".
func TestApplyCanonicalOrderContractKeepsEmptyNeedsEmpty(t *testing.T) {
	order := &Order{
		ID:              "order-l14-kosong",
		ServiceCategory: CanonicalRideHailing,
		Model:           "ride_hailing",
		Status:          "searching",
	}
	order.ServiceMetadata = OrderServiceMetadata{Ride: &RideFacts{}}

	order.ApplyCanonicalOrderContract()

	if len(order.RideAccessibilityNeeds) != 0 {
		t.Fatalf("kebutuhan kosong menjadi %v", order.RideAccessibilityNeeds)
	}
}

// Vertikal non-ride tidak boleh mendapat kebutuhan aksesibilitas meskipun field
// datarnya terisi: itu data yang tidak berlaku untuk order tersebut.
func TestApplyCanonicalOrderContractIgnoresNeedsForOtherVerticals(t *testing.T) {
	order := &Order{
		ID:                     "order-food",
		ServiceCategory:        CanonicalFood,
		Model:                  "food_delivery",
		Status:                 "searching",
		RideAccessibilityNeeds: []string{RideAccessibilityChildSeat},
	}

	order.ApplyCanonicalOrderContract()

	if len(order.RideAccessibilityNeeds) != 0 {
		t.Fatalf("kebutuhan aksesibilitas bertahan pada vertikal non-ride: %v",
			order.RideAccessibilityNeeds)
	}
}
