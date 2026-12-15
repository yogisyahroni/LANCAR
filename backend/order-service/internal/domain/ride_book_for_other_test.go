package domain

import (
	"errors"
	"testing"
)

// F6: memesan ride untuk orang lain. Yang diuji di sini adalah batas yang
// membuat fitur ini aman: pemesan tetap bisa memesan untuk dirinya seperti
// sekarang, penumpang lain wajib punya identitas yang dapat ditemui driver, dan
// data penumpang tidak dibagikan lebih lama dari yang diperlukan.

func validBookForOther() RideBookForOtherInput {
	return RideBookForOtherInput{
		Relationship:     RidePassengerFamily,
		PassengerName:    "Siti Rahma",
		PassengerPhone:   "081234567890",
		BookedByID:       "booker-1",
		PassengerID:      "",
		PassengerConsent: true,
	}
}

func TestRideBookForOtherAcceptsFamilyWithConsent(t *testing.T) {
	got, err := ValidateRideBookForOther(validBookForOther())
	if err != nil {
		t.Fatalf("pesanan sah ditolak: %v", err)
	}
	if got.Relationship != RidePassengerFamily {
		t.Fatalf("hubungan = %q, mau family", got.Relationship)
	}
	if got.Name != "Siti Rahma" {
		t.Fatalf("nama = %q", got.Name)
	}
	if got.Phone != "081234567890" {
		t.Fatalf("telepon = %q", got.Phone)
	}
}

// Jalur lama harus benar-benar tidak berubah: pemesan adalah penumpang, tidak
// ada data pihak lain yang dikumpulkan, dan tidak ada persetujuan yang diminta
// karena tidak ada data siapa pun untuk dibagikan.
func TestRideBookForOtherSelfRequiresNoPassengerData(t *testing.T) {
	got, err := ValidateRideBookForOther(RideBookForOtherInput{
		Relationship: RidePassengerSelf,
		BookedByID:   "booker-1",
		PassengerID:  "booker-1",
	})
	if err != nil {
		t.Fatalf("pesanan untuk diri sendiri ditolak: %v", err)
	}
	if got.Name != "" || got.Phone != "" {
		t.Fatalf("jalur self mengumpulkan data penumpang: %+v", got)
	}
	if got.Relationship != RidePassengerSelf {
		t.Fatalf("hubungan = %q, mau self", got.Relationship)
	}
}

func TestRideBookForOtherSelfCannotPointAtAnotherAccount(t *testing.T) {
	in := RideBookForOtherInput{
		Relationship: RidePassengerSelf,
		BookedByID:   "booker-1",
		PassengerID:  "someone-else",
	}
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("'self' menunjuk akun lain diterima: %v", err)
	}
}

func TestRideBookForOtherRequiresName(t *testing.T) {
	// Tanpa nama, driver hanya bisa menebak siapa yang harus ditemui di titik
	// jemput — dan bertanya ke orang yang salah di jalan adalah risiko nyata.
	for _, name := range []string{"", "   "} {
		in := validBookForOther()
		in.PassengerName = name
		if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
			t.Fatalf("nama %q diterima, mau ditolak", name)
		}
	}
}

func TestRideBookForOtherRequiresPhone(t *testing.T) {
	in := validBookForOther()
	in.PassengerPhone = ""
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("telepon kosong diterima: %v", err)
	}
}

func TestRideBookForOtherNormalisesPhoneSeparators(t *testing.T) {
	// Klien berbeda menulis nomor dengan cara berbeda. Nomor yang tidak seragam
	// akan menggagalkan perbandingan saat driver mencoba menghubungi penumpang.
	cases := []struct {
		raw  string
		want string
	}{
		{"081234567890", "081234567890"},
		{"0812-3456-7890", "081234567890"},
		{"0812 3456 7890", "081234567890"},
		{"(0812) 3456-7890", "081234567890"},
		{"+6281234567890", "+6281234567890"},
		{"+62 812 3456 7890", "+6281234567890"},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			in := validBookForOther()
			in.PassengerPhone = tc.raw
			got, err := ValidateRideBookForOther(in)
			if err != nil {
				t.Fatalf("nomor %q ditolak: %v", tc.raw, err)
			}
			if got.Phone != tc.want {
				t.Fatalf("normalisasi %q = %q, mau %q", tc.raw, got.Phone, tc.want)
			}
		})
	}
}

func TestRideBookForOtherRefusesUnusablePhone(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"terlalu pendek", "0812"},
		{"terlalu panjang", "0812345678901234567890"},
		{"memuat huruf", "0812abc7890"},
		{"tanda plus di tengah", "0812+34567890"},
		{"tanpa awalan 0 atau +62", "81234567890"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validBookForOther()
			in.PassengerPhone = tc.raw
			if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
				t.Fatalf("nomor %q diterima, mau ditolak", tc.raw)
			}
		})
	}
}

func TestRideBookForOtherRequiresPassengerConsent(t *testing.T) {
	// Penumpang tidak membuka aplikasi. Pemesan satu-satunya yang bisa memastikan
	// penumpang tahu namanya akan dilihat driver.
	in := validBookForOther()
	in.PassengerConsent = false
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("tanpa persetujuan diterima: %v", err)
	}
}

func TestRideBookForOtherRefusesUnknownRelationship(t *testing.T) {
	cases := []RidePassengerRelationship{"", "tetangga", "SELF", "family "}
	for _, r := range cases {
		in := validBookForOther()
		in.Relationship = r
		if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
			t.Fatalf("hubungan %q diterima, mau ditolak", r)
		}
	}
}

func TestRideBookForOtherRefusesContradictoryIdentity(t *testing.T) {
	// Menyatakan penumpang adalah orang lain, tetapi menunjuk akun pemesan
	// sendiri: salah satunya pasti keliru, dan menebak yang mana berarti memilih
	// pihak yang dirugikan.
	in := validBookForOther()
	in.PassengerID = in.BookedByID
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("identitas bertentangan diterima: %v", err)
	}
}

func TestRideBookForOtherRequiresBooker(t *testing.T) {
	in := validBookForOther()
	in.BookedByID = ""
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("tanpa pemesan diterima: %v", err)
	}
}

func TestRideBookForOtherRefusesAbsurdNameLength(t *testing.T) {
	in := validBookForOther()
	in.PassengerName = string(make([]rune, maxPassengerNameRunes+1))
	if _, err := ValidateRideBookForOther(in); !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("nama kepanjangan diterima: %v", err)
	}
}

// Data penumpang hanya boleh sampai ke driver saat ada driver yang ditugaskan
// DAN perjalanan masih berjalan.
func TestPassengerDetailsForDriverIsScopedToTheTrip(t *testing.T) {
	details := RidePassengerDetails{
		Relationship: RidePassengerFamily,
		Name:         "Siti Rahma",
		Phone:        "081234567890",
	}

	cases := []struct {
		name           string
		driverAssigned bool
		tripActive     bool
		wantFull       bool
		reason         string
	}{
		{"belum ada driver", false, false, false, "membagikan lebih awal berarti data berpindah ke pihak yang belum tentu menjemput"},
		{"driver ada, perjalanan belum jalan", true, false, false, "akses belum perlu"},
		{"driver ada, perjalanan berjalan", true, true, true, "satu-satunya kondisi yang memerlukan data"},
		{"perjalanan selesai", true, false, false, "kegunaannya habis; menyimpan lebih lama menambah risiko"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := PassengerDetailsForDriver(details, tc.driverAssigned, tc.tripActive)
			if tc.wantFull {
				if got.Name != details.Name {
					t.Fatalf("nama tidak diteruskan padahal seharusnya: %+v", got)
				}
				// Nama boleh; nomor TIDAK, bahkan pada kondisi paling permisif.
				if got.Phone != "" {
					t.Fatalf("nomor penumpang ikut ke driver: %+v", got)
				}
				return
			}
			if got.Name != "" || got.Phone != "" {
				t.Fatalf("data pribadi penumpang bocor (%s): %+v", tc.reason, got)
			}
			if got.Relationship != details.Relationship {
				t.Fatalf("hubungan hilang padahal bukan data sensitif: %+v", got)
			}
		})
	}
}

// Keputusan pemilik 2026-12-15: driver dan penumpang hanya boleh berhubungan
// lewat chat in-app dan telepon in-app. Nomor pribadi tidak boleh sampai ke
// device driver dalam keadaan apa pun, karena aplikasi yang tidak pernah menerima
// nomor tidak bisa salah memakainya.
func TestPassengerPhoneNeverReachesTheDriver(t *testing.T) {
	details := RidePassengerDetails{
		Relationship: RidePassengerFriend,
		Name:         "Budi",
		Phone:        "081298765432",
		PassengerID:  "11111111-1111-4111-8111-111111111111",
	}

	// Sapuan seluruh kombinasi keadaan: tidak ada satu pun yang boleh membawa
	// nomor. Ini lebih kuat daripada memeriksa satu kondisi yang dianggap penting.
	for _, driverAssigned := range []bool{false, true} {
		for _, tripActive := range []bool{false, true} {
			got := PassengerDetailsForDriver(details, driverAssigned, tripActive)
			if got.Phone != "" {
				t.Fatalf("nomor bocor ke driver (driverAssigned=%t tripActive=%t): %+v",
					driverAssigned, tripActive, got)
			}
		}
	}
}
