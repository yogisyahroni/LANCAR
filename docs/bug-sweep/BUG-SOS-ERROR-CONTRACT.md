# BUG-SOS-ERROR-CONTRACT — penolakan SOS keluar sebagai 500, bukan 403/409

**Tingkat:** P0 (kontrak galat pada fitur keselamatan)
**Status:** DIPERBAIKI, menunggu pengulas
**Tanggal temuan:** 2026-12-27
**Berkas terdampak:** `backend/order-service/internal/domain/sos.go`,
`internal/service/sos_service.go`, `internal/handler/sos_handler.go`

---

## Ringkasan

Setelah pemilik insiden mulai diperiksa (lihat `BUG-SOS-AUTHORIZATION.md`), penolakan
itu **terjadi** tetapi tidak pernah sampai ke klien dalam bentuk yang bisa ditindaklanjuti.
Kelima handler SOS sama-sama berakhir di `middleware.WriteInternalError`
(`sos_handler.go:48,85,121,156,191` sebelum perbaikan), sehingga:

- penolakan otorisasi tampil sebagai **500** — aplikasi tidak bisa membedakan
  "Anda tidak berhak atas insiden ini" dari "server rusak", dan pengguna disuruh mencoba lagi
  pada aksi yang tidak akan pernah berhasil;
- insiden yang sudah selesai dan kuota penolong penuh juga **500**, padahal keduanya konflik
  state yang jelas;
- pesan domain berbahasa Indonesia seperti `"kuota penolong penuh (max 5)"`
  (`sos_service.go:160`) keluar sebagai pesan galat internal.

## Bukti bahwa ini nyata, bukan bacaan kode

Tiga test gagal lebih dulu, dan pesannya menyebut status yang benar-benar dikirim:

```
--- FAIL: TestSosHandlerMapsAuthorizationRefusalToForbidden
    authorization refusal returned 500, want 403;
    body={"success":false,"code":"ERR_INTERNAL","message":"Terjadi kesalahan internal..."}
--- FAIL: TestSosHandlerMapsResolvedIncidentToConflict
    resolved incident returned 500, want 409; ...
--- FAIL: TestSosHandlerMapsFullHelperQuotaToConflict
    full helper quota returned 500, want 409; ...
```

## Perbaikan

1. **Sentinel di paket `domain`** (`domain/sos.go`), bukan di `service`: handler hanya
   mengimpor `domain` dan `middleware`, jadi sentinel di `service` tidak bisa dicocokkan tanpa
   menambah ketergantungan lapisan yang salah. Tiga sentinel:
   `ErrSosNotAssignedCourier`, `ErrSosIncidentResolved`, `ErrSosHelperQuotaFull`.
2. **Service** mengembalikan sentinel itu di tujuh titik: kuota penuh (`:160`), insiden
   selesai (`:206`, `:524`, `:607`), bukan penolong (`:229`, `:551`), bukan korban (`:618`).
3. **Satu helper pemetaan** `writeSosError` di handler, dipakai kelima jalur, bukan lima
   salinan logika:
   - `ErrSosNotAssignedCourier` → **403** `ERR_SOS_NOT_ASSIGNED`
   - `ErrSosIncidentResolved` → **409** `ERR_SOS_INCIDENT_RESOLVED`
   - `ErrSosHelperQuotaFull` → **409** `ERR_SOS_HELPER_QUOTA_FULL`
   - galat lain → **500** lewat `WriteInternalError`, teks internal tetap tidak keluar.
4. Pesan ke klien memakai kalimat Indonesia yang siap tampil dan tidak menyebut angka kuota
   dari dalam kode.

## Yang belum ditutup, dan tidak diklaim selesai

- **`RequireRoles` masih belum dipasang** pada `/couriers/sos/*`
  (`middleware/role_middleware.go:13` tersedia, belum dipakai di `phase_routes.go:295-299`).
  Pemetaan galat tidak menggantikan pembatasan peran.
- **Kode galat baru belum masuk kontrak OpenAPI** — `order-service` belum punya spesifikasi
  kontrak; ini bagian FASE 1 yang belum dikerjakan.
- **Belum ada skenario multi-pihak level 2/3** untuk alur SOS terhadap PostgreSQL
  (AGENTS.md §15) — `NOT_RUN`.
- Test handler memakai stub service, bukan HTTP penuh; header, middleware, dan correlation id
  tidak ikut diuji di sini.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Kelima handler SOS memetakan semua galat ke 500 | VERIFIED (sebelum perbaikan) | merahnya: `TestSosHandlerMaps*` → `returned 500, want 403/409` |
| Pesan `"kuota penolong penuh (max 5)"` keluar ke klien | VERIFIED (sebelum perbaikan) | `sos_service.go:160` + `WriteInternalError` di `sos_handler.go:85` |
| Ketiga status kini benar | VERIFIED | `go test ./internal/handler -run TestSosHandler` → 4/4 PASS |
| Teks galat internal tidak bocor ke klien | VERIFIED | `TestSosHandlerDoesNotLeakInternalErrorText` PASS; body 500 tidak memuat teks DB |
| Penjaga kepemilikan tetap utuh setelah tipe galat berubah | VERIFIED | `go test ./internal/service -run 'TestArriveAtSOS\|TestSubmitHelperReport\|TestMarkAsTampered'` → 4/4 PASS |
| Seluruh `order-service` tetap hijau | VERIFIED | `go build ./...` exit 0; `go test ./...` 15 paket `ok` |
| Format berkas yang diubah bersih | VERIFIED | `gofmt -l` pada 5 berkas → tidak ada keluaran |
| `RequireRoles` belum dipasang di rute SOS | VERIFIED | `phase_routes.go:295-299`; `role_middleware.go:13` |
