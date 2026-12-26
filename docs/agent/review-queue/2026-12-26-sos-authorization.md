# REVIEW — tiga jalur SOS kini memeriksa pemilik insiden

**Tag:** `[REVIEW:authz]`
**Tanggal:** 2026-12-26
**Pemicu:** perubahan otorisasi pada fitur keselamatan (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/service/sos_service.go` | `ArriveAtSOS` + `SubmitHelperReport` memeriksa keanggotaan penolong; `MarkAsTampered` memeriksa korban |
| `internal/service/sos_authorization_test.go` | 4 test baru (3 merah lebih dulu, 1 penjaga anti-overblocking) |

## Mengapa ini P0

Rute SOS memakai `AuthMiddleware`, tetapi identitas yang sah tidak pernah dicocokkan dengan
insiden yang disebut. Kurir mana pun yang tahu UUID insiden bisa menyelesaikannya, menyumbang
laporan penolong, atau menandainya sabotase GPS.

## Yang perlu diperiksa pengulas

1. **Bentuk galat.** Penolakan otorisasi dikembalikan sebagai galat biasa dan handler
   memetakannya ke 500 (`sos_handler.go:85,121,156`). Perilakunya benar, kontrak galatnya
   belum — 403/409 belum dibedakan. Mohon diputuskan apakah ini ditutup di commit terpisah.
2. **Tambahan query pada jalur panas.** Setiap accept/report/arrive kini membaca roster
   penolong (`GetHelpersByIncident`). Untuk insiden dengan maksimal 5 penolong, biayanya
   kecil, tetapi ini query tambahan pada jalur keselamatan — periksa apakah perlu di-cache.
3. **`RequireRoles` belum dipasang.** `/couriers/sos/*` masih bisa dipanggil peran mana pun.
   Pemeriksaan keanggotaan menutup dampak praktisnya, tetapi pembatasan peran tetap celah
   terbuka yang sengaja tidak saya sentuh di commit ini.
4. **`MarkAsTampered` memakai `req.VictimID` dari konteks JWT** (`sos_handler.go:153`), bukan
   dari body — jadi tidak bisa dipalsukan klien. Yang saya tambahkan hanya pencocokan dengan
   korban insiden.

## Bukti yang dijalankan

```
sebelum: 3 test gagal — "a courier who never accepted this incident resolved it",
         "a stranger filed a helper report", "a non-victim marked ... as tampered"
sesudah: go test ./internal/service/ -run TestArriveAtSOS|TestSubmitHelperReport|TestMarkAsTampered -> 4/4 PASS
         go test ./...   (order-service) -> 15 paket ok
```

## Tidak diuji (NOT_RUN)

Skenario multi-pihak level 2/3 terhadap PostgreSQL sungguhan (AGENTS.md §15); verifikasi
pengulas dengan mutasi pada tiap penjaga.
