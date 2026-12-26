# BUG-SOS-CROSS-WALLET-REFERENCE — hadiah penolong tidak pernah dibayar karena referensi dibagi dengan penalti korban

**Tingkat:** P0 (jalur uang, fitur keselamatan)
**Status:** DIPERBAIKI
**Tanggal temuan:** 2026-12-27
**Berkas terdampak:** `backend/payment-service/internal/service/wallet_service.go`

---

## Ringkasan

Satu insiden SOS menghasilkan dua gerakan uang yang berbeda pemiliknya:

| Gerakan | Fungsi | Dompet | `reference_id` | `Type` |
|---|---|---|---|---|
| Penalti korban (SOS palsu) | `DeductFakeSosPenalty` (`:785`) | korban | ID insiden (`:828`) | `ADJUSTMENT` (`:824`) |
| Hadiah penolong | `CreditSosHelperReward` (`:874`) | penolong | ID insiden (`:911`) | `ADJUSTMENT` (`:907`) |

Referensinya sengaja sama — keduanya milik insiden yang sama. Tipe transaksinya juga
sama. Yang membedakan hanya `wallet_id`.

Pemeriksaan idempotensi keduanya memanggil `GetTransactionByReferenceID(ctx, referenceID)`,
dan fungsi itu mencari **hanya** dengan `reference_id = $1 LIMIT 1`
(`postgres_repository.go:404-413`) tanpa scope wallet. Akibatnya, untuk insiden yang
penaltinya sudah tercatat, `CreditSosHelperReward` menemukan **baris milik korban**,
menyimpulkan "hadiah sudah pernah dibayar", lalu `return nil`.

Kerusakannya senyap dan itu bagian terburuknya: penolong yang sudah menolong tidak pernah
menerima uangnya, pemanggil menerima sukses, dan tidak ada galat maupun log yang
membedakannya dari kiriman ulang yang sah. `isUniqueViolation` tidak pernah menyala karena
tidak ada yang sampai ke database.

## Bukti bahwa ini nyata, bukan bacaan kode

Dua test gagal lebih dulu, dan pesannya menyebut gerakan uang yang hilang:

```
--- FAIL: TestSosRewardIsNotSkippedByPenaltyOnAnotherWallet
    hadiah dilewati karena baris milik wallet lain: saldo digerakkan 0 kali, want 1
--- FAIL: TestSosPenaltyIsNotSkippedByRewardOnAnotherWallet
    penalti dilewati karena baris milik wallet lain: saldo digerakkan 0 kali, want 1
```

## Perbaikan

Pemeriksaan idempotensi dipindahkan **ke dalam transaksi, setelah dompet diketahui**, dan
keputusannya membandingkan dompet:

```go
existing, err := s.repo.GetTransactionByReferenceID(txCtx, referenceID)
if existing != nil && existing.WalletID == wallet.ID {
    // benar-benar sudah diproses untuk dompet ini
    return nil
}
```

Sama untuk `DeductFakeSosPenalty` dan `CreditSosHelperReward`. Jalur replay setelah
unique-violation (`:862-868`, `:942-948`) tidak diubah karena di sana yang kalah balapan
memang pemilik baris yang sama.

## Riwayat test yang perlu dibaca pengulas

Perbaikan pertama membuat dua test idempotensi lama gagal
(`saldo digerakkan 1 kali pada kiriman ulang, want 0`). Itu bukan regresi perilaku:
fixture-nya menyimpan baris dengan `WalletID: uuid.Nil` sementara fake `GetByUserID`
mengembalikan `uuid.New()` baru setiap panggilan, sehingga replay sah tidak pernah
dikenali. Fake kini punya `walletID` yang bisa dipatok, dan keempat test memakai dompet
eksplisit — dua test replay memakai dompet **sama**, dua test lintas-dompet memakai dompet
**berbeda**. Hasilnya deterministik, bukan bergantung kebetulan dua UUID acak.

## Yang belum ditutup, dan tidak diklaim selesai

- **Akar penyebabnya masih ada.** `GetTransactionByReferenceID`
  (`postgres_repository.go:397-417`) tetap tidak di-scope ke wallet/tipe, dan dipakai di
  11 titik `wallet_service.go`. Fungsi ini masih bisa mengembalikan baris dompet lain untuk
  referensi yang memang dibagi. Yang saya perbaiki baru dua pemanggil SOS.
- **Belum diuji terhadap PostgreSQL sungguhan.** Test memakai fake repo; belum ada
  skenario level 2/3 (AGENTS.md §15) untuk alur insiden SOS dari penalti sampai hadiah.
- **Tidak saya ubah:** `isUniqueViolation` pada jalur replay SOS masih memakai lookup tanpa
  scope. Dampaknya terbatas (hanya setelah konflik unik nyata), tetapi tetap celah yang
  sama bentuknya.

## Tabel klaim (AGENTS.md §16.9)

| Klaim | Label | Sumber |
|---|---|---|
| Penalti dan hadiah SOS memakai `reference_id` yang sama (ID insiden) | VERIFIED | `wallet_service.go:828` dan `:911` |
| Keduanya memakai `TypeAdjustment`, hanya wallet yang berbeda | VERIFIED | `wallet_service.go:824` dan `:907` |
| Lookup idempotensi tidak di-scope wallet | VERIFIED | `postgres_repository.go:404-413` |
| Hadiah/penalti dulu dilewati karena baris dompet lain | VERIFIED | merahnya kedua test di atas (`saldo digerakkan 0 kali, want 1`) |
| Sesudah perbaikan, kedelapan test SOS hijau | VERIFIED | `go test ./internal/service -run TestSos` → 8/8 PASS |
| Seluruh `payment-service` tetap hijau | VERIFIED | `go build ./...` exit 0; `go test ./...` 8 paket `ok` |
| Fixture lama rapuh karena `WalletID: uuid.Nil` vs `uuid.New()` di fake | VERIFIED | merahnya `TestSosPenaltyIsIdempotentByReferenceID` sesudah perbaikan pertama |
| `GetTransactionByReferenceID` masih tanpa scope wallet/tipe | VERIFIED | `postgres_repository.go:397-417` |
