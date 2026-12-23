package service

// Guard: keputusan POD/pickup harus memeriksa jarak kurir ke titik tujuan.
//
// Kenapa ini ada: `ScanPackage` menerima `scan.Latitude` dan `scan.Longitude`
// sejak awal (handler/order_handler.go mengisinya dari permintaan), tetapi
// badan fungsinya tidak pernah membaca kedua medan itu. Artinya kurir dapat
// menandai "delivered" dari lokasi mana pun, dan bukti serah-terima - yang
// menjadi dasar memutus sengketa "paket tidak sampai" - tidak mengikat apa pun.
//
// Industri menaruh geofence di 50-150 m dengan poligon per alamat (Shipsy,
// ePOD verification). Repo ini sudah punya `haversineKM` di
// order_service_geo.go dan `RiskLevel` anti-fake-GPS di domain/tracking_anomaly.go,
// jadi yang kurang bukan mesin melainkan pemanggilannya.
//
// Guard ini membaca SUMBER karena sebuah cabang jarak yang tidak pernah
// dijalankan tetap lolos dari uji perilaku apa pun.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanPackageChecksDistance(t *testing.T) {
	path := filepath.Join("order_consolidation.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("tidak bisa membaca %s: %v", path, err)
	}
	text := string(src)

	// `ScanPackage` harus berupa satu blok; kita potong badan fungsinya supaya
	// tidak tertipu pemakaian haversineKM di fungsi lain dalam berkas yang sama.
	start := strings.Index(text, "func (s *orderServiceImpl) ScanPackage(")
	if start < 0 {
		t.Fatalf("ScanPackage tidak ditemukan di %s - guard ini perlu diperbarui, bukan dilewati", path)
	}
	body := text[start:]

	required := []struct {
		token string
		why   string
	}{
		{"scan.Latitude", "lintang kurir saat scan tidak pernah dibaca, jadi jarak tidak mungkin dihitung"},
		{"haversineKM", "fungsi jarak yang sudah ada di order_service_geo.go tidak dipanggil di jalur scan"},
		{"podGeofenceRadius", "radius harus berasal dari konfigurasi per vertikal, bukan angka di dalam fungsi"},
	}

	var missing []string
	for _, r := range required {
		if !strings.Contains(body, r.token) {
			missing = append(missing, "  - `"+r.token+"`: "+r.why)
		}
	}

	if len(missing) > 0 {
		t.Fatalf(
			"ScanPackage belum memvalidasi jarak kurir ke titik tujuan.\n"+
				"Yang tidak ditemukan di badan fungsi:\n\n%s\n\n"+
				"Tanpa ini, bukti serah-terima tidak mengikat lokasi dan sengketa POD tidak bisa\n"+
				"diputus objektif. Tambahkan pemeriksaan memakai haversineKM yang sudah ada,\n"+
				"dengan radius dari system_configs dan `warn` sebagai mode awal.",
			strings.Join(missing, "\n"),
		)
	}
}
