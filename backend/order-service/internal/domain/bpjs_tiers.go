package domain

import (
	"encoding/json"
	"fmt"
)

// L8 / PP 50/2025 — DASAR PENGHASILAN BERLAPIS untuk peserta bukan penerima upah.
//
// BPJS tidak memotong persentase dari upah persis yang dilaporkan. Ia memilih
// DASAR dari tabel lapisan, lalu memotong 1% dari dasar itu. Sumber:
// BPJS Ketenagakerjaan, "Besaran Iuran BPJS Ketenagakerjaan untuk Peserta Bukan
// Penerima Upah BPU" (26 Mar 2026):
//
//	<= 1.099.000        dasar 1.000.000
//	1.100.000-1.299.000 dasar 1.200.000
//	1.300.000-1.499.000 dasar 1.400.000
//	1.500.000-1.699.000 dasar 1.600.000
//	1.700.000-1.899.000 dasar 1.800.000
//
// Ini menjelaskan temuan ronde sebelumnya: 1% dari Rp1.100.000 adalah Rp11.000,
// sedangkan contoh resmi menyebut Rp12.000. Selisihnya bukan kesalahan hitung,
// melainkan karena dasarnya Rp1.200.000.
//
// Tabel ini KONFIGURASI, bukan konstanta, karena ia angka yang menggerakkan uang
// dan dapat berubah tanpa perubahan kode. Default di bawah mencerminkan tabel resmi
// yang terbaca; nilai config selalu menang.

// BPJSKeyEarningsTiers adalah kunci config berisi tabel lapisan sebagai JSON.
const BPJSKeyEarningsTiers = "bpjstk_earnings_tiers"

// BPJSEarningsTier adalah satu lapisan: rentang penghasilan dan dasar yang dipakai.
//
// MaxIDR = 0 berarti lapisan terbuka ke atas. Itu diperlukan karena penghasilan
// pengemudi bisa melewati tabel, dan menolak mendaftarkan mereka hanya karena
// berpenghasilan lebih tinggi akan menghukum yang justru lebih mampu membayar.
type BPJSEarningsTier struct {
	MinIDR  int `json:"min_idr"`
	MaxIDR  int `json:"max_idr"`
	BaseIDR int `json:"base_idr"`
}

// DefaultBPJSEarningsTiers returns the official table read from BPJS.
func DefaultBPJSEarningsTiers() []BPJSEarningsTier {
	return []BPJSEarningsTier{
		{MinIDR: 0, MaxIDR: 1_099_000, BaseIDR: 1_000_000},
		{MinIDR: 1_100_000, MaxIDR: 1_299_000, BaseIDR: 1_200_000},
		{MinIDR: 1_300_000, MaxIDR: 1_499_000, BaseIDR: 1_400_000},
		{MinIDR: 1_500_000, MaxIDR: 1_699_000, BaseIDR: 1_600_000},
		{MinIDR: 1_700_000, MaxIDR: 1_899_000, BaseIDR: 1_800_000},
	}
}

// ValidateBPJSEarningsTiers rejects tables that cannot decide a contribution.
//
// Tiga hal yang diperiksa, semuanya karena alternatifnya adalah hasil yang
// bergantung pada urutan pembacaan:
//   - rentang tidak sah (min > max, dasar negatif);
//   - urutan tidak menaik, sehingga pencarian berhenti di lapisan yang salah;
//   - tumpang tindih, sehingga satu penghasilan masuk dua lapisan dan iurannya
//     bergantung pada lapisan mana yang dibaca lebih dulu.
func ValidateBPJSEarningsTiers(tiers []BPJSEarningsTier) error {
	if len(tiers) == 0 {
		return fmt.Errorf("%s must define at least one tier", BPJSKeyEarningsTiers)
	}
	for i, tier := range tiers {
		if tier.MinIDR < 0 {
			return fmt.Errorf("%s tier %d: min_idr must not be negative", BPJSKeyEarningsTiers, i)
		}
		if tier.BaseIDR <= 0 {
			return fmt.Errorf("%s tier %d: base_idr must be positive", BPJSKeyEarningsTiers, i)
		}
		// MaxIDR = 0 means open-ended; otherwise max must not precede min.
		if tier.MaxIDR != 0 && tier.MaxIDR < tier.MinIDR {
			return fmt.Errorf("%s tier %d: max_idr %d is below min_idr %d", BPJSKeyEarningsTiers, i, tier.MaxIDR, tier.MinIDR)
		}
		if i == 0 {
			continue
		}
		prev := tiers[i-1]
		if tier.MinIDR <= prev.MinIDR {
			return fmt.Errorf("%s tier %d: min_idr %d does not increase (previous %d)", BPJSKeyEarningsTiers, i, tier.MinIDR, prev.MinIDR)
		}
		// A previous open-ended tier swallows everything after it.
		if prev.MaxIDR == 0 {
			return fmt.Errorf("%s tier %d: an open-ended tier must be last", BPJSKeyEarningsTiers, i-1)
		}
		if tier.MinIDR <= prev.MaxIDR {
			return fmt.Errorf("%s tier %d: min_idr %d overlaps previous max_idr %d", BPJSKeyEarningsTiers, i, tier.MinIDR, prev.MaxIDR)
		}
	}
	return nil
}

// ParseBPJSEarningsTiers reads the table from its JSON config representation.
//
// A malformed table returns an error rather than falling back to the default:
// an operator who edited the table must not be told nothing while the platform
// quietly uses other numbers.
func ParseBPJSEarningsTiers(raw string) ([]BPJSEarningsTier, error) {
	var tiers []BPJSEarningsTier
	if err := json.Unmarshal([]byte(raw), &tiers); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", BPJSKeyEarningsTiers, err)
	}
	if err := ValidateBPJSEarningsTiers(tiers); err != nil {
		return nil, err
	}
	return tiers, nil
}

// ResolveBPJSEarningsBase picks the contribution base for a monthly earning.
//
// Above the highest bounded tier the highest base is used (BPJS describes the
// table as extending with income; refusing to enrol a higher earner would be
// worse than applying the top tier). Non-positive earnings fall into the lowest
// tier rather than producing a negative base.
func ResolveBPJSEarningsBase(monthlyIDR int, tiers []BPJSEarningsTier) (int, bool) {
	if len(tiers) == 0 {
		return 0, false
	}
	if monthlyIDR < 0 {
		monthlyIDR = 0
	}
	for _, tier := range tiers {
		if monthlyIDR < tier.MinIDR {
			// Below this tier's floor; the caller gave an earning that falls between
			// tiers. Treating it as the previous tier would be a guess, so the
			// honest answer is "no tier claims this".
			continue
		}
		if tier.MaxIDR == 0 || monthlyIDR <= tier.MaxIDR {
			return tier.BaseIDR, true
		}
	}
	// Above every bounded tier: use the highest base.
	highest := tiers[len(tiers)-1]
	if highest.MaxIDR != 0 && monthlyIDR > highest.MaxIDR {
		return highest.BaseIDR, true
	}
	return 0, false
}
