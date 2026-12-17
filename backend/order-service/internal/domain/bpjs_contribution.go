package domain

import "strings"

// L8 / Perpres 27/2026 Pasal 14 dan Pasal 26 huruf a, dengan angka dari
// PP 50/2025.
//
// Angka dan sumbernya, dinyatakan di sini supaya tidak perlu dicari ulang dan
// tidak bisa berubah tanpa jejak:
//
//   - JKK: 1% dari dasar penghasilan penetapan manfaat.
//   - JKM: Rp6.800 flat, tidak bergantung besaran upah.
//   - Keringanan: 50% dari iuran yang seharusnya (Pasal 4 ayat (1) PP 50/2025).
//   - Periode keringanan sektor transportasi: iuran Januari 2026 sampai
//     Maret 2027.
//
// TEMUAN YANG BELUM TERTUTUP — lapisan dasar penghasilan. Contoh resmi BPJS
// menyebut upah Rp1.100.000–1.299.000 beriuran Rp12.000. Tarif 1% dari batas
// bawah rentang itu menghasilkan Rp11.000, bukan Rp12.000; Rp12.000 setara 1%
// dari Rp1.200.000. Artinya BPJS memakai DASAR PER LAPISAN, bukan upah persis
// yang dilaporkan. Tabel lapisan lengkapnya tidak terbaca di sesi ini, jadi
// fungsi di bawah menghitung 1% dari dasar yang diberikan dan TIDAK mengarang
// lapisan. Pemanggil yang punya dasar per lapisan akan mendapat angka yang
// benar; pemanggil yang memberi upah mentah akan mendapat angka sedikit di
// bawah contoh resmi untuk rentang tersebut. Perbedaan ini sengaja dibiarkan
// terlihat, bukan disembunyikan dengan pembulatan.
//
// Sumber: BPJS Ketenagakerjaan, "Diskon 50 persen Iuran BPJS Ketenagakerjaan
// Ini Dia Syaratnya" (19 Feb 2026), yang mengutip Pasal 2 dan Pasal 4 PP
// 50/2025; teks peraturan tercatat di JDIH BPK (LN 2025/191, TLN 7150).
//
// Mengapa tarif dihitung alih-alih disimpan sebagai satu angka jadi: tarif
// JKK bergantung pada dasar penghasilan, dan keringanan berakhir pada tanggal
// tertentu. Konstanta "premium = 8.400" akan menjadi salah diam-diam begitu
// Maret 2027 lewat, tanpa ada yang tahu kapan harus mengubahnya.

const (
	// BPJSJKKRatePercent adalah tarif JKK untuk peserta bukan penerima upah.
	BPJSJKKRatePercent = 1
	// BPJSJKMContributionIDR adalah iuran JKM flat per bulan.
	BPJSJKMContributionIDR = 6_800
	// BPJSReliefPercent adalah keringanan iuran menurut PP 50/2025 Pasal 4(1).
	BPJSReliefPercent = 50
)

// BPJS relief window for the transport sector, inclusive on both ends.
const (
	bpjsReliefFirstMonth = "2026-01"
	bpjsReliefLastMonth  = "2027-03"
)

// BPJSReliefAppliesTo reports whether the 50% relief applies to the contribution
// for the given month, formatted YYYY-MM.
//
// Transport is the sector this platform belongs to, so the transport window is
// the one encoded. A malformed month is treated as outside the window: guessing
// "probably inside" would reduce a contribution that may legally be full, and
// under-collecting social insurance is the direction with worse consequences.
func BPJSReliefAppliesTo(month string) bool {
	trimmed := strings.TrimSpace(month)
	if len(trimmed) != len("2006-01") {
		return false
	}
	// String comparison is valid for YYYY-MM because the format is fixed-width
	// and big-endian. Parsing a date would accept "2026-1" and similar, which is
	// a needless way to get the boundary wrong.
	return trimmed >= bpjsReliefFirstMonth && trimmed <= bpjsReliefLastMonth
}

// BPJSJKKContributionIDR returns the JKK contribution for a monthly earnings
// base, before any relief.
//
// Rounded down rather than up. The regulation sets a percentage; rounding up
// would collect slightly more than the percentage allows, and the direction of
// that error favours nobody but the collector. A negative or zero base yields
// zero rather than a negative contribution.
func BPJSJKKContributionIDR(baseIDR int) int {
	if baseIDR <= 0 {
		return 0
	}
	return baseIDR * BPJSJKKRatePercent / 100
}

// BPJSContributionIDR returns the JKK and JKM contributions for one month,
// applying the PP 50/2025 relief when withRelief is true.
//
// The relief is applied to each programme separately because JKM is a flat
// amount rather than a percentage: halving the JKK percentage and halving the
// JKM rupiah are different operations that happen to share a number today.
func BPJSContributionIDR(baseIDR int, withRelief bool) (jkkIDR, jkmIDR int) {
	jkkIDR = BPJSJKKContributionIDR(baseIDR)
	jkmIDR = BPJSJKMContributionIDR
	if withRelief {
		jkkIDR = jkkIDR * (100 - BPJSReliefPercent) / 100
		jkmIDR = jkmIDR * (100 - BPJSReliefPercent) / 100
	}
	return jkkIDR, jkmIDR
}
