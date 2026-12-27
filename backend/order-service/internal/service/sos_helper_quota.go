package service

import "context"

// Berkas ini memuat pembacaan kuota penolong SOS dari `system_configs`.
// Dipisahkan dari sos_service.go supaya berkas alur insiden tetap di bawah batas
// baris repo (650) — pemisahan menurut tanggung jawab, bukan sekadar memangkas.

// sosHelperQuotaKey adalah kunci `system_configs` untuk jumlah penolong yang
// boleh menerima satu insiden SOS.
const sosHelperQuotaKey = "sos_helper_quota_per_incident"

// sosHelperQuotaFallback dipakai hanya bila baris config tidak ada. Nilainya
// UNVERIFIED terhadap kebijakan operasional — angka ini diwarisi dari literal
// yang dulu tertanam di kode, bukan hasil kalibrasi. Setelah baris
// `system_configs` diisi, nilai config selalu menang.
const sosHelperQuotaFallback = 5

// helperQuota mengembalikan kuota penolong yang berlaku. Tanpa repository config
// ia jatuh ke fallback agar perakitan service yang lebih ringan (mis. test lama)
// tetap berjalan, tetapi nilai yang dikonfigurasi selalu didahulukan.
func (s *DefaultSosService) helperQuota(ctx context.Context) int {
	if s.configRepo == nil {
		return sosHelperQuotaFallback
	}
	quota := s.configRepo.GetIntConfig(ctx, sosHelperQuotaKey, sosHelperQuotaFallback)
	if quota <= 0 {
		// Nilai tak wajar (0 atau negatif) tidak boleh mematikan SOS sepenuhnya:
		// insiden tetap butuh penolong. Kembali ke fallback dan biarkan config
		// diperbaiki oleh admin.
		return sosHelperQuotaFallback
	}
	return quota
}
