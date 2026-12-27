# [REVIEW:money] Webhook provider menolak referensi yang tercatat di lebih dari satu dompet

- **Tanggal:** 2026-12-27 (UTC)
- **Area:** B (payment-service)
- **Klasifikasi review:** money
- **Berkas yang berubah:**
  - `backend/payment-service/internal/domain/wallet.go`
  - `backend/payment-service/internal/repository/postgres_repository.go`
  - `backend/payment-service/internal/service/wallet_service.go`
  - `backend/payment-service/internal/service/webhook_callback_ambiguity_test.go` (baru)
  - `docs/bug-sweep/BUG-WEBHOOK-AMBIGUOUS-REFERENCE.md` (baru)
  - `docs/PRODUCTION-READINESS-MATRIX.md`

## Apa yang berubah

`HandleTopUpCallback` dan `HandleDisbursementCallback` hanya menerima `reference_id` dari provider,
lalu membaca transaksi dengan lookup yang mencari `reference_id` saja dan `LIMIT 1`. Baris hasil
bacaan itu dipakai untuk **memindahkan saldo** (`UpdateBalance(tx.WalletID, …)`), jadi bila satu
referensi tercatat di dua dompet, dompet yang tidak berhak bertambah.

Referensi top-up dibentuk dari kunci idempotensi kiriman klien (`TOPUP-<key>`), dan index uniknya
hanya `(wallet_id, type, reference_id)` — dua pengguna berbeda bisa menghasilkan referensi identik.

Perbaikan: `GetTransactionsByReferenceID` mengembalikan **semua** baris untuk sebuah referensi, dan
`walletService.resolveWebhookTransaction` menolak memproses bila hasilnya nol atau lebih dari satu
dompet. Kedua callback memakai fungsi itu.

## Mengapa menolak, bukan memilih

Webhook yang gagal bisa ditinjau operator; saldo yang sudah masuk ke dompet salah jauh lebih mahal
untuk dibatalkan. Provider umumnya mengulang kiriman, sehingga penolakan tidak menghilangkan
notifikasi — catatan: sifat "mengulang" itu **ASSUMED** di dokumen bukti, belum dibaca dari
dokumentasi provider.

## Bukti yang dijalankan

Merah lebih dulu — callback memproses referensi ambigu tanpa galat dan mengkredit dompet lain:

```
--- FAIL: TestTopUpCallbackRefusesAmbiguousReference
    webhook_callback_ambiguity_test.go:119: webhook memproses referensi ambigu tanpa galat;
    saldo dompet A=0 B=75000
```

Sesudah perbaikan, tiga test hijau (dua ambigu + satu kontrol positif referensi tunggal):

```
ok  tembus/payment-service/internal/service
```

Uji mutasi (AGENTS.md §15.8) — penjagaan diganti menebak baris pertama:

```
--- FAIL: TestTopUpCallbackRefusesAmbiguousReference        (A=50000 B=0)
--- FAIL: TestDisbursementCallbackRefusesAmbiguousReference (A=52500 B=0)
--- pulih ---  8 paket ok
```

Mutan pertama **gagal membuktikan apa pun** (`MUTATION_NOT_APPLIED`) karena here-string PowerShell
tidak cocok dengan line ending berkas; saya ulang dengan target satu baris.

`go build ./...` exit 0, `go vet ./internal/...` exit 0, `go test ./... -count=1` 8 paket `ok`.

## Yang tidak diklaim

- Tidak ada endpoint admin untuk memilih dompet yang benar saat referensi ambigu ditemukan di
  produksi; penyelesaiannya masih manual.
- Pencegahan di hulu (menurunkan kunci idempotensi per dompet) belum diputuskan pemilik karena
  mengubah perilaku replay klien.
- Query `UNION ALL` baru belum diukur dengan `EXPLAIN`; dukungan index INFERRED.
- Provider Xendit sungguhan `NOT_RUN` (butuh kunci pemilik).
