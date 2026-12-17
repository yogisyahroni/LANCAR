package domain

import (
	"testing"
)

// L14 / Perpres 27/2026 Pasal 6 huruf g — pelindungan penyandang disabilitas.
//
// Pasal 6 menyebut kewajiban tanpa mengatur bentuknya. Bentuk yang dipilih di
// sini diambil dari praktik yang berjalan di pasar Indonesia, bukan dikarang:
// Grab menjalankan GrabAccess dengan akomodasi per jenis disabilitas (rompi
// khusus untuk Mitra Tuli, kartu bergambar untuk Mitra Car), dan aplikasi ride
// di Indonesia menyediakan permintaan kendaraan dengan ruang masuk lebih besar.
//
// Yang diuji di sini adalah dasar teknisnya: kendaraan dapat MENYATAKAN
// kemampuan aksesibilitas, dan pernyataan itu tervalidasi sehingga tidak
// menjadi teks bebas yang tidak bisa dicocokkan dengan kebutuhan penumpang.

// Setiap fitur aksesibilitas yang dikenal harus punya label yang dibaca pengguna.
func TestRideAccessibilityFeaturesHaveLabels(t *testing.T) {
	features := RideAccessibilityFeatures()
	if len(features) == 0 {
		t.Fatal("katalog fitur aksesibilitas kosong")
	}
	seen := map[string]bool{}
	for _, f := range features {
		if f.Code == "" || f.Label == "" {
			t.Fatalf("fitur tidak lengkap: %+v", f)
		}
		if seen[f.Code] {
			t.Fatalf("fitur %q muncul lebih dari sekali", f.Code)
		}
		seen[f.Code] = true
	}
}

// Kode tak dikenal ditolak, bukan diterima diam-diam.
func TestValidateRideAccessibilityFeaturesRejectsUnknown(t *testing.T) {
	if err := ValidateRideAccessibilityFeatures([]string{"kursi_terbang"}); err == nil {
		t.Fatal("fitur tak dikenal diterima; katalog akan berisi nilai yang tidak bisa dicocokkan")
	}
}

// Fitur sah diterima dan dinormalkan (spasi/ huruf besar tidak membuatnya beda).
func TestValidateRideAccessibilityFeaturesNormalizes(t *testing.T) {
	got, err := NormalizeRideAccessibilityFeatures([]string{" Wheelchair_Ramp ", "CHILD_SEAT"})
	if err != nil {
		t.Fatalf("fitur sah ditolak: %v", err)
	}
	// Hasilnya TERURUT, bukan mengikuti urutan masukan: dua deklarasi yang
	// isinya sama harus bisa dibandingkan tanpa memedulikan urutan penulisan.
	if len(got) != 2 || got[0] != RideAccessibilityChildSeat || got[1] != RideAccessibilityWheelchairRamp {
		t.Fatalf("normalisasi salah: %v (harus terurut dan bersih dari spasi/huruf besar)", got)
	}
}

// Duplikat tidak menghasilkan entri ganda.
func TestNormalizeRideAccessibilityFeaturesDeduplicates(t *testing.T) {
	got, err := NormalizeRideAccessibilityFeatures([]string{"child_seat", "Child_Seat", "child_seat"})
	if err != nil {
		t.Fatalf("duplikat fitur sah ditolak: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("duplikat tidak dibuang: %v", got)
	}
}

// Permintaan penumpang harus bisa dicocokkan: kendaraan hanya "memenuhi" bila
// ia benar-benar menyatakan semua fitur yang diminta.
func TestRideVehicleSatisfiesAccessibility(t *testing.T) {
	vehicle := []string{RideAccessibilityWheelchairRamp, RideAccessibilityChildSeat}

	if !RideVehicleSatisfiesAccessibility(vehicle, []string{RideAccessibilityChildSeat}) {
		t.Fatal("kendaraan dengan kursi anak harus memenuhi permintaan kursi anak")
	}
	if !RideVehicleSatisfiesAccessibility(vehicle, nil) {
		t.Fatal("permintaan kosong harus selalu terpenuhi")
	}
	if RideVehicleSatisfiesAccessibility(vehicle, []string{RideAccessibilityServiceAnimal}) {
		t.Fatal("kendaraan tanpa izin hewan pendamping tidak boleh dianggap memenuhi")
	}
	if RideVehicleSatisfiesAccessibility(nil, []string{RideAccessibilityWheelchairRamp}) {
		t.Fatal("kendaraan tanpa atribut tidak boleh memenuhi permintaan apa pun")
	}
}

// Atribut kendaraan menolak fitur aksesibilitas yang tidak dikenal, sehingga
// katalog tidak menyimpan nilai yang tidak bisa dicocokkan.
func TestRideVehicleAttributesRejectUnknownAccessibilityFeature(t *testing.T) {
	attrs := RideVehicleAttributes{
		VehicleType:   RideVehicleCar,
		Powertrain:    RidePowertrainICE,
		Accessibility: []string{"rampa_magis"},
	}
	if err := attrs.Validate(); err == nil {
		t.Fatal("atribut kendaraan menerima fitur aksesibilitas tak dikenal")
	}
}

// Sepeda motor tidak boleh mengklaim aksesibilitas kursi roda: itu kendaraan
// yang tidak mungkin memenuhinya, dan menerimanya akan membuat penumpang
// memesan kendaraan yang tidak bisa menampungnya.
func TestRideVehicleMotorRejectsWheelchairAccess(t *testing.T) {
	attrs := RideVehicleAttributes{
		VehicleType:   RideVehicleMotor,
		Powertrain:    RidePowertrainICE,
		Accessibility: []string{RideAccessibilityWheelchairRamp},
	}
	if err := attrs.Validate(); err == nil {
		t.Fatal("motor menerima atribut aksesibilitas kursi roda")
	}
}
