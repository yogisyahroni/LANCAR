package domain

import (
	"errors"
	"fmt"
)

// F10: siapa yang menanggung kerugian saat insiden.
//
// Keputusan pemilik 2026-12-15, dicatat apa adanya:
//
//   - Korban CUSTOMER (penumpang): ditanggung perusahaan, dan klaim asuransi
//     perjalanan dipakai bila ada.
//   - Korban DRIVER: TIDAK ditanggung, kecuali kematian — dan untuk kematian ada
//     santunan.
//   - Korban PIHAK KETIGA: tidak diputuskan pemilik, jadi aturan ini TIDAK menebak.
//     Ia mengembalikan "perlu ditinjau manusia" alih-alih menolak atau membayar.
//
// Berkas ini hanya memuat aturan, bukan pembayaran. Angka santunan TIDAK PERNAH
// dikarang di sini: nominalnya datang dari policy yang eksplisit, dan bila belum
// diisi, hasilnya "perlu ditinjau" — bukan nol. Menebak nominal kerugian orang
// adalah kesalahan yang tidak bisa ditarik kembali setelah dibayarkan.
//
// Kenapa driver tidak otomatis ditanggung: driver adalah mitra, bukan pekerja.
// Menanggung semua kerugian driver berarti perusahaan menjadi penjamin universal
// untuk risiko yang tidak ia kendalikan. Santunan kematian adalah pengecualian yang
// disengaja: kerugiannya final dan keluarganya tidak punya jalan lain.

var ErrIncidentLiabilityInvalid = errors.New("incident liability input is invalid")

// IncidentVictimParty adalah pihak yang mengalami kerugian.
type IncidentVictimParty string

const (
	IncidentVictimCustomer   IncidentVictimParty = "customer"
	IncidentVictimDriver     IncidentVictimParty = "driver"
	IncidentVictimThirdParty IncidentVictimParty = "third_party"
)

// IncidentOutcome adalah hasil kerugian yang menentukan apakah pengecualian
// kematian berlaku.
type IncidentOutcome string

const (
	IncidentOutcomeInjury   IncidentOutcome = "injury"
	IncidentOutcomeDeath    IncidentOutcome = "death"
	IncidentOutcomeProperty IncidentOutcome = "property_damage"
	IncidentOutcomeOther    IncidentOutcome = "other"
)

// IncidentLiabilityPolicy adalah kebijakan tertulis yang menentukan tanggung
// jawab. Nominal sengaja dipisahkan dari aturan, karena besaran santunan adalah
// keputusan bisnis yang berubah tanpa deploy, bukan logika.
type IncidentLiabilityPolicy struct {
	// DeathBenefitIDR adalah santunan untuk korban meninggal.
	//
	// Nol berarti BELUM DIATUR. Aturan memperlakukannya sebagai "perlu ditinjau
	// manusia", bukan sebagai "tidak ada santunan" — perbedaan itu menentukan
	// apakah keluarga korban menerima apa pun.
	DeathBenefitIDR int64
	// PolicyVersion memungkinkan penelusuran keputusan pada satu waktu.
	PolicyVersion string
}

// Validate menolak policy yang tidak bisa dijalankan.
func (p IncidentLiabilityPolicy) Validate() error {
	if p.DeathBenefitIDR < 0 {
		return fmt.Errorf("%w: santunan kematian tidak boleh negatif", ErrIncidentLiabilityInvalid)
	}
	if p.PolicyVersion == "" {
		return fmt.Errorf("%w: policy version wajib diisi", ErrIncidentLiabilityInvalid)
	}
	return nil
}

// InsidenDefaultsDeathBenefitIDR adalah santunan kematian yang berlaku bila
// konfigurasi tidak menyebut angka lain.
//
// Keputusan pemilik 2026-12-15: Rp1.000.000.
//
// Angka ini hidup di backend dan SENGAJA tidak muncul di aplikasi mana pun.
// Santunan bukan alur produk: ia diproses lewat jalur klaim manusia, dengan
// dokumen dan verifikasi yang tidak bisa diwakili satu tombol. Menampilkannya di
// aplikasi akan menciptakan harapan bahwa uangnya datang otomatis, dan itu bukan
// yang dijanjikan.
//
// Nilai ini adalah DEFAULT, bukan satu-satunya kemungkinan: policy yang tersimpan
// (bila ada) tetap menang. Yang dijaga di sini adalah agar kasus kematian tidak
// berhenti di peninjauan manual hanya karena belum ada yang mengisi angka.
const InsidenDefaultsDeathBenefitIDR int64 = 1_000_000

// DefaultIncidentLiabilityPolicy adalah policy yang dipakai bila tidak ada
// konfigurasi tersimpan.
func DefaultIncidentLiabilityPolicy() IncidentLiabilityPolicy {
	return IncidentLiabilityPolicy{
		DeathBenefitIDR: InsidenDefaultsDeathBenefitIDR,
		PolicyVersion:   "incident-liability-v1",
	}
}

// IncidentCoverage menyatakan SIAPA yang menanggung kerugian.
type IncidentCoverage string

const (
	// IncidentCoverageCompanyInsurance berarti perusahaan menanggung, dengan
	// klaim asuransi perjalanan dipakai bila penumpang membelinya.
	IncidentCoverageCompanyInsurance IncidentCoverage = "company_and_insurance"
	// IncidentCoverageDeathBenefit berarti yang berlaku adalah santunan kematian,
	// bukan penggantian kerugian.
	IncidentCoverageDeathBenefit IncidentCoverage = "death_benefit"
	// IncidentCoverageCompanyOnly berarti perusahaan menanggung tanpa jalur
	// asuransi (mis. korban bukan penumpang berasuransi).
	IncidentCoverageCompanyOnly IncidentCoverage = "company_only"
	// IncidentCoverageNotCovered berarti tidak ada tanggungan. Ini keputusan
	// yang sah dan harus dinyatakan terang, bukan disamarkan sebagai "diproses".
	IncidentCoverageNotCovered IncidentCoverage = "not_covered"
	// IncidentCoverageManualReview berarti aturan tidak memutuskan sendiri.
	// Dipakai untuk pihak ketiga dan untuk santunan yang nominalnya belum diatur.
	IncidentCoverageManualReview IncidentCoverage = "manual_review"
)

// IncidentLiabilityDecision adalah hasil aturan untuk satu insiden.
type IncidentLiabilityDecision struct {
	Coverage IncidentCoverage
	// Covered menyatakan ada pihak yang menanggung kerugian.
	Covered bool
	// BenefitIDR adalah nominal santunan yang berlaku. Hanya bermakna bila
	// Coverage = death_benefit.
	BenefitIDR int64
	// InsuranceClaimable menyatakan jalur klaim asuransi perjalanan tersedia.
	InsuranceClaimable bool
	// RequiresHumanReview menandai keputusan yang tidak boleh dijalankan otomatis.
	RequiresHumanReview bool
	// Reason menjelaskan keputusan untuk log, dukungan, dan keluarga korban.
	Reason string
}

// IncidentLiabilityInput adalah fakta yang dibutuhkan aturan.
type IncidentLiabilityInput struct {
	Victim  IncidentVictimParty
	Outcome IncidentOutcome
	// VictimHadTravelInsurance menyatakan penumpang membeli asuransi perjalanan
	// untuk order ini. Hanya relevan untuk korban customer.
	VictimHadTravelInsurance bool
	// CompanyAtFault menyatakan perusahaan dinilai bersalah pada penilaian awal.
	// False tidak otomatis berarti tidak ditanggung: aturan ini menjawab "siapa
	// yang menanggung bila terjadi insiden", bukan "apakah perusahaan bersalah".
	CompanyAtFault bool
}

// EvaluateIncidentLiability menjawab siapa yang menanggung kerugian.
//
// Aturan ini sengaja TIDAK memutuskan tingkat kesalahan. Itu pertanyaan berbeda
// yang jawabannya datang dari peninjauan insiden; mencampurnya akan membuat
// keluarga korban menunggu sengketa sebelum tahu apakah ada yang menanggung.
func EvaluateIncidentLiability(in IncidentLiabilityInput, policy IncidentLiabilityPolicy) (IncidentLiabilityDecision, error) {
	if err := policy.Validate(); err != nil {
		return IncidentLiabilityDecision{}, err
	}

	switch in.Victim {
	case IncidentVictimCustomer:
		// Keputusan pemilik: penumpang ditanggung perusahaan, dan asuransi
		// dipakai bila dibeli.
		if in.Outcome == IncidentOutcomeDeath {
			// Kematian penumpang tetap tanggungan perusahaan + asuransi, tetapi
			// bila santunan juga diatur, itu dicatat terpisah supaya tidak
			// terhitung dua kali sebagai penggantian kerugian.
			return IncidentLiabilityDecision{
				Coverage:            IncidentCoverageCompanyInsurance,
				Covered:             true,
				InsuranceClaimable:  in.VictimHadTravelInsurance,
				BenefitIDR:          policy.DeathBenefitIDR,
				RequiresHumanReview: policy.DeathBenefitIDR == 0,
				Reason:              "customer_death_company_and_insurance",
			}, nil
		}
		return IncidentLiabilityDecision{
			Coverage:           IncidentCoverageCompanyInsurance,
			Covered:            true,
			InsuranceClaimable: in.VictimHadTravelInsurance,
			Reason:             "customer_covered_by_company",
		}, nil

	case IncidentVictimDriver:
		// Keputusan pemilik: driver TIDAK ditanggung, kecuali kematian.
		if in.Outcome == IncidentOutcomeDeath {
			if policy.DeathBenefitIDR <= 0 {
				// Nominal belum diatur. Menebak akan berarti membayar angka
				// yang tidak pernah disetujui siapa pun; menolak akan berarti
				// keluarga korban tidak menerima apa pun padahal keputusannya
				// sudah menyatakan ada santunan.
				return IncidentLiabilityDecision{
					Coverage:            IncidentCoverageManualReview,
					RequiresHumanReview: true,
					Reason:              "driver_death_benefit_not_configured",
				}, nil
			}
			return IncidentLiabilityDecision{
				Coverage:   IncidentCoverageDeathBenefit,
				Covered:    true,
				BenefitIDR: policy.DeathBenefitIDR,
				Reason:     "driver_death_benefit",
			}, nil
		}
		return IncidentLiabilityDecision{
			Coverage: IncidentCoverageNotCovered,
			Covered:  false,
			Reason:   "driver_not_covered_except_death",
		}, nil

	case IncidentVictimThirdParty:
		// Tidak ada keputusan pemilik untuk pihak ketiga. Aturan tidak menebak:
		// menolak bisa berarti perusahaan lalai secara hukum, sedangkan membayar
		// otomatis membuka jalur klaim tanpa batas.
		return IncidentLiabilityDecision{
			Coverage:            IncidentCoverageManualReview,
			RequiresHumanReview: true,
			Reason:              "third_party_requires_review",
		}, nil

	default:
		return IncidentLiabilityDecision{}, fmt.Errorf(
			"%w: pihak korban %q tidak dikenal", ErrIncidentLiabilityInvalid, in.Victim)
	}
}
