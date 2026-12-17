package domain

import (
	"strings"
	"testing"
)

// L11 / Perpres 27/2026 Pasal 4(2) huruf j: pengemudi berhak atas penjelasan
// sistem otomatis yang berdampak pada layanannya.
//
// Kode alasan dan teksnya sudah ada, tetapi hanya bisa dibaca satu per satu lewat
// NewRideRestrictionNotice. Tanpa katalog, tidak ada permukaan yang bisa
// menampilkan "keputusan otomatis apa saja yang mungkin mengenai saya dan apa
// artinya" — dan itulah yang dituntut Pasal 4(2)(j). Penjelasan yang hanya bisa
// diakses setelah keputusan menghukum Anda tidak menjelaskan sistem; ia
// menjelaskan hukuman.

// Katalog harus mencakup SETIAP kode yang dikenal, bukan sebagian.
func TestRideRestrictionExplanationsCoverEveryCode(t *testing.T) {
	explanations := RideRestrictionExplanations()

	if len(explanations) != len(rideRestrictionReasonTexts) {
		t.Fatalf("katalog berisi %d kode, tetapi ada %d kode dikenal; "+
			"kode yang tidak terdaftar tidak bisa dijelaskan ke pengemudi",
			len(explanations), len(rideRestrictionReasonTexts))
	}

	seen := make(map[RideRestrictionReasonCode]bool, len(explanations))
	for _, notice := range explanations {
		if seen[notice.Code] {
			t.Fatalf("kode %q muncul lebih dari sekali", notice.Code)
		}
		seen[notice.Code] = true
		if strings.TrimSpace(notice.Message) == "" {
			t.Fatalf("kode %q tidak punya teks penjelasan", notice.Code)
		}
	}
}

// Setiap kode di katalog harus benar-benar bisa membangun notice.
func TestRideRestrictionExplanationsBuildValidNotices(t *testing.T) {
	for _, listed := range RideRestrictionExplanations() {
		rebuilt, err := NewRideRestrictionNotice(listed.Code)
		if err != nil {
			t.Fatalf("kode %q ada di katalog tetapi ditolak NewRideRestrictionNotice: %v", listed.Code, err)
		}
		if rebuilt.Message != listed.Message {
			t.Fatalf("kode %q: teks katalog %q berbeda dari notice %q", listed.Code, listed.Message, rebuilt.Message)
		}
		if rebuilt.Appealable != listed.Appealable {
			t.Fatalf("kode %q: appealable katalog %v berbeda dari notice %v", listed.Code, listed.Appealable, rebuilt.Appealable)
		}
	}
}

// Urutan harus stabil: katalog yang urutannya berubah tiap panggilan membuat
// diff, snapshot, dan test klien gagal tanpa sebab yang berarti.
func TestRideRestrictionExplanationsOrderIsStable(t *testing.T) {
	first := RideRestrictionExplanations()
	second := RideRestrictionExplanations()
	if len(first) != len(second) {
		t.Fatal("panjang katalog berubah antar panggilan")
	}
	for i := range first {
		if first[i].Code != second[i].Code {
			t.Fatalf("urutan berubah pada indeks %d: %q lalu %q", i, first[i].Code, second[i].Code)
		}
	}
}

// Katalog tidak boleh bisa dirusak pemanggil: ia dipakai bersama handler.
func TestRideRestrictionExplanationsReturnsFreshSlice(t *testing.T) {
	first := RideRestrictionExplanations()
	if len(first) == 0 {
		t.Fatal("katalog kosong")
	}
	original := first[0].Code
	first[0].Code = "DIRUSAK_PEMANGGIL"

	second := RideRestrictionExplanations()
	if second[0].Code != original {
		t.Fatal("mengubah slice yang dikembalikan memengaruhi panggilan berikutnya")
	}
}
