-- Migration: hentikan transaksi wallet ganda untuk satu referensi ekonomi.
--
-- CreateTransaction adalah satu-satunya jalur tulis transaksi wallet, dan ia
-- hanya menjalankan INSERT. Akibatnya dua permintaan yang membawa referensi sama
-- (webhook provider terkirim dua kali, retry setelah timeout, dua instance yang
-- berlomba pada order yang sama) sama-sama sampai ke database dan sama-sama
-- menulis baris. Tabel transaksi lalu memuat dua baris untuk satu peristiwa
-- ekonomi — dan justru baris itulah yang dijumlahkan saat rekonsiliasi saldo.
--
-- Penjaganya index unik parsial, bukan UNIQUE biasa, karena reference_id boleh
-- NULL dan baris yang memang tidak membawa referensi (penyesuaian internal,
-- payout tanpa referensi provider) harus tetap boleh ada lebih dari satu.
--
-- Index ini dipasang SETELAH audit duplikat di staging; di database yang sudah
-- memuat duplikat, CREATE INDEX akan gagal dan itu memang yang diinginkan —
-- kegagalan itu menamai masalah yang harus dibereskan lebih dulu, bukan
-- menyembunyikannya.
--
-- Query audit (jalankan sebelum migrasi ini di setiap environment):
--   SELECT wallet_id, type, reference_id, COUNT(*)
--   FROM customer_wallet_transactions
--   WHERE reference_id IS NOT NULL AND reference_id <> ''
--   GROUP BY wallet_id, type, reference_id HAVING COUNT(*) > 1;
--   -- ulangi untuk courier_wallet_transactions

CREATE UNIQUE INDEX IF NOT EXISTS uq_customer_wallet_tx_reference
    ON customer_wallet_transactions (wallet_id, type, reference_id)
    WHERE reference_id IS NOT NULL AND reference_id <> '';

CREATE UNIQUE INDEX IF NOT EXISTS uq_courier_wallet_tx_reference
    ON courier_wallet_transactions (wallet_id, type, reference_id)
    WHERE reference_id IS NOT NULL AND reference_id <> '';

-- Down: index ini hanya penjaga idempotensi; menghapusnya mengembalikan
-- kemampuan menulis baris ganda, jadi blok Down sengaja tidak menghapus apa pun
-- (preseden: 20260708000004_platform_cost_configs.sql).
