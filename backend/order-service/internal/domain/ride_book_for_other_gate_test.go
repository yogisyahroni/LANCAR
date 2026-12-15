package domain

import (
	"errors"
	"testing"
	"time"
)

// F6/F7: syarat pemesan untuk memesan ride bagi ORANG LAIN.
//
// Yang diuji di sini adalah hal-hal yang, kalau salah, menghasilkan rasa aman
// palsu: gerbang yang terlihat menegakkan sesuatu padahal tidak, gerbang yang
// meloloskan semua orang tanpa bukti, dan pemesanan biasa yang ikut terkena
// aturan yang tidak ditujukan padanya.

func gateNow() time.Time {
	return time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
}

func enabledGatePolicy() RideBookForOtherGatePolicy {
	return RideBookForOtherGatePolicy{
		RequireVerifiedBooker: true,
		MinBadgeLevel:         PassengerBadgePhone,
		PolicyVersion:         "gate-test-v1",
	}
}

func phoneVerifiedEvidence(at time.Time) PassengerBadgeEvidence {
	return PassengerBadgeEvidence{PhoneVerifiedAt: at}
}

// Gerbang mati adalah keadaan yang benar untuk dikapalkan sekarang — tetapi ia
// harus TERLIHAT mati. Kalau ia mengaku menegakkan sesuatu, operator akan
// menyangka pemesanan bagi orang lain sudah terbatas padahal belum.
func TestRideBookForOtherGateDisabledIsHonest(t *testing.T) {
	decision, err := EvaluateRideBookForOtherGate(
		true, PassengerBadgeEvidence{}, DefaultRideBookForOtherGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("gerbang mati tidak boleh menolak pemesanan")
	}
	if decision.Enforced {
		t.Fatal("gerbang mati mengaku menegakkan sesuatu; itu rasa aman yang palsu")
	}
	if decision.Reason == "" {
		t.Fatal("alasan wajib ada untuk log dan dukungan")
	}
}

// Gerbang menyala TANPA bukti harus menolak, bukan meloloskan. Ini inti
// fail-closed: bukti kosong berarti "belum diverifikasi", bukan "tidak perlu".
func TestRideBookForOtherGateEnforcedRejectsNoEvidence(t *testing.T) {
	decision, err := EvaluateRideBookForOtherGate(
		true, PassengerBadgeEvidence{}, enabledGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if decision.Allowed {
		t.Fatal("pemesanan bagi orang lain lolos tanpa bukti verifikasi")
	}
	if !decision.Enforced {
		t.Fatal("keputusan penolakan harus menyatakan gerbang benar-benar menegakkan")
	}
}

func TestRideBookForOtherGateEnforcedAllowsVerifiedPhone(t *testing.T) {
	evidence := phoneVerifiedEvidence(gateNow().Add(-24 * time.Hour))
	decision, err := EvaluateRideBookForOtherGate(true, evidence, enabledGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("pemesan dengan telepon terverifikasi ditolak: %s", decision.Reason)
	}
	if !decision.Enforced {
		t.Fatal("gerbang menyala harus menyatakan dirinya menegakkan")
	}
}

// Verifikasi kedaluwarsa tidak boleh terus dipakai: badge adalah klaim tentang
// keadaan yang bisa berubah, dan F7 sudah menetapkan masa berlakunya.
func TestRideBookForOtherGateEnforcedRejectsExpiredVerification(t *testing.T) {
	// Telepon berlaku 180 hari; ini lebih tua dari itu.
	evidence := phoneVerifiedEvidence(gateNow().Add(-400 * 24 * time.Hour))
	decision, err := EvaluateRideBookForOtherGate(true, evidence, enabledGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if decision.Allowed {
		t.Fatal("verifikasi kedaluwarsa masih meloloskan pemesanan bagi orang lain")
	}
}

// Badge identitas lebih kuat dari telepon, jadi ia juga memenuhi syarat minimum
// telepon. Sebaliknya tidak berlaku.
func TestRideBookForOtherGateIdentitySatisfiesPhoneRequirement(t *testing.T) {
	evidence := PassengerBadgeEvidence{
		IdentityVerifiedAt: gateNow().Add(-48 * time.Hour),
	}
	decision, err := EvaluateRideBookForOtherGate(true, evidence, enabledGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Allowed {
		t.Fatalf("badge identitas ditolak untuk syarat minimum telepon: %s", decision.Reason)
	}
}

func TestRideBookForOtherGateRequiresIdentityWhenConfigured(t *testing.T) {
	policy := enabledGatePolicy()
	policy.MinBadgeLevel = PassengerBadgeIdentity

	onlyPhone, err := EvaluateRideBookForOtherGate(
		true, phoneVerifiedEvidence(gateNow().Add(-time.Hour)), policy, gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if onlyPhone.Allowed {
		t.Fatal("syarat minimum identitas diloloskan oleh badge telepon saja")
	}

	withIdentity, err := EvaluateRideBookForOtherGate(true, PassengerBadgeEvidence{
		PhoneVerifiedAt:    gateNow().Add(-time.Hour),
		IdentityVerifiedAt: gateNow().Add(-time.Hour),
	}, policy, gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !withIdentity.Allowed {
		t.Fatalf("badge identitas ditolak padahal syaratnya identitas: %s", withIdentity.Reason)
	}
}

// Pemesanan untuk DIRI SENDIRI tidak boleh ikut tersaring, bahkan saat gerbang
// menyala. Aturan ini hanya untuk pihak ketiga.
func TestRideBookForOtherGateNeverFiltersSelfBooking(t *testing.T) {
	decision, err := EvaluateRideBookForOtherGate(
		false, PassengerBadgeEvidence{}, enabledGatePolicy(), gateNow())
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Allowed {
		t.Fatal("pemesanan untuk diri sendiri ditolak oleh gerbang pihak ketiga")
	}
	if decision.Enforced {
		t.Fatal("pemesanan untuk diri sendiri tidak boleh dilaporkan sebagai ditegakkan")
	}
}

func TestRideBookForOtherGateRejectsUnknownMinimumLevel(t *testing.T) {
	policy := enabledGatePolicy()
	policy.MinBadgeLevel = PassengerBadgeLevel("platinum")
	_, err := EvaluateRideBookForOtherGate(true, PassengerBadgeEvidence{}, policy, gateNow())
	if !errors.Is(err, ErrRideBookForOtherInvalidInput) {
		t.Fatalf("tingkat badge tak dikenal diterima: %v", err)
	}
}

func TestRideBookForOtherGatePolicyRequiresVersion(t *testing.T) {
	policy := enabledGatePolicy()
	policy.PolicyVersion = ""
	if _, err := EvaluateRideBookForOtherGate(true, PassengerBadgeEvidence{}, policy, gateNow()); err == nil {
		t.Fatal("policy tanpa versi diterima, mau ditolak")
	}
}

func TestDefaultRideBookForOtherGateIsDisabled(t *testing.T) {
	// Default yang salah di sini berarti fitur mati saat deploy, atau sebaliknya:
	// gerbang menyala padahal belum ada sumber bukti.
	policy := DefaultRideBookForOtherGatePolicy()
	if policy.RequireVerifiedBooker {
		t.Fatal("default menyalakan gerbang padahal sumber bukti verifikasi belum ada")
	}
	if err := policy.Validate(); err != nil {
		t.Fatalf("policy default harus sah: %v", err)
	}
}
