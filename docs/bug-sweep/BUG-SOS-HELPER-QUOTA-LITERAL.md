# Kuota penolong SOS: dari literal ke `system_configs`

**Status:** SELESAI di sisi kode dan test. Baris `system_configs`-nya belum di-seed —
itu pekerjaan konfigurasi yang tercatat di bawah.
**Tanggal:** 2026-12-27 (UTC).
**Klasifikasi:** jalur keselamatan + parameter bisnis (AGENTS.md §6.1).

## Masalahnya

`DefaultSosService.AcceptSOS` menolak penolong ke-6 dengan literal di kode:

```go
if count >= 5 {
    return nil, domain.ErrSosHelperQuotaFull
}
```

AGENTS.md §6.1 menetapkan ambang seperti ini adalah konfigurasi, bukan konstanta: mengubahnya
tidak boleh menuntut deploy. `order-service` sudah punya mekanisme yang tepat —
`domain.ConfigRepository.GetIntConfig(ctx, key, fallback)` di atas tabel `system_configs` — dan
dipakai puluhan jalur lain (tarif BPJS, asuransi, geofence, reservasi). Jalur SOS saja yang
melewatinya.

## Perbaikannya

- `DefaultSosService` menerima `domain.ConfigRepository` lewat konstruktor (pola yang sama dengan
  `NewInsuranceService`).
- Kuota dibaca lewat `helperQuota(ctx)` dengan kunci `sos_helper_quota_per_incident`.
- Fallback `5` tetap ada, ditandai **UNVERIFIED** di komentar: angka itu warisan literal lama, bukan
  hasil kalibrasi kebijakan operasional. Nilai config selalu menang bila barisnya ada.
- Nilai tak wajar (≤ 0) kembali ke fallback. Kuota nol akan mematikan SOS sepenuhnya — insiden tetap
  butuh penolong, dan admin yang harus memperbaiki config-nya, bukan pengguna yang menanggung.
- Delapan call-site diperbarui: satu di `cmd/api/phase_services.go:36`, tujuh di test SOS.

## Bukti yang dijalankan

Merah lebih dulu — test ditulis sebelum konstruktor berubah:

```
internal\service\sos_helper_quota_test.go:66:34: too many arguments in call to NewSosService
	have (*sosQuotaRepo, nil, *sosQuotaConfig)
	want (domain.SosRepository, domain.NotificationService)
FAIL	tembus/order-service/internal/service [build failed]
```

Hijau sesudahnya:

```
ok  	tembus/order-service/internal/service
```

Uji mutasi (AGENTS.md §15.8) — literal `5` dikembalikan:

```
mutation applied (literal quota restored)
--- FAIL: TestAcceptSOSReadsHelperQuotaFromConfig/menolak_ketika_jumlah_penolong_mencapai_kuota_config
    kuota config 2 dengan 2 penolong harus menolak, dapat <nil>
--- FAIL: TestAcceptSOSReadsHelperQuotaFromConfig/menerima_ketika_jumlah_penolong_masih_di_bawah_kuota_config
    kuota config 9 dengan 5 penolong harus diterima, dapat sos: helper quota is full
--- pulih ---
go build ./... exit 0   go vet ./internal/... exit 0   seluruh paket order-service ok
```

Kedua subtest sengaja bergerak berlawanan arah (kuota 2 harus menolak, kuota 9 harus menerima), jadi
lulus karena kebetulan tidak mungkin terjadi.

## Dua panic yang bukan cacat produksi

Run pertama paket `internal/service` merah karena **fake test saya sendiri**, bukan kode:

1. `panic: nil pointer dereference` di `AcceptSOS.func1` → `GetUserIDByCourierProfileID`. Goroutine
   notifikasi memanggil method yang tidak saya implementasikan, sehingga jatuh ke interface yang
   di-embed nil.
2. Setelah itu diperbaiki, panic berikutnya di `sendFCMPushNotification` →
   `GetFCMTokensByUserIDs`, penyebabnya sama.

Keduanya ditutup dengan stub di fake (peta token kosong), bukan dengan melonggarkan test or produksi.

## Yang tidak diklaim

- **Baris `system_configs` belum di-seed.** Tanpa baris itu, perilaku produksi tetap memakai fallback
  5 — sama seperti sebelumnya. Membuat barisnya adalah pekerjaan migrasi/seed terpisah, dan nilainya
  harus diputuskan pemilik (bukan saya karang).
- **Belum ada permukaan admin** untuk mengubah kuota ini; sesuai §6.1 butir 4, parameter baru disebut
  "configurable" setelah API + form admin + audit ada. Saat ini baru sisi baca.
- Angka 5 yang jadi fallback **UNVERIFIED** terhadap kebijakan keselamatan.
- Skenario multi-pihak SOS level 2/3 tetap `NOT_RUN`.

## Tabel klaim

| Klaim | Label | Sumber |
|---|---|---|
| Kuota penolong dulu literal `5` di `AcceptSOS` | VERIFIED | `sos_service.go` sebelum perubahan (baris 159 lama) |
| `order-service` sudah punya `GetIntConfig(key, fallback)` | VERIFIED | `domain/config.go:18`; banyak pemakai (mis. `insurance_params.go`) |
| Kuota kini dibaca dari `sos_helper_quota_per_incident` | VERIFIED | `helperQuota()` + test `TestAcceptSOSReadsHelperQuotaFromConfig` |
| Nilai config selalu menang atas fallback | VERIFIED | test kuota 2 dan 9 hijau |
| Tanpa repository config, service tidak panik dan memakai fallback | VERIFIED | `TestAcceptSOSFallsBackWhenConfigRepositoryMissing` |
| Test menjaga terhadap regresi | VERIFIED | mutan literal membuat dua subtest merah, lalu hijau setelah dipulihkan |
| Seluruh paket order-service tetap hijau | VERIFIED | `go test ./...` dan `go vet ./internal/...`, exit 0 |
