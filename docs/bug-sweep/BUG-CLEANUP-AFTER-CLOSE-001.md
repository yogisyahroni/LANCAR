# BUG-CLEANUP-AFTER-CLOSE-001 — pembersihan fixture berjalan setelah database ditutup

## Gejala

Langkah CI baru "Integration suites, second run on the same database" menemukan
**empat belas** test order-service merah pada run KEDUA, padahal run pertama
hijau. Contoh nama yang muncul: `TestRideAudioRepositorySmoke`,
`TestRideBookedPassengerRepositorySmoke`, `TestUpdateStatusOptimistic*`,
`TestUserNotificationPreferencesRoundTrip`. Di merchant-service, run pertama
hijau dan run kedua gagal di `TestMerchantEnforcementIntegration` dengan
"deferred action should activate after order completion, got
pending_safe_completion".

Running lokal satu kali selalu hijau, jadi gejalanya hanya muncul pada run
berikutnya di database yang sama.

## Akar masalah

Dua cacat berbeda dengan akibat yang sama, yaitu baris fixture tertinggal:

1. **`defer db.Close()` berjalan SEBELUM `t.Cleanup`.** Urutan eksekusi Go:
   `defer` dijalankan saat fungsi test selesai, lalu `t.Cleanup`. Setelah
   diperbaiki untuk melaporkan galat, pesannya terbaca jelas:

   ```
   cleanup gagal (hapus delivery_batch_orders (order)): sql: database is closed
   ```

   Artinya setiap pembersihan fixture di berkas pola ini **tidak pernah
   berhasil**. Karena galatnya dulu ditelan, tidak ada yang tahu.

2. **Menghapus order aktif tanpa memindahkannya ke status terminal.** Trigger
   `enforce_order_leg_lifecycle` menolak menghapus leg 1 selama order masih
   aktif ("the leg is the state of record the earnings ledger was written
   from"), lalu `DELETE FROM orders` ditolak `order_legs_order_id_fkey`.
   Di merchant-service ini membuat delapan order aktif tertinggal per run, dan
   `refresh_merchant_enforcement_actions()` melihat order aktif itu sehingga
   aksi paksa yang seharusnya aktif tetap `pending_safe_completion`.

## Perbaikan

- `db.Close()` dipindah ke `t.Cleanup` yang didaftarkan **paling awal**
  (LIFO → berjalan paling akhir), di berkas-berkas yang pembersihannya memakai
  `db`.
- Pembersihan order memakai urutan yang benar: status terminal dulu, lalu
  `order_events`/`food_order_items`/`order_legs`, lalu `orders`, dalam satu
  transaksi karena trigger-nya `DEFERRABLE`.
- Pemanggilan pengganti memakai `testdb.Cleanup` / `t.Errorf`, sehingga
  kegagalan pembersihan dilaporkan pada run yang menyebabkannya.

## Bukti dua arah

| Paket | Sebelum | Sesudah |
|---|---|---|
| order-service `internal/repository` | run kedua merah (14 test) | **ok** dua run berturut-turut (22,7 s / 22,2 s) |
| order-service `TestDeliveryBatch*` | `sql: database is closed` setiap run | **ok** tiga run berturut-turut |
| payment-service `internal/repository` | berpotensi sama | **ok** dua run berturut-turut |
| merchant-service `internal/repository` | run 2 merah (`pending_safe_completion`) | **ok** dua run berturut-turut (3,9 s / 4,1 s) |

Ratchet pembersihan ikut turun dari 205 → **196** pemanggilan setelah
perbaikan ini, dan baseline-nya diturunkan (tidak dinaikkan).

## Sisa yang belum dikerjakan

Tidak semua berkas pola ini disentuh pada putaran ini. Pembatasan dilakukan
sesuai keputusan owner (C lalu A: hanya berkas yang terbukti terdampak), agar
perubahan tidak menyebar tanpa verifikasi per paket.
