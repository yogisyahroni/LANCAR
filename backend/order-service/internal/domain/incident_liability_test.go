package domain

import (
	"errors"
	"testing"
)

// F10: siapa yang menanggung kerugian saat insiden.
//
// Keputusan pemilik 2026-12-15 yang diuji di sini:
//   - korban customer  → perusahaan, asuransi dipakai bila dibeli
//   - korban driver    → TIDAK ditanggung, kecuali kematian (santunan)
//
// Dua kesalahan yang paling mahal kalau terjadi, dan karena itu diuji eksplisit:
// driver cedera yang tiba-tiba "ditanggung", dan santunan yang nominalnya belum
// diatur tetapi diam-diam dibaca sebagai nol (artinya keluarga korban tidak
// menerima apa pun padahal keputusannya menyatakan ada santunan).

func liabilityPolicy(benefit int64) IncidentLiabilityPolicy {
	return IncidentLiabilityPolicy{DeathBenefitIDR: benefit, PolicyVersion: "liability-test-v1"}
}

func TestIncidentLiabilityCoversCustomerThroughCompanyAndInsurance(t *testing.T) {
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:                   IncidentVictimCustomer,
		Outcome:                  IncidentOutcomeInjury,
		VictimHadTravelInsurance: true,
	}, liabilityPolicy(0))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Covered {
		t.Fatal("korban penumpang harusnya ditanggung perusahaan")
	}
	if decision.Coverage != IncidentCoverageCompanyInsurance {
		t.Fatalf("coverage = %q, mau %q", decision.Coverage, IncidentCoverageCompanyInsurance)
	}
	if !decision.InsuranceClaimable {
		t.Fatal("penumpang berauransi harus punya jalur klaim")
	}
	if decision.RequiresHumanReview {
		t.Fatal("kasus penumpang yang jelas tidak boleh menunggu peninjauan")
	}
}

func TestIncidentLiabilityCustomerWithoutInsuranceIsStillCovered(t *testing.T) {
	// Asuransi adalah jalur tambahan, bukan syarat ditanggung.
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimCustomer,
		Outcome: IncidentOutcomeProperty,
	}, liabilityPolicy(0))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Covered {
		t.Fatal("penumpang tanpa asuransi tidak boleh kehilangan tanggungan perusahaan")
	}
	if decision.InsuranceClaimable {
		t.Fatal("tanpa asuransi tidak boleh mengaku ada jalur klaim")
	}
}

// Inti keputusan pemilik: driver cedera TIDAK ditanggung.
func TestIncidentLiabilityDoesNotCoverInjuredDriver(t *testing.T) {
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimDriver,
		Outcome: IncidentOutcomeInjury,
	}, liabilityPolicy(50_000_000))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if decision.Covered {
		t.Fatal("driver cedera tidak ditanggung, tetapi aturan menyatakan ditanggung")
	}
	if decision.Coverage != IncidentCoverageNotCovered {
		t.Fatalf("coverage = %q, mau %q", decision.Coverage, IncidentCoverageNotCovered)
	}
	if decision.BenefitIDR != 0 {
		t.Fatalf("kerugian yang tidak ditanggung menghasilkan santunan %d", decision.BenefitIDR)
	}
}

func TestIncidentLiabilityPaysDeathBenefitForDriver(t *testing.T) {
	// Pengecualian yang disengaja: kematian.
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimDriver,
		Outcome: IncidentOutcomeDeath,
	}, liabilityPolicy(50_000_000))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Covered {
		t.Fatal("kematian driver harus mendapat santunan")
	}
	if decision.Coverage != IncidentCoverageDeathBenefit {
		t.Fatalf("coverage = %q, mau %q", decision.Coverage, IncidentCoverageDeathBenefit)
	}
	if decision.BenefitIDR != 50_000_000 {
		t.Fatalf("santunan = %d, mau 50000000", decision.BenefitIDR)
	}
}

// Nominal yang belum diatur TIDAK BOLEH dibaca sebagai nol.
func TestIncidentLiabilityUnconfiguredDeathBenefitNeedsReview(t *testing.T) {
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimDriver,
		Outcome: IncidentOutcomeDeath,
	}, liabilityPolicy(0))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.RequiresHumanReview {
		t.Fatal("santunan belum diatur harus diserahkan ke peninjauan, bukan diputuskan otomatis")
	}
	if decision.Covered {
		t.Fatal("tanpa nominal, aturan tidak boleh mengklaim sudah menanggung")
	}
	if decision.Reason == "" {
		t.Fatal("alasan wajib ada supaya keputusan bisa dijelaskan ke keluarga korban")
	}
}

func TestIncidentLiabilityCustomerDeathKeepsCompanyCoverage(t *testing.T) {
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:                   IncidentVictimCustomer,
		Outcome:                  IncidentOutcomeDeath,
		VictimHadTravelInsurance: true,
	}, liabilityPolicy(50_000_000))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.Covered || decision.Coverage != IncidentCoverageCompanyInsurance {
		t.Fatalf("kematian penumpang harus tetap ditanggung perusahaan, dapat %q", decision.Coverage)
	}
}

// Pihak ketiga tidak diputuskan pemilik, jadi aturan tidak boleh menebak.
func TestIncidentLiabilityThirdPartyRequiresReview(t *testing.T) {
	decision, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimThirdParty,
		Outcome: IncidentOutcomeInjury,
	}, liabilityPolicy(50_000_000))
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if !decision.RequiresHumanReview {
		t.Fatal("pihak ketiga harus diserahkan ke peninjauan")
	}
	if decision.Covered {
		t.Fatal("aturan tidak boleh membayar pihak ketiga secara otomatis")
	}
}

func TestIncidentLiabilityRejectsUnknownVictim(t *testing.T) {
	_, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimParty("robot"),
		Outcome: IncidentOutcomeInjury,
	}, liabilityPolicy(0))
	if !errors.Is(err, ErrIncidentLiabilityInvalid) {
		t.Fatalf("pihak tak dikenal diterima: %v", err)
	}
}

func TestIncidentLiabilityPolicyRejectsNegativeBenefit(t *testing.T) {
	_, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimDriver,
		Outcome: IncidentOutcomeDeath,
	}, liabilityPolicy(-1))
	if !errors.Is(err, ErrIncidentLiabilityInvalid) {
		t.Fatalf("santunan negatif diterima: %v", err)
	}
}

func TestIncidentLiabilityPolicyRequiresVersion(t *testing.T) {
	policy := IncidentLiabilityPolicy{DeathBenefitIDR: 1_000_000}
	if _, err := EvaluateIncidentLiability(IncidentLiabilityInput{
		Victim:  IncidentVictimCustomer,
		Outcome: IncidentOutcomeInjury,
	}, policy); err == nil {
		t.Fatal("policy tanpa versi diterima, mau ditolak")
	}
}
