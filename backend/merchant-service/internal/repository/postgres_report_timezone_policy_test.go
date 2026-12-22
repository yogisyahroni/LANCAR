package repository

import (
	"os"
	"strings"
	"testing"
)

// Business calendar laporan merchant harus memakai zona entitas, bukan session
// timezone PostgreSQL dan bukan Asia/Jakarta global.
//
// Diukur di PostgreSQL 16 pada instant fisik yang sama
// (2027-03-31 20:00:00+00):
//
//	sesi UTC        -> date_trunc('day', NOW()) = 2027-03-31 00:00:00+00
//	sesi Asia/Jayapura -> 2027-04-01 00:00:00+09
//	sesi Asia/Makassar -> 2027-04-01 00:00:00+08
//
// Artinya laporan "hari ini" seorang merchant WITA/WIT bisa memotong periode di
// tengah hari kerjanya, dan angkanya berubah tergantung siapa yang menjalankan
// query - bukan tergantung zona merchant itu.
//
// Guard ini memeriksa fungsi pembentuk filter yang benar-benar dipakai produksi
// (periodFilterFor), bukan salinan SQL di dalam test, karena salinan akan tetap
// hijau walau query produksinya diubah.

func TestPeriodFilterAnchorsToMerchantTimezone(t *testing.T) {
	got := periodFilterFor("o", "daily")
	if !strings.Contains(got, "operating_timezone") {
		t.Fatalf("filter harian harus memakai operating_timezone merchant, dapat %q", got)
	}
	if strings.Contains(got, "date_trunc('day', NOW())") {
		t.Fatalf("filter harian tidak boleh memakai date_trunc('day', NOW()) "+
			"(mengikuti session timezone), dapat %q", got)
	}
	// Local midnight must be converted back to an absolute instant, otherwise
	// the comparison is between a timestamptz column and a local wall clock.
	if !strings.Contains(got, "AT TIME ZONE") {
		t.Fatalf("batas hari harus dikonversi kembali ke instant, dapat %q", got)
	}
}

func TestPeriodFilterWeeklyStaysSevenDays(t *testing.T) {
	// The weekly window is a rolling 7 days from the entity's current moment;
	// it must not silently collapse to a day when the timezone changes.
	got := periodFilterFor("o", "weekly")
	if !strings.Contains(got, "7 days") {
		t.Fatalf("filter weekly harus tetap 7 hari, dapat %q", got)
	}
}

func TestReportQueriesDoNotHardcodeJakarta(t *testing.T) {
	raw, err := os.ReadFile("postgres_report_repository.go")
	if err != nil {
		t.Fatalf("baca repository: %v", err)
	}
	var code strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") {
			continue
		}
		code.WriteString(line)
		code.WriteString("\n")
	}
	if strings.Contains(code.String(), "'Asia/Jakarta'") {
		t.Fatalf("laporan merchant tidak boleh hardcode 'Asia/Jakarta'; " +
			"pakai operating_timezone merchant")
	}
}

func TestMerchantTimezoneFallbackIsDocumented(t *testing.T) {
	// Empty or blank operating_timezone must fall back to a named market zone,
	// never to the server session zone. merchants.operating_timezone itself is
	// NOT NULL DEFAULT 'Asia/Jakarta', so the same value is the honest fallback.
	got := merchantReportTimezoneExpr("$1")
	if !strings.Contains(got, "NULLIF") {
		t.Errorf("fallback harus membedakan kosong dari terisi, dapat %q", got)
	}
	if !strings.Contains(got, "Asia/Jakarta") {
		t.Errorf("fallback zona harus eksplisit, dapat %q", got)
	}
	if !strings.Contains(got, "$1") {
		t.Errorf("ekspresi zona harus memakai kunci merchant yang diberikan, dapat %q", got)
	}
}
