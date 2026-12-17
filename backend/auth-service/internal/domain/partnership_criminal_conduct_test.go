package domain

import (
	"strings"
	"testing"
)

// Klausul pelanggaran hukum — permintaan pemilik 2026-12-18.
//
// Pemilik meminta perjanjian kemitraan memuat ketentuan bahwa pencurian,
// pelecehan, dan perbuatan melanggar hukum lainnya dilaporkan langsung ke pihak
// berwajib dan diproses hukum sebagaimana mestinya.
//
// Dua keputusan yang membentuk implementasinya:
//
//  1. **Bukan surat baru.** Daftar a–n berasal dari Pasal 4(2) Perpres. Menambah
//     surat "o" akan membuat daftar itu menyimpang dari sumbernya. Klausul ini
//     karena itu masuk sebagai SYARAT SUBSTANSI pada isi perjanjian, bukan butir
//     baru dalam daftar pasal.
//  2. **Asalnya dicatat.** Teks ini berasal dari pemilik, bukan dari pembacaan
//     Perpres oleh agent. Penanda asalnya dijaga fungsi tersendiri supaya tidak
//     diam-diam naik status menjadi "terverifikasi hukum".

// Teks kanonis harus menyebut ketiga hal yang diminta pemilik.
func TestPartnershipCriminalConductClauseCoversOwnerRequest(t *testing.T) {
	clause := PartnershipCriminalConductClause()
	lowered := strings.ToLower(clause)

	for _, want := range []string{"pencurian", "pelecehan", "melanggar hukum"} {
		if !strings.Contains(lowered, want) {
			t.Fatalf("klausul tidak menyebut %q: %s", want, clause)
		}
	}
	for _, want := range []string{"pihak berwajib", "proses hukum"} {
		if !strings.Contains(lowered, want) {
			t.Fatalf("klausul tidak menyebut tindak lanjut %q: %s", want, clause)
		}
	}
}

// Klausul ini tidak boleh mengubah sifat non-eksklusif kemitraan.
func TestPartnershipCriminalConductClauseIsNotExclusive(t *testing.T) {
	if err := CheckPartnershipNonExclusive(PartnershipCriminalConductClause()); err != nil {
		t.Fatalf("klausul pelanggaran hukum dianggap eksklusif: %v", err)
	}
}

// Perjanjian tanpa klausul ini harus gagal validasi.
//
// Alasannya bukan kerapian: perjanjian yang tidak menyebut tindak lanjut
// pelanggaran hukum meninggalkan celah tafsir tentang apa yang terjadi bila
// pengemudi atau penumpang melakukan pencurian atau pelecehan. Pemilik meminta
// akibat hukumnya dinyatakan, bukan disimpulkan.
func TestPartnershipAgreementRequiresCriminalConductClause(t *testing.T) {
	version := PartnershipAgreementVersion{
		Version:         1,
		EffectiveFrom:   "2026-12-18",
		Provisions:      VerifiedPartnershipProvisions(),
		RevisionSummary: "",
		Body:            strings.Repeat("Ketentuan kemitraan yang sah. ", 20),
	}
	if err := version.Validate(); err == nil {
		t.Fatal("perjanjian tanpa klausul pelanggaran hukum lolos validasi")
	} else if !strings.Contains(strings.ToLower(err.Error()), "pelanggaran hukum") {
		t.Fatalf("error tidak menjelaskan klausul yang hilang: %v", err)
	}
}

// Perjanjian yang memuat klausul itu lolos.
func TestPartnershipAgreementAcceptsCriminalConductClause(t *testing.T) {
	version := PartnershipAgreementVersion{
		Version:       1,
		EffectiveFrom: "2026-12-18",
		Provisions:    VerifiedPartnershipProvisions(),
		Body:          "Ketentuan kemitraan yang sah. " + PartnershipCriminalConductClause(),
	}
	if err := version.Validate(); err != nil {
		t.Fatalf("perjanjian dengan klausul lengkap ditolak: %v", err)
	}
}

// Asal klausul dicatat dan memuat penanda UNVERIFIED, sama seperti daftar surat
// k–n: teks dari pemilik belum berarti teks yang sudah ditinjau konselor hukum.
func TestPartnershipCriminalConductProvenanceIsExplicit(t *testing.T) {
	provenance := PartnershipCriminalConductProvenance()
	if !strings.Contains(provenance, "UNVERIFIED") {
		t.Fatalf("asal klausul tidak menandai status belum terverifikasi: %q", provenance)
	}
	// Ditulis dalam bahasa Inggris mengikuti PartnershipProvisionProvenance yang
	// sudah ada; yang penting sumbernya disebut, bukan bahasanya.
	lowered := strings.ToLower(provenance)
	if !strings.Contains(lowered, "owner") && !strings.Contains(lowered, "pemilik") {
		t.Fatalf("asal klausul tidak menyebut sumbernya (owner/pemilik): %q", provenance)
	}
}
