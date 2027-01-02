# Review queue - WP-40 admin order execution leg

- task: WP-40 perbaikan P0 pembuatan order di admin-service agar wajib membuat execution leg
- tags: [REVIEW:money]
- reason: trigger deferred `trg_order_requires_execution_leg` menolak COMMIT setiap `INSERT INTO orders` yang tidak memiliki `order_legs` leg 1; `createCustomerOrder`, pembuatan order bulk, dan `createOrder` admin sebelumnya hanya mengisi `orders` sehingga API mengembalikan 500. Helper `insertOrderExecutionLeg` menambah baris `order_legs` (`leg_number=1`, `status='pending'`, `assigned_fee_idr=0`, `ON CONFLICT DO NOTHING`) di transaksi yang sama dengan order, sama seperti order-service.
- verifier harus memastikan:
  1. Ketiga jalur pembuatan order admin-service memanggil `insertOrderExecutionLeg(client, orderId)` sebelum `COMMIT`, di dalam transaksi yang sama, dan rollback bila insert gagal.
  2. Nilai leg awal tetap `leg_number=1`, `status='pending'`, `assigned_fee_idr=0`; tidak ada perhitungan tarif atau uang baru di jalur ini.
  3. Perilaku idempoten `ON CONFLICT (order_id, leg_number) DO NOTHING` tetap aman bila leg sudah ada.
  4. Core Part A lokal lulus dengan trigger aktif (`persisted_order_count=1`, `persisted_payment_count=1`, `cleanup=PASS`).
- evidence: docs/task-evidence/WP-40.md
