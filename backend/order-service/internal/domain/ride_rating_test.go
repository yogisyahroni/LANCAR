package domain

import (
	"errors"
	"testing"
)

// F1: rating dua arah. Yang diuji di sini adalah aturan yang menjaga agar satu
// penilaian tidak bisa menimpa penilaian lain, tidak bisa dikirim dua kali, dan
// tidak bisa diberikan oleh pihak yang tidak berhak.

func validDriverToCustomer() RideRatingInput {
	return RideRatingInput{
		Direction: RideRatingDirection{
			Rater:   RideRaterDriver,
			Ratee:   RideRaterCustomer,
			OrderID: "order-1",
			RaterID: "driver-1",
			RateeID: "customer-1",
		},
		Rating:         4,
		Comment:        "penumpang tepat waktu",
		OrderCompleted: true,
	}
}

func TestValidateRideRatingAcceptsDriverRatingCustomer(t *testing.T) {
	got, err := ValidateRideRating(validDriverToCustomer())
	if err != nil {
		t.Fatalf("penilaian sah ditolak: %v", err)
	}
	if got.Rater != RideRaterDriver || got.Ratee != RideRaterCustomer {
		t.Fatalf("arah tersimpan %s->%s, mau driver->customer", got.Rater, got.Ratee)
	}
	if got.OrderID != "order-1" || got.RaterID != "driver-1" || got.RateeID != "customer-1" {
		t.Fatalf("identitas penilaian tidak lengkap: %+v", got)
	}
	if got.Rating != 4 {
		t.Fatalf("rating = %v, mau 4", got.Rating)
	}
}

// Arah pelanggan menilai driver tetap harus sah, karena F1 menambah arah balik —
// bukan menggantikan arah yang sudah berjalan.
func TestValidateRideRatingKeepsTheCustomerDirection(t *testing.T) {
	in := validDriverToCustomer()
	in.Direction.Rater = RideRaterCustomer
	in.Direction.Ratee = RideRaterDriver
	in.Direction.RaterID = "customer-1"
	in.Direction.RateeID = "driver-1"

	if _, err := ValidateRideRating(in); err != nil {
		t.Fatalf("arah customer->driver ditolak: %v", err)
	}
}

func TestValidateRideRatingRejectsUnknownDirection(t *testing.T) {
	// Pasangan bebas seperti customer menilai customer tidak punya arti, tetapi
	// akan lolos semua pemeriksaan lain kalau arah tidak divalidasi.
	cases := []struct {
		name  string
		rater RideRaterRole
		ratee RideRaterRole
	}{
		{"customer menilai customer", RideRaterCustomer, RideRaterCustomer},
		{"driver menilai driver", RideRaterDriver, RideRaterDriver},
		{"customer menilai merchant", RideRaterCustomer, "merchant"},
		{"rater kosong", "", RideRaterDriver},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validDriverToCustomer()
			in.Direction.Rater = tc.rater
			in.Direction.Ratee = tc.ratee
			if _, err := ValidateRideRating(in); !errors.Is(err, ErrRideRatingInvalidInput) {
				t.Fatalf("arah %q->%q diterima, mau ditolak (err=%v)", tc.rater, tc.ratee, err)
			}
		})
	}
}

func TestValidateRideRatingRefusesSelfRating(t *testing.T) {
	// Menilai diri sendiri adalah cara termurah menaikkan skor sendiri.
	in := validDriverToCustomer()
	in.Direction.RateeID = in.Direction.RaterID
	if _, err := ValidateRideRating(in); !errors.Is(err, ErrRideRatingInvalidInput) {
		t.Fatalf("menilai diri sendiri diterima: %v", err)
	}
}

func TestValidateRideRatingRequiresCompletedTrip(t *testing.T) {
	// Menilai perjalanan yang belum selesai berarti menilai sesuatu yang belum
	// terjadi, dan membuka jalan menekan penumpang saat perjalanan masih jalan.
	in := validDriverToCustomer()
	in.OrderCompleted = false
	if _, err := ValidateRideRating(in); !errors.Is(err, ErrRideRatingInvalidInput) {
		t.Fatalf("perjalanan belum selesai diterima: %v", err)
	}
}

func TestValidateRideRatingRefusesSecondRatingInSameDirection(t *testing.T) {
	in := validDriverToCustomer()
	in.AlreadyRated = true
	if _, err := ValidateRideRating(in); !errors.Is(err, ErrRideRatingInvalidInput) {
		t.Fatalf("penilaian kedua pada arah yang sama diterima: %v", err)
	}
}

// Dua arah adalah dua penilaian yang berbeda: driver sudah menilai bukan berarti
// customer kehilangan hak menilai. Idempotensi berlaku per arah, bukan per order.
func TestValidateRideRatingIsIdempotentPerDirectionNotPerOrder(t *testing.T) {
	driver := validDriverToCustomer()
	driver.AlreadyRated = true
	if _, err := ValidateRideRating(driver); err == nil {
		t.Fatal("driver menilai dua kali diterima")
	}

	customer := validDriverToCustomer()
	customer.Direction.Rater = RideRaterCustomer
	customer.Direction.Ratee = RideRaterDriver
	customer.Direction.RaterID = "customer-1"
	customer.Direction.RateeID = "driver-1"
	customer.AlreadyRated = false
	if _, err := ValidateRideRating(customer); err != nil {
		t.Fatalf("customer kehilangan hak menilai karena driver sudah menilai: %v", err)
	}
}

func TestValidateRideRatingEnforcesStarRange(t *testing.T) {
	cases := []struct {
		name    string
		rating  float64
		wantErr bool
	}{
		{"nol", 0, true},
		{"di bawah minimum", 0.5, true},
		{"minimum sah", 1, false},
		{"tengah", 3, false},
		{"maksimum sah", 5, false},
		{"di atas maksimum", 5.5, true},
		{"setengah bintang", 3.5, true},
		{"negatif", -1, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := validDriverToCustomer()
			in.Rating = tc.rating
			_, err := ValidateRideRating(in)
			if tc.wantErr && err == nil {
				t.Fatalf("rating %v diterima, mau ditolak", tc.rating)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("rating %v ditolak: %v", tc.rating, err)
			}
		})
	}
}

func TestApplyRideRatingFirstRatingReplacesInitialAverage(t *testing.T) {
	// Nilai awal pihak yang belum pernah dinilai adalah 5,0 dengan hitungan nol.
	// Penilaian pertama harus MENGGANTIKAN nilai itu, bukan mencampurnya menjadi
	// (5+4)/2 — kesalahan yang membuat penilaian buruk pertama tidak berefek.
	rating, err := ValidateRideRating(validDriverToCustomer())
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	summary, err := ApplyRideRating(RideRatingSummary{
		Ratee:   RideRaterCustomer,
		Average: 5.0,
		Count:   0,
	}, rating)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if summary.Average != 4 {
		t.Fatalf("rata-rata pertama = %v, mau 4 (bukan campuran dengan nilai awal 5)", summary.Average)
	}
	if summary.Count != 1 {
		t.Fatalf("count = %d, mau 1", summary.Count)
	}
}

func TestApplyRideRatingAveragesSubsequentRatings(t *testing.T) {
	rating, err := ValidateRideRating(validDriverToCustomer())
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	// Dua penilaian sebelumnya dengan rata-rata 4, ditambah satu bintang 1.
	summary, err := ApplyRideRating(RideRatingSummary{
		Ratee:   RideRaterCustomer,
		Average: 4,
		Count:   2,
	}, rating)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	want := (4.0*2 + 4) / 3
	if summary.Average != want {
		t.Fatalf("rata-rata = %v, mau %v", summary.Average, want)
	}
	if summary.Count != 3 {
		t.Fatalf("count = %d, mau 3", summary.Count)
	}
}

func TestApplyRideRatingRefusesMismatchedRatee(t *testing.T) {
	// Menambahkan penilaian customer ke agregat driver akan mencampur dua arah
	// yang seharusnya terpisah.
	rating := RideRating{Rater: RideRaterDriver, Ratee: RideRaterCustomer, OrderID: "o", RaterID: "d", RateeID: "c", Rating: 4}
	if _, err := ApplyRideRating(RideRatingSummary{Ratee: RideRaterDriver}, rating); !errors.Is(err, ErrRideRatingInvalidInput) {
		t.Fatalf("agregat driver menerima rating untuk customer: %v", err)
	}
}

func TestApplyRideRatingRecordsTheDirection(t *testing.T) {
	// "Rating 4,8" tanpa keterangan arah tidak bisa dijawab "dinilai oleh siapa".
	rating := RideRating{Rater: RideRaterDriver, Ratee: RideRaterCustomer, OrderID: "o", RaterID: "d", RateeID: "c", Rating: 5}
	summary, err := ApplyRideRating(RideRatingSummary{Ratee: RideRaterCustomer}, rating)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	if summary.RatedByDir != RideRaterDriver {
		t.Fatalf("arah = %q, mau driver", summary.RatedByDir)
	}
}
