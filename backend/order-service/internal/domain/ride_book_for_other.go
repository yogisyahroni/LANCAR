package domain

import (
	"errors"
	"fmt"
	"strings"
)

// F6: memesan ride untuk orang lain.
//
// Fitur ini terlihat seperti penambahan dua field (nama dan telepon penumpang),
// tetapi risikonya bukan soal field. Ketika pemesan dan penumpang adalah dua
// orang berbeda, tiga hal berubah sekaligus:
//
//  1. KESELAMATAN. Driver berhenti di suatu titik dan menghadapi orang yang
//     tidak ia kenal, atas dasar pesanan orang lain. Driver harus tetap tahu
//     siapa yang akan masuk ke mobilnya, dan penumpang harus tahu bahwa namanya
//     dibagikan ke driver — bukan ditelepon tanpa diberi tahu.
//  2. PERSETUJUAN. Penumpang tidak pernah membuka aplikasi. Membagikan nama
//     dan nomornya ke driver adalah pemrosesan data pribadi orang yang belum
//     tentu setuju. Karena itu yang dibagikan harus seminimal mungkin dan
//     hanya setelah perjalanan benar-benar terjadi.
//  3. TANGGUNG JAWAB. Kalau terjadi pembatalan, kerusakan, atau tindak pidana,
//     harus jelas siapa yang bertanggung jawab: pemesan yang memesan, atau
//     penumpang yang menaiki kendaraan. Tanpa kejelasan itu, keduanya bisa
//     saling melempar.
//
// Berkas ini hanya memuat aturannya, bukan penyimpanan maupun endpoint. Aturan
// yang membuat fitur ini aman atau tidak aman, dan itu harus bisa diuji tanpa
// database.

var ErrRideBookForOtherInvalidInput = errors.New("invalid ride book-for-other input")

// RidePassengerRelationship menjelaskan siapa penumpang bagi pemesan.
//
// Disediakan sebagai daftar tertutup, bukan teks bebas, karena nilainya dipakai
// untuk penilaian risiko: driver melihat "keluarga" atau "rekan kerja" dengan
// arti yang sama setiap kali, bukan 40 ragam ejaan.
type RidePassengerRelationship string

const (
	// RidePassengerSelf berarti tidak ada pihak lain: pemesan adalah penumpang.
	// Ini jalur yang sudah berjalan dan tidak boleh berubah perilakunya.
	RidePassengerSelf      RidePassengerRelationship = "self"
	RidePassengerFamily    RidePassengerRelationship = "family"
	RidePassengerFriend    RidePassengerRelationship = "friend"
	RidePassengerColleague RidePassengerRelationship = "colleague"
	RidePassengerOther     RidePassengerRelationship = "other"
)

// RideBookForOtherInput adalah satu pesanan beserta data penumpangnya.
type RideBookForOtherInput struct {
	Relationship RidePassengerRelationship
	// PassengerName dan PassengerPhone hanya relevan bila pemesan bukan
	// penumpang. Keduanya tidak boleh kosong pada kasus itu, karena driver yang
	// tidak punya nama hanya bisa menebak siapa yang harus ditemui.
	PassengerName  string
	PassengerPhone string
	// BookedByID dan PassengerID adalah identitas akun. PassengerID boleh kosong
	// karena penumpang mungkin tidak punya akun: justru itu inti fiturnya.
	BookedByID  string
	PassengerID string
	// PassengerConsent disetel ketika pemesan menyatakan bahwa penumpang sudah
	// mengetahui data mereka akan dibagikan ke driver.
	PassengerConsent bool
}

// RidePassengerDetails adalah data penumpang yang boleh diteruskan ke driver.
type RidePassengerDetails struct {
	Relationship RidePassengerRelationship
	Name         string
	// Phone disimpan dalam bentuk yang sudah dinormalisasi, dan pemanggil wajib
	// memperlakukannya sebagai data sensitif: jangan dicatat ke log mentah.
	Phone string
	// PassengerID adalah akun penumpang bila pemesan menunjuk akun yang dikenal.
	//
	// Kosong adalah keadaan yang sah: penumpang mungkin tidak punya akun, dan itu
	// memang inti fiturnya. Konsekuensinya hanya satu — notifikasi in-app tidak
	// punya tujuan, dan itu harus dilaporkan apa adanya, bukan dipalsukan
	// sebagai terkirim. Nomor telepon TIDAK boleh dipakai sebagai pengganti:
	// mengirim pesan ke nomor butuh kredensial provider SMS, dan menebak akun
	// dari nomor berarti menyampaikan data perjalanan ke orang yang belum tentu
	// pemiliknya.
	PassengerID string
}

// ValidateRideBookForOther memutuskan apakah pesanan boleh diterima dan data apa
// yang boleh diteruskan ke driver.
//
// Urutan pemeriksaan disengaja: identitas pemesan dulu (tanpa itu tidak ada
// yang bertanggung jawab), lalu bentuk hubungan, lalu kelengkapan data, dan
// terakhir persetujuan. Persetujuan diperiksa terakhir supaya pesan errornya
// tidak menjadi jalan untuk menebak data orang lain.
func ValidateRideBookForOther(in RideBookForOtherInput) (RidePassengerDetails, error) {
	if strings.TrimSpace(in.BookedByID) == "" {
		return RidePassengerDetails{}, fmt.Errorf("%w: pemesan wajib diketahui", ErrRideBookForOtherInvalidInput)
	}

	relationship, err := normalizePassengerRelationship(in.Relationship)
	if err != nil {
		return RidePassengerDetails{}, err
	}

	// Jalur lama: pemesan adalah penumpang. Tidak ada data pihak lain yang perlu
	// dikumpulkan atau dibagikan, dan perilakunya harus tetap seperti sekarang.
	if relationship == RidePassengerSelf {
		if strings.TrimSpace(in.PassengerID) != "" && in.PassengerID != in.BookedByID {
			return RidePassengerDetails{}, fmt.Errorf(
				"%w: hubungan 'self' tidak boleh menunjuk akun penumpang lain", ErrRideBookForOtherInvalidInput)
		}
		return RidePassengerDetails{Relationship: RidePassengerSelf}, nil
	}

	// Memesan untuk akun diri sendiri sambil menyatakan hubungan lain adalah
	// data yang saling bertentangan; salah satunya pasti keliru, dan menebak
	// yang mana akan memilih pihak yang dirugikan.
	if in.PassengerID != "" && in.PassengerID == in.BookedByID {
		return RidePassengerDetails{}, fmt.Errorf(
			"%w: hubungan %q menyatakan pihak lain, tetapi akun penumpang sama dengan pemesan",
			ErrRideBookForOtherInvalidInput, relationship)
	}

	name := strings.TrimSpace(in.PassengerName)
	if name == "" {
		// Tanpa nama, driver hanya bisa menebak siapa yang harus ditemui di
		// titik jemput — dan bertanya ke orang yang salah di jalan adalah risiko
		// nyata, bukan ketidaknyamanan.
		return RidePassengerDetails{}, fmt.Errorf("%w: nama penumpang wajib diisi", ErrRideBookForOtherInvalidInput)
	}
	if len([]rune(name)) > maxPassengerNameRunes {
		return RidePassengerDetails{}, fmt.Errorf("%w: nama penumpang terlalu panjang", ErrRideBookForOtherInvalidInput)
	}

	phone, err := normalizePassengerPhone(in.PassengerPhone)
	if err != nil {
		return RidePassengerDetails{}, err
	}

	if !in.PassengerConsent {
		// Persetujuan bukan formalitas: penumpang tidak membuka aplikasi, jadi
		// pemesanlah satu-satunya yang bisa memastikan penumpang tahu namanya
		// akan dilihat driver.
		return RidePassengerDetails{}, fmt.Errorf(
			"%w: pemesan harus menyatakan bahwa penumpang mengetahui datanya dibagikan ke driver",
			ErrRideBookForOtherInvalidInput)
	}

	return RidePassengerDetails{
		Relationship: relationship,
		Name:         name,
		Phone:        phone,
		PassengerID:  strings.TrimSpace(in.PassengerID),
	}, nil
}

// maxPassengerNameRunes membatasi nama pada 80 karakter. Bukan aturan bisnis,
// melainkan pagar terhadap input yang jelas salah (tempelan teks panjang) yang
// akan diteruskan ke layar driver.
const maxPassengerNameRunes = 80

// minPassengerPhoneDigits dan maxPassengerPhoneDigits mengikuti panjang nomor
// Indonesia: 08xx (10-13 digit) sampai +62 (11-14 digit). Rentangnya longgar
// dengan sengaja, karena menolak nomor sah lebih merugikan daripada menerima
// nomor yang sedikit tidak biasa.
const (
	minPassengerPhoneDigits = 9
	maxPassengerPhoneDigits = 15
)

func normalizePassengerRelationship(r RidePassengerRelationship) (RidePassengerRelationship, error) {
	switch r {
	case RidePassengerSelf, RidePassengerFamily, RidePassengerFriend, RidePassengerColleague, RidePassengerOther:
		return r, nil
	case "":
		// Kosong berarti pemesan belum menjawab. Menebak "self" akan diam-diam
		// menghapus fitur yang sedang dipakai; menebak "other" akan meminta data
		// yang belum tentu ada.
		return "", fmt.Errorf("%w: hubungan pemesan dengan penumpang wajib dipilih", ErrRideBookForOtherInvalidInput)
	default:
		return "", fmt.Errorf("%w: hubungan penumpang %q tidak dikenal", ErrRideBookForOtherInvalidInput, r)
	}
}

// normalizePassengerPhone menerima pemisah yang lazim ditulis orang (spasi,
// tanda hubung, kurung) lalu menyisakan digit beserta awalan + bila ada.
//
// Normalisasi dilakukan di sini, bukan di klien, karena klien berbeda-beda dan
// nomor yang tidak seragam akan menggagalkan perbandingan saat driver mencoba
// menghubungi penumpang.
func normalizePassengerPhone(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("%w: nomor telepon penumpang wajib diisi", ErrRideBookForOtherInvalidInput)
	}

	var b strings.Builder
	digits := 0
	for i, r := range trimmed {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
			digits++
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')' || r == '.':
			// pemisah yang lazim ditulis orang; diabaikan
		default:
			return "", fmt.Errorf("%w: nomor telepon penumpang memuat karakter tidak sah", ErrRideBookForOtherInvalidInput)
		}
	}

	if digits < minPassengerPhoneDigits || digits > maxPassengerPhoneDigits {
		return "", fmt.Errorf("%w: nomor telepon penumpang tidak masuk akal (%d digit)", ErrRideBookForOtherInvalidInput, digits)
	}

	normalized := b.String()
	// Nomor Indonesia tanpa awalan negara harus dimulai dari 0; selain itu
	// kemungkinan besar salah ketik atau nomor luar negeri tanpa awalan.
	if !strings.HasPrefix(normalized, "+") && !strings.HasPrefix(normalized, "0") {
		return "", fmt.Errorf("%w: nomor telepon penumpang harus diawali 0 atau +62", ErrRideBookForOtherInvalidInput)
	}
	return normalized, nil
}

// PassengerDetailsForDriver memutuskan data penumpang apa yang boleh dilihat
// driver, dan kapan.
//
// Ini pemisahan yang penting: validasi di atas menjawab "apakah pesanan boleh
// diterima", sedangkan fungsi ini menjawab "apa yang boleh dibagikan". Tanpa
// pemisahan itu, aturan seperti "jangan kirim nomor sebelum driver ditugaskan"
// akan tercampur ke validasi dan mudah hilang saat validasi diubah.
//
// LARANGAN KONTAK (keputusan pemilik 2026-12-15): nomor telepon penumpang TIDAK
// PERNAH dibagikan ke driver, bahkan ketika perjalanan sedang berjalan.
//
// Alasannya bukan sekadar minimisasi data. Menghubungi nomor pribadi adalah jalur
// yang dilarang; satu-satunya kanal yang sah antara driver dan penumpang adalah
// chat in-app dan telepon in-app. Nomor yang tidak pernah sampai ke device driver
// membuat larangan itu ditegakkan oleh bentuk data, bukan oleh niat baik aplikasi
// — aplikasi yang tidak pernah menerima nomor tidak bisa salah memakainya, dan
// tangkapan layar atau log di device driver juga tidak bisa membocorkannya.
//
// Nomor tetap disimpan di server karena dibutuhkan untuk identitas, sengketa, dan
// pemberitahuan; ia hanya tidak pernah ikut ke arah driver.
func PassengerDetailsForDriver(details RidePassengerDetails, driverAssigned bool, tripActive bool) RidePassengerDetails {
	// Sebelum ada driver, tidak ada yang perlu melihat data penumpang. Membagikan
	// lebih awal berarti data pribadi penumpang berpindah ke pihak yang belum
	// tentu akan menjemputnya.
	if !driverAssigned {
		return RidePassengerDetails{Relationship: details.Relationship}
	}
	if !tripActive {
		// Perjalanan sudah selesai atau dibatalkan: akses ke nomor penumpang
		// dicabut, karena kegunaannya sudah habis dan menyimpannya lebih lama
		// hanya menambah risiko.
		return RidePassengerDetails{Relationship: details.Relationship}
	}
	// Driver hanya menerima nama dan hubungan. Nomornya tidak: kontak hanya lewat
	// chat in-app dan telepon in-app, jadi tidak ada alasan sah bagi device driver
	// untuk memegang nomor pribadi penumpang.
	return RidePassengerDetails{
		Relationship: details.Relationship,
		Name:         details.Name,
		PassengerID:  details.PassengerID,
	}
}
