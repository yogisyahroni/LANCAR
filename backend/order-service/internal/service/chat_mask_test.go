package service

import (
	"strings"
	"testing"
)

// Penyamaran kontak di chat dan deskripsi laporan hanya berguna kalau ia
// menutup format yang benar-benar dipakai orang. Test lama
// (TestMaskContactDetails) hanya memeriksa bahwa keluarannya BERUBAH, jadi
// nomor yang lolos sebagian tetap hijau — persis lubang yang ditutup di sini.
//
// Yang diuji adalah hasil akhirnya: tidak boleh ada satu pun digit nomor
// tersisa di keluaran.

const maskedMarker = "[kontak disamarkan]"

// digitRuns mengembalikan kelompok digit yang masih terlihat di teks.
func digitRuns(text string) []string {
	var runs []string
	var current strings.Builder
	flush := func() {
		if current.Len() >= 4 {
			runs = append(runs, current.String())
		}
		current.Reset()
	}
	for _, r := range text {
		if r >= '0' && r <= '9' {
			current.WriteRune(r)
			continue
		}
		flush()
	}
	flush()
	return runs
}

func TestMaskContactDetailsClosesSeparatedPhoneFormats(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		// Nomor bertitik: kelas karakter lama hanya menerima digit, spasi, dan
		// tanda hubung, jadi bentuk ini lolos utuh.
		{"titik", "transfer ke 0812.3456.7890 ya"},
		{"kurung", "nomor saya (0812) 3456-7890"},
		// \d diwajibkan langsung setelah 62, sehingga satu spasi saja sudah
		// membuat seluruh nomor tidak dikenali.
		{"plus62 berspasi", "wa saya +62 812-3456-7890"},
		{"plus62 berspasi titik", "hub +62 812.3456.7890"},
		// Kontrol: bentuk yang sudah dikenali tetap harus dikenali.
		{"polos", "hubungi 081234567890"},
		{"berspasi", "hubungi 0812 3456 7890"},
		{"tanda hubung", "hubungi 0812-3456-7890"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := maskContactDetails(tc.in)
			if !strings.Contains(got, maskedMarker) {
				t.Fatalf("tidak ada penanda penyamaran: %q -> %q", tc.in, got)
			}
			if runs := digitRuns(got); len(runs) > 0 {
				t.Fatalf("nomor masih terbaca setelah disamarkan: %q -> %q (sisa digit: %v)",
					tc.in, got, runs)
			}
		})
	}
}

// Penyamaran tidak boleh menghapus teks biasa yang kebetulan memuat angka.
func TestMaskContactDetailsLeavesOrdinaryTextAlone(t *testing.T) {
	cases := []string{
		"pesanan tiba jam 10.30",
		"total 25000 rupiah untuk 3 item",
		"order 2026-12-27 sudah selesai",
	}
	for _, in := range cases {
		got := maskContactDetails(in)
		if got != in {
			t.Fatalf("teks biasa ikut disamarkan: %q -> %q", in, got)
		}
	}
}
