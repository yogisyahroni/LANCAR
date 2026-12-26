# REVIEW — kontrak galat SOS: 500 menjadi 403/409

**Tag:** `[REVIEW:authz]`
**Tanggal:** 2026-12-27
**Pemicu:** perubahan otorisasi pada fitur keselamatan (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/domain/sos.go` | 3 sentinel: `ErrSosNotAssignedCourier`, `ErrSosIncidentResolved`, `ErrSosHelperQuotaFull` |
| `internal/service/sos_service.go` | 7 titik mengembalikan sentinel, bukan `errors.New`/`fmt.Errorf` |
| `internal/handler/sos_handler.go` | 1 helper `writeSosError`, dipakai kelima jalur |
| `internal/handler/sos_handler_error_contract_test.go` | 4 test kontrak (3 merah lebih dulu) |

## Yang perlu diperiksa pengulas

1. **Sentinel ditaruh di `domain`, bukan `service`.** Handler hanya mengimpor `domain` dan
   `middleware`; menaruh sentinel di `service` memaksa handler mengimpor lapisan implementasi.
   Mohon dipastikan ini sesuai arah ketergantungan yang disepakati.
2. **Pembagian 403 vs 409.** "Bukan penolong/korban insiden ini" → 403 (otorisasi).
   "Insiden sudah selesai" dan "kuota penolong penuh" → 409 (konflik state). Kuota penuh bisa
   diperdebatkan sebagai 429; saya pilih 409 karena batasnya per-insiden, bukan per-laju.
3. **Pesan ke klien berbahasa Indonesia** dan menyebut kuota tanpa angkanya. Kalau kuota harus
   tampil, angkanya wajib datang dari konfigurasi (`system_configs`), bukan literal `5` di kode —
   AGENTS.md §6.1.
4. **Kuota 5 masih literal** di `sos_service.go:159` (`count >= 5`). Tidak saya ubah di commit
   ini karena memindahkannya butuh baris seed + surface admin; tercatat sebagai celah §6.1.
5. **`RequireRoles` tetap belum dipasang** di `/couriers/sos/*`. Pemetaan galat tidak
   menggantikan pembatasan peran.

## Bukti yang dijalankan

```
sebelum: --- FAIL: TestSosHandlerMapsAuthorizationRefusalToForbidden
             authorization refusal returned 500, want 403
         --- FAIL: TestSosHandlerMapsResolvedIncidentToConflict  (500, want 409)
         --- FAIL: TestSosHandlerMapsFullHelperQuotaToConflict  (500, want 409)
sesudah: go test ./internal/handler -run TestSosHandler      -> 4/4 PASS
         go test ./internal/service -run 'TestArriveAtSOS|TestSubmitHelperReport|TestMarkAsTampered'
                                                             -> 4/4 PASS
         go build ./...                                      -> exit 0
         go test ./...            (order-service)            -> 15 paket ok
         gofmt -l <5 berkas berubah>                          -> tidak ada keluaran
```

## Tidak diuji (NOT_RUN)

Skenario multi-pihak level 2/3 terhadap PostgreSQL; HTTP penuh dengan middleware dan
correlation id (test memakai stub service dan `httptest`).
