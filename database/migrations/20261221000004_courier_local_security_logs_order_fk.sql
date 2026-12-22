-- Menyelaraskan courier_local_security_logs dengan pola tabel audit lain.
--
-- Migrasi 20261221000003 membuat tabel ini dengan order_id tanpa foreign key.
-- Itu menyimpang dari pola repo: tujuh tabel audit/event lain sudah memakai FK
-- ke orders(id) - ads_billing_events, communication_events,
-- courier_incentive_events, courier_safety_events, driver_penalty_log,
-- ride_boarding_pin_events, dan sla_logs. Tanpa FK, order_id bisa berisi UUID
-- yang tidak pernah ada, dan jejak keamanan kurir tidak bisa di-join ke order
-- yang dimaksud.
--
-- ON DELETE SET NULL dipilih mengikuti empat dari tujuh preseden itu (termasuk
-- courier_safety_events, yang paling dekat maknanya): jejak audit harus tetap
-- ada meski order-nya dihapus, dan baris audit tidak boleh ikut terhapus hanya
-- karena order hilang. ON DELETE CASCADE akan menghapus bukti aksi keamanan
-- kurir - justru hal yang paling tidak diinginkan dari tabel audit.
--
-- Diperiksa sebelum menulis migrasi ini: orders.id dan order_id sama-sama uuid,
-- dan tidak ada satu pun baris dengan order_id yatim (0 baris), sehingga
-- constraint bisa dipasang langsung tanpa backfill.
--
-- Catatan: 20261221000003 TIDAK diedit karena sudah diterapkan dan tercatat di
-- goose; mengubahnya akan merusak checksum migrasi yang sudah berjalan.

-- +goose Up
ALTER TABLE courier_local_security_logs
    ADD CONSTRAINT courier_local_security_logs_order_id_fkey
    FOREIGN KEY (order_id) REFERENCES orders(id) ON DELETE SET NULL;

-- Pola baca: "aksi keamanan apa yang tercatat untuk order ini" - dipakai saat
-- menelusuri insiden yang dilaporkan kurir.
CREATE INDEX IF NOT EXISTS idx_courier_local_security_logs_order
    ON courier_local_security_logs (order_id)
    WHERE order_id IS NOT NULL;

-- +goose Down
DROP INDEX IF EXISTS idx_courier_local_security_logs_order;
ALTER TABLE courier_local_security_logs
    DROP CONSTRAINT IF EXISTS courier_local_security_logs_order_id_fkey;
