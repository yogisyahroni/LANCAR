# BUG-SOS-AUTHORIZATION — tiga jalur SOS bertindak atas insiden tanpa memeriksa siapa pemanggilnya

**Tingkat:** P0 (keselamatan dan otorisasi)
**Status:** DIPERBAIKI, menunggu pengulas
**Tanggal temuan:** 2026-12-26
**Berkas terdampak:** `backend/order-service/internal/service/sos_service.go`

---

## Ringkasan

Rute SOS sudah memakai `AuthMiddleware` dan `RequireIdempotencyKey`
(`cmd/api/phase_routes.go:295-299`), jadi identitas pemanggil tepercaya. Yang tidak ada
adalah pemeriksaan bahwa identitas itu berhak atas insiden yang disebut di body. Tiga
jalur mengambil insiden berdasarkan UUID lalu langsung bertindak:

| Jalur | Baris (sebelum) | Yang bisa dilakukan orang luar |
|---|---|---|
| `ArriveAtSOS` | `:494-517` | Menyelesaikan insiden orang lain: status jadi `resolved_real`, penolong lain menerima push "bantuan tiba", korban diberi tahu bantuannya selesai padahal tidak ada yang datang |
| `SubmitHelperReport` | `:199-214` | Menyumbang laporan penolong pada insiden yang bukan miliknya, lalu memicu `CheckAndResolveConsensus` — vote palsu vs nyata bisa digeser |
| `MarkAsTampered` | `:550-573` | Menandai insiden orang lain sebagai sabotase GPS dan **menangguhkan akun pemanggil** selama 3 hari |

Pada fitur keselamatan, ketiganya menghapus nilai fitur itu sendiri: panggilan darurat bisa
ditutup oleh orang asing, dan status "bantuan datang" bisa dibuat tanpa ada yang datang.

## Bukti bahwa ini nyata, bukan bacaan kode

Ketiga test gagal lebih dulu, dengan pesan yang menyebut perilakunya:

```
--- FAIL: TestArriveAtSOSRejectsANonHelper
    a courier who never accepted this incident resolved it
--- FAIL: TestSubmitHelperReportRejectsANonHelper
    a stranger filed a helper report on someone else's incident
--- FAIL: TestMarkAsTamperedRejectsANonVictim
    a non-victim marked someone else's incident as tampered
```

## Perbaikan

Semua memakai data yang **sudah ada** — tidak ada kolom, tabel, atau migrasi baru:

1. **`ArriveAtSOS`** membaca roster penolong lewat `GetHelpersByIncident` dan menolak bila
   `req.HelperID` tidak ada di dalamnya. Diperiksa **sebelum** `UpdateHelperStatus`,
   `UpdateIncident`, dan push, sehingga penolakan tidak meninggalkan efek samping apa pun.
2. **`SubmitHelperReport`** memakai pemeriksaan keanggotaan yang sama, diperiksa **sebelum**
   laporan disimpan dan **sebelum** `CheckAndResolveConsensus` dipicu.
3. **`MarkAsTampered`** menolak bila `incident.VictimCourierID != req.VictimID`, diperiksa
   **sebelum** insiden ditandai sabotase dan sebelum `SuspendCourier`.

Setiap penolakan menulis `slog.WarnContext` dengan `incident_id` dan `courier_id` (UUID,
bukan PII) supaya percobaan lintas-insiden terlihat di log.

## Yang belum ditutup, dan tidak diklaim selesai

- **Bentuk galat masih 500.** Handler SOS memetakan **semua** galat service ke
  `middleware.WriteInternalError` (`sos_handler.go:85,121,156`). Penolakan otorisasi kini
  benar-benar terjadi, tetapi tampil sebagai 500, bukan 403/409. Ini celah kontrak galat
  yang terpisah dan belum diperbaiki — pesan domain berbahasa Indonesia seperti
  `"kuota penolong penuh (max 5)"` (`sos_service.go:160`) juga ikut bocor ke klien.
- **Peran tidak dibatasi di rute.** `/couriers/sos/*` tidak memakai `RequireRoles`
  (`middleware/role_middleware.go:13` tersedia tetapi tidak dipasang), sehingga peran apa pun
  yang terautentikasi bisa memanggilnya. Pemeriksaan keanggotaan penolong menutup dampak
  praktisnya untuk alur penolong, tetapi pembatasan peran tetap belum ada.
- **Belum diuji terhadap PostgreSQL sungguhan.** Test memakai fake repo; belum ada skenario
  multi-pihak level 2/3 (AGENTS.md §15) untuk alur SOS.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Rute SOS memakai `AuthMiddleware` + `RequireIdempotencyKey` | VERIFIED | `backend/order-service/cmd/api/phase_routes.go:295-299` |
| `ArriveAtSOS` menyelesaikan insiden tanpa memeriksa keanggotaan penolong | VERIFIED | merahnya: `--- FAIL: TestArriveAtSOSRejectsANonHelper` |
| `SubmitHelperReport` menerima laporan dari bukan penolong | VERIFIED | merahnya: `--- FAIL: TestSubmitHelperReportRejectsANonHelper` |
| `MarkAsTampered` menandai insiden tanpa mencocokkan korban | VERIFIED | merahnya: `--- FAIL: TestMarkAsTamperedRejectsANonVictim` |
| Ketiga penjaga menutup celah itu | VERIFIED | `go test ./internal/service/ -run 'TestArriveAtSOS\|TestSubmitHelperReport\|TestMarkAsTampered'` → 4/4 PASS |
| Suite `order-service` hijau setelah perubahan | VERIFIED | `go test ./... -count=1` → 15 paket `ok` |
| Handler memetakan semua galat SOS ke 500 | VERIFIED | `internal/handler/sos_handler.go:85,121,156` |
| `RequireRoles` tersedia tetapi tidak dipasang di rute SOS | VERIFIED | `internal/middleware/role_middleware.go:13`; tidak muncul di `phase_routes.go:295-299` |
| Skenario multi-pihak level 2/3 belum ada | VERIFIED (absen) | tidak ada `*sos*scenario_test.go` di `internal/service` |
