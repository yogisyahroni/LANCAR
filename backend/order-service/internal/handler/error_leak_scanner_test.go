package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tembus/order-service/internal/middleware"
)

// C3: pemindai kebocoran galat pada respons HTTP.
//
// Sebelum ini, 51 tempat menulis `err.Error()` langsung ke respons berstatus
// 500. Galat itu membawa teks milik database dan jaringan — `pq: ...`, potongan
// SQLSTATE, nama host. Akibatnya kegagalan biasa berubah menjadi pengintaian
// internal bagi siapa pun yang bisa memicu satu galat: penyerang belajar nama
// host database, jenis driver, dan bentuk kueri tanpa pernah menyentuh sistem.
//
// Test ini menjaga kelas bug-nya, bukan satu kejadian. Ia memindai sumber, jadi
// rute yang ditambahkan nanti otomatis tercakup tanpa perlu didaftarkan — sifat
// yang membuatnya berbeda dari test per-endpoint yang hanya memeriksa yang sudah
// diingat penulisnya.
//
// Alasan memakai pemindaian sumber dan bukan respons per rute: untuk membuktikan
// kebocoran pada setiap rute, tiap rute harus bisa dipaksa gagal di dalam test —
// itu berarti menulis puluhan test HTTP yang masing-masing menyuntik galat ke
// service. Pemindaian memberi cakupan yang sama untuk kelas ini dengan biaya
// jauh lebih kecil, dan langsung menunjuk baris pelakunya.

// Tambahkan pola di sini bila ada bentuk penyimpanan galat lain yang ditemukan.
var errorLeakPatterns = []struct {
	name    string
	pattern *regexp.Regexp
	why     string
}{
	{
		name:    "err.Error() pada status 500",
		pattern: regexp.MustCompile(`(?m)^.*(?:http\.Error\(w,\s*err\.Error\(\)[^\n]*StatusInternalServerError|WriteError\(w,\s*http\.StatusInternalServerError[^\n]*err\.Error\(\))`),
		why:     "galat mentah sampai ke klien lengkap dengan detail database/jaringan",
	},
	{
		name:    "err.Error() dirangkai ke body JSON 500",
		pattern: regexp.MustCompile(`(?m)^.*http\.Error\(w,\s*[` + "`" + `"][^"\n]*[` + "`" + `"][^\n]*err\.Error\(\)[^\n]*StatusInternalServerError`),
		why:     "merangkai galat ke body manual melewati pemformatan yang sama",
	},
}

// Anggota paket handler yang sah untuk mengirim galat 5xx.
const safeInternalWriters = "WriteInternalError"

func TestNoHandlerLeaksInternalErrorText(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}

	scanned := 0
	var findings []string
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read source dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		scanned++
		body, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		text := string(body)
		for _, p := range errorLeakPatterns {
			for _, match := range p.pattern.FindAllString(text, -1) {
				findings = append(findings, name+": "+p.name+" — "+p.why+"\n\t"+strings.TrimSpace(match))
			}
		}
	}

	// Penjaga terhadap pemindai yang diam-diam tidak memindai apa pun. Tanpa ini,
	// pemindai yang berhenti menemukan berkas akan tampak "bersih" selamanya.
	if scanned == 0 {
		t.Fatalf("tidak ada berkas sumber yang dipindai; pemindai ini tidak membuktikan apa pun")
	}

	if len(findings) > 0 {
		t.Fatalf("%d kebocoran galat internal pada respons HTTP;\n"+
			"gunakan middleware.%s(w, err, code, correlationID) untuk 5xx:\n\n%s",
			len(findings), safeInternalWriters, strings.Join(findings, "\n\n"))
	}
}

// Helper harus tetap menjadi satu-satunya jalan keluar untuk 5xx, dan pesan yang
// ia kirim tidak boleh memuat teks galat. Keduanya dikunci di sini supaya
// perbaikan tidak bisa dibatalkan dengan mengubah helper-nya saja.
func TestInternalErrorHelperKeepsDetailOutOfTheResponse(t *testing.T) {
	rec := httptest.NewRecorder()
	sentinel := "pq: connection to db-primary.internal:5432 refused (SQLSTATE 08006)"

	// Jalankan lewat middleware yang sama dengan produksi, bukan
	// context.Background() kosong: kode korelasi hanya ada bila ada yang
	// mengisinya, dan test yang memakai konteks kosong akan menguji jalur yang
	// tidak pernah dilalui permintaan sungguhan.
	inner := func(w http.ResponseWriter, r *http.Request) {
		middleware.WriteInternalError(w, errors.New(sentinel), "ERR_INTERNAL",
			middleware.GetCorrelationID(r.Context()))
	}
	middleware.CorrelationIDMiddleware(inner)(rec, httptest.NewRequest(http.MethodGet, "/probe", nil))

	body := rec.Body.String()
	for _, leak := range []string{"pq:", "db-primary.internal", "5432", "SQLSTATE", "08006"} {
		if strings.Contains(body, leak) {
			t.Fatalf("respons memuat detail internal %q: %s", leak, body)
		}
	}
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	// Kode korelasi harus tetap ada: itulah cara operator menemukan galat aslinya
	// di log tanpa membocorkannya ke klien.
	if !strings.Contains(body, "correlation_id") {
		t.Fatalf("respons harus menyertakan correlation_id agar galat asli bisa dilacak: %s", body)
	}
}
