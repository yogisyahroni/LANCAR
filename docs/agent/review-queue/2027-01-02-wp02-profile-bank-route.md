# Review queue - WP-02 customer bank profile route

- task: WP-02 rute PATCH /api/v1/profile/bank untuk sesi web cookie dan JWT
- tags: [REVIEW:authz]
- reason: rute `PATCH /api/v1/profile/bank` dipindahkan dari auth-service (Bearer-only) ke admin-service dengan middleware `requireMobileOrWebAuth`, policy gateway `web-session-or-jwt`, validasi field bank, dan update `users` yang dibatasi role customer serta kepemilikan id dari sesi; GET profil customer kini juga mengembalikan field bank.
- verifier harus memastikan:
  1. Handler hanya mengubah baris `users` dengan `id = req.user.id`, `role = 'customer'`, `deleted_at IS NULL`; tanpa sesi 401, customer lain tidak dapat mengubah data.
  2. Validasi panjang/karakter nama bank, nomor rekening, dan nama pemilik; `bank_verified` selalu direset false saat update.
  3. Gateway meneruskan `PATCH /api/v1/profile/bank` ke admin-service (bukan auth-service) dan policy auth matrix tetap `web-session-or-jwt`; route reachability dan OpenAPI drift tetap hijau.
  4. GET `/api/v1/customer/profile` tidak membocorkan field sensitif lain dan tetap mengembalikan bentuk lama ditambah field bank.
- evidence: docs/task-evidence/WP-02.md
