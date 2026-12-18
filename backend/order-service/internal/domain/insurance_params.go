package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

// RH-015 — parameter asuransi yang sebelumnya tertanam di kode.
//
// Dua hal yang belum dinamis, keduanya keputusan bisnis yang seharusnya dapat
// diubah admin tanpa deploy:
//
//  1. Hari pengingat kedaluwarsa polis, sebelumnya literal `[]int{30, 14, 7}` di
//     service. Kapan pengemudi diingatkan menentukan apakah ia sempat memperpanjang;
//     itu kebijakan operasional, bukan sifat sistem.
//
//  2. Nama penyedia asuransi, sebelumnya hanya dari environment variable.
//     Environment tidak dapat diubah dari dashboard, sehingga mengganti penyedia
//     menuntut deploy.
//
// Pola mengikuti config lain di repo: baca `system_configs`, dan bila barisnya
// belum ada pakai default yang dinyatakan sebagai fallback.

const (
	// InsuranceKeyReminderDays adalah daftar hari sebelum kedaluwarsa untuk
	// mengirim pengingat, sebagai JSON array integer.
	InsuranceKeyReminderDays = "insurance_reminder_days"
	// InsuranceKeyProviderName adalah nama penyedia asuransi yang dicatat pada polis.
	//
	// Memakai kunci `insurance_provider` yang SUDAH ADA, bukan kunci baru. Kunci itu
	// sudah disunting dari dashboard admin, tetapi tidak dibaca kode mana pun —
	// sehingga admin dapat mengubahnya dan tidak terjadi apa-apa. Itu bug yang sama
	// dengan `bpjstk_premium_monthly_idr` di ronde sebelumnya: nilai mati yang tetap
	// dapat diubah membuat administrator mengira perubahannya berlaku.
	//
	// Membuat kunci kedua akan meninggalkan kunci lama tetap dapat disunting, jadi
	// yang benar adalah menghubungkan kunci yang ada.
	InsuranceKeyProviderName = "insurance_provider"
)

// OrderInsuranceProviderPending adalah status jujur ketika belum ada penyedia yang
// dikonfigurasi. Mencantumkan nama penyedia fiktif pada polis lebih buruk daripada
// mengaku bahwa aktivasi belum terjadi.
const OrderInsuranceProviderPending = "pending_provider_activation"

// DefaultInsuranceReminderDays adalah nilai yang berlaku bila config belum diisi.
// Sengaja sama dengan literal yang digantikan, sehingga migrasi tidak mengubah
// perilaku diam-diam.
func DefaultInsuranceReminderDays() []int {
	return []int{30, 14, 7}
}

// LoadInsuranceReminderDays reads the reminder schedule from configuration.
//
// Nilai yang mustahil ditolak, bukan diganti default: hari nol atau negatif akan
// mengirim pengingat untuk polis yang sudah kedaluwarsa, atau tidak mengirim sama
// sekali — dua-duanya berarti pengemudi kehilangan perlindungan tanpa peringatan.
func LoadInsuranceReminderDays(ctx context.Context, cfg ConfigRepository) ([]int, error) {
	fallback := DefaultInsuranceReminderDays()
	if cfg == nil {
		return fallback, nil
	}
	raw := strings.TrimSpace(cfg.GetStringConfig(ctx, InsuranceKeyReminderDays, ""))
	if raw == "" {
		return fallback, nil
	}

	var days []int
	if err := json.Unmarshal([]byte(raw), &days); err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", InsuranceKeyReminderDays, err)
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("%s must list at least one day", InsuranceKeyReminderDays)
	}
	seen := make(map[int]bool, len(days))
	for _, day := range days {
		if day <= 0 {
			return nil, fmt.Errorf("%s contains %d; reminder days must be positive", InsuranceKeyReminderDays, day)
		}
		if seen[day] {
			// Duplikat mengirim pengingat yang sama dua kali untuk satu polis.
			return nil, fmt.Errorf("%s lists day %d more than once", InsuranceKeyReminderDays, day)
		}
		seen[day] = true
	}
	return days, nil
}

// ResolveOrderInsuranceProviderName picks the provider recorded on a policy.
//
// Urutannya disengaja: config dulu, karena hanya config yang dapat diubah admin
// tanpa deploy. Environment menjadi fallback untuk deployment yang belum mengisi
// baris config. Bila keduanya kosong, hasilnya status "belum diaktivasi" — bukan
// nama karangan.
func ResolveOrderInsuranceProviderName(ctx context.Context, cfg ConfigRepository, envValue string) string {
	if cfg != nil {
		if name := strings.TrimSpace(cfg.GetStringConfig(ctx, InsuranceKeyProviderName, "")); name != "" {
			return name
		}
	}
	if name := strings.TrimSpace(envValue); name != "" {
		return name
	}
	return OrderInsuranceProviderPending
}
