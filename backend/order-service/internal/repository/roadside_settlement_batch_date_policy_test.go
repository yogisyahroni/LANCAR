package repository

import (
	"os"
	"strings"
	"testing"
	"time"
)

// TestRoadsidePayoutBatchDateDoesNotUseSessionDate mengunci kebijakan
// "business calendar memakai zona entitas, bukan session timezone Postgres".
//
// `batch_date` dahulu diisi CURRENT_DATE, yang mengikuti TimeZone sesi.
// Diukur langsung di Postgres: instant fisik yang sama
// (2027-03-31 20:00:00+00) menghasilkan 2027-03-31 pada sesi UTC dan
// 2027-04-01 pada sesi Asia/Jayapura. Payout yang sama karena itu masuk batch
// harian berbeda tergantung siapa yang menjalankan prosesnya.
//
// The guard reads the source because settlementBatchDate alone cannot catch a
// regression in the SQL: a future edit could reintroduce CURRENT_DATE while
// every helper unit test stays green.
func TestRoadsidePayoutBatchDateDoesNotUseSessionDate(t *testing.T) {
	raw, err := os.ReadFile("roadside_settlement_finalizer.go")
	if err != nil {
		t.Fatalf("baca finalizer: %v", err)
	}
	// Strip line comments so the explanation of the old bug does not trip the
	// guard; only executable SQL matters.
	var code strings.Builder
	for _, line := range strings.Split(string(raw), "\n") {
		if trimmed := strings.TrimSpace(line); strings.HasPrefix(trimmed, "//") {
			continue
		}
		code.WriteString(line)
		code.WriteString("\n")
	}
	source := code.String()

	if strings.Contains(source, "CURRENT_DATE") {
		t.Fatalf("batch_date payout tidak boleh memakai CURRENT_DATE (session timezone); " +
			"hitung dari zona market kurir")
	}
	// The chain is payout_records.courier_id (users.id) -> courier_profiles.user_id
	// -> market_code -> courier_market_configs.timezone. A roadside order has no
	// merchant, so the courier's market is the only entity zone available.
	if !strings.Contains(source, "loadCourierMarketTimezone") {
		t.Fatalf("finalizer harus mengambil zona market kurir sebagai dasar batch_date")
	}
	if !strings.Contains(source, "settlementBatchDate") {
		t.Fatalf("finalizer harus menghitung batch_date lewat settlementBatchDate, bukan tanggal DB")
	}
}

// TestSettlementBatchDateFollowsEntityZone membuktikan matematikanya, bukan
// hanya ketiadaan CURRENT_DATE di teks sumber.
//
// Dua instant dipakai karena satu instant tidak bisa memisahkan ketiga zona
// sekaligus: pada 16:30 UTC tanggal 31 Maret, Jayapura (UTC+9) sudah 1 April
// sementara Jakarta (UTC+7) masih 31 Maret; pada 20:00 UTC, ketiga zona
// Indonesia sudah 1 April tetapi UTC masih 31 Maret.
func TestSettlementBatchDateFollowsEntityZone(t *testing.T) {
	cases := []struct {
		name      string
		instant   time.Time
		timezone  string
		wantLocal string
	}{
		{
			name:      "WIT lewat tengah malam lebih dulu dari WITA dan WIB",
			instant:   time.Date(2027, 3, 31, 15, 30, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-04-01",
		},
		{
			name:      "WITA masih 31 Maret pada instant yang sama",
			instant:   time.Date(2027, 3, 31, 15, 30, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-03-31",
		},
		{
			name:      "WIB masih 31 Maret pada instant yang sama",
			instant:   time.Date(2027, 3, 31, 15, 30, 0, 0, time.UTC),
			timezone:  "Asia/Jakarta",
			wantLocal: "2027-03-31",
		},
		{
			name:      "WITA sudah lewat tengah malam saat WIB belum",
			instant:   time.Date(2027, 3, 31, 16, 30, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-04-01",
		},
		{
			name:      "WIB masih 31 Maret pada instant yang sama dengan WITA",
			instant:   time.Date(2027, 3, 31, 16, 30, 0, 0, time.UTC),
			timezone:  "Asia/Jakarta",
			wantLocal: "2027-03-31",
		},
		{
			name:      "ketiga zona Indonesia sudah 1 April saat UTC belum",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "Asia/Jakarta",
			wantLocal: "2027-04-01",
		},
		{
			name:      "WITA pada instant itu",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-04-01",
		},
		{
			name:      "WIT pada instant itu",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-04-01",
		},
		{
			name:      "UTC sendiri tetap 31 Maret",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "UTC",
			wantLocal: "2027-03-31",
		},
		{
			name:      "market multi-negara dengan DST musim panas",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "Europe/London",
			wantLocal: "2027-03-31",
		},
		{
			name:      "market multi-negara dengan DST musim dingin",
			instant:   time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC),
			timezone:  "America/New_York",
			wantLocal: "2027-03-31",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := settlementBatchDate(tc.instant, tc.timezone)
			if tc.wantLocal != got.Format("2006-01-02") {
				t.Errorf("zona %s: batch_date = %s, mau %s",
					tc.timezone, got.Format("2006-01-02"), tc.wantLocal)
			}
			// The value must stay an instant in a named IANA zone, never a
			// fixed offset carried around as canonical truth.
			if _, offset := got.Zone(); offset == 0 && tc.timezone != "UTC" {
				t.Errorf("zona %s menghasilkan offset 0; curiga jatuh ke UTC", tc.timezone)
			}
		})
	}
}

// TestSettlementBatchDateFallsBackWhenZoneMissing menjaga fallback tetap
// dijelaskan, bukan diam-diam memakai zona server.
func TestSettlementBatchDateFallsBackWhenZoneMissing(t *testing.T) {
	instant := time.Date(2027, 3, 31, 20, 0, 0, 0, time.UTC)

	// time.LoadLocation("") returns UTC without an error, so the empty case is
	// the regression that matters most: it once produced 2027-03-31 here.
	for _, timezone := range []string{"", "   ", "Bukan/Zona", "UTC+7"} {
		got := settlementBatchDate(instant, timezone)
		if got.Format("2006-01-02") != "2027-04-01" {
			t.Errorf("zona %q: batch_date = %s, mau 2027-04-01 (zona bisnis default)",
				timezone, got.Format("2006-01-02"))
		}
	}

	wantName, _ := instant.In(mustLoadFallback(t)).Zone()
	gotName, _ := settlementBatchDate(instant, "").Zone()
	if gotName != wantName {
		t.Errorf("fallback memakai zona %s, mau %s", gotName, wantName)
	}
}

func mustLoadFallback(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(courierMarketFallbackTimezone)
	if err != nil {
		t.Fatalf("zona fallback %s tidak tersedia di tzdata: %v", courierMarketFallbackTimezone, err)
	}
	return loc
}
