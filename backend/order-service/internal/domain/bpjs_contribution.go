package domain

import (
	"context"
	"fmt"
	"strings"
)

// L8 / Perpres 27/2026 Pasal 14 dan Pasal 26 huruf a, dengan angka dari PP 50/2025.
//
// Seluruh ANGKA ada di konfigurasi, bukan di kode. Sebelumnya tarif ditulis sebagai
// konstanta Go di berkas ini, dan itu keliru untuk angka yang bergerak: periode
// keringanan berakhir Maret 2027, dan sebuah konstanta akan menjadi salah diam-diam
// tanpa ada yang tahu kapan harus berubah. Admin kini dapat mengubahnya lewat
// PATCH /admin/settings/:key tanpa deploy.
//
// Yang TETAP di kode hanya NAMA kunci dan default-nya, karena kode harus punya
// sesuatu untuk dipakai saat baris config belum ada. Default-nya adalah angka
// resmi PP 50/2025 dan ditandai demikian; nilai config selalu menang.
//
// Sumber angka default:
//   - JKK 1% dari dasar penghasilan — BPJS Ketenagakerjaan, "Diskon 50 persen
//     Iuran BPJS Ketenagakerjaan Ini Dia Syaratnya" (19 Feb 2026).
//   - JKM Rp6.800 flat — sumber yang sama.
//   - Keringanan 50% — PP 50/2025 Pasal 4 ayat (1).
//   - Jendela transportasi Januari 2026 – Maret 2027 — PP 50/2025 Pasal 3.

const (
	// BPJSKeyJKKRatePercent adalah tarif JKK dalam persen (integer).
	BPJSKeyJKKRatePercent = "bpjstk_jkk_rate_percent"
	// BPJSKeyJKMContributionIDR adalah iuran JKM per bulan dalam rupiah.
	BPJSKeyJKMContributionIDR = "bpjstk_jkm_contribution_idr"
	// BPJSKeyReliefPercent adalah keringanan iuran dalam persen.
	BPJSKeyReliefPercent = "bpjstk_relief_percent"
	// BPJSKeyReliefFirstMonth adalah bulan pertama keringanan berlaku (YYYY-MM).
	BPJSKeyReliefFirstMonth = "bpjstk_relief_first_month"
	// BPJSKeyReliefLastMonth adalah bulan terakhir keringanan berlaku (YYYY-MM).
	BPJSKeyReliefLastMonth = "bpjstk_relief_last_month"
)

// Default nilai PP 50/2025, dipakai hanya bila baris config belum ada.
const (
	BPJSDefaultJKKRatePercent     = 1
	BPJSDefaultJKMContributionIDR = 6_800
	BPJSDefaultReliefPercent      = 50
	BPJSDefaultReliefFirstMonth   = "2026-01"
	BPJSDefaultReliefLastMonth    = "2027-03"
)

// BPJSRates adalah angka yang benar-benar dipakai satu perhitungan.
//
// Dibawa sebagai nilai, bukan dibaca ulang di tengah perhitungan: satu permintaan
// harus memakai satu set angka, walaupun admin mengubah config pada saat yang sama.
type BPJSRates struct {
	JKKRatePercent     int
	JKMContributionIDR int
	ReliefPercent      int
	ReliefFirstMonth   string
	ReliefLastMonth    string
	// EarningsTiers adalah tabel lapisan dasar penghasilan. Disimpan bersama tarif
	// karena keduanya menentukan angka yang sama: iuran = tarif x dasar lapisan.
	EarningsTiers []BPJSEarningsTier
}

// DefaultBPJSRates returns the PP 50/2025 figures.
func DefaultBPJSRates() BPJSRates {
	return BPJSRates{
		JKKRatePercent:     BPJSDefaultJKKRatePercent,
		JKMContributionIDR: BPJSDefaultJKMContributionIDR,
		ReliefPercent:      BPJSDefaultReliefPercent,
		ReliefFirstMonth:   BPJSDefaultReliefFirstMonth,
		ReliefLastMonth:    BPJSDefaultReliefLastMonth,
		EarningsTiers:      DefaultBPJSEarningsTiers(),
	}
}

// LoadBPJSRates reads the rates from configuration, falling back to the PP figures.
//
// A config row that exists but holds a nonsensical value is NOT silently replaced
// by the default: a negative rate or a percent above 100 is refused here, because
// a configuration that looks applied but is ignored is worse than a visible error.
// Genuinely missing rows fall back, which is the documented behaviour for a
// platform that has not seeded the values yet.
func LoadBPJSRates(ctx context.Context, cfg ConfigRepository) (BPJSRates, error) {
	rates := DefaultBPJSRates()
	if cfg == nil {
		return rates, nil
	}

	rates.JKKRatePercent = cfg.GetIntConfig(ctx, BPJSKeyJKKRatePercent, rates.JKKRatePercent)
	rates.JKMContributionIDR = cfg.GetIntConfig(ctx, BPJSKeyJKMContributionIDR, rates.JKMContributionIDR)
	rates.ReliefPercent = cfg.GetIntConfig(ctx, BPJSKeyReliefPercent, rates.ReliefPercent)
	rates.ReliefFirstMonth = cfg.GetStringConfig(ctx, BPJSKeyReliefFirstMonth, rates.ReliefFirstMonth)
	rates.ReliefLastMonth = cfg.GetStringConfig(ctx, BPJSKeyReliefLastMonth, rates.ReliefLastMonth)

	// Tabel lapisan juga konfigurasi. Bila barisnya ada tetapi bentuknya rusak,
	// itu ERROR, bukan alasan memakai default: operator yang menyunting tabel harus
	// tahu suntingannya tidak dipakai, bukan dibiarkan mengira sudah berlaku.
	if rawTiers := cfg.GetStringConfig(ctx, BPJSKeyEarningsTiers, ""); strings.TrimSpace(rawTiers) != "" {
		tiers, tiersErr := ParseBPJSEarningsTiers(rawTiers)
		if tiersErr != nil {
			return BPJSRates{}, tiersErr
		}
		rates.EarningsTiers = tiers
	}

	if err := rates.Validate(); err != nil {
		return BPJSRates{}, err
	}
	return rates, nil
}

// Validate refuses values that cannot produce a lawful contribution.
func (r BPJSRates) Validate() error {
	if r.JKKRatePercent < 0 || r.JKKRatePercent > 100 {
		return fmt.Errorf("%s must be between 0 and 100, got %d", BPJSKeyJKKRatePercent, r.JKKRatePercent)
	}
	if r.JKMContributionIDR < 0 {
		return fmt.Errorf("%s must not be negative, got %d", BPJSKeyJKMContributionIDR, r.JKMContributionIDR)
	}
	if r.ReliefPercent < 0 || r.ReliefPercent > 100 {
		return fmt.Errorf("%s must be between 0 and 100, got %d", BPJSKeyReliefPercent, r.ReliefPercent)
	}
	for _, m := range []struct {
		key   string
		value string
	}{
		{BPJSKeyReliefFirstMonth, r.ReliefFirstMonth},
		{BPJSKeyReliefLastMonth, r.ReliefLastMonth},
	} {
		if !isYearMonth(m.value) {
			return fmt.Errorf("%s must be YYYY-MM, got %q", m.key, m.value)
		}
	}
	if r.ReliefFirstMonth > r.ReliefLastMonth {
		return fmt.Errorf("%s (%s) is after %s (%s)",
			BPJSKeyReliefFirstMonth, r.ReliefFirstMonth, BPJSKeyReliefLastMonth, r.ReliefLastMonth)
	}
	if err := ValidateBPJSEarningsTiers(r.EarningsTiers); err != nil {
		return err
	}
	return nil
}

// ReliefAppliesTo reports whether the relief covers the contribution for a month
// (YYYY-MM). A malformed month counts as OUTSIDE the window: under-collecting
// social insurance is the worse direction to be wrong in.
func (r BPJSRates) ReliefAppliesTo(month string) bool {
	trimmed := strings.TrimSpace(month)
	if !isYearMonth(trimmed) {
		return false
	}
	// Fixed-width big-endian format means string comparison is date comparison.
	return trimmed >= r.ReliefFirstMonth && trimmed <= r.ReliefLastMonth
}

// Contribution returns the JKK and JKM contributions for one month.
//
// JKK rounds DOWN. The regulation sets a percentage; rounding up would collect more
// than the percentage allows, and that error favours only the collector.
func (r BPJSRates) Contribution(baseIDR int, withRelief bool) (jkkIDR, jkmIDR int) {
	if baseIDR > 0 {
		jkkIDR = baseIDR * r.JKKRatePercent / 100
	}
	jkmIDR = r.JKMContributionIDR
	if withRelief {
		jkkIDR = jkkIDR * (100 - r.ReliefPercent) / 100
		jkmIDR = jkmIDR * (100 - r.ReliefPercent) / 100
	}
	return jkkIDR, jkmIDR
}

// ContributionForEarnings resolves the tier base for a monthly earning and
// returns the contributions that actually apply.
//
// This is the entry point callers should use: passing a raw wage straight to
// Contribution is what produced Rp11.000 where BPJS charges Rp12.000, because
// the regulation picks a tier base rather than taking a percentage of the
// reported wage.
func (r BPJSRates) ContributionForEarnings(monthlyIDR int, withRelief bool) (jkkIDR, jkmIDR int, baseIDR int, ok bool) {
	baseIDR, ok = ResolveBPJSEarningsBase(monthlyIDR, r.EarningsTiers)
	if !ok {
		return 0, 0, 0, false
	}
	jkkIDR, jkmIDR = r.Contribution(baseIDR, withRelief)
	return jkkIDR, jkmIDR, baseIDR, true
}

func isYearMonth(value string) bool {
	if len(value) != len("2006-01") {
		return false
	}
	if value[4] != '-' {
		return false
	}
	for i, c := range value {
		if i == 4 {
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
