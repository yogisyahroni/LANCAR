package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// L8 / PP 50/2025 — iuran memakai DASAR LAPISAN, bukan upah mentah.
//
// BPJS memilih dasar potong dari tabel lapisan, lalu memotong 1% dari dasar itu.
// Memakai upah mentah menghasilkan angka yang berbeda: penghasilan Rp1.100.000
// masuk lapisan yang dasarnya Rp1.200.000, sehingga iurannya Rp12.000 — bukan
// Rp11.000 seperti 1% x 1.100.000.
//
// Sumber tabel: BPJS Ketenagakerjaan, "Besaran Iuran BPJS Ketenagakerjaan untuk
// Peserta Bukan Penerima Upah BPU" (26 Mar 2026).
//
// Test ini menguji penegakannya di jalur PENDAFTARAN, karena tabel yang benar
// tetapi tidak dipakai sama saja dengan tidak ada — persis kesalahan yang terjadi
// pada total iuran ronde sebelumnya.

// Penghasilan di tengah lapisan memakai dasar lapisan, bukan angkanya sendiri.
func TestEnrollBPJSTKUsesTierBaseNotRawEarnings(t *testing.T) {
	cfg := newBPJSConfig()
	// Rp1.100.000: batas bawah lapisan yang dasarnya 1.200.000.
	cfg.overrides["bpjstk_earnings_base_idr"] = 1_100_000
	// Porsi kurir disamakan dengan total agar pengecekan batas tidak mengganggu.
	cfg.overrides["bpjstk_courier_share_idr"] = 9_400

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err != nil {
		t.Fatalf("enroll gagal: %v", err)
	}

	// Dasar lapisan 1.200.000 -> JKK 12.000, keringanan 50% -> 6.000.
	// JKM 6.800 -> 3.400. Total 9.400.
	//
	// Bila implementasi memakai upah mentah: JKK 11.000 -> 5.500, total 8.900.
	if repo.created.PremiumMonthlyIDR == 8_900 {
		t.Fatal("iuran 8.900 berarti upah mentah dipakai langsung; BPJS memotong " +
			"persentase dari DASAR LAPISAN, bukan dari penghasilan yang dilaporkan")
	}
	if repo.created.PremiumMonthlyIDR != 9_400 {
		t.Fatalf("iuran = %d, want 9.400 (dasar lapisan 1.200.000)", repo.created.PremiumMonthlyIDR)
	}
}

// Tabel lapisan yang diubah admin langsung mengubah iuran.
func TestEnrollBPJSTKFollowsAdminTierChange(t *testing.T) {
	cfg := newBPJSConfig()
	cfg.overrides["bpjstk_earnings_base_idr"] = 1_100_000
	// Porsi kurir harus di dalam total yang BARU (8.400), bukan total lama. Nilai
	// 9.400 di sini akan ditolak pemeriksaan batas — dan itu memang perilaku yang
	// benar: porsi di atas total berarti perusahaan menagih lebih dari iurannya.
	cfg.overrides["bpjstk_courier_share_idr"] = 8_400
	// Admin mengubah tabel: lapisan 1.100.000 kini memakai dasar 1.000.000.
	cfg.strings[domain.BPJSKeyEarningsTiers] = `[
		{"min_idr":0,"max_idr":1099000,"base_idr":1000000},
		{"min_idr":1100000,"max_idr":1299000,"base_idr":1000000}
	]`

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err != nil {
		t.Fatalf("enroll gagal: %v", err)
	}

	// Dasar 1.000.000 -> JKK 10.000, keringanan 50% -> 5.000; JKM 3.400. Total 8.400.
	if repo.created.PremiumMonthlyIDR != 8_400 {
		t.Fatalf("iuran = %d, want 8.400 setelah tabel lapisan diubah admin", repo.created.PremiumMonthlyIDR)
	}
}

// Tabel lapisan yang rusak menggagalkan pendaftaran, bukan diam-diam memakai default.
func TestEnrollBPJSTKRejectsMalformedTierTable(t *testing.T) {
	cfg := newBPJSConfig()
	cfg.strings[domain.BPJSKeyEarningsTiers] = `{bukan array}`

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err == nil {
		t.Fatal("tabel lapisan rusak diterima; operator akan mengira suntingannya berlaku")
	}
}
