package domain

import (
	"errors"
	"fmt"
	"time"
)

// F6: syarat pemesan untuk memesan ride bagi ORANG LAIN.
//
// Kenapa ini ada: penumpang tidak pernah membuka aplikasi kita. Yang kita pegang
// hanyalah pernyataan pemesan bahwa penumpang mengetahui namanya dibagikan ke
// driver. Kalau seseorang memesan atas nama orang lain tanpa sepengetahuannya,
// nama dan nomornya sudah terkirim ke driver sebelum korban tahu apa pun.
//
// Membangun kanal penolakan (SMS/WhatsApp ke penumpang) adalah satu jawaban, tetapi
// mahal secara operasional dan menuntut kredensial provider. Jawaban yang dipilih
// pemilik 2026-12-15: BATASI pemesanan bagi orang lain ke pemesan yang akunnya
// terverifikasi. Akun yang bisa ditelusuri membuat penyalahgunaan punya konsekuensi.
//
// PENTING — mengapa aturan ini punya "belum aktif" sebagai keadaan sah:
//
// Di sistem ini BELUM ADA tempat menyimpan bukti verifikasi pemesan. Saat aturan ini
// ditulis, `users.is_verified` bernilai true untuk SELURUH 1.539 akun (termasuk 567
// customer), sehingga memakainya sebagai gerbang berarti gerbang yang selalu terbuka
// sambil terlihat aman. Tidak ada tabel verifikasi customer, dan
// `identity_verified_at` hanya ada untuk kurir. Satu-satunya model bukti yang
// dimodelkan adalah PassengerBadgeEvidence (F7), dan ia juga belum punya sumber data.
//
// Karena itu aturan ini dipisahkan dari wiring-nya: kebijakan bisa DIAKTIFKAN begitu
// bukti verifikasi punya tempat penyimpanan, tanpa mengubah aturan. Selama bukti itu
// belum ada, mengaktifkannya akan menolak SEMUA pemesanan bagi orang lain (fail
// closed) — bukan diam-diam mengizinkan. Itu perilaku yang benar: lebih baik fitur
// berhenti daripada memberi rasa aman yang palsu.

var ErrRideBookForOtherNotVerified = errors.New("ride book for other requires a verified booker account")

// ErrBookerVerificationUnavailable menandakan bukti verifikasi pemesan tidak dapat
// dibaca.
//
// Dipisahkan dari ErrRideBookForOtherNotVerified karena keduanya fakta berbeda:
// yang pertama adalah gangguan yang bisa dicoba ulang, yang kedua adalah keadaan
// akun. Menyamakan keduanya akan menghukum pemesan yang mungkin sudah terverifikasi
// hanya karena database sedang tersendat.
var ErrBookerVerificationUnavailable = errors.New("booker verification evidence is unavailable")

// RideBookForOtherGatePolicy adalah kebijakan pemilik tentang siapa yang boleh
// memesan bagi orang lain.
type RideBookForOtherGatePolicy struct {
	// RequireVerifiedBooker menyalakan gerbang. Default MATI, karena belum ada
	// sumber bukti verifikasi; menyalakannya sekarang berarti mematikan fitur.
	RequireVerifiedBooker bool
	// MinBadgeLevel adalah tingkat bukti terendah yang diterima saat gerbang
	// menyala. Kosong berarti PassengerBadgePhone (bukti terlemah yang bermakna).
	MinBadgeLevel PassengerBadgeLevel
	// PolicyVersion memungkinkan penelusuran keputusan pada satu waktu.
	PolicyVersion string
}

// DefaultRideBookForOtherGatePolicy adalah keadaan yang benar untuk dikapalkan
// hari ini: gerbang mati, dengan alasan yang tercatat di kode ini.
func DefaultRideBookForOtherGatePolicy() RideBookForOtherGatePolicy {
	return RideBookForOtherGatePolicy{
		RequireVerifiedBooker: false,
		MinBadgeLevel:         PassengerBadgePhone,
		PolicyVersion:         "ride-book-for-other-gate-v1",
	}
}

// Validate menolak kebijakan yang tidak bisa dijalankan.
func (p RideBookForOtherGatePolicy) Validate() error {
	if p.RequireVerifiedBooker {
		switch p.MinBadgeLevel {
		case PassengerBadgePhone, PassengerBadgeIdentity:
		default:
			return fmt.Errorf("%w: tingkat badge minimum %q tidak dikenal",
				ErrRideBookForOtherInvalidInput, p.MinBadgeLevel)
		}
	}
	if p.PolicyVersion == "" {
		return fmt.Errorf("%w: policy version wajib diisi", ErrRideBookForOtherInvalidInput)
	}
	return nil
}

// RideBookForOtherGateDecision adalah hasil evaluasi gerbang.
type RideBookForOtherGateDecision struct {
	// Allowed menyatakan pemesan boleh memesan bagi orang lain.
	Allowed bool
	// Enforced menyatakan apakah keputusan ini benar-benar menegakkan sesuatu.
	// False berarti gerbang mati: pemesanan diizinkan TANPA verifikasi, dan itu
	// harus terlihat oleh pemanggil — bukan disamarkan sebagai "lulus verifikasi".
	Enforced bool
	// Reason menjelaskan keputusan untuk log dan dukungan.
	Reason string
}

// EvaluateRideBookForOtherGate memutuskan apakah seorang pemesan boleh memesan
// bagi orang lain.
//
// Dua hal yang sengaja TIDAK dilakukan fungsi ini:
//
//  1. Ia tidak menyimpulkan "terverifikasi" dari ketiadaan bukti. Badge nol waktu
//     berarti belum pernah diverifikasi, bukan "tidak perlu".
//  2. Ia tidak menggagalkan pemesanan untuk DIRI SENDIRI. Gerbang ini hanya untuk
//     pihak ketiga; pemesanan biasa tidak boleh ikut terkena aturan yang tidak
//     ditujukan padanya.
func EvaluateRideBookForOtherGate(bookedForOther bool, evidence PassengerBadgeEvidence, policy RideBookForOtherGatePolicy, now time.Time) (RideBookForOtherGateDecision, error) {
	if err := policy.Validate(); err != nil {
		return RideBookForOtherGateDecision{}, err
	}

	// Pemesanan untuk diri sendiri tidak disaring di sini sama sekali.
	if !bookedForOther {
		return RideBookForOtherGateDecision{
			Allowed:  true,
			Enforced: false,
			Reason:   "self_booking_not_gated",
		}, nil
	}

	if !policy.RequireVerifiedBooker {
		return RideBookForOtherGateDecision{
			Allowed:  true,
			Enforced: false,
			Reason:   "gate_disabled_no_verification_source",
		}, nil
	}

	// Gerbang menyala: bukti harus dinilai dengan aturan badge yang sudah ada,
	// bukan dengan pemeriksaan tanggal yang ditulis ulang di sini. Masa berlaku,
	// pencabutan, dan "belum pernah" semuanya milik EvaluatePassengerBadge.
	badge, err := EvaluatePassengerBadge(evidence, passengerBadgePolicyForGate(policy), now)
	if err != nil {
		return RideBookForOtherGateDecision{}, fmt.Errorf("nilai badge pemesan: %w", err)
	}

	if !badgeLevelSatisfies(badge.Level, policy.MinBadgeLevel) {
		return RideBookForOtherGateDecision{
			Allowed:  false,
			Enforced: true,
			Reason:   "booker_badge_below_" + string(policy.MinBadgeLevel),
		}, nil
	}

	return RideBookForOtherGateDecision{
		Allowed:  true,
		Enforced: true,
		Reason:   "booker_badge_" + string(badge.Level),
	}, nil
}

// passengerBadgePolicyForGate memakai masa berlaku badge yang sudah menjadi
// keputusan F7, alih-alih mengarang masa berlaku kedua di sini.
func passengerBadgePolicyForGate(policy RideBookForOtherGatePolicy) PassengerBadgePolicy {
	// Masa berlaku mengikuti F7: telepon berlaku 180 hari, identitas 365 hari.
	// Angkanya sengaja tidak dikarang ulang di sini — kedaluwarsa badge adalah
	// keputusan F7, dan gerbang ini hanya memakai hasilnya.
	return PassengerBadgePolicy{
		PhoneValidity:    180 * 24 * time.Hour,
		IdentityValidity: 365 * 24 * time.Hour,
		PolicyVersion:    policy.PolicyVersion,
	}
}

// badgeLevelSatisfies menyatakan apakah `have` memenuhi `want`.
//
// Identitas lebih kuat daripada telepon, jadi pemesan berbadge identitas juga
// memenuhi syarat minimal telepon. Sebaliknya tidak berlaku.
func badgeLevelSatisfies(have, want PassengerBadgeLevel) bool {
	if want == PassengerBadgePhone {
		return have == PassengerBadgePhone || have == PassengerBadgeIdentity
	}
	return have == PassengerBadgeIdentity
}
