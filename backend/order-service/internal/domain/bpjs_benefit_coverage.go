package domain

import (
	"context"
	"fmt"
)

// L8 / PP 50/2025 — CAKUPAN MANFAAT jaminan sosial pengemudi.
//
// Sebelumnya hanya BESARAN IURAN yang terbukti. Manfaat yang dijanjikan kepada
// pengemudi — santunan kematian, beasiswa anak, biaya pemakaman — tidak pernah
// dihitung di mana pun, sehingga angka seperti "48x upah" hanya hidup di dokumen.
// Padahal angka itulah yang menentukan eksposur perusahaan bila terjadi kematian.
// Eksposur yang tidak dihitung tidak bisa dikelola sebagai risiko.
//
// Sumber angka (BPJS Ketenagakerjaan):
//   - JKK: santunan kematian 48x upah, beasiswa maksimal Rp174 juta untuk 2 anak
//     (artikel "Besaran Iuran BPJS Ketenagakerjaan untuk Peserta Bukan Penerima
//     Upah BPU", 26 Mar 2026).
//   - JKM: uang tunai Rp42 juta berupa santunan kematian, biaya pemakaman, dan
//     santunan berkala; beasiswa maksimal Rp174 juta untuk 2 anak.
//
// Seluruh angka ini KONFIGURASI, bukan konstanta, karena BPJS dapat mengubahnya
// dan angka yang ditanam akan menjadi salah tanpa ada yang tahu. Default di bawah
// mencerminkan angka resmi yang terbaca; nilai config selalu menang.

const (
	// BPJSKeyJKKDeathMultiplier adalah pengali santunan kematian JKK terhadap upah.
	BPJSKeyJKKDeathMultiplier = "bpjstk_jkk_death_benefit_multiplier"
	// BPJSKeyJKMCashBenefitIDR adalah manfaat tunai JKM (santunan + pemakaman +
	// santunan berkala).
	BPJSKeyJKMCashBenefitIDR = "bpjstk_jkm_cash_benefit_idr"
	// BPJSKeyScholarshipMaxIDR adalah plafon beasiswa per penerima.
	BPJSKeyScholarshipMaxIDR = "bpjstk_scholarship_max_idr"
	// BPJSKeyScholarshipMaxChildren adalah jumlah anak yang berhak atas beasiswa.
	BPJSKeyScholarshipMaxChildren = "bpjstk_scholarship_max_children"
)

// Default nilai cakupan manfaat menurut sumber resmi di atas.
const (
	BPJSDefaultJKKDeathMultiplier     = 48
	BPJSDefaultJKMCashBenefitIDR      = 42_000_000
	BPJSDefaultScholarshipMaxIDR      = 174_000_000
	BPJSDefaultScholarshipMaxChildren = 2
)

// BPJSBenefitCoverage adalah cakupan manfaat yang berlaku satu perhitungan.
//
// Dibawa sebagai nilai, bukan dibaca ulang di tengah perhitungan: satu laporan
// harus memakai satu set angka walaupun admin mengubah config pada saat yang sama.
type BPJSBenefitCoverage struct {
	JKKDeathMultiplier     int
	JKMCashBenefitIDR      int
	ScholarshipMaxIDR      int
	ScholarshipMaxChildren int
}

// DefaultBPJSBenefitCoverage returns the figures read from BPJS.
func DefaultBPJSBenefitCoverage() BPJSBenefitCoverage {
	return BPJSBenefitCoverage{
		JKKDeathMultiplier:     BPJSDefaultJKKDeathMultiplier,
		JKMCashBenefitIDR:      BPJSDefaultJKMCashBenefitIDR,
		ScholarshipMaxIDR:      BPJSDefaultScholarshipMaxIDR,
		ScholarshipMaxChildren: BPJSDefaultScholarshipMaxChildren,
	}
}

// LoadBPJSBenefitCoverage reads the coverage from configuration.
//
// Config yang ada tetapi isinya mustahil ditolak dengan error, bukan diganti
// default: pengelola risiko yang mengira angkanya sudah berubah, sementara
// perhitungan memakai angka lain, akan salah menilai eksposur.
func LoadBPJSBenefitCoverage(ctx context.Context, cfg ConfigRepository) (BPJSBenefitCoverage, error) {
	coverage := DefaultBPJSBenefitCoverage()
	if cfg == nil {
		return coverage, nil
	}

	coverage.JKKDeathMultiplier = cfg.GetIntConfig(ctx, BPJSKeyJKKDeathMultiplier, coverage.JKKDeathMultiplier)
	coverage.JKMCashBenefitIDR = cfg.GetIntConfig(ctx, BPJSKeyJKMCashBenefitIDR, coverage.JKMCashBenefitIDR)
	coverage.ScholarshipMaxIDR = cfg.GetIntConfig(ctx, BPJSKeyScholarshipMaxIDR, coverage.ScholarshipMaxIDR)
	coverage.ScholarshipMaxChildren = cfg.GetIntConfig(ctx, BPJSKeyScholarshipMaxChildren, coverage.ScholarshipMaxChildren)

	if err := coverage.Validate(); err != nil {
		return BPJSBenefitCoverage{}, err
	}
	return coverage, nil
}

// Validate refuses coverage that cannot describe a real obligation.
func (c BPJSBenefitCoverage) Validate() error {
	if c.JKKDeathMultiplier < 0 {
		return fmt.Errorf("%s must not be negative, got %d", BPJSKeyJKKDeathMultiplier, c.JKKDeathMultiplier)
	}
	if c.JKMCashBenefitIDR < 0 {
		return fmt.Errorf("%s must not be negative, got %d", BPJSKeyJKMCashBenefitIDR, c.JKMCashBenefitIDR)
	}
	if c.ScholarshipMaxIDR < 0 {
		return fmt.Errorf("%s must not be negative, got %d", BPJSKeyScholarshipMaxIDR, c.ScholarshipMaxIDR)
	}
	if c.ScholarshipMaxChildren < 0 {
		return fmt.Errorf("%s must not be negative, got %d", BPJSKeyScholarshipMaxChildren, c.ScholarshipMaxChildren)
	}
	return nil
}

// JKKDeathBenefitIDR returns the death benefit for a monthly wage.
//
// A non-positive wage yields zero rather than a negative benefit. The multiplier
// is applied to the wage as given: unlike the contribution, which uses a tier
// base, the benefit follows the wage the participant is registered with.
func (c BPJSBenefitCoverage) JKKDeathBenefitIDR(monthlyWageIDR int) int {
	if monthlyWageIDR <= 0 {
		return 0
	}
	return monthlyWageIDR * c.JKKDeathMultiplier
}

// ScholarshipTotalIDR returns the scholarship available for a number of children.
//
// The figure is a TOTAL ceiling, not an amount per child: BPJS states "beasiswa
// maksimal Rp174 juta untuk 2 orang anak", i.e. up to Rp174 million for two
// children. Multiplying it by the number of children - which this function did
// before a test caught it - doubled the stated obligation to Rp348 million for
// three children.
//
// That matters because this number drives the risk register. Overstating exposure
// by a factor of two is as wrong as understating it: one makes the company reserve
// money it does not owe, the other leaves it short.
func (c BPJSBenefitCoverage) ScholarshipTotalIDR(children int) int {
	if children <= 0 || c.ScholarshipMaxChildren <= 0 {
		return 0
	}
	// Having at least one eligible child unlocks the ceiling; the ceiling itself
	// does not grow with each additional child.
	return c.ScholarshipMaxIDR
}

// DeathExposureIDR returns the total cash exposure for one death: the JKK death
// benefit plus the JKM cash benefit.
//
// Scholarship is deliberately excluded because it depends on how many children
// the participant has, which is not a property of the wage. Mixing them would
// produce an "exposure" that silently assumes a family size.
func (c BPJSBenefitCoverage) DeathExposureIDR(monthlyWageIDR int) int {
	return c.JKKDeathBenefitIDR(monthlyWageIDR) + c.JKMCashBenefitIDR
}
