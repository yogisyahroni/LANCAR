package domain_test

import (
	"context"
	"testing"

	"tembus/order-service/internal/domain"
)

// L8 / PP 50/2025 — CAKUPAN MANFAAT, bukan hanya iuran.
//
// Sebelumnya hanya besaran iuran yang terbukti; manfaat yang dijanjikan belum
// dihitung di mana pun, sehingga angka seperti "santunan 48x upah" hanya hidup di
// dokumen. Padahal angka itu yang menentukan eksposur perusahaan bila terjadi
// kematian — dan eksposur yang tidak dihitung tidak bisa dikelola.
//
// Sumber angka (BPJS Ketenagakerjaan, artikel iuran BPU 26 Mar 2026 dan artikel
// diskon 50% 19 Feb 2026):
//   - JKK: santunan kematian 48x upah, beasiswa maksimal Rp174 juta untuk 2 anak.
//   - JKM: uang tunai Rp42 juta (santunan kematian, biaya pemakaman, santunan
//     berkala), beasiswa maksimal Rp174 juta untuk 2 anak.
//
// Seluruh angka ini KONFIGURASI, karena ia bergerak: BPJS dapat mengubahnya, dan
// angka yang ditanam akan menjadi salah tanpa ada yang tahu.

// Nilai default harus mencerminkan angka resmi yang terbaca.
func TestBPJSBenefitDefaultsMatchOfficialFigures(t *testing.T) {
	b := domain.DefaultBPJSBenefitCoverage()
	if b.JKKDeathMultiplier != 48 {
		t.Fatalf("pengali santunan JKK = %d, want 48", b.JKKDeathMultiplier)
	}
	if b.ScholarshipMaxIDR != 174_000_000 {
		t.Fatalf("beasiswa = %d, want 174.000.000", b.ScholarshipMaxIDR)
	}
	if b.JKMCashBenefitIDR != 42_000_000 {
		t.Fatalf("manfaat JKM = %d, want 42.000.000", b.JKMCashBenefitIDR)
	}
	if b.ScholarshipMaxChildren != 2 {
		t.Fatalf("jumlah anak = %d, want 2", b.ScholarshipMaxChildren)
	}
}

// Nilai config MENANG atas default.
func TestBPJSBenefitCoverageFromConfigWins(t *testing.T) {
	cfg := newFakeConfig()
	cfg.ints[domain.BPJSKeyJKKDeathMultiplier] = 50
	cfg.ints[domain.BPJSKeyScholarshipMaxIDR] = 200_000_000
	cfg.ints[domain.BPJSKeyJKMCashBenefitIDR] = 45_000_000
	cfg.ints[domain.BPJSKeyScholarshipMaxChildren] = 3

	b, err := domain.LoadBPJSBenefitCoverage(context.Background(), cfg)
	if err != nil {
		t.Fatalf("membaca config gagal: %v", err)
	}
	if b.JKKDeathMultiplier != 50 || b.ScholarshipMaxIDR != 200_000_000 ||
		b.JKMCashBenefitIDR != 45_000_000 || b.ScholarshipMaxChildren != 3 {
		t.Fatalf("nilai config tidak dipakai: %+v", b)
	}
}

// Angka mustahil ditolak, bukan dipakai diam-diam.
func TestBPJSBenefitCoverageRejectsImpossibleConfig(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*fakeConfig)
	}{
		{"pengali negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyJKKDeathMultiplier] = -1 }},
		{"beasiswa negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyScholarshipMaxIDR] = -1 }},
		{"manfaat JKM negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyJKMCashBenefitIDR] = -1 }},
		{"jumlah anak negatif", func(c *fakeConfig) { c.ints[domain.BPJSKeyScholarshipMaxChildren] = -1 }},
	}
	for _, tc := range cases {
		cfg := newFakeConfig()
		tc.setup(cfg)
		if _, err := domain.LoadBPJSBenefitCoverage(context.Background(), cfg); err == nil {
			t.Fatalf("%s: nilai ngawur diterima", tc.name)
		}
	}
}

// Santunan kematian JKK dihitung dari upah, dengan batas atas.
func TestBPJSJKKDeathBenefitComputation(t *testing.T) {
	b := domain.DefaultBPJSBenefitCoverage()

	// 48 x Rp1.200.000 = Rp57.600.000.
	if got := b.JKKDeathBenefitIDR(1_200_000); got != 57_600_000 {
		t.Fatalf("santunan JKK = %d, want 57.600.000", got)
	}
	// Upah nol/negatif tidak menghasilkan manfaat negatif.
	for _, wage := range []int{-1000, 0} {
		if got := b.JKKDeathBenefitIDR(wage); got < 0 {
			t.Fatalf("upah %d menghasilkan santunan negatif %d", wage, got)
		}
	}
}

// Beasiswa dibatasi jumlah anak dan plafon per penerima.
func TestBPJSScholarshipIsBoundedByChildrenAndCap(t *testing.T) {
	b := domain.DefaultBPJSBenefitCoverage()

	// Satu anak: plafon penuh tersedia.
	if got := b.ScholarshipTotalIDR(1); got != 174_000_000 {
		t.Fatalf("beasiswa 1 anak = %d, want 174.000.000", got)
	}
	// Tiga anak: hanya dua yang dihitung, sesuai ketentuan "maksimal 2 anak".
	if got := b.ScholarshipTotalIDR(3); got != 174_000_000 {
		t.Fatalf("beasiswa 3 anak = %d, want 174.000.000 (maksimal 2 anak, bukan 3)", got)
	}
	// Nol anak: tidak ada beasiswa.
	if got := b.ScholarshipTotalIDR(0); got != 0 {
		t.Fatalf("beasiswa 0 anak = %d, want 0", got)
	}
}

// Eksposur total yang ditanggung bila terjadi kematian.
func TestBPJSTotalExposureCombinesBothPrograms(t *testing.T) {
	b := domain.DefaultBPJSBenefitCoverage()

	// JKK 48 x 1.200.000 = 57.600.000, ditambah JKM 42.000.000 = 99.600.000.
	// Beasiswa dihitung terpisah karena syaratnya (anak) berbeda.
	got := b.DeathExposureIDR(1_200_000)
	if got != 99_600_000 {
		t.Fatalf("eksposur = %d, want 99.600.000 (JKK 57.600.000 + JKM 42.000.000)", got)
	}
}
