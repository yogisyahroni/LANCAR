-- Jejak audit keamanan kurir tidak boleh ikut terhapus saat profil kurir dihapus.
--
-- Migrasi 20261221000003 membuat courier_id sebagai UUID NOT NULL dengan FK
-- ON DELETE CASCADE. Akibatnya menghapus satu baris courier_profiles ikut
-- menghapus seluruh bukti aksi keamanannya (panic button, rekam paksa, session
-- lock) - justru pada saat bukti itu paling dibutuhkan, misalnya saat kurir
-- berhenti atau akunnya dihapus dan insiden lamanya sedang ditelusuri.
--
-- Perubahan: courier_id menjadi nullable, dan FK menjadi ON DELETE SET NULL.
-- Baris audit tetap ada; courier_id menjadi NULL. Ini pilihan yang sama dengan
-- order_id (20261221000004): tabel audit mempertahankan barisnya, dan kehilangan
-- tautan lebih baik daripada kehilangan bukti.
--
-- Konsekuensi yang disengaja: setelah profil dihapus, baris audit tidak bisa
-- lagi di-join ke kurir tertentu. Kalau identitas kurir perlu tetap terbaca
-- setelah penghapusan, itu butuh kolom snapshot tersendiri - bukan tugas
-- migrasi ini.
--
-- 20261221000003 TIDAK diedit karena sudah diterapkan dan tercatat goose;
-- mengubahnya akan merusak checksum migrasi yang sudah berjalan.

-- +goose Up
ALTER TABLE courier_local_security_logs
    ALTER COLUMN courier_id DROP NOT NULL;

-- Constraint lama harus dilepas lebih dulu: ON DELETE ditentukan saat FK dibuat
-- dan tidak bisa diubah di tempat.
ALTER TABLE courier_local_security_logs
    DROP CONSTRAINT IF EXISTS courier_local_security_logs_courier_id_fkey;

ALTER TABLE courier_local_security_logs
    ADD CONSTRAINT courier_local_security_logs_courier_id_fkey
    FOREIGN KEY (courier_id) REFERENCES courier_profiles(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE courier_local_security_logs
    DROP CONSTRAINT IF EXISTS courier_local_security_logs_courier_id_fkey;

-- Rollback harus mengembalikan NOT NULL. Kalau ada baris dengan courier_id NULL
-- (hasil SET NULL sebelumnya), penghapusan tautannya sudah terjadi dan tidak bisa
-- dipulihkan; migrasi down akan gagal dengan jelas alih-alih diam-diam
-- memasang NOT NULL pada data yang melanggar. Itu perilaku yang diinginkan.
ALTER TABLE courier_local_security_logs
    ALTER COLUMN courier_id SET NOT NULL;

ALTER TABLE courier_local_security_logs
    ADD CONSTRAINT courier_local_security_logs_courier_id_fkey
    FOREIGN KEY (courier_id) REFERENCES courier_profiles(id) ON DELETE CASCADE;
