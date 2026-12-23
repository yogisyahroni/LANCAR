package middleware

// Guard: batas rate limit yang menyentuh uang dan keamanan harus berasal dari
// konfigurasi, bukan literal di dalam source.
//
// Kenapa ini ada: AGENTS.md §6.1 menetapkan bahwa nilai yang memindahkan uang
// atau berasal dari regulasi wajib bisa diubah tanpa deploy. Limit OTP adalah
// dua-duanya - ia membatasi biaya SMS berbayar (SMS pumping, lihat advisory
// NCSC soal SMS pumping) sekaligus melindungi nomor pengguna dari OTP bombing.
// Sebelum ronde ini keempat kebijakan ditulis sebagai literal di rate_limiter.go
// dan dibaca sekali saat paket diinisialisasi, sehingga tidak ada cara
// mengubahnya tanpa membangun ulang layanan.
//
// Guard ini menolak kembalinya literal. Ia sengaja membaca SUMBER, bukan
// nilai runtime, karena yang dilarang adalah bentuk kodenya: sebuah kebijakan
// yang dirakit dari konstanta bernama di dalam `var ( ... )` akan lolos dari
// pemeriksaan runtime mana pun.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// barePolicyLiteral mencocokkan `maxRequests:` atau `window:` yang diikuti
// angka literal atau durasi literal di dalam sumber.
//
// Yang DIIZINKAN adalah rujukan ke config, misalnya:
//
//	maxRequests:  cfg.DefaultMax("rate_limit.otp_send.max", 3)
//	window:       cfg.DefaultDuration("rate_limit.otp_send.window_seconds", 5*time.Minute)
//
// sehingga baris itu memuat nama key, bukan sekadar angka.
var barePolicyLiteral = regexp.MustCompile(`(?m)^\s*(maxRequests|window)\s*:\s*[0-9]`)

// requiredConfigKeys adalah kunci yang WAJIB muncul di sumber. Pemeriksaan
// literal di atas saja tidak cukup: mengganti nama field menjadi `maxDefault`
// akan meloloskan literal itu tanpa membuatnya bisa diatur. Menuntut nama kunci
// menutup celah tersebut, karena kunci hanya berguna bila benar-benar dibaca.
var requiredConfigKeys = []string{
	"rate_limit.global_ip.max",
	"rate_limit.global_ip.window_seconds",
	"rate_limit.auth_ip.max",
	"rate_limit.auth_ip.window_seconds",
	"rate_limit.otp_send_ip.max",
	"rate_limit.otp_send_ip.window_seconds",
	"rate_limit.otp_verify_ip.max",
	"rate_limit.otp_verify_ip.window_seconds",
	// Batas per-nomor dipisahkan dari batas per-IP. Sebelumnya keduanya
	// memakai satu kebijakan yang sama, sehingga tidak mungkin mengetatkan
	// salah satu tanpa ikut mengetatkan yang lain.
	"rate_limit.otp_send_phone.max",
	"rate_limit.otp_send_phone.window_seconds",
}

func TestRateLimitPoliciesComeFromConfig(t *testing.T) {
	path := filepath.Join("..", "middleware", "rate_limiter.go")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("tidak bisa membaca %s: %v", path, err)
	}
	text := string(src)

	var offenders []string
	for i, line := range strings.Split(text, "\n") {
		if barePolicyLiteral.MatchString(line) {
			offenders = append(offenders, formatOffender(i+1, line))
		}
	}

	if len(offenders) > 0 {
		t.Fatalf(
			"ditemukan %d batas rate limit sebagai literal di source, padahal limit OTP/auth\n"+
				"wajib dibaca dari system_configs (AGENTS.md §6.1) agar bisa diubah tanpa deploy:\n\n%s\n\n"+
				"Perbaikan: baca nilai dari ConfigRepository dengan default yang sama seperti literal,\n"+
				"lalu pertahankan default itu sebagai fallback eksplisit.",
			len(offenders), strings.Join(offenders, "\n"),
		)
	}

	var missingKeys []string
	for _, key := range requiredConfigKeys {
		if !strings.Contains(text, key) {
			missingKeys = append(missingKeys, "  - "+key)
		}
	}
	if len(missingKeys) > 0 {
		t.Fatalf(
			"%d kunci konfigurasi rate limit belum dibaca dari system_configs:\n\n%s\n\n"+
				"Tanpa kunci ini, batas OTP dan auth hanya bisa diubah dengan membangun ulang\n"+
				"layanan - padahal itu permukaan yang langsung membakar biaya SMS dan menjadi\n"+
				"target SMS pumping.",
			len(missingKeys), strings.Join(missingKeys, "\n"),
		)
	}
}

func formatOffender(lineNo int, line string) string {
	return "  rate_limiter.go:" + itoa(lineNo) + "  " + strings.TrimSpace(line)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}
