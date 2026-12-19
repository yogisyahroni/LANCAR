# BUG-SOS-IDEMPOTENCY-001 — penalti dan hadiah SOS tidak idempoten di penerima

Status: **COMPLETE** — diperbaiki 2026-12-19, terbukti dengan test dua arah.

## Kenapa dokumen ini ada

`AUD-009` butir 2 menyisakan empat klien HTTP tanpa percobaan ulang, dan tiga di
antaranya memindahkan uang. Selama beberapa ronde saya menolak menambahkan retry
dengan alasan "idempotensi penerima belum ada" — tetapi saya tidak pernah
memeriksa apakah alasan itu benar. Saat diperiksa, jawabannya **tidak seragam**,
dan dua cacat nyata muncul.

## Temuan 1 — asimetri di antara operasi uang payment-service

| Operasi | Memeriksa `reference_id` sebelum memindahkan uang? |
|---|---|
| `ProcessTip` | **ya** (`GetTransactionByReferenceID`, baris ~891) |
| `DeductFromHold` | **ya** (baris ~1010, log `hold_deduct_idempotent_skip`) |
| `DeductFakeSosPenalty` | **tidak** |
| `CreditSosHelperReward` | **tidak** |

Dua yang terakhir langsung mengubah saldo lalu menulis jurnal.

## Temuan 2 — akibatnya bukan penagihan ganda, tetapi kegagalan permanen yang menyamar

Yang saya duga di awal (saldo terpotong dua kali) **tidak terjadi**, karena
`ledger_journals.idempotency_key` dijaga UNIQUE di database:

```
CREATE UNIQUE INDEX ledger_journals_idempotency_key_key ON public.ledger_journals USING btree (idempotency_key)
```

Jadi transaksi kedua di-rollback. Tetapi pemanggil menerima **galat 500**, bukan
sukses. Pemanggil yang menganggapnya gagal akan mencoba lagi, dan seterusnya:
kegagalan permanen yang di permukaan terlihat seperti gangguan jaringan. Itu
bentuk kerusakan yang membuat retry tampak berbahaya, padahal sumbernya bukan
retry.

## Temuan 3 — `reference_id` kosong diterima, dan kuncinya bertabrakan

Handler SOS tidak menolak `reference_id` kosong, sementara kunci jurnal
diturunkan darinya:

```go
IdempotencyKey: fmt.Sprintf("LEDGER-SOS-PENALTY-%s", referenceID)
```

Dengan `reference_id` kosong, **seluruh** penalti SOS berbagi kunci
`LEDGER-SOS-PENALTY-`. Insiden kedua ditolak database sebagai duplikat insiden
pertama — penalti nyata tidak pernah tercatat, dan tidak ada yang tahu.

## Perbaikan

`payment-service/internal/service/wallet_service.go`, mengikuti pola yang sudah
dipakai `ProcessTip`:

1. `reference_id` wajib diisi (setelah `TrimSpace`) pada kedua fungsi.
2. `GetTransactionByReferenceID` diperiksa sebelum uang bergerak; bila sudah ada,
   kembalikan `nil` (sukses tanpa efek) — bukan galat, karena pemanggil yang
   menerima galat akan mengulang selamanya.
3. Bila pengecekan idempotensi itu sendiri gagal, kembalikan galat — jangan
   lanjut tanpa jaminan.

`order-service/internal/service/sos_service.go`:

4. Kedua fungsi uang SOS kini memakai context dari pemanggil (sebelumnya tidak
   ada context sama sekali), membangun ulang request tiap percobaan, dan
   **memeriksa status respons**. Sebelumnya status respons dibuang seluruhnya,
   sehingga 500 ditelan diam-diam dan penalti yang tidak pernah tercatat tampak
   berhasil.
5. Retry ber-jitter ditambahkan — aman karena penerimanya kini idempoten per
   `reference_id` (ID insiden, bukan ID percobaan).

`order-service/internal/service/driver_penalty_service.go`:

6. `hold-deduct` mendapat retry yang sama, karena `DeductFromHold` sudah terbukti
   memeriksa `reference_id`.

## Bukti, dua arah

Test gagal-sebelum-perbaikan (`payment-service/internal/service/sos_idempotency_test.go`):

```
--- FAIL: TestSosPenaltyIsIdempotentByReferenceID
    saldo digerakkan 1 kali pada kiriman ulang, want 0
--- FAIL: TestSosRewardIsIdempotentByReferenceID
    saldo digerakkan 1 kali pada kiriman ulang, want 0
--- FAIL: TestSosPenaltyRejectsEmptyReferenceID
    reference_id kosong harus ditolak, bukan diterima lalu memakai kunci jurnal yang bertabrakan
--- FAIL: TestSosRewardRejectsEmptyReferenceID
    reference_id kosong harus ditolak pada reward juga
```

Sesudah perbaikan: keempatnya PASS, dan seluruh payment-service lulus
(7 paket, 0 gagal).

Test retry sisi pemanggil (`order-service/internal/service/sos_wallet_retry_test.go`,
`hold_deduct_retry_test.go`), juga dibuktikan menggigit dengan mematikan retry
sementara:

```
--- FAIL: TestPostSosWalletRetriesServerErrors
    percobaan ulang seharusnya menyelamatkan pemanggilan: sos wallet status 503 for reference incident-1
```

Sesudah dipulihkan: 6 test lulus, dan seluruh order-service lulus
(15 paket, 0 gagal).

## Batas yang dinyatakan

- Klien uang yang **tetap** tidak diberi retry: `merchant_settlement_disburse_service.go`
  (`payment/disburse`). Idempotensi jalur disbursement belum diperiksa dengan
  kedalaman yang sama, dan disbursement menyangkut uang keluar ke pihak ketiga.
  Menyamakan perlakuannya tanpa memeriksa akan mengulang kesalahan yang baru saja
  diperbaiki di dokumen ini.
- Klasifikasi galat permanen versus sementara pada pemanggil masih berbasis teks
  pesan; belum diuji terhadap galat vendor sungguhan.
