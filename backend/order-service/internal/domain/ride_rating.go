package domain

import (
	"errors"
	"fmt"
)

// F1: rating dua arah — driver menilai penumpang.
//
// Sampai sekarang hanya ada satu arah. Customer menilai driver lewat
// orders.courier_rating, dan itu satu kolom yang memang milik customer. Menaruh
// rating driver di kolom yang sama akan menimpa rating customer, jadi arah balik
// butuh penyimpanan sendiri: satu kejadian tidak boleh mengubah catatan pihak
// lain.
//
// Berkas ini hanya memuat aturannya, bukan penyimpanannya. Aturan dan penyimpanan
// dipisah karena aturannya yang perlu diuji di batas — siapa boleh menilai siapa,
// kapan, berapa kali — dan itu keputusan yang tidak boleh bergantung pada tabel
// mana yang akhirnya dipakai.
//
// Alasan fiturnya penting: tanpa arah balik, satu-satunya pihak yang punya jejak
// adalah penumpang. Driver yang berulang kali menerima penumpang bermasalah tidak
// punya cara membangun dasar untuk menolak, dan platform tidak punya data untuk
// membedakan driver yang sering mengeluh dari penumpang yang memang bermasalah.

var ErrRideRatingInvalidInput = errors.New("invalid ride rating input")

// RideRaterRole adalah pihak yang memberi penilaian.
type RideRaterRole string

const (
	// RideRaterCustomer menilai driver. Arah ini sudah berjalan lewat
	// orders.courier_rating.
	RideRaterCustomer RideRaterRole = "customer"
	// RideRaterDriver menilai penumpang. Arah ini yang ditambahkan F1.
	RideRaterDriver RideRaterRole = "driver"
)

// RideRatingDirection menjelaskan siapa menilai siapa, sehingga satu fungsi tidak
// bisa dipakai untuk arah yang salah hanya karena parameternya mirip.
type RideRatingDirection struct {
	Rater   RideRaterRole
	Ratee   RideRaterRole
	OrderID string
	// RaterID dan RateeID adalah pemilik sebenarnya dari kedua belah pihak.
	RaterID string
	RateeID string
}

// RideRatingInput adalah masukan satu penilaian.
type RideRatingInput struct {
	Direction RideRatingDirection
	// Rating adalah bintang 1..5. Setengah bintang tidak diterima, karena
	// agregatnya dihitung sebagai rata-rata dan menerima pecahan membuat ambang
	// tidak lagi dapat dijelaskan ke pengguna.
	Rating  float64
	Comment string
	// OrderCompleted menandakan perjalanan sudah selesai.
	OrderCompleted bool
	// AlreadyRated menandakan arah ini sudah pernah dinilai untuk order tersebut.
	AlreadyRated bool
}

// RideRating adalah penilaian yang sudah lolos aturan dan siap disimpan.
type RideRating struct {
	Rater   RideRaterRole
	Ratee   RideRaterRole
	OrderID string
	RaterID string
	RateeID string
	// Rating disimpan sebagai nilai yang sudah dipotong ke rentang sah.
	Rating  float64
	Comment string
}

// ValidateRideRating memutuskan apakah sebuah penilaian boleh dicatat.
//
// Urutan pemeriksaan disengaja: identitas dulu, baru status, baru nilai. Kalau
// nilai diperiksa lebih dulu, orang yang tidak berhak menilai tetap mendapat
// pesan tentang rentang bintang — dan itu membocorkan bahwa endpoint-nya hidup.
func ValidateRideRating(in RideRatingInput) (RideRating, error) {
	if err := validateRatingDirection(in.Direction); err != nil {
		return RideRating{}, err
	}
	if !in.OrderCompleted {
		// Menilai perjalanan yang belum selesai berarti menilai sesuatu yang
		// belum terjadi. Untuk driver ini juga mencegah taktik menekan penumpang
		// dengan ancaman rating buruk saat perjalanan masih berjalan.
		return RideRating{}, fmt.Errorf("%w: penilaian hanya untuk perjalanan yang sudah selesai", ErrRideRatingInvalidInput)
	}
	if in.AlreadyRated {
		// Satu arah, satu penilaian. Dua penilaian dari pihak yang sama akan
		// menggeser rata-rata hanya dengan mengulang, bukan karena pengalaman
		// baru — dan bagi driver itu berarti penumpang bisa "memperbaiki" diri
		// dengan mengirim ulang.
		return RideRating{}, fmt.Errorf("%w: arah ini sudah dinilai untuk order tersebut", ErrRideRatingInvalidInput)
	}
	if in.Rating < 1 || in.Rating > 5 {
		return RideRating{}, fmt.Errorf("%w: rating harus antara 1 dan 5 bintang, diterima %.2f", ErrRideRatingInvalidInput, in.Rating)
	}
	// Bintang setengah ditolak: agregatnya rata-rata, dan menerima pecahan
	// membuat ambang "penumpang bermasalah" tidak lagi bisa dijelaskan.
	if in.Rating != float64(int(in.Rating)) {
		return RideRating{}, fmt.Errorf("%w: rating harus bilangan bulat, diterima %.2f", ErrRideRatingInvalidInput, in.Rating)
	}

	return RideRating{
		Rater:   in.Direction.Rater,
		Ratee:   in.Direction.Ratee,
		OrderID: in.Direction.OrderID,
		RaterID: in.Direction.RaterID,
		RateeID: in.Direction.RateeID,
		Rating:  in.Rating,
		Comment: in.Comment,
	}, nil
}

func validateRatingDirection(d RideRatingDirection) error {
	if d.OrderID == "" {
		return fmt.Errorf("%w: order wajib diisi", ErrRideRatingInvalidInput)
	}
	// Arah harus salah satu dari dua pasangan yang memang ada. Pasangan bebas
	// akan membuka jalur seperti "customer menilai customer", yang tidak punya
	// arti tetapi akan lolos semua pemeriksaan lain.
	switch {
	case d.Rater == RideRaterCustomer && d.Ratee == RideRaterDriver:
	case d.Rater == RideRaterDriver && d.Ratee == RideRaterCustomer:
	default:
		return fmt.Errorf("%w: arah penilaian tidak dikenal (%s menilai %s)", ErrRideRatingInvalidInput, d.Rater, d.Ratee)
	}
	if d.RaterID == "" || d.RateeID == "" {
		return fmt.Errorf("%w: penilai dan yang dinilai wajib diketahui", ErrRideRatingInvalidInput)
	}
	// Seseorang tidak boleh menilai dirinya sendiri; itu akan membuat agregat
	// tidak bermakna dan menjadi cara termurah menaikkan skor sendiri.
	if d.RaterID == d.RateeID {
		return fmt.Errorf("%w: tidak boleh menilai diri sendiri", ErrRideRatingInvalidInput)
	}
	return nil
}

// RideRatingSummary adalah agregat satu pihak pada satu arah.
//
// Arah ikut disimpan karena rata-rata driver-dinilai-penumpang dan
// penumpang-dinilai-driver tidak boleh tercampur: mencampurnya akan membuat
// "rating 4,8" tidak lagi bisa dijawab "dinilai oleh siapa".
type RideRatingSummary struct {
	Ratee      RideRaterRole
	Average    float64
	Count      int
	RatedByDir RideRaterRole
}

// ApplyRideRating menambahkan satu penilaian ke agregat secara inkremental.
//
// Nilai awal untuk pihak yang belum punya penilaian adalah rata-rata 5,0 dengan
// hitungan nol — sama seperti courier_profiles.avg_rating yang sudah dipakai —
// sehingga penilaian pertama menggantikan nilai awal itu, bukan mencampurnya.
func ApplyRideRating(summary RideRatingSummary, rating RideRating) (RideRatingSummary, error) {
	if rating.Rater == "" || rating.Ratee == "" {
		return RideRatingSummary{}, fmt.Errorf("%w: rating belum divalidasi", ErrRideRatingInvalidInput)
	}
	if summary.Ratee != "" && summary.Ratee != rating.Ratee {
		return RideRatingSummary{}, fmt.Errorf("%w: agregat milik %s tidak bisa diisi rating untuk %s",
			ErrRideRatingInvalidInput, summary.Ratee, rating.Ratee)
	}
	if summary.Count < 0 {
		return RideRatingSummary{}, fmt.Errorf("%w: jumlah penilaian tidak boleh negatif", ErrRideRatingInvalidInput)
	}

	previous := summary.Average
	if summary.Count == 0 {
		previous = 0
	}
	count := summary.Count + 1
	average := (previous*float64(summary.Count) + rating.Rating) / float64(count)

	return RideRatingSummary{
		Ratee:      rating.Ratee,
		Average:    average,
		Count:      count,
		RatedByDir: rating.Rater,
	}, nil
}
