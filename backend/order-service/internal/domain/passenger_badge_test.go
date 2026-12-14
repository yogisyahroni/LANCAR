package domain

import (
	"errors"
	"testing"
	"time"
)

// F7: badge verifikasi penumpang. Yang diuji adalah batas yang mencegah badge
// berbohong: kedaluwarsa, pencabutan, dan bukti yang tidak masuk akal.

func badgeNow() time.Time {
	return time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
}

func badgePolicy() PassengerBadgePolicy {
	return PassengerBadgePolicy{
		PhoneValidity:    180 * 24 * time.Hour,
		IdentityValidity: 365 * 24 * time.Hour,
		PolicyVersion:    "test-v1",
	}
}

func TestPassengerBadgeNoEvidenceMeansNoClaim(t *testing.T) {
	// Nilai default harus "tidak ada klaim", bukan klaim terlemah.
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level != PassengerBadgeNone {
		t.Fatalf("level = %q, mau kosong saat tanpa bukti", got.Level)
	}
	if got.Reason == "" {
		t.Fatal("alasan kosong harus dijelaskan, untuk log dan dukungan")
	}
	if PassengerBadgeIsDisplayable(got, badgeNow()) {
		t.Fatal("badge tanpa bukti tidak boleh ditampilkan")
	}
	if PassengerBadgeLabel(got) != "" {
		t.Fatalf("label = %q, mau kosong tanpa badge", PassengerBadgeLabel(got))
	}
}

func TestPassengerBadgePhoneOnlyIsWeakerClaim(t *testing.T) {
	// Telepon terverifikasi membuktikan penguasaan satu nomor, bukan identitas.
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{
		PhoneVerifiedAt: badgeNow().Add(-24 * time.Hour),
	}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level != PassengerBadgePhone {
		t.Fatalf("level = %q, mau phone", got.Level)
	}
	if label := PassengerBadgeLabel(got); label != "Nomor penumpang terverifikasi" {
		t.Fatalf("label = %q, harus menyebut nomor bukan identitas", label)
	}
	if !PassengerBadgeIsDisplayable(got, badgeNow()) {
		t.Fatal("badge telepon yang masih berlaku harus dapat ditampilkan")
	}
}

func TestPassengerBadgeIdentityOutranksPhone(t *testing.T) {
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{
		PhoneVerifiedAt:    badgeNow().Add(-time.Hour),
		IdentityVerifiedAt: badgeNow().Add(-48 * time.Hour),
	}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level != PassengerBadgeIdentity {
		t.Fatalf("level = %q, mau identity (bukti terkuat menang)", got.Level)
	}
	if label := PassengerBadgeLabel(got); label != "Identitas penumpang terverifikasi" {
		t.Fatalf("label = %q", label)
	}
}

func TestPassengerBadgeExpiresExactlyAtBoundary(t *testing.T) {
	policy := badgePolicy()
	verified := badgeNow()
	bounds := []struct {
		name      string
		at        time.Time
		wantLevel PassengerBadgeLevel
	}{
		{"tepat saat verifikasi", verified, PassengerBadgeIdentity},
		{"satu detik sebelum kedaluwarsa", verified.Add(policy.IdentityValidity - time.Second), PassengerBadgeIdentity},
		{"tepat kedaluwarsa", verified.Add(policy.IdentityValidity), PassengerBadgeNone},
		{"setelah kedaluwarsa", verified.Add(policy.IdentityValidity + time.Hour), PassengerBadgeNone},
	}
	for _, b := range bounds {
		t.Run(b.name, func(t *testing.T) {
			got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{IdentityVerifiedAt: verified}, policy, b.at)
			if err != nil {
				t.Fatalf("evaluate: %v", err)
			}
			if got.Level != b.wantLevel {
				t.Fatalf("level = %q, mau %q pada %s", got.Level, b.wantLevel, b.name)
			}
		})
	}
}

func TestPassengerBadgeRevocationBeatsUnexpiredEvidence(t *testing.T) {
	// Bukti yang sudah dicabut tidak boleh tetap menaikkan level hanya karena
	// tanggalnya belum lewat.
	verified := badgeNow().Add(-24 * time.Hour)
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{
		IdentityVerifiedAt: verified,
		IdentityRevokedAt:  badgeNow().Add(-time.Hour),
	}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level == PassengerBadgeIdentity {
		t.Fatal("identitas yang dicabut masih tampil sebagai identitas terverifikasi")
	}
	if !got.Revoked {
		t.Fatal("status dicabut tidak tercatat, driver tidak akan tahu kenapa badge hilang")
	}
	if PassengerBadgeIsDisplayable(got, badgeNow()) && got.Level == PassengerBadgeIdentity {
		t.Fatal("badge identitas yang dicabut tidak boleh dapat ditampilkan")
	}
}

func TestPassengerBadgeRevocationFallsBackToPhone(t *testing.T) {
	// Identitas dicabut tetapi telepon masih sah: badge turun, bukan hilang,
	// dan alasannya tetap tercatat.
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{
		PhoneVerifiedAt:    badgeNow().Add(-time.Hour),
		IdentityVerifiedAt: badgeNow().Add(-48 * time.Hour),
		IdentityRevokedAt:  badgeNow().Add(-30 * time.Minute),
	}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level != PassengerBadgePhone {
		t.Fatalf("level = %q, mau phone setelah identitas dicabut", got.Level)
	}
	if got.Reason == "" {
		t.Fatal("penurunan level harus punya alasan")
	}
}

func TestPassengerBadgeIgnoresFutureEvidence(t *testing.T) {
	// Verifikasi bertanggal masa depan adalah data rusak atau manipulasi jam.
	// Menerimanya berarti badge berlaku lebih lama dari yang seharusnya.
	got, err := EvaluatePassengerBadge(PassengerBadgeEvidence{
		IdentityVerifiedAt: badgeNow().Add(24 * time.Hour),
	}, badgePolicy(), badgeNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if got.Level != PassengerBadgeNone {
		t.Fatalf("level = %q, mau kosong untuk bukti bertanggal masa depan", got.Level)
	}
}

func TestPassengerBadgePolicyValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*PassengerBadgePolicy)
	}{
		{"masa berlaku telepon nol", func(p *PassengerBadgePolicy) { p.PhoneValidity = 0 }},
		{"masa berlaku identitas negatif", func(p *PassengerBadgePolicy) { p.IdentityValidity = -time.Hour }},
		{"policy version kosong", func(p *PassengerBadgePolicy) { p.PolicyVersion = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := badgePolicy()
			tc.mutate(&p)
			if err := p.Validate(); !errors.Is(err, ErrPassengerBadgeInvalidInput) {
				t.Fatalf("policy %q diterima, mau ditolak", tc.name)
			}
		})
	}
	if err := badgePolicy().Validate(); err != nil {
		t.Fatalf("policy fixture harus sah: %v", err)
	}
}

func TestPassengerBadgeRequiresReferenceTime(t *testing.T) {
	if _, err := EvaluatePassengerBadge(PassengerBadgeEvidence{}, badgePolicy(), time.Time{}); !errors.Is(err, ErrPassengerBadgeInvalidInput) {
		t.Fatalf("waktu acuan nol diterima: %v", err)
	}
}

func TestPassengerBadgeLabelNeverOverclaims(t *testing.T) {
	// Badge tidak boleh dibaca sebagai jaminan keselamatan. Label harus menyebut
	// APA yang diverifikasi.
	for _, level := range []PassengerBadgeLevel{PassengerBadgePhone, PassengerBadgeIdentity} {
		label := PassengerBadgeLabel(PassengerBadge{Level: level})
		if label == "" {
			t.Fatalf("level %q tanpa label", level)
		}
		for _, forbidden := range []string{"aman", "terpercaya", "terjamin"} {
			if containsFold(label, forbidden) {
				t.Fatalf("label %q memuat klaim berlebih %q", label, forbidden)
			}
		}
	}
}

// containsFold menghindari ketergantungan pada strings di berkas test ini agar
// niat asersinya terbaca langsung.
func containsFold(haystack, needle string) bool {
	h, n := []rune(lowerRunes(haystack)), []rune(lowerRunes(needle))
	if len(n) == 0 || len(h) < len(n) {
		return false
	}
	for i := 0; i+len(n) <= len(h); i++ {
		match := true
		for j := range n {
			if h[i+j] != n[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

func lowerRunes(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r >= 'A' && r <= 'Z' {
			r = r + ('a' - 'A')
		}
		out = append(out, r)
	}
	return string(out)
}
