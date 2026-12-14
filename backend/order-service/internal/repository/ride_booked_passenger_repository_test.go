package repository

import (
	"context"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"tembus/order-service/internal/domain"
)

// F6: penyimpanan data penumpang ride.
//
// Test di berkas ini menjaga tiga hal yang membuat fitur ini aman, dan ketiganya
// mudah rusak tanpa disadari:
//
//  1. replay tidak membuat baris kedua (ON CONFLICT pada order_id);
//  2. jalur 'self' tidak pernah menyimpan nama/telepon pihak lain;
//  3. penyimpanan menolak data yang tidak bisa dipertanggungjawabkan (hubungan
//     asing, persetujuan hilang) walau pemanggil lupa memvalidasi.

func validBookedPassenger() domain.RideBookedPassenger {
	return domain.RideBookedPassenger{
		OrderID:        "11111111-1111-4111-8111-111111111111",
		BookedByID:     "22222222-2222-4222-8222-222222222222",
		Relationship:   domain.RidePassengerFamily,
		PassengerName:  "Siti Rahma",
		PassengerPhone: "081234567890",
		ConsentGiven:   true,
	}
}

// Replay permintaan yang sama harus menimpa baris yang sama. Kalau insert biasa
// yang dipakai, replay akan gagal karena primary key, atau — lebih buruk, kalau
// kuncinya bukan order_id — membuat dua penumpang untuk satu order dan driver
// tidak tahu mana yang benar.
func TestSaveRideBookedPassengerIsIdempotentOnOrderID(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta("ON CONFLICT (order_id) DO UPDATE")).
		WithArgs(
			"11111111-1111-4111-8111-111111111111",
			"22222222-2222-4222-8222-222222222222",
			nil, // passenger_id kosong dikirim sebagai NULL
			string(domain.RidePassengerFamily),
			"Siti Rahma",
			"081234567890",
			true,
		).
		WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewRideBookedPassengerRepository(db)
	if err := repo.SaveRideBookedPassenger(context.Background(), validBookedPassenger()); err != nil {
		t.Fatalf("simpan data penumpang sah gagal: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ekspektasi query tidak terpenuhi: %v", err)
	}
}

// Jalur 'self' tidak mengumpulkan data pihak lain. Menyimpan nama/telepon di
// jalur itu berarti menyalin data pemesan ke tabel yang justru dibuat untuk
// membatasi data pihak ketiga.
func TestSaveRideBookedPassengerRefusesPassengerDataOnSelf(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideBookedPassengerRepository(db)
	p := validBookedPassenger()
	p.Relationship = domain.RidePassengerSelf
	p.PassengerName = "Pemesan Sendiri"
	p.PassengerPhone = "081234567890"

	if err := repo.SaveRideBookedPassenger(context.Background(), p); err == nil {
		t.Fatal("data penumpang pada jalur 'self' diterima, mau ditolak")
	}
	// Tidak boleh ada query sama sekali: penolakan terjadi sebelum menyentuh DB.
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("query dijalankan padahal input ditolak: %v", err)
	}
}

func TestSaveRideBookedPassengerRefusesInvalidRows(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(p *domain.RideBookedPassenger)
	}{
		{"tanpa order", func(p *domain.RideBookedPassenger) { p.OrderID = "" }},
		{"tanpa pemesan", func(p *domain.RideBookedPassenger) { p.BookedByID = "" }},
		{"hubungan asing", func(p *domain.RideBookedPassenger) {
			p.Relationship = domain.RidePassengerRelationship("tetangga")
		}},
		{"tanpa nama", func(p *domain.RideBookedPassenger) { p.PassengerName = "" }},
		{"tanpa persetujuan", func(p *domain.RideBookedPassenger) { p.ConsentGiven = false }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("open sqlmock: %v", err)
			}
			defer db.Close()

			p := validBookedPassenger()
			tc.mutate(&p)

			repo := NewRideBookedPassengerRepository(db)
			if err := repo.SaveRideBookedPassenger(context.Background(), p); err == nil {
				t.Fatalf("%s diterima, mau ditolak", tc.name)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("query dijalankan padahal input ditolak: %v", err)
			}
		})
	}
}

// Order tanpa baris penumpang adalah keadaan NORMAL (jalur self, atau order lama
// sebelum fitur ini ada). Ia harus menghasilkan (nil, nil), bukan error, supaya
// pemanggil tidak memperlakukan ketiadaan sebagai kegagalan.
func TestGetRideBookedPassengerReturnsNilWhenAbsent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_booked_passengers")).
		WithArgs("11111111-1111-4111-8111-111111111111").
		WillReturnRows(sqlmock.NewRows([]string{
			"order_id", "booked_by_id", "passenger_id", "relationship",
			"passenger_name", "passenger_phone", "consent_given", "consent_at",
		}))

	repo := NewRideBookedPassengerRepository(db)
	got, err := repo.GetRideBookedPassenger(context.Background(), "11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("order tanpa data penumpang dianggap error: %v", err)
	}
	if got != nil {
		t.Fatalf("mau nil, dapat %+v", got)
	}
}

func TestGetRideBookedPassengerReadsStoredDetails(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectQuery(regexp.QuoteMeta("FROM ride_booked_passengers")).
		WithArgs("11111111-1111-4111-8111-111111111111").
		WillReturnRows(sqlmock.NewRows([]string{
			"order_id", "booked_by_id", "passenger_id", "relationship",
			"passenger_name", "passenger_phone", "consent_given", "consent_at",
		}).AddRow(
			"11111111-1111-4111-8111-111111111111",
			"22222222-2222-4222-8222-222222222222",
			"",
			"family",
			"Siti Rahma",
			"081234567890",
			true,
			nil,
		))

	repo := NewRideBookedPassengerRepository(db)
	got, err := repo.GetRideBookedPassenger(context.Background(), "11111111-1111-4111-8111-111111111111")
	if err != nil {
		t.Fatalf("baca data penumpang gagal: %v", err)
	}
	if got == nil || got.PassengerName != "Siti Rahma" || got.PassengerPhone != "081234567890" {
		t.Fatalf("data penumpang tidak terbaca benar: %+v", got)
	}
	if got.Relationship != domain.RidePassengerFamily {
		t.Fatalf("hubungan = %q, mau family", got.Relationship)
	}
}

// Pembersihan nomor telepon adalah inti keputusan bentuk tabel: nomor hilang,
// riwayat perjalanan tetap ada.
func TestPurgeRideBookedPassengerPhoneOnlyClearsPhone(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	mock.ExpectExec(regexp.QuoteMeta("SET passenger_phone = NULL")).
		WithArgs("11111111-1111-4111-8111-111111111111").
		WillReturnResult(sqlmock.NewResult(0, 1))

	repo := NewRideBookedPassengerRepository(db)
	if err := repo.PurgeRideBookedPassengerPhone(context.Background(), "11111111-1111-4111-8111-111111111111"); err != nil {
		t.Fatalf("bersihkan nomor gagal: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("ekspektasi query tidak terpenuhi: %v", err)
	}
}

func TestRideBookedPassengerRejectsMalformedOrderID(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("open sqlmock: %v", err)
	}
	defer db.Close()

	repo := NewRideBookedPassengerRepository(db)
	if _, err := repo.GetRideBookedPassenger(context.Background(), "bukan-uuid"); err == nil {
		t.Fatal("order id tidak sah diterima, mau ditolak")
	}
}
