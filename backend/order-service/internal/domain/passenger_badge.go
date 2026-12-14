package domain

import (
	"errors"
	"fmt"
	"time"
)

// F7: badge verifikasi penumpang.
//
// Badge ini menjawab satu pertanyaan saja: "apakah identitas penumpang ini pernah
// kami periksa?" Ia TIDAK menjawab "apakah penumpang ini orang baik" dan tidak
// boleh ditampilkan seolah begitu. Driver yang menganggap badge sebagai jaminan
// keselamatan akan mengambil risiko yang tidak ia sadari, jadi aturannya harus
// menahan diri sejak di kode, bukan hanya di teks UI.
//
// Dua hal yang membuat fitur seperti ini berbahaya kalau dikerjakan sembarangan:
//
//  1. Badge yang bisa dipalsukan. Kalau badge diberikan atas dasar data yang
//     diisi sendiri penumpang (mis. nama di profil), ia tidak memverifikasi apa
//     pun — hanya menambah teks yang terlihat meyakinkan.
//  2. Badge yang tidak pernah kedaluwarsa. Nomor telepon didaur ulang operator
//     dan dokumen bisa berpindah tangan; verifikasi yang benar hari ini tidak
//     dengan sendirinya benar setahun lagi.
//
// Karena itu berkas ini memisahkan LEVEL bukti dan menolak menaikkan badge
// melampaui bukti yang benar-benar dimiliki.

var ErrPassengerBadgeInvalidInput = errors.New("invalid passenger badge input")

// PassengerBadgeLevel adalah tingkat verifikasi yang boleh ditampilkan.
type PassengerBadgeLevel string

const (
	// PassengerBadgeNone berarti belum ada verifikasi. Nol nilai, dan itu
	// disengaja: nilai default harus "tidak ada klaim", bukan klaim terlemah.
	PassengerBadgeNone PassengerBadgeLevel = ""
	// PassengerBadgePhone berarti nomor telepon terverifikasi lewat OTP.
	// Ini bukti terlemah: membuktikan seseorang menguasai satu nomor, bukan
	// bahwa namanya sesuai.
	PassengerBadgePhone PassengerBadgeLevel = "phone"
	// PassengerBadgeIdentity berarti identitas diperiksa terhadap dokumen.
	// Bukti terkuat yang dimodelkan di sini.
	PassengerBadgeIdentity PassengerBadgeLevel = "identity"
)

// PassengerBadgeEvidence adalah bukti yang benar-benar dimiliki sistem.
type PassengerBadgeEvidence struct {
	// PhoneVerifiedAt terisi saat OTP berhasil. Nol berarti tidak pernah.
	PhoneVerifiedAt time.Time
	// IdentityVerifiedAt terisi saat dokumen lolos pemeriksaan.
	IdentityVerifiedAt time.Time
	// IdentityRevokedAt terisi bila verifikasi identitas kemudian dibatalkan
	// (mis. dokumen kedaluwarsa atau terbukti bukan miliknya).
	IdentityRevokedAt time.Time
}

// PassengerBadgePolicy membatasi berapa lama sebuah verifikasi dianggap berlaku.
//
// Kedaluwarsa bukan formalitas: tanpa itu, badge menjadi klaim permanen tentang
// keadaan yang bisa berubah.
type PassengerBadgePolicy struct {
	PhoneValidity    time.Duration
	IdentityValidity time.Duration
	// PolicyVersion memungkinkan penelusuran mengapa sebuah badge diberikan
	// atau dicabut pada waktu tertentu.
	PolicyVersion string
}

// Validate menolak policy yang tidak masuk akal. Masa berlaku nol atau negatif
// berarti badge tidak pernah sah, dan itu kesalahan konfigurasi, bukan cara
// mematikan fitur (untuk mematikan, jangan tampilkan badge-nya).
func (p PassengerBadgePolicy) Validate() error {
	if p.PhoneValidity <= 0 {
		return fmt.Errorf("%w: masa berlaku verifikasi telepon harus positif", ErrPassengerBadgeInvalidInput)
	}
	if p.IdentityValidity <= 0 {
		return fmt.Errorf("%w: masa berlaku verifikasi identitas harus positif", ErrPassengerBadgeInvalidInput)
	}
	if p.PolicyVersion == "" {
		return fmt.Errorf("%w: policy version wajib diisi", ErrPassengerBadgeInvalidInput)
	}
	return nil
}

// PassengerBadge adalah hasil evaluasi untuk satu penumpang.
type PassengerBadge struct {
	Level PassengerBadgeLevel
	// ValidUntil adalah batas berlaku level yang diberikan. Nol bila tidak ada
	// badge sama sekali.
	ValidUntil time.Time
	// Revoked menandakan verifikasi identitas pernah dicabut, sehingga driver
	// melihat "pernah diverifikasi, kini dicabut" alih-alih badge yang hilang
	// tanpa penjelasan.
	Revoked bool
	// Reason menjelaskan mengapa tidak ada badge, untuk log dan dukungan.
	Reason        string
	PolicyVersion string
}

// EvaluatePassengerBadge menentukan badge yang jujur untuk satu penumpang.
//
// Urutannya: cabut dulu, lalu pilih bukti terkuat yang masih berlaku. Mencabut
// didahulukan karena bukti yang sudah dibatalkan tidak boleh tetap menaikkan
// level hanya karena tanggalnya belum lewat.
func EvaluatePassengerBadge(evidence PassengerBadgeEvidence, policy PassengerBadgePolicy, now time.Time) (PassengerBadge, error) {
	if err := policy.Validate(); err != nil {
		return PassengerBadge{}, err
	}
	if now.IsZero() {
		return PassengerBadge{}, fmt.Errorf("%w: waktu acuan wajib diisi", ErrPassengerBadgeInvalidInput)
	}

	result := PassengerBadge{PolicyVersion: policy.PolicyVersion}

	// "Tidak SETELAH now", bukan "sebelum now". Verifikasi yang terjadi tepat pada
	// saat evaluasi adalah verifikasi yang baru saja berhasil, dan membuangnya
	// berarti badge hilang pada detik pertama ia sah. Yang ditolak hanya bukti
	// bertanggal lebih maju dari now, karena itu data rusak atau jam yang diubah.
	identityValid := !evidence.IdentityVerifiedAt.IsZero() &&
		!evidence.IdentityVerifiedAt.After(now) &&
		now.Before(evidence.IdentityVerifiedAt.Add(policy.IdentityValidity))
	phoneValid := !evidence.PhoneVerifiedAt.IsZero() &&
		!evidence.PhoneVerifiedAt.After(now) &&
		now.Before(evidence.PhoneVerifiedAt.Add(policy.PhoneValidity))

	// Pencabutan berlaku atas verifikasi identitas: kalau dicabut setelah
	// verifikasi diberikan, badge identitas tidak boleh lagi tampil.
	revoked := !evidence.IdentityRevokedAt.IsZero() &&
		!evidence.IdentityVerifiedAt.IsZero() &&
		evidence.IdentityRevokedAt.After(evidence.IdentityVerifiedAt)
	if revoked {
		identityValid = false
		result.Revoked = true
	}

	switch {
	case identityValid:
		result.Level = PassengerBadgeIdentity
		result.ValidUntil = evidence.IdentityVerifiedAt.Add(policy.IdentityValidity)
		return result, nil
	case phoneValid:
		result.Level = PassengerBadgePhone
		result.ValidUntil = evidence.PhoneVerifiedAt.Add(policy.PhoneValidity)
		if revoked {
			// Identitas dicabut tetapi telepon masih sah: badge turun, tidak
			// hilang, dan alasannya tetap tercatat.
			result.Reason = "verifikasi identitas dicabut, tersisa verifikasi telepon"
		}
		return result, nil
	default:
		result.Reason = "tidak ada verifikasi yang berlaku"
		if revoked {
			result.Reason = "verifikasi identitas dicabut"
		}
		return result, nil
	}
}

// PassengerBadgeIsDisplayable menjawab apakah badge boleh ditampilkan ke driver.
//
// Dipisahkan dari EvaluatePassengerBadge supaya "punya badge" dan "boleh
// menampilkan badge" tidak bisa berbeda pendapat tanpa ketahuan.
func PassengerBadgeIsDisplayable(badge PassengerBadge, now time.Time) bool {
	if badge.Level == PassengerBadgeNone {
		return false
	}
	if badge.Revoked && badge.Level == PassengerBadgeIdentity {
		// Verifikasi identitas yang dicabut tidak boleh tampil sebagai identitas
		// terverifikasi.
		return false
	}
	if badge.ValidUntil.IsZero() {
		return false
	}
	return now.Before(badge.ValidUntil)
}

// PassengerBadgeLabel menghasilkan teks yang menyatakan apa yang badge itu
// sebenarnya, bukan yang orang ingin ia artikan.
//
// "Penumpang terverifikasi" saja terlalu mudah dibaca sebagai "penumpang aman".
// Label di sini menyebut APA yang diverifikasi.
func PassengerBadgeLabel(badge PassengerBadge) string {
	switch badge.Level {
	case PassengerBadgeIdentity:
		return "Identitas penumpang terverifikasi"
	case PassengerBadgePhone:
		return "Nomor penumpang terverifikasi"
	default:
		return ""
	}
}
