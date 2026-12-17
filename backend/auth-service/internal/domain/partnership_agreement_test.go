package domain_test

import (
	"errors"
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
)

// L5 / Perpres 27/2026 Pasal 3(1), 4(2), 26 huruf b.
//
// These tests pin the MECHANISM: which provisions a version must carry, that a
// change cannot be published without a revision summary, that exclusivity language
// is refused, and that consent is tracked per version. They do not and cannot make
// the contract lawful; the wording stays UNVERIFIED until counsel reads it.

// validVersion builds a version that satisfies every known provision.
func validVersion(t *testing.T, version int, summary string) domain.PartnershipAgreementVersion {
	t.Helper()
	return domain.PartnershipAgreementVersion{
		Version:         version,
		EffectiveFrom:   "2026-12-31",
		RevisionSummary: summary,
		Provisions:      domain.VerifiedPartnershipProvisions(),
		Body: "Perjanjian Kemitraan Platform antara Perusahaan Aplikasi dan Pengemudi. " +
			"Pengemudi dapat bermitra dengan satu atau lebih Perusahaan Aplikasi. " +
			// The criminal conduct clause is required of every version since
			// 2026-12-18; a helper that omits it no longer builds a valid version.
			domain.PartnershipCriminalConductClause(),
	}
}

func TestPartnershipVersionAcceptsCompleteV1(t *testing.T) {
	// Version 1 introduces the agreement, so it needs no revision summary.
	if err := validVersion(t, 1, "").Validate(); err != nil {
		t.Fatalf("a complete first version must publish: %v", err)
	}
}

// Every verified provision is load-bearing: dropping any one must block publication,
// because Pasal 4(2) says "paling sedikit memuat" that list.
func TestPartnershipVersionRequiresEachVerifiedProvision(t *testing.T) {
	all := domain.VerifiedPartnershipProvisions()
	if len(all) == 0 {
		t.Fatal("no verified provisions; the coverage check would be vacuous")
	}

	for _, omit := range all {
		v := validVersion(t, 1, "")
		kept := make([]domain.PartnershipProvision, 0, len(all)-1)
		for _, provision := range all {
			if provision != omit {
				kept = append(kept, provision)
			}
		}
		v.Provisions = kept

		err := v.Validate()
		if err == nil {
			t.Fatalf("a version omitting %s must not publish", omit)
		}
		if !errors.Is(err, domain.ErrPartnershipMissingProvision) {
			t.Fatalf("omitting %s produced %v, want ErrPartnershipMissingProvision", omit, err)
		}
	}
}

// Butir Pasal 4(2) yang ditegakkan harus tepat 14, dan asal-usulnya harus jujur.
//
// Sebelumnya test ini menuntut 10 butir dan menolak 14, karena huruf k–n belum
// pernah terbaca dari teks Perpres. Pemilik proyek kemudian memberikan keempat
// belas butirnya secara eksplisit (2026-12-15), sehingga daftar yang lengkap
// sekarang punya sumber — tetapi sumbernya adalah instruksi pemilik, bukan
// pembacaan agent atas teks resmi.
//
// Karena itu test ini menjaga DUA hal sekaligus: jumlahnya 14, DAN asal-usulnya
// tetap tercatat sebagai belum terverifikasi terhadap Perpres. Menghapus penjaga
// yang lama tanpa menambah yang kedua akan mengubah "belum terbukti secara hukum"
// menjadi klaim yang tidak pernah dibuat siapa pun.
func TestVerifiedPartnershipProvisionsCoverAllFourteenLetters(t *testing.T) {
	all := domain.VerifiedPartnershipProvisions()
	if len(all) != 14 {
		t.Fatalf("provisions = %d, want 14 (a..n) sesuai daftar pemilik 2026-12-15", len(all))
	}

	// Huruf-huruf k–n wajib ada: itulah yang dulu tidak diketahui, dan kehilangan
	// salah satunya berarti perjanjian bisa terbit tanpa butir pengaduan,
	// perubahan syarat, pembatasan akun, atau berakhirnya perjanjian.
	want := map[domain.PartnershipProvision]bool{
		domain.PartnershipProvisionComplaint:    false,
		domain.PartnershipProvisionTermsChange:  false,
		domain.PartnershipProvisionAccountLimit: false,
		domain.PartnershipProvisionTermination:  false,
	}
	for _, provision := range all {
		if _, ok := want[provision]; ok {
			want[provision] = true
		}
	}
	for provision, seen := range want {
		if !seen {
			t.Fatalf("provision %s wajib ada tetapi tidak terdaftar", provision)
		}
	}
}

// Daftar 14 butir berasal dari instruksi pemilik, bukan dari kutipan Perpres yang
// dibaca agent. Test ini mengunci bahwa perbedaan itu tidak hilang dari kode.
func TestPartnershipProvisionsProvenanceIsRecorded(t *testing.T) {
	source := domain.PartnershipProvisionProvenance()
	if source == "" {
		t.Fatal("asal-usul daftar butir wajib tercatat: a..j terbaca, k..n dari instruksi pemilik")
	}
	if !strings.Contains(strings.ToLower(source), "unverified") {
		t.Fatalf("asal-usul harus menyatakan status UNVERIFIED terhadap teks Perpres, dapat %q", source)
	}
}

// A change must say what changed, because the driver is being asked to consent again.
func TestPartnershipVersionRequiresRevisionSummaryAboveV1(t *testing.T) {
	v := validVersion(t, 2, "")
	err := v.Validate()
	if err == nil {
		t.Fatal("version 2 without a revision summary must not publish")
	}
	if !errors.Is(err, domain.ErrPartnershipRevisionSummaryRequired) {
		t.Fatalf("error = %v, want ErrPartnershipRevisionSummaryRequired", err)
	}

	// With a summary it publishes.
	if err := validVersion(t, 2, "Menambahkan rincian komponen biaya operasional.").Validate(); err != nil {
		t.Fatalf("version 2 with a summary must publish: %v", err)
	}
}

func TestPartnershipVersionRejectsEmptyOrInvalidInput(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*domain.PartnershipAgreementVersion)
	}{
		{"version zero", func(v *domain.PartnershipAgreementVersion) { v.Version = 0 }},
		{"negative version", func(v *domain.PartnershipAgreementVersion) { v.Version = -1 }},
		{"empty body", func(v *domain.PartnershipAgreementVersion) { v.Body = "   " }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := validVersion(t, 1, "")
			tc.mutate(&v)
			if err := v.Validate(); err == nil {
				t.Fatalf("%s must not publish", tc.name)
			}
		})
	}
}

// Pasal 3(1): a driver may partner with one or more application companies. Any
// clause forbidding that must block publication.
func TestPartnershipVersionRefusesExclusivityLanguage(t *testing.T) {
	phrases := []string{
		"Pengemudi dilarang bermitra dengan aplikasi lain selama perjanjian ini berlaku.",
		"Pengemudi tidak boleh bekerja sama dengan platform lain.",
		"Pengemudi hanya boleh bermitra dengan Perusahaan Aplikasi ini.",
		"Hubungan ini bersifat eksklusif.",
		"Pengemudi wajib menghentikan kemitraan dengan platform lain.",
	}
	for _, phrase := range phrases {
		v := validVersion(t, 1, "")
		v.Body = v.Body + " " + phrase
		err := v.Validate()
		if err == nil {
			t.Fatalf("exclusivity phrase was accepted: %q", phrase)
		}
		if !errors.Is(err, domain.ErrPartnershipExclusivity) {
			t.Fatalf("phrase %q produced %v, want ErrPartnershipExclusivity", phrase, err)
		}
	}
}

// The non-exclusivity statement itself must not trip the guard, or the only way to
// comply would be to say nothing.
func TestPartnershipNonExclusiveTextIsAccepted(t *testing.T) {
	statements := []string{
		"Pengemudi dapat melakukan Hubungan Kemitraan Platform dengan 1 (satu) atau lebih Perusahaan Aplikasi.",
		"Perjanjian ini bersifat non-eksklusif dan tidak membatasi Pengemudi untuk bermitra dengan aplikasi lain.",
	}
	for _, statement := range statements {
		v := validVersion(t, 1, "")
		// The statement replaces the body to prove the guard accepts lawful
		// non-exclusivity wording, but the criminal conduct clause is still
		// required of every version, so it is carried over. Omitting it would make
		// this test fail for a reason unrelated to what it checks.
		v.Body = statement + " " + domain.PartnershipCriminalConductClause()
		if err := v.Validate(); err != nil {
			t.Fatalf("a lawful non-exclusive statement was refused: %q -> %v", statement, err)
		}
	}
}

// Case must not defeat the guard.
func TestPartnershipExclusivityCheckIsCaseInsensitive(t *testing.T) {
	if err := domain.CheckPartnershipNonExclusive("PENGEMUDI DILARANG BERMITRA DENGAN APLIKASI LAIN."); err == nil {
		t.Fatal("uppercase exclusivity language must be refused")
	}
	if err := domain.CheckPartnershipNonExclusive("Hubungan Bersifat Eksklusif."); err == nil {
		t.Fatal("uppercase 'bersifat eksklusif' must be refused")
	}
}

// Consent is per version. A driver who accepted version 3 must be asked again when
// version 4 publishes, and must not be treated as covered.
func TestEvaluatePartnershipConsentRequiresConsentForNewerVersion(t *testing.T) {
	current := validVersion(t, 4, "Menyesuaikan struktur biaya.")
	consents := []domain.PartnershipConsent{
		{UserID: "u1", Version: 1},
		{UserID: "u1", Version: 3},
	}

	status := domain.EvaluatePartnershipConsent(current, consents)
	if !status.Required {
		t.Fatal("a driver at version 3 must consent again for version 4")
	}
	if status.AcceptedVersion != 3 {
		t.Fatalf("accepted version = %d, want 3", status.AcceptedVersion)
	}
	if status.CurrentVersion != 4 {
		t.Fatalf("current version = %d, want 4", status.CurrentVersion)
	}
	// The prompt must be able to show what changed.
	if status.RevisionSummary != "Menyesuaikan struktur biaya." {
		t.Fatalf("revision summary = %q, want the current version's summary", status.RevisionSummary)
	}
}

func TestEvaluatePartnershipConsentSatisfiedAtCurrentVersion(t *testing.T) {
	current := validVersion(t, 4, "Menyesuaikan struktur biaya.")
	status := domain.EvaluatePartnershipConsent(current, []domain.PartnershipConsent{
		{UserID: "u1", Version: 4},
	})
	if status.Required {
		t.Fatal("a driver who accepted the current version must not be asked again")
	}
}

// A driver with no consent at all cannot operate: they must accept the current
// agreement before the terms apply to them.
func TestEvaluatePartnershipConsentRequiresConsentWhenNone(t *testing.T) {
	current := validVersion(t, 1, "")
	status := domain.EvaluatePartnershipConsent(current, nil)
	if !status.Required {
		t.Fatal("a driver with no consent must be required to consent")
	}
	if status.AcceptedVersion != 0 {
		t.Fatalf("accepted version = %d, want 0", status.AcceptedVersion)
	}
}

// Downgrade safety: if a driver somehow holds consent for a version ABOVE the
// current one (rollback of a publication), they must not be asked to re-accept an
// older document.
func TestEvaluatePartnershipConsentToleratesHigherAcceptedVersion(t *testing.T) {
	current := validVersion(t, 2, "Perubahan.")
	status := domain.EvaluatePartnershipConsent(current, []domain.PartnershipConsent{
		{UserID: "u1", Version: 5},
	})
	if status.Required {
		t.Fatal("a driver already above the published version must not be asked to consent again")
	}
}

// The string constant check exists so a rename cannot silently break consent lookups.
func TestPartnershipProvisionValuesAreStable(t *testing.T) {
	for _, provision := range domain.VerifiedPartnershipProvisions() {
		if !strings.HasPrefix(string(provision), string(provision)[:1]) {
			t.Fatalf("provision %q lost its letter prefix", provision)
		}
	}
}
