# BUG-REFUND-FIXTURE-CLEANUP-001 — test refund gagal pada run kedua karena pembersihannya sendiri

**Status:** FIXED (dibuktikan dengan dua run berturut-turut)
**Ditemukan:** 2026-12-21, saat `make test` penuh dijalankan setelah pekerjaan gerbang PREPARE
**Tingkat:** Sedang — bukan bug produksi, tetapi membuat suite tidak bisa dipercaya: gagal pada run kedua tanpa ada perubahan kode
**Berkas:** `backend/order-service/internal/repository/refund_claim_integration_test.go`

## Gejala

Run pertama hijau, run berikutnya merah — tanpa satu baris kode berubah:

```
--- FAIL: TestClaimPendingRefundsTakesEachRowOnce
    refund_claim_integration_test.go:92: seed refund: pq: duplicate key value
    violates unique constraint "idx_refunds_single_active_per_order" (23505)
--- FAIL: TestRequeueRefundReturnsProcessingToPendingOnly
    refund_claim_integration_test.go:127: seed refund: pq: duplicate key value ...
```

Kedua test **PASS bila dijalankan sendiri** setelah DB dibersihkan, dan **FAIL
bila dijalankan sebagai bagian paket penuh**. Perbedaan itu yang membuatnya
menyesatkan: tampak seperti bug query `ClaimPendingRefunds`, padahal bukan.

## Akar masalah — dua cacat yang saling menutupi

Index-nya:

```sql
CREATE UNIQUE INDEX idx_refunds_single_active_per_order
    ON refunds (order_id)
 WHERE status IN ('pending', 'processed');
```

**Cacat 1: fixture memilih order yang mungkin sudah punya refund aktif.**

```sql
SELECT o.customer_id, o.id FROM orders o JOIN users u ON u.id = o.customer_id LIMIT 1
```

`LIMIT 1` tanpa syarat apa pun. Bila run sebelumnya meninggalkan refund aktif pada
order itu, penyisipan berikutnya langsung ditolak index di atas.

**Cacat 2: pembersihan menelan galatnya sendiri.**

```go
t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM refunds WHERE id = $1::uuid`, refundID) })
```

`DELETE` itu **selalu gagal** begitu test menyentuh klaim, karena dua penghalang
berlapis:

1. `merchant_statement_entries_refund_id_fkey` memakai **`ON DELETE RESTRICT`** —
   refund tidak boleh hilang selama entri statement-nya ada.
2. Trigger `trg_prevent_merchant_statement_mutation` menolak `DELETE` pada
   `merchant_statement_entries`, jadi entri itu pun tidak bisa dibersihkan lebih dulu.

Entri statement sendiri muncul karena `trg_merchant_refund_statement_after_change`
menulisnya otomatis saat status refund berubah — jadi setiap test yang mengklaim
refund otomatis membuat baris yang tidak bisa dihapus dengan cara biasa.

Karena galat ditelan, sisa baris tidak pernah terlihat, dan run berikutnya yang
menanggung akibatnya.

## Perbaikan

1. Fixture kini memilih order yang **belum punya refund aktif**:

```sql
WHERE NOT EXISTS (SELECT 1 FROM refunds r
                   WHERE r.order_id = o.id AND r.status IN ('pending','processed'))
ORDER BY o.created_at DESC
```

2. Cleanup menghapus dengan **urutan FK yang benar**, memakai pola yang sudah
   dipakai test lain di repo ini (`merchant_finance_statement_integration_test.go:67`)
   — trigger imutabilitas dimatikan sementara, bukan dilewati secara permanen:

```go
ALTER TABLE merchant_statement_entries DISABLE TRIGGER trg_prevent_merchant_statement_mutation
DELETE FROM merchant_statement_entries WHERE refund_id = $1
ALTER TABLE merchant_statement_entries ENABLE TRIGGER trg_prevent_merchant_statement_mutation
DELETE FROM refunds WHERE id = $1
```

3. Setiap langkah **melaporkan** kegagalannya lewat `t.Errorf`, bukan `_, _ =`.
   Pembersihan yang gagal harus terlihat, bukan diam.

## Bukti

| Skenario | Hasil |
|---|---|
| DB bersih, run pertama | **PASS** |
| Run kedua tanpa membersihkan DB di antaranya | **PASS** (32,4 s) |
| Run ketiga, kondisi sama | **PASS** (32,0 s) |

Sebelum perbaikan, run kedua selalu gagal `23505`.

## Catatan

Trigger imutabilitas **tidak** dilemahkan: ia dimatikan hanya selama blok
pembersihan test ini dan langsung dinyalakan kembali. Yang berubah adalah test
membersihkan jejaknya sendiri dengan urutan yang benar, bukan bahwa constraint
produksi dilonggarkan.
