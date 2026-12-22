package service

import (
	"strings"
	"testing"
	"time"
)

// TestValidateScheduledAt_MerchantTimezoneWITA_WIT — bukti bahwa validasi jadwal
// memakai zona merchant, bukan WIB global.
//
// Kasus-kasus di bawah sengaja dipilih agar hasilnya BERBEDA kalau validasi
// jatuh kembali ke WIB; kasus yang lolos di kedua zona tidak membuktikan apa pun.
func TestValidateScheduledAt_MerchantTimezoneWITA_WIT(t *testing.T) {
	buka, tutup := strPtr("18:00"), strPtr("02:00")
	makassar, err := time.LoadLocation("Asia/Makassar")
	if err != nil {
		t.Fatalf("load Asia/Makassar: %v", err)
	}
	jayapura, err := time.LoadLocation("Asia/Jayapura")
	if err != nil {
		t.Fatalf("load Asia/Jayapura: %v", err)
	}

	cases := []struct {
		name     string
		timezone string
		now      time.Time
		sa       time.Time
		wantErr  bool
		why      string
	}{
		{
			// 23:30 WITA = 22:30 WIB — valid di kedua zona, jadi hanya memastikan
			// kasus bahagia tidak rusak (DoD: order 23:30 Makassar harus valid).
			name:     "wita_23:30_valid_di_jam_operasional",
			timezone: "Asia/Makassar",
			now:      time.Date(2026, 8, 9, 19, 0, 0, 0, makassar),
			sa:       time.Date(2026, 8, 9, 23, 30, 0, 0, makassar),
			wantErr:  false,
			why:      "23:30 WITA masih di dalam 18:00-02:00",
		},
		{
			// 02:10 WITA = 01:10 WIB. Di WITA sudah lewat tutup 02:00; di WIB
			// masih dianggap buka. Kalau validasi memakai WIB, test ini lolos
			// padahal seharusnya ditolak.
			name:     "wita_02:10_ditolak_karena_lewat_tutup",
			timezone: "Asia/Makassar",
			now:      time.Date(2026, 8, 10, 1, 30, 0, 0, makassar),
			sa:       time.Date(2026, 8, 10, 2, 10, 0, 0, makassar),
			wantErr:  true,
			why:      "02:10 WITA > tutup 02:00, sedangkan di WIB masih 01:10",
		},
		{
			// 02:10 WIT = 00:10 WIB. Di WIT sudah lewat tutup 02:00; di WIB
			// masih jauh di dalam jendela lintas malam.
			name:     "wit_02:10_ditolak_karena_lewat_tutup",
			timezone: "Asia/Jayapura",
			now:      time.Date(2026, 8, 10, 1, 30, 0, 0, jayapura),
			sa:       time.Date(2026, 8, 10, 2, 10, 0, 0, jayapura),
			wantErr:  true,
			why:      "02:10 WIT > tutup 02:00, sedangkan di WIB masih 00:10",
		},
		{
			// now 00:30 WITA (9 Agu 23:30 WIB), jadwal 01:10 WITA (10 Agu 00:10 WIB).
			// Di WITA keduanya hari yang sama; di WIB jadwalnya jatuh "besok" dan
			// akan ditolak oleh aturan same-day.
			name:     "wita_lintas_tengah_malam_tetap_hari_yang_sama",
			timezone: "Asia/Makassar",
			now:      time.Date(2026, 8, 10, 0, 30, 0, 0, makassar),
			sa:       time.Date(2026, 8, 10, 1, 10, 0, 0, makassar),
			wantErr:  false,
			why:      "di WIB jadwal ini terbaca sebagai hari berikutnya",
		},
		{
			// 23:30 WIT = 21:30 WIB — valid di kedua zona, memastikan WIT tidak
			// entah bagaimana bergeser 2 jam.
			name:     "wit_23:30_valid_di_jam_operasional",
			timezone: "Asia/Jayapura",
			now:      time.Date(2026, 8, 9, 19, 0, 0, 0, jayapura),
			sa:       time.Date(2026, 8, 9, 23, 30, 0, 0, jayapura),
			wantErr:  false,
			why:      "23:30 WIT masih di dalam 18:00-02:00",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateScheduledAtForMerchant(&tc.sa, buka, tutup, tc.timezone, tc.now)
			if tc.wantErr && err == nil {
				t.Fatalf("%s: harus ditolak (%s), tapi lolos", tc.name, tc.why)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("%s: harus valid (%s), tapi ditolak: %v", tc.name, tc.why, err)
			}
			if tc.wantErr && err != nil && !strings.Contains(err.Error(), "jam operasional") {
				t.Fatalf("%s: galat bukan soal jam operasional: %v", tc.name, err)
			}
		})
	}
}
