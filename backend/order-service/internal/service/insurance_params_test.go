package service

import (
	"context"
	"testing"

	"tembus/order-service/internal/domain"
)

// insuranceParamsConfig is a minimal config repository for these tests.
//
// Written locally rather than reusing newFakeConfig from the domain test package:
// that helper lives in domain_test and is not visible here. The existing service
// stubs (fakeInsuranceConfig, bpjsConfig, rideInsuranceConfig) each cover only the
// methods their own test needed, and none supports GetStringConfig.
type insuranceParamsConfig struct {
	domain.ConfigRepository
	strings map[string]string
}

func (c insuranceParamsConfig) GetStringConfig(_ context.Context, key string, fallback string) string {
	if v, ok := c.strings[key]; ok {
		return v
	}
	return fallback
}

func newInsuranceParamsConfig() insuranceParamsConfig {
	return insuranceParamsConfig{strings: map[string]string{}}
}

// RH-015 sisa: parameter asuransi yang masih tertanam di kode.
//
// Dua hal yang belum dinamis:
//
//  1. Hari pengingat kedaluwarsa polis ditulis sebagai literal `[]int{30, 14, 7}`.
//     Itu parameter bisnis: kapan pengemudi diingatkan menentukan apakah ia sempat
//     memperpanjang, dan mengubahnya tidak boleh menuntut deploy.
//
//  2. Nama penyedia hanya dibaca dari environment variable. Environment tidak dapat
//     diubah admin dari dashboard, sehingga perubahan penyedia menuntut deploy.
//
// Keduanya mengikuti pola yang sudah dipakai di repo: baca `system_configs`, dan
// bila barisnya belum ada pakai default yang dinyatakan sebagai fallback.

// Hari pengingat dibaca dari config.
func TestInsuranceReminderDaysFromConfig(t *testing.T) {
	cfg := newInsuranceParamsConfig()
	cfg.strings[domain.InsuranceKeyReminderDays] = `[45, 21, 7]`

	days, err := domain.LoadInsuranceReminderDays(context.Background(), cfg)
	if err != nil {
		t.Fatalf("membaca config gagal: %v", err)
	}
	want := []int{45, 21, 7}
	if len(days) != len(want) {
		t.Fatalf("jumlah hari = %d, want %d (%v)", len(days), len(want), days)
	}
	for i := range want {
		if days[i] != want[i] {
			t.Fatalf("hari[%d] = %d, want %d", i, days[i], want[i])
		}
	}
}

// Tanpa baris config, default yang dipakai — dan default itu sama dengan perilaku
// sebelumnya, sehingga migrasi tidak mengubah apa pun diam-diam.
func TestInsuranceReminderDaysFallBackToDefaults(t *testing.T) {
	days, err := domain.LoadInsuranceReminderDays(context.Background(), newInsuranceParamsConfig())
	if err != nil {
		t.Fatalf("membaca default gagal: %v", err)
	}
	want := []int{30, 14, 7}
	if len(days) != len(want) {
		t.Fatalf("default = %v, want %v", days, want)
	}
	for i := range want {
		if days[i] != want[i] {
			t.Fatalf("default[%d] = %d, want %d", i, days[i], want[i])
		}
	}
}

// Hari yang mustahil ditolak: nol atau negatif akan membuat pengingat dikirim
// untuk polis yang sudah kedaluwarsa, atau tidak sama sekali.
func TestInsuranceReminderDaysRejectInvalidValues(t *testing.T) {
	cases := []string{
		`[30, 0, 7]`,
		`[30, -14, 7]`,
		`[]`,
		`{bukan array}`,
	}
	for _, raw := range cases {
		cfg := newInsuranceParamsConfig()
		cfg.strings[domain.InsuranceKeyReminderDays] = raw
		if _, err := domain.LoadInsuranceReminderDays(context.Background(), cfg); err == nil {
			t.Fatalf("nilai %q diterima, seharusnya ditolak", raw)
		}
	}
}

// Nama penyedia: config menang, environment menjadi fallback berikutnya.
func TestOrderInsuranceProviderNamePrefersConfig(t *testing.T) {
	cfg := newInsuranceParamsConfig()
	cfg.strings[domain.InsuranceKeyProviderName] = "Mitra Asuransi Nusantara"

	if got := domain.ResolveOrderInsuranceProviderName(context.Background(), cfg, ""); got != "Mitra Asuransi Nusantara" {
		t.Fatalf("penyedia = %q, want nilai config", got)
	}

	// Config kosong -> environment dipakai.
	empty := newInsuranceParamsConfig()
	if got := domain.ResolveOrderInsuranceProviderName(context.Background(), empty, "DariEnv"); got != "DariEnv" {
		t.Fatalf("penyedia = %q, want DariEnv", got)
	}

	// Keduanya kosong -> status jujur bahwa aktivasi belum terjadi, BUKAN nama
	// penyedia yang dikarang. Polis yang mencantumkan penyedia fiktif lebih buruk
	// daripada polis yang mengaku belum aktif.
	if got := domain.ResolveOrderInsuranceProviderName(context.Background(), empty, ""); got != domain.OrderInsuranceProviderPending {
		t.Fatalf("penyedia = %q, want %q", got, domain.OrderInsuranceProviderPending)
	}
}
