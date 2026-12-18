package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"tembus/order-service/internal/domain"
)

// L8 / PP 50/2025 — iuran yang DICATAT saat pendaftaran harus berasal dari tarif.
//
// Test ini ada karena bug nyata: `EnrollBPJSTK` membaca total dari kunci config
// `bpjstk_premium_monthly_idr` yang berisi 16.800 (nilai lama), sehingga karena
// config selalu menang, perhitungan tarif JKK 1% + JKM 6.800 dengan keringanan 50%
// (total 9.400) TIDAK PERNAH terpakai. Angka lama itu hardcode yang berpindah ke
// database: tetap satu angka, tetap tidak bisa diturunkan, dan tetap salah ketika
// periode keringanan berganti.
//
// Stub config sebelumnya hanya mengembalikan fallback untuk hampir semua kunci,
// jadi tidak ada test yang bisa melihat selisih itu.

// bpjsConfig fills the rate keys the way the seed migration does.
type bpjsConfig struct {
	domain.ConfigRepository
	overrides map[string]int
	strings   map[string]string
}

func (c bpjsConfig) GetFloatConfig(context.Context, string, float64) float64 { return 0.002 }
func (c bpjsConfig) GetIntConfig(_ context.Context, key string, fallback int) int {
	if v, ok := c.overrides[key]; ok {
		return v
	}
	return fallback
}
func (c bpjsConfig) GetStringConfig(_ context.Context, key string, fallback string) string {
	if v, ok := c.strings[key]; ok {
		return v
	}
	return fallback
}

type bpjsInsuranceRepo struct {
	fakeInsuranceRepo
	created *domain.CourierInsurance
}

func (r *bpjsInsuranceRepo) CreateCourierInsurance(_ context.Context, ins *domain.CourierInsurance) error {
	r.created = ins
	return nil
}

func newBPJSConfig() bpjsConfig {
	// Nilai sama dengan seed migrasi 20261218000001.
	return bpjsConfig{
		overrides: map[string]int{
			domain.BPJSKeyJKKRatePercent:     1,
			domain.BPJSKeyJKMContributionIDR: 6800,
			domain.BPJSKeyReliefPercent:      50,
			"bpjstk_earnings_base_idr":       1200000,
			"bpjstk_coverage_idr":            50000000,
			"bpjstk_courier_share_idr":       9400,
			// Kunci lama yang dulu menimpa perhitungan. Nilainya sengaja
			// dipertahankan di sini untuk membuktikan kunci ini TIDAK lagi dibaca
			// sebagai total.
			"bpjstk_premium_monthly_idr": 16800,
		},
		strings: map[string]string{
			domain.BPJSKeyReliefFirstMonth: "2026-01",
			domain.BPJSKeyReliefLastMonth:  "2027-03",
		},
	}
}

// Total iuran DITURUNKAN dari tarif, bukan diambil dari kunci lama.
func TestEnrollBPJSTKDerivesPremiumFromRates(t *testing.T) {
	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, newBPJSConfig())

	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err != nil {
		t.Fatalf("enroll BPJS gagal: %v", err)
	}
	if repo.created == nil {
		t.Fatal("tidak ada baris asuransi yang dibuat")
	}

	// JKK: 1% x 1.200.000 = 12.000, keringanan 50% -> 6.000.
	// JKM: 6.800 -> 3.400. Total 9.400.
	const wantTotal = 9400
	if repo.created.PremiumMonthlyIDR == 16800 {
		t.Fatalf("iuran = 16800; kunci lama bpjstk_premium_monthly_idr masih menimpa "+
			"perhitungan tarif (seharusnya %d)", wantTotal)
	}
	if repo.created.PremiumMonthlyIDR != wantTotal {
		t.Fatalf("iuran = %d, want %d (JKK 6.000 + JKM 3.400)", repo.created.PremiumMonthlyIDR, wantTotal)
	}

	// Pembagian harus konsisten: dua bagian menjumlah tepat total, tidak pernah
	// lebih atau kurang, karena bagian perusahaan adalah selisih.
	sum := repo.created.CompanyShareIDR + repo.created.CourierShareIDR
	if sum != repo.created.PremiumMonthlyIDR {
		t.Fatalf("pembagian %d + %d = %d, tidak sama dengan total %d",
			repo.created.CompanyShareIDR, repo.created.CourierShareIDR, sum, repo.created.PremiumMonthlyIDR)
	}
}

// Perubahan tarif oleh admin langsung mengubah iuran yang dicatat.
func TestEnrollBPJSTKFollowsAdminRateChange(t *testing.T) {
	cfg := newBPJSConfig()
	// Admin menaikkan tarif JKK menjadi 2%.
	cfg.overrides[domain.BPJSKeyJKKRatePercent] = 2

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err != nil {
		t.Fatalf("enroll gagal: %v", err)
	}

	// JKK: 2% x 1.200.000 = 24.000, keringanan 50% -> 12.000. JKM 3.400. Total 15.400.
	if repo.created.PremiumMonthlyIDR != 15400 {
		t.Fatalf("iuran = %d, want 15400 setelah tarif JKK diubah admin", repo.created.PremiumMonthlyIDR)
	}
}

// Porsi kurir di luar batas ditolak, bukan diam-diam dipakai.
func TestEnrollBPJSTKRejectsCourierShareAbovePremium(t *testing.T) {
	cfg := newBPJSConfig()
	cfg.overrides["bpjstk_courier_share_idr"] = 99999 // jauh di atas total

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err == nil {
		t.Fatal("porsi kurir melebihi total iuran diterima; perusahaan akan menagih " +
			"lebih besar daripada iuran yang sebenarnya")
	}
}

// Tarif yang mustahil di config menggagalkan pendaftaran, bukan kembali ke default.
func TestEnrollBPJSTKRejectsImpossibleRates(t *testing.T) {
	cfg := newBPJSConfig()
	cfg.overrides[domain.BPJSKeyJKKRatePercent] = 150

	repo := &bpjsInsuranceRepo{}
	svc := NewInsuranceService(repo, nil, cfg)
	if _, err := svc.EnrollBPJSTK(context.Background(), uuid.New()); err == nil {
		t.Fatal("tarif JKK 150% diterima; config yang mustahil harus gagal terlihat, " +
			"bukan diam-diam diganti default")
	}
}
