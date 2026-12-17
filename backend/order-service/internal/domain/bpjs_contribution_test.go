package domain

import (
	"testing"
	"time"
)

// L8 / PP 50/2025 — iuran JKK dan JKM bagi Peserta Bukan Penerima Upah.
//
// Angka di bawah diambil dari sumber resmi, bukan diperkirakan:
//
//   - JKK: 1% dari dasar penghasilan penetapan manfaat (BPJS Ketenagakerjaan,
//     artikel "Diskon 50 persen Iuran BPJS Ketenagakerjaan Ini Dia Syaratnya").
//     Contoh resmi: upah Rp1.100.000–1.299.000 → iuran Rp12.000.
//   - JKM: Rp6.800 flat, tidak bergantung upah. Sumber yang sama.
//   - Keringanan 50% dari iuran yang seharusnya (Pasal 4 ayat (1) PP 50/2025).
//   - Masa berlaku sektor transportasi: iuran Januari 2026 s.d. Maret 2027.
//
// Mengapa dihitung, bukan ditulis sebagai satu angka: tarif dan periode
// keringanan diatur per sektor dan berakhir pada tanggal tertentu. Menulis
// "premium 8.400" sebagai konstanta akan membuat nilainya salah diam-diam
// begitu periodenya lewat, tanpa ada yang tahu kapan harus berubah.

func transportPeriodStart() time.Time {
	return time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
}

// Keringanan berlaku pada iuran Januari 2026 sampai Maret 2027.
func TestBPJSReliefAppliesDuringTransportWindow(t *testing.T) {
	cases := []struct {
		month string
		want  bool
	}{
		{"2025-12", false},
		{"2026-01", true},
		{"2026-06", true},
		{"2027-03", true},
		{"2027-04", false},
	}
	for _, c := range cases {
		got := BPJSReliefAppliesTo(c.month)
		if got != c.want {
			t.Fatalf("bulan %s: keringanan = %v, want %v", c.month, got, c.want)
		}
	}
}

// Batas periode inklusif: Maret 2027 masih dapat, April 2027 tidak.
func TestBPJSReliefWindowBoundariesAreInclusive(t *testing.T) {
	if !BPJSReliefAppliesTo("2027-03") {
		t.Fatal("Maret 2027 harus masih mendapat keringanan")
	}
	if BPJSReliefAppliesTo("2027-04") {
		t.Fatal("April 2027 tidak boleh mendapat keringanan")
	}
}

// JKK = 1% dari dasar penghasilan yang diberikan.
func TestBPJSJKKIsOnePercentOfBase(t *testing.T) {
	if got := BPJSJKKContributionIDR(1_200_000); got != 12_000 {
		t.Fatalf("JKK untuk dasar Rp1.200.000 = %d, want 12000", got)
	}
	if got := BPJSJKKContributionIDR(1_100_000); got != 11_000 {
		t.Fatalf("JKK untuk dasar Rp1.100.000 = %d, want 11000", got)
	}
}

// TEMUAN, bukan kelulusan: contoh resmi BPJS menyebut rentang upah
// Rp1.100.000–1.299.000 beriuran Rp12.000, yang setara 1% dari Rp1.200.000 —
// bukan 1% dari batas bawah rentang. Artinya BPJS memakai dasar per lapisan.
//
// Test ini MENGUNCI temuan itu supaya tidak hilang: ia gagal bila tarif kita
// suatu hari diubah sehingga selisihnya menutup tanpa tabel lapisan yang
// benar-benar terbaca. Selama tabel lapisan belum ada, perbedaan ini memang
// harus terlihat.
func TestBPJSOfficialExampleImpliesTieredBase(t *testing.T) {
	official := 12_000
	fromBandLowerBound := BPJSJKKContributionIDR(1_100_000)
	if fromBandLowerBound == official {
		t.Fatal("tarif 1% dari batas bawah rentang kini sama dengan contoh resmi; " +
			"bila itu disengaja, hapus test ini dan catat tabel lapisan yang dipakai")
	}
	t.Logf("selisih yang diketahui: 1%% dari Rp1.100.000 = Rp%d, contoh resmi Rp%d "+
		"(setara 1%% dari Rp1.200.000) — tabel lapisan belum terbaca", fromBandLowerBound, official)
}

// Keringanan 50%: JKK Rp12.000 → Rp6.000, JKM Rp6.800 → Rp3.400.
func TestBPJSReliefHalvesBothContributions(t *testing.T) {
	jkk, jkm := BPJSContributionIDR(1_200_000, true)
	if jkk != 6_000 {
		t.Fatalf("JKK setelah keringanan = %d, want 6000 (1%% dari 1.200.000 = 12.000, dipotong 50%%)", jkk)
	}
	if jkm != 3_400 {
		t.Fatalf("JKM setelah keringanan = %d, want 3400 (6.800 dipotong 50%%)", jkm)
	}
}

// Tanpa keringanan, tarif penuh.
func TestBPJSContributionWithoutRelief(t *testing.T) {
	jkk, jkm := BPJSContributionIDR(1_200_000, false)
	if jkk != 12_000 {
		t.Fatalf("JKK tanpa keringanan = %d, want 12000", jkk)
	}
	if jkm != 6_800 {
		t.Fatalf("JKM tanpa keringanan = %d, want 6800", jkm)
	}
}

// Pembulatan: iuran JKK harus rupiah utuh, dan tidak boleh membulatkan ke atas
// diam-diam sehingga melebihi 1% yang diatur.
func TestBPJSJKKRoundsDownToWholeRupiah(t *testing.T) {
	got := BPJSJKKContributionIDR(1_234_567)
	want := 12_345 // 1% dari 1.234.567 = 12.345,67 → potong ke bawah
	if got != want {
		t.Fatalf("JKK = %d, want %d", got, want)
	}
}

// Dasar penghasilan negatif atau nol tidak menghasilkan iuran negatif.
func TestBPJSContributionNeverNegative(t *testing.T) {
	for _, base := range []int{-1000, 0} {
		jkk, jkm := BPJSContributionIDR(base, true)
		if jkk < 0 || jkm < 0 {
			t.Fatalf("dasar %d menghasilkan iuran negatif: JKK=%d JKM=%d", base, jkk, jkm)
		}
	}
}
