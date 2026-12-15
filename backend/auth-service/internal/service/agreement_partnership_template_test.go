package service

import (
	"strings"
	"testing"

	"tembus/auth-service/internal/domain"
)

// L5 / Perpres 27/2026 Pasal 4(2) and 26 huruf b.
//
// The domain validator proves the RULE. These tests prove the document a driver
// actually receives: the real template, rendered the way CreateCourierAgreement
// renders it, must carry every verified provision and must not contain exclusivity
// language. A mechanism nobody wired to the template would pass the domain tests
// while shipping a five-clause agreement — which is exactly the gap that existed
// before this change.

// renderIssuedMitraAgreement renders the real template with the real data shape.
func renderIssuedMitraAgreement(t *testing.T) (string, domain.PartnershipAgreementVersion) {
	t.Helper()
	svc := &AgreementService{}
	version := CurrentPartnershipAgreementVersion()
	if err := version.Validate(); err != nil {
		t.Fatalf("the current published version is not issuable: %v", err)
	}

	html, err := svc.renderAgreementHTML("mitra_agreement", map[string]interface{}{
		"NamaLengkap":        "Budi Santoso",
		"NIK":                "3171234567890001",
		"NomorHP":            "081234567890",
		"Email":              "budi@example.test",
		"Tanggal":            "12 Desember 2026",
		"Waktu":              "21:00 WIB",
		"Platform":           "TEMBUS",
		"PT":                 "PT TEMBUS LINTAS TEKNOLOGI",
		"VersiPerjanjian":    version.Version,
		"RingkasanPerubahan": version.RevisionSummary,
	})
	if err != nil {
		t.Fatalf("render mitra agreement: %v", err)
	}
	return html, version
}

// Every verified provision must be visible in the issued text, under its own clause.
// The clause headings name the letter so a reviewer can check coverage by reading.
func TestIssuedMitraAgreementCoversEveryVerifiedProvision(t *testing.T) {
	html, _ := renderIssuedMitraAgreement(t)

	// Each letter a..n must appear as an explicit reference in the document.
	letters := []string{
		"Pasal 4 ayat (2) huruf a",
		"Pasal 4 ayat (2) huruf b",
		"Pasal 4 ayat (2) huruf c",
		"Pasal 4 ayat (2) huruf d",
		"Pasal 4 ayat (2) huruf e",
		"Pasal 4 ayat (2) huruf f",
		"Pasal 4 ayat (2) huruf g",
		"Pasal 4 ayat (2) huruf h",
		"Pasal 4 ayat (2) huruf i",
		"Pasal 4 ayat (2) huruf j",
		"Pasal 4 ayat (2) huruf k",
		"Pasal 4 ayat (2) huruf l",
		"Pasal 4 ayat (2) huruf m",
		"Pasal 4 ayat (2) huruf n",
	}
	for _, letter := range letters {
		if !strings.Contains(html, letter) {
			t.Fatalf("issued agreement does not reference %q; that provision is not in the document", letter)
		}
	}

	// And the provision list the version claims must be the same set.
	verified := domain.VerifiedPartnershipProvisions()
	if len(verified) != len(letters) {
		t.Fatalf("verified provisions = %d but the document was checked for %d letters",
			len(verified), len(letters))
	}

	// Butir k..n berasal dari instruksi pemilik, bukan dari pembacaan teks Perpres.
	// Naskah yang dikirim ke driver WAJIB menyatakan itu; kalau penandanya hilang,
	// driver membaca klaim kelengkapan yang tidak pernah dibuat siapa pun.
	if !strings.Contains(html, "belum diverifikasi") {
		t.Fatal("naskah tidak menyatakan bahwa butir k..n belum diverifikasi terhadap teks resmi")
	}
	if !strings.Contains(html, "14 pasal") && !strings.Contains(html, "a sampai n") {
		t.Fatal("naskah tidak menyebut cakupan 14 butir (a sampai n)")
	}
}

// Pasal 3(1): the issued document must state non-exclusivity and must not contain any
// prohibited clause. Checked on the rendered HTML, not on a constant.
func TestIssuedMitraAgreementIsNonExclusiveInItsActualText(t *testing.T) {
	html, _ := renderIssuedMitraAgreement(t)

	if err := domain.CheckPartnershipNonExclusive(html); err != nil {
		t.Fatalf("issued agreement contains exclusivity language: %v", err)
	}
	if !strings.Contains(strings.ToLower(html), "non-eksklusif") {
		t.Fatal("issued agreement does not state that the partnership is non-exclusive")
	}
	// The right to partner with others must be stated affirmatively, not merely
	// absent from the prohibitions.
	if !strings.Contains(html, "1 (satu) atau lebih Perusahaan Aplikasi") {
		t.Fatal("issued agreement does not state the driver may partner with one or more application companies")
	}
}

// The version the driver consents to must appear on the document, otherwise the
// stored record cannot be tied to the text the driver read.
func TestIssuedMitraAgreementShowsItsVersion(t *testing.T) {
	html, version := renderIssuedMitraAgreement(t)
	if !strings.Contains(html, "Versi Perjanjian") {
		t.Fatal("issued agreement does not display its version")
	}
	if version.Version <= 0 {
		t.Fatalf("current version = %d, want at least 1", version.Version)
	}
}

// The document must carry the UNVERIFIED notice while the wording awaits legal
// review. If this test ever fails because the notice was removed, that removal is a
// claim of legal verification nobody made.
func TestIssuedMitraAgreementCarriesUnverifiedNotice(t *testing.T) {
	html, _ := renderIssuedMitraAgreement(t)
	if !strings.Contains(html, "UNVERIFIED") {
		t.Fatal("issued agreement lost its UNVERIFIED notice; that would imply legal review happened")
	}
	if !strings.Contains(html, "belum ditinjau penasihat hukum") {
		t.Fatal("issued agreement no longer says the text has not been reviewed by legal counsel")
	}
}

// The fee clauses must match L1: the 8% cap is stated against Biaya Jasa Layanan
// Transportasi, and the two components are itemised separately. A template that
// stated a different number would contradict the settlement enforcement in
// order-service.
func TestIssuedMitraAgreementStatesEightPercentCap(t *testing.T) {
	html, _ := renderIssuedMitraAgreement(t)
	if !strings.Contains(html, "8% (delapan persen)") {
		t.Fatal("issued agreement does not state the 8% application fee ceiling")
	}
	if !strings.Contains(html, "Biaya Jasa Layanan Transportasi") {
		t.Fatal("issued agreement does not name the base the ceiling applies to")
	}
	// Itemisation is what Pasal 11 ayat (2) requires of the receipt, and the agreement
	// has to promise the same thing the receipt delivers.
	if !strings.Contains(html, "dirinci secara terpisah") {
		t.Fatal("issued agreement does not require the two fee components to be itemised separately")
	}
}

// A version bumped without a summary must not issue. This is the rule that keeps a
// driver from being asked to consent to unknown changes.
func TestInvalidCurrentVersionWouldBlockIssuance(t *testing.T) {
	broken := CurrentPartnershipAgreementVersion()
	broken.Version = 2
	broken.RevisionSummary = ""
	if err := broken.Validate(); err == nil {
		t.Fatal("a version above 1 without a revision summary must not be issuable")
	}
}

// The template must not be able to drop the non-exclusivity clause silently: that
// clause is the only thing making the document lawful under Pasal 3(1).
func TestMitraTemplateContainsNonExclusivityClause(t *testing.T) {
	if !strings.Contains(mitraAgreementTemplate, "NON-EKSKLUSIF") {
		t.Fatal("mitra template no longer contains the non-exclusivity statement")
	}
}
