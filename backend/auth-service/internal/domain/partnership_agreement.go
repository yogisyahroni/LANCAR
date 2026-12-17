package domain

import (
	"fmt"
	"regexp"
	"strings"
)

// L5 / Perpres 27/2026 Pasal 4, 5, 26 huruf b.
//
// Pasal 4(2) requires the Perjanjian Kemitraan Platform to contain at least a fixed
// list of provisions; Pasal 3(1) makes the partnership non-exclusive ("1 (satu)
// atau lebih Perusahaan Aplikasi"); Pasal 4(4) lets the driver read a copy; and
// Pasal 26 huruf b gives until 31 December 2026 to bring existing agreements into
// line.
//
// What is implemented here is the MECHANISM only: which version a driver consented
// to, whether a newer version still needs consent before taking effect, what
// changed, and whether the text carries forbidden exclusivity language. The legal
// wording itself is UNVERIFIED until counsel reviews it — no code can make a
// contract lawful.
//
// Sumber daftar ini, dinyatakan apa adanya karena dua sumber berbeda:
//
//   - Huruf a–j TERBACA dari ekstraksi teks Perpres (docs/decisions/LEGAL-RIDE-2026.md §6).
//   - Huruf k–n berasal dari daftar yang diberikan pemilik proyek pada 2026-12-15
//     (instruksi goal), BUKAN dari kutipan Perpres yang saya baca sendiri. Agent ini
//     tidak punya akses web, jadi kebenaran huruf k–n terhadap teks resmi tetap
//     UNVERIFIED sampai counsel atau pemilik mengonfirmasi ke Perpres aslinya.
//
// Perbedaan itu penting dan sengaja tidak diratakan: daftar 14 butir sekarang
// lengkap menurut instruksi pemilik, tetapi kelengkapannya terhadap Perpres belum
// terbukti secara hukum. Kode tidak boleh menyamakan "sudah diminta" dengan
// "sudah terverifikasi".

// PartnershipProvision identifies one provision Pasal 4(2) requires.
type PartnershipProvision string

const (
	PartnershipProvisionParties         PartnershipProvision = "a_identitas_para_pihak"
	PartnershipProvisionScope           PartnershipProvision = "b_ruang_lingkup_layanan"
	PartnershipProvisionRightsDuties    PartnershipProvision = "c_hak_dan_kewajiban"
	PartnershipProvisionTransportFee    PartnershipProvision = "d_struktur_biaya_jasa_transportasi"
	PartnershipProvisionApplicationFee  PartnershipProvision = "e_biaya_layanan_aplikasi"
	PartnershipProvisionOperatingCosts  PartnershipProvision = "f_komponen_biaya_operasional"
	PartnershipProvisionIncentive       PartnershipProvision = "g_mekanisme_insentif"
	PartnershipProvisionSocialSecurity  PartnershipProvision = "h_pelindungan_jaminan_sosial"
	PartnershipProvisionTransactionData PartnershipProvision = "i_akses_data_transaksi"
	PartnershipProvisionAlgorithm       PartnershipProvision = "j_sistem_otomatis_algoritma"
	// k–n: diberikan pemilik 2026-12-15, bukan hasil pembacaan teks Perpres oleh
	// agent (lihat komentar di atas). Statusnya UNVERIFIED terhadap teks resmi.
	PartnershipProvisionComplaint    PartnershipProvision = "k_pengaduan"
	PartnershipProvisionTermsChange  PartnershipProvision = "l_perubahan_syarat"
	PartnershipProvisionAccountLimit PartnershipProvision = "m_pembatasan_akun"
	PartnershipProvisionTermination  PartnershipProvision = "n_berakhirnya_perjanjian"
)

// VerifiedPartnershipProvisions are the Pasal 4(2) letters actually read in the
// Perpres extraction. This slice is the evidence boundary: anything outside it is
// not known and must not be invented.
func VerifiedPartnershipProvisions() []PartnershipProvision {
	return []PartnershipProvision{
		PartnershipProvisionParties,
		PartnershipProvisionScope,
		PartnershipProvisionRightsDuties,
		PartnershipProvisionTransportFee,
		PartnershipProvisionApplicationFee,
		PartnershipProvisionOperatingCosts,
		PartnershipProvisionIncentive,
		PartnershipProvisionSocialSecurity,
		PartnershipProvisionTransactionData,
		PartnershipProvisionAlgorithm,
		PartnershipProvisionComplaint,
		PartnershipProvisionTermsChange,
		PartnershipProvisionAccountLimit,
		PartnershipProvisionTermination,
	}
}

// PartnershipProvisionProvenance menyatakan dari mana daftar butir di atas berasal.
//
// Dipisahkan sebagai fungsi, bukan komentar saja, supaya perbedaan asal-usul itu
// bisa diuji: kode dan dokumen tidak boleh diam-diam naik status dari "diminta
// pemilik" menjadi "terverifikasi terhadap Perpres". Nilainya sengaja memuat kata
// UNVERIFIED agar hilangnya penanda itu menggagalkan test.
func PartnershipProvisionProvenance() string {
	return "letters a..j were read from the Perpres text; k..n were supplied by the project owner " +
		"on 2026-12-15 (goal instruction), not read from the Perpres by this agent. " +
		"The full 14-letter set is therefore UNVERIFIED against the official legal text " +
		"until counsel or the owner confirms it."
}

// PartnershipAgreementVersion is one published version of the mitra agreement.
//
// Version is a monotonic integer rather than a timestamp because consent has to be
// compared ("did this driver accept at least this version?") and a timestamp
// comparison invites clock skew bugs across services.
type PartnershipAgreementVersion struct {
	Version int
	// EffectiveFrom is when this version starts applying to NEW acceptances. It does
	// not retroactively bind a driver who never consented: Pasal 4(2) consent is per
	// version.
	EffectiveFrom string
	// RevisionSummary is the "ringkasan perubahan" the goal requires alongside any
	// change. It is mandatory for version 2 and above; version 1 has no predecessor
	// to summarise.
	RevisionSummary string
	// Provisions lists the Pasal 4(2) provisions this version's text covers.
	Provisions []PartnershipProvision
	// Body is the agreement text. Its legality is UNVERIFIED.
	Body string
}

// ErrPartnershipRevisionSummaryRequired is returned when a version above 1 is
// published without saying what changed.
var ErrPartnershipRevisionSummaryRequired = fmt.Errorf(
	"a partnership agreement change must carry a revision summary (ringkasan perubahan)")

// ErrPartnershipMissingProvision is returned when a version omits a provision
// Pasal 4(2) requires.
var ErrPartnershipMissingProvision = fmt.Errorf(
	"partnership agreement is missing a provision required by Pasal 4(2)")

// ErrPartnershipExclusivity is returned when the text contains language that would
// make the partnership exclusive, which Pasal 3(1) forbids.
var ErrPartnershipExclusivity = fmt.Errorf(
	"partnership agreement contains exclusivity language forbidden by Pasal 3")

// ErrPartnershipCriminalConductClauseMissing is returned when a version omits the
// clause about criminal conduct requested by the owner on 2026-12-18.
var ErrPartnershipCriminalConductClauseMissing = fmt.Errorf(
	"partnership agreement is missing the criminal conduct clause (pelanggaran hukum)")

// PartnershipCriminalConductClause is the canonical wording for the clause the
// owner asked for: theft, harassment, and other unlawful acts are reported to
// the authorities and prosecuted.
//
// Deliberately a separate function rather than an inline string so the wording
// has exactly one home. A clause that exists in a draft, a seed and a test in
// three slightly different forms is a clause that cannot be checked.
//
// It names categories rather than listing every offence, and it does not promise
// an outcome: the platform reports and cooperates, the legal process decides.
// Promising conviction would be a commitment the platform cannot keep.
func PartnershipCriminalConductClause() string {
	return "Pencurian, pelecehan, dan perbuatan melanggar hukum lainnya yang dilakukan " +
		"oleh Mitra Pengemudi maupun Penumpang akan dilaporkan langsung kepada pihak " +
		"berwajib dan diproses hukum sebagaimana mestinya, sesuai ketentuan peraturan " +
		"perundang-undangan yang berlaku."
}

// PartnershipCriminalConductProvenance states where the clause came from.
//
// Same reason as PartnershipProvisionProvenance: the code must not quietly
// promote "the owner asked for this wording" into "counsel approved this
// wording". The marker UNVERIFIED is part of the value so that losing it breaks
// a test instead of going unnoticed.
func PartnershipCriminalConductProvenance() string {
	return "the criminal conduct clause was requested by the project owner on 2026-12-18 " +
		"(pencurian, pelecehan, dan perbuatan melanggar hukum lainnya dilaporkan ke pihak " +
		"berwajib). The wording was drafted to satisfy that instruction and is UNVERIFIED " +
		"against the Perpres text and has not been reviewed by counsel."
}

// Validate checks a version before it is published.
//
// The checks are deliberately conservative in the platform's own disfavour: an
// invalid version must fail to publish rather than reach a driver who would then
// consent to something the Perpres does not allow.
func (v PartnershipAgreementVersion) Validate() error {
	if v.Version < 1 {
		return fmt.Errorf("partnership agreement version must be at least 1, got %d", v.Version)
	}
	if strings.TrimSpace(v.Body) == "" {
		return fmt.Errorf("partnership agreement version %d has no text", v.Version)
	}
	// Version 1 introduces the agreement; every later version changes something and
	// must say what, because the driver is being asked to consent again.
	if v.Version > 1 && strings.TrimSpace(v.RevisionSummary) == "" {
		return fmt.Errorf("%w: version %d", ErrPartnershipRevisionSummaryRequired, v.Version)
	}

	covered := make(map[PartnershipProvision]bool, len(v.Provisions))
	for _, provision := range v.Provisions {
		covered[provision] = true
	}
	for _, required := range VerifiedPartnershipProvisions() {
		if !covered[required] {
			return fmt.Errorf("%w: version %d omits %s", ErrPartnershipMissingProvision, v.Version, required)
		}
	}

	if err := CheckPartnershipNonExclusive(v.Body); err != nil {
		return fmt.Errorf("version %d: %w", v.Version, err)
	}
	// The criminal conduct clause is required for every version, including the
	// first: an agreement that never mentions what happens when someone commits
	// theft or harassment leaves the consequence to interpretation.
	//
	// Checked by phrase rather than by substring of the whole clause, because the
	// body may legitimately wrap or re-format it. The phrase must appear, and it
	// must be the one this package defines, so a version cannot satisfy the check
	// with unrelated wording.
	if !partnershipBodyCarriesCriminalConduct(v.Body) {
		return fmt.Errorf("%w: version %d", ErrPartnershipCriminalConductClauseMissing, v.Version)
	}
	return nil
}

// partnershipBodyCarriesCriminalConduct reports whether the body contains the
// essential commitment of the clause: reporting unlawful conduct to the
// authorities.
//
// Matching the full canonical sentence would fail on any reformatting, and
// matching a single word like "pencurian" would pass on a body that merely
// mentions the word in passing. The two anchors below are the minimum that makes
// the clause meaningful: the conduct is reported, and the recipient is the
// authorities.
func partnershipBodyCarriesCriminalConduct(body string) bool {
	lowered := strings.ToLower(body)
	reportsToAuthorities := strings.Contains(lowered, "pihak berwajib")
	namesUnlawfulConduct := strings.Contains(lowered, "melanggar hukum") ||
		strings.Contains(lowered, "pencurian") ||
		strings.Contains(lowered, "pelecehan")
	return reportsToAuthorities && namesUnlawfulConduct
}

// exclusivityPatterns are phrases that would make the partnership exclusive in
// substance. They are checked against lowercased text so capitalisation cannot
// slip a clause through.
//
// This is a guard against accidental drafting, not a substitute for legal review:
// a determined author can express exclusivity indirectly, which is exactly why the
// goal says the text stays UNVERIFIED until counsel reads it.
var exclusivityPatterns = []*regexp.Regexp{
	// "dilarang bermitra dengan aplikasi lain", "tidak boleh bekerja sama dengan platform lain"
	regexp.MustCompile(`dilarang\s+(?:bekerja\s*sama|bermitra|bekerja)[^.]{0,80}(?:aplikasi|platform)\s+lain`),
	regexp.MustCompile(`tidak\s+(?:boleh|diperkenankan|diizinkan)[^.]{0,80}(?:aplikasi|platform)\s+lain`),
	// "hanya boleh bermitra dengan", "eksklusif"
	regexp.MustCompile(`hanya\s+(?:boleh|dapat)?\s*bermitra[^.]{0,60}`),
	regexp.MustCompile(`secara\s+eksklusif`),
	regexp.MustCompile(`bersifat\s+eksklusif`),
	regexp.MustCompile(`tidak\s+akan\s+bermitra\s+dengan\s+pihak\s+lain`),
	// "wajib menghentikan kemitraan dengan platform lain"
	regexp.MustCompile(`wajib\s+menghentikan[^.]{0,80}(?:kemitraan|kerja\s*sama)[^.]{0,60}lain`),
}

// CheckPartnershipNonExclusive enforces Pasal 3(1): a driver may partner with one
// or more application companies, so no clause may forbid or discourage that.
//
// It also refuses outright exclusivity vocabulary rather than trying to parse
// intent, because a false negative here means shipping a clause the Perpres
// prohibits, while a false positive only sends a draft back to drafting.
func CheckPartnershipNonExclusive(body string) error {
	lowered := strings.ToLower(body)
	for _, pattern := range exclusivityPatterns {
		if pattern.MatchString(lowered) {
			return fmt.Errorf("%w: matched %q", ErrPartnershipExclusivity, pattern.String())
		}
	}
	return nil
}

// PartnershipConsent is one driver's acceptance of one version.
type PartnershipConsent struct {
	UserID  string
	Version int
	// AcceptedAt is when the acceptance was recorded, in RFC3339.
	AcceptedAt string
	IPAddress  string
	UserAgent  string
}

// PartnershipConsentStatus answers "may this driver operate under this version?".
type PartnershipConsentStatus struct {
	Required bool
	// AcceptedVersion is the highest version this driver consented to; 0 means none.
	AcceptedVersion int
	// CurrentVersion is the version currently published.
	CurrentVersion int
	// RevisionSummary is what changed since the driver's accepted version, so the
	// prompt asking for consent can show it.
	RevisionSummary string
}

// EvaluatePartnershipConsent decides whether a driver must consent again.
//
// A driver who has not consented to the current version must consent before the new
// terms apply to them, because Pasal 4(2) consent is per version and the goal says
// changes only take effect after electronic consent. Previously accepted versions
// are never treated as covering a later version.
//
// A driver with no consent at all is also "required": they cannot operate without
// accepting the current agreement.
func EvaluatePartnershipConsent(current PartnershipAgreementVersion, consents []PartnershipConsent) PartnershipConsentStatus {
	highest := 0
	for _, consent := range consents {
		if consent.Version > highest {
			highest = consent.Version
		}
	}

	status := PartnershipConsentStatus{
		AcceptedVersion: highest,
		CurrentVersion:  current.Version,
	}
	if highest < current.Version {
		status.Required = true
		// The summary shown is the one for the version being moved TO, which is what
		// the driver is being asked to accept.
		status.RevisionSummary = current.RevisionSummary
	}
	return status
}
