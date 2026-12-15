package domain

import (
	"errors"
	"fmt"
	"strings"
)

// F1: rating dua arah, driver menilai penumpang.
//
// Sampai sekarang hanya ada satu arah. Customer menilai driver lewat
// orders.courier_rating, dan itu satu kolom yang memang milik customer. Menaruh
// rating driver di kolom yang sama akan menimpa rating customer, jadi arah balik
// butuh penyimpanan sendiri: satu kejadian tidak boleh mengubah catatan pihak
// lain.
//
// Berkas ini hanya memuat aturannya, bukan penyimpanannya. Aturan dan penyimpanan
// dipisah karena aturannya yang perlu diuji di batas (siapa boleh menilai siapa,
// kapan, berapa kali) dan itu keputusan yang tidak boleh bergantung pada tabel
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

// RidePassengerRatingTag adalah alasan singkat di balik rating driver ke
// penumpang. Himpunannya tertutup supaya label yang dipakai untuk menandai
// tinjauan tidak menjadi teks bebas: teks bebas tidak bisa dihitung, tidak bisa
// diterjemahkan, dan cepat berubah menjadi tempat menuliskan keluhan panjang
// yang seharusnya masuk jalur banding.
type RidePassengerRatingTag string

const (
	RidePassengerTagLateAtPickup  RidePassengerRatingTag = "late_at_pickup"
	RidePassengerTagRude          RidePassengerRatingTag = "rude"
	RidePassengerTagSafetyConcern RidePassengerRatingTag = "safety_concern"
	RidePassengerTagUnclean       RidePassengerRatingTag = "unclean"
	RidePassengerTagNoShowRisk    RidePassengerRatingTag = "no_show_risk"
)

// ridePassengerRatingTags adalah satu-satunya sumber kebenaran himpunan tag.
var ridePassengerRatingTags = map[RidePassengerRatingTag]struct{}{
	RidePassengerTagLateAtPickup:  {},
	RidePassengerTagRude:          {},
	RidePassengerTagSafetyConcern: {},
	RidePassengerTagUnclean:       {},
	RidePassengerTagNoShowRisk:    {},
}

const (
	// MinRideRatingCommentRunes dan MaxRideRatingCommentRunes membatasi komentar
	// rating. Batas bawah mengikuti pola MinRideAbuseReviewNoteRunes: komentar
	// yang lebih pendek dari itu tidak memberi tahu apa pun yang tidak sudah
	// dikatakan bintang dan tag.
	MinRideRatingCommentRunes = 10
	MaxRideRatingCommentRunes = 500
)

// IsLowPassengerRating menandai rating yang memicu tinjauan. Ambang 2 dipilih
// karena bintang 1-2 berarti pengalaman yang tidak boleh diulang; bintang 3
// masih bisa berarti "biasa saja".
//
// Nilai di luar 1..5 tidak mungkin tersimpan (CHECK di DB dan ValidateRideRating
// menolaknya), jadi fungsi ini tidak mengembalikan error: nilai apa pun yang
// tidak sah cenderung ke arah ditinjau, bukan ke arah diabaikan.
func IsLowPassengerRating(score float64) bool {
	return score <= 2
}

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
	// Tags hanya berlaku untuk arah driver ke penumpang. Arah customer ke
	// driver sudah punya jalur sendiri dan tidak memakai label ini.
	Tags []RidePassengerRatingTag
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
	Tags    []RidePassengerRatingTag
}

// ValidateRideRating memutuskan apakah sebuah penilaian boleh dicatat.
//
// Urutan pemeriksaan disengaja: identitas dulu, baru status, baru nilai. Kalau
// nilai diperiksa lebih dulu, orang yang tidak berhak menilai tetap mendapat
// pesan tentang rentang bintang, dan itu membocorkan bahwa endpoint-nya hidup.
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
		// baru, dan bagi driver itu berarti penumpang bisa "memperbaiki" diri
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
	// Komentar boleh kosong: bintang dan tag sudah cukup untuk penilaian normal.
	// Kalau diisi, isinya harus cukup panjang untuk menjelaskan sesuatu.
	comment := strings.TrimSpace(in.Comment)
	if comment != "" {
		runes := len([]rune(comment))
		if runes < MinRideRatingCommentRunes || runes > MaxRideRatingCommentRunes {
			return RideRating{}, fmt.Errorf("%w: komentar harus %d-%d karakter, diterima %d",
				ErrRideRatingInvalidInput, MinRideRatingCommentRunes, MaxRideRatingCommentRunes, runes)
		}
	}
	tags, err := validatePassengerRatingTags(in.Direction.Ratee, in.Tags)
	if err != nil {
		return RideRating{}, err
	}

	return RideRating{
		Rater:   in.Direction.Rater,
		Ratee:   in.Direction.Ratee,
		OrderID: in.Direction.OrderID,
		RaterID: in.Direction.RaterID,
		RateeID: in.Direction.RateeID,
		Rating:  in.Rating,
		Comment: comment,
		Tags:    tags,
	}, nil
}

// validatePassengerRatingTags memeriksa label terhadap himpunan tertutup.
// Duplikat dibuang karena tag adalah himpunan: mengirim "rude" dua kali tidak
// membuat keluhan dua kali lebih berat, dan menyimpannya dua kali hanya membuat
// hitungan label di laporan membingungkan.
func validatePassengerRatingTags(ratee RideRaterRole, tags []RidePassengerRatingTag) ([]RidePassengerRatingTag, error) {
	if len(tags) == 0 {
		return nil, nil
	}
	if ratee != RideRaterCustomer {
		return nil, fmt.Errorf("%w: tag hanya untuk penilaian driver ke penumpang", ErrRideRatingInvalidInput)
	}
	seen := make(map[RidePassengerRatingTag]struct{}, len(tags))
	out := make([]RidePassengerRatingTag, 0, len(tags))
	for _, tag := range tags {
		if _, ok := ridePassengerRatingTags[tag]; !ok {
			return nil, fmt.Errorf("%w: tag %q tidak dikenal", ErrRideRatingInvalidInput, tag)
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out, nil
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
// hitungan nol, sama seperti courier_profiles.avg_rating yang sudah dipakai,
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
