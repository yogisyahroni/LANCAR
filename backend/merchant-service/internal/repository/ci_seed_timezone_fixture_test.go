package repository

import (
	"os"
	"strings"
	"testing"
)

// Fixture CI hanya berisi market `id` (Asia/Jakarta). Akibatnya setiap perilaku
// zona yang hanya berbeda untuk WITA/WIT tidak pernah dijalankan dengan data
// nyata di CI: test kebijakan yang ada memeriksa bentuk SQL dan matematika
// helper, tetapi tidak ada satu pun merchant berzona `Asia/Makassar` atau
// `Asia/Jayapura` yang bisa dipakai membuktikan batas tengah malamnya.
//
// Guard ini membaca berkas fixture yang benar-benar dijalankan workflow
// (`.github/workflows/staging.yml` memanggil `ci/seed_merchant_fixtures.sql`
// sebelum test merchant-service dan order-service), bukan salinan isinya,
// supaya fixture yang kehilangan zona tersebut gagal di sini - bukan diam-diam
// melewati seluruh jalur WITA/WIT.
func TestCISeedFixtureProvidesWITAandWITMerchants(t *testing.T) {
	// backend/merchant-service/internal/repository -> repo root, lalu ci/.
	raw, err := os.ReadFile("../../../../ci/seed_merchant_fixtures.sql")
	if err != nil {
		t.Fatalf("baca fixture seed CI: %v", err)
	}

	// Komentar menjelaskan kenapa zona itu penting; hanya baris yang benar-benar
	// dieksekusi yang boleh dihitung sebagai bukti.
	var code strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") {
			continue
		}
		code.WriteString(line)
		code.WriteString("\n")
	}
	source := code.String()

	for _, zone := range []string{"Asia/Makassar", "Asia/Jayapura"} {
		if !strings.Contains(source, "'"+zone+"'") {
			t.Errorf("fixture CI tidak menyediakan merchant berzona %s; "+
				"tanpa itu batas tengah malam WITA/WIT tidak pernah diuji dengan data", zone)
		}
	}

	// Zona harus menempel pada baris merchants (kolom operating_timezone), bukan
	// sekadar muncul di suatu tempat di berkas - misalnya di dalam komentar
	// penjelasan atau di tabel lain.
	if !strings.Contains(source, "operating_timezone") {
		t.Errorf("fixture CI harus mengisi kolom operating_timezone pada merchants")
	}
}
