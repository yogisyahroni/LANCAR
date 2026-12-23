package repository

import (
	"testing"
	"time"
)

// Batas tengah malam tiga zona Indonesia, diukur dari UTC:
//
//	WIT  (Asia/Jayapura, UTC+9) -> tengah malam lokal pada 15:00 UTC
//	WITA (Asia/Makassar, UTC+8) -> tengah malam lokal pada 16:00 UTC
//	WIB  (Asia/Jakarta,  UTC+7) -> tengah malam lokal pada 17:00 UTC
//
// Jadi 16:59 dan 17:00 UTC yang diminta goal menyilang batas **WIB**: pada
// 16:59 UTC WIB masih 31 Maret 23:59 sementara WITA (00:59) dan WIT (01:59)
// sudah 1 April; satu menit kemudian ketiganya sudah 1 April. Batas WITA dan
// WIT sendiri ada di 16:00 dan 15:00 UTC, jadi keduanya diuji eksplisit di sini
// supaya klaim "WITA/WIT ikut diuji" tidak bergantung pada satu menit yang
// sebenarnya milik WIB.
//
// Test memakai fungsi produksi (settlementBatchDate), bukan salinan aritmetika,
// sehingga perubahan pada helper akan menggagalkannya.
func TestSettlementBatchDateMidnightBoundaryWITAandWIT(t *testing.T) {
	cases := []struct {
		name      string
		instant   time.Time
		timezone  string
		wantLocal string
		wantTime  string
	}{
		// ── 16:59 / 17:00 UTC: menit yang diminta goal (batas WIB) ──
		{
			name:      "16:59 UTC, WIB (UTC+7) masih 31 Maret 23:59",
			instant:   time.Date(2027, 3, 31, 16, 59, 0, 0, time.UTC),
			timezone:  "Asia/Jakarta",
			wantLocal: "2027-03-31",
			wantTime:  "23:59",
		},
		{
			name:      "16:59 UTC, WITA (UTC+8) sudah 1 April 00:59",
			instant:   time.Date(2027, 3, 31, 16, 59, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-04-01",
			wantTime:  "00:59",
		},
		{
			name:      "16:59 UTC, WIT (UTC+9) sudah 1 April 01:59",
			instant:   time.Date(2027, 3, 31, 16, 59, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-04-01",
			wantTime:  "01:59",
		},
		{
			name:      "17:00 UTC, WIB baru saja lewat tengah malam (1 April 00:00)",
			instant:   time.Date(2027, 3, 31, 17, 0, 0, 0, time.UTC),
			timezone:  "Asia/Jakarta",
			wantLocal: "2027-04-01",
			wantTime:  "00:00",
		},
		{
			name:      "17:00 UTC, WITA 1 April 01:00",
			instant:   time.Date(2027, 3, 31, 17, 0, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-04-01",
			wantTime:  "01:00",
		},
		{
			name:      "17:00 UTC, WIT 1 April 02:00",
			instant:   time.Date(2027, 3, 31, 17, 0, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-04-01",
			wantTime:  "02:00",
		},

		// ── batas WITA sendiri, 16:00 UTC ──
		{
			name:      "15:59 UTC, WITA masih 31 Maret 23:59",
			instant:   time.Date(2027, 3, 31, 15, 59, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-03-31",
			wantTime:  "23:59",
		},
		{
			name:      "16:00 UTC, WITA sudah 1 April 00:00",
			instant:   time.Date(2027, 3, 31, 16, 0, 0, 0, time.UTC),
			timezone:  "Asia/Makassar",
			wantLocal: "2027-04-01",
			wantTime:  "00:00",
		},

		// ── batas WIT sendiri, 15:00 UTC ──
		{
			name:      "14:59 UTC, WIT masih 31 Maret 23:59",
			instant:   time.Date(2027, 3, 31, 14, 59, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-03-31",
			wantTime:  "23:59",
		},
		{
			name:      "15:00 UTC, WIT sudah 1 April 00:00",
			instant:   time.Date(2027, 3, 31, 15, 0, 0, 0, time.UTC),
			timezone:  "Asia/Jayapura",
			wantLocal: "2027-04-01",
			wantTime:  "00:00",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := settlementBatchDate(tc.instant, tc.timezone)
			if got.Format("2006-01-02") != tc.wantLocal {
				t.Errorf("batch_date = %s, mau %s (instant %s zona %s)",
					got.Format("2006-01-02"), tc.wantLocal,
					tc.instant.Format(time.RFC3339), tc.timezone)
			}
			if got.Format("15:04") != tc.wantTime {
				t.Errorf("jam lokal = %s, mau %s", got.Format("15:04"), tc.wantTime)
			}
			// batch_date harus tetap instant di zona bernama dengan offset
			// Asia-nya, bukan jatuh ke UTC karena tzdata tak ketemu.
			if _, offset := got.Zone(); offset == 0 {
				t.Errorf("offset 0 pada zona %s; curiga jatuh ke UTC", tc.timezone)
			}
		})
	}
}

// Satu menit di sekitar tengah malam tidak boleh menghasilkan tanggal yang sama:
// 23:59 dan 00:00 adalah dua batch berbeda, dan itulah yang membuat batch_date
// bisa dipakai sebagai kunci rekonsiliasi harian. Diuji pada tengah malam WITA
// (16:00 UTC), bukan 17:00 UTC, karena di 17:00 WITA sudah 1 April sejak 16:00.
func TestSettlementBatchDateChangesAcrossMidnightMinute(t *testing.T) {
	before := settlementBatchDate(time.Date(2027, 3, 31, 15, 59, 0, 0, time.UTC), "Asia/Makassar")
	after := settlementBatchDate(time.Date(2027, 3, 31, 16, 0, 0, 0, time.UTC), "Asia/Makassar")

	if before.Format("2006-01-02") == after.Format("2006-01-02") {
		t.Fatalf("23:59 dan 00:00 WITA jatuh ke batch_date yang sama (%s); "+
			"batas tengah malam tidak berefek", before.Format("2006-01-02"))
	}
	if diff := after.Sub(before); diff != time.Minute {
		t.Fatalf("selisih instant = %v, mau 1m; zona menggeser lebih dari batas hari", diff)
	}
}
