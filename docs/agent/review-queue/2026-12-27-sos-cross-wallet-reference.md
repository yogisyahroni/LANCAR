# REVIEW — idempotensi SOS kini membandingkan dompet, bukan sekadar referensi

**Tag:** `[REVIEW:money]`
**Tanggal:** 2026-12-27
**Pemicu:** perubahan pada jalur uang (§14.10).

## Apa yang berubah

| Berkas | Perubahan |
|---|---|
| `internal/service/wallet_service.go` | `DeductFakeSosPenalty` dan `CreditSosHelperReward` memeriksa idempotensi di dalam transaksi dan membandingkan `WalletID` |
| `internal/service/sos_cross_wallet_reference_test.go` | 2 test baru (keduanya merah lebih dulu) |
| `internal/service/sos_idempotency_test.go` | `sosRepo` diberi `walletID` yang bisa dipatok; 2 fixture replay memakai dompet eksplisit |

## Mengapa ini P0

Penalti korban dan hadiah penolong memakai `reference_id` insiden yang sama. Lookup
idempotensi hanya mencari `reference_id`, jadi hadiah penolong menemukan baris milik korban
dan berhenti tanpa membayar. Uang tidak berpindah, pemanggil menerima sukses, tanpa galat
dan tanpa log — kegagalan yang tak terlihat pada fitur keselamatan.

## Yang perlu diperiksa pengulas

1. **Pemeriksaan pindah ke dalam transaksi.** Ini menambah satu query di dalam `WithTx`.
   Untuk dua operasi SOS yang jarang, biayanya kecil, tetapi periksa apakah ada alasan
   menjaga pre-check tetap di luar transaksi (mis. menghindari lock lebih lama).
2. **Jalur replay unique-violation belum disentuh** (`:862-868`, `:942-948`). Di sana yang
   kalah balapan memang pemilik baris yang sama, jadi lookup tanpa scope masih benar —
   tetapi bentuknya sama dengan bug yang baru diperbaiki. Mohon diputuskan apakah perlu
   disamakan sekarang atau dicatat sebagai utang.
3. **Akar penyebab masih ada:** `GetTransactionByReferenceID` tetap tanpa scope wallet/tipe
   dan dipakai 11 titik. Saya hanya memperbaiki dua pemanggil SOS di commit ini.
4. **Perubahan fixture test.** Fake `sosRepo` kini punya `walletID`; dua test replay diubah
   agar memakai dompet eksplisit. Tanpa itu, test replay bergantung pada dua UUID acak yang
   kebetulan tidak cocok — hijau karena kebetulan, bukan karena kebenaran.

## Bukti yang dijalankan

```
sebelum: --- FAIL: TestSosRewardIsNotSkippedByPenaltyOnAnotherWallet
             hadiah dilewati karena baris milik wallet lain: saldo digerakkan 0 kali, want 1
         --- FAIL: TestSosPenaltyIsNotSkippedByRewardOnAnotherWallet
             penalti dilewati karena baris milik wallet lain: saldo digerakkan 0 kali, want 1
sesudah: go test ./internal/service -run TestSos   -> 8/8 PASS
         go build ./...                            -> exit 0
         go test ./...   (payment-service)         -> 8 paket ok
```

## Tidak diuji (NOT_RUN)

Skenario multi-pihak level 2/3 terhadap PostgreSQL sungguhan; belum ada test yang menempuh
alur penuh insiden SOS (penalti korban lalu hadiah penolong) lewat API.
