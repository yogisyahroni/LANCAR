-- Seed batas rate limit untuk order creation, POD upload, KTP upload, dan
-- tracking publik ke system_configs.
--
-- Sebelumnya batas-batas ini tersebar sebagai env atau literal di layanan.
-- Dengan baris di bawah, operator dapat mengetatkan atau melonggarkan batas
-- lewat admin tanpa restart. Nilai awal sama dengan default sebelumnya:
--   order creation   50 / 300 detik
--   POD upload       60 / 60 detik
--   KTP upload        5 / 600 detik
--   public tracking  20 / 60 detik
--
-- ON CONFLICT DO NOTHING: nilai yang sudah disunting operator tidak boleh
-- ditimpa saat migrasi dijalankan ulang.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('rate_limit.order_create.max', '50',
   'Batas jumlah pembuatan order per pengguna dalam satu jendela waktu.', 'security'),
  ('rate_limit.order_create.window_seconds', '300',
   'Jendela waktu batas pembuatan order dalam detik.', 'security'),
  ('rate_limit.pod_upload.max', '60',
   'Batas jumlah upload bukti POD per kurir dalam satu jendela waktu.', 'security'),
  ('rate_limit.pod_upload.window_seconds', '60',
   'Jendela waktu batas upload bukti POD dalam detik.', 'security'),
  ('rate_limit.ktp_upload.max', '5',
   'Batas jumlah upload dokumen KTP per kurir dalam satu jendela waktu.', 'security'),
  ('rate_limit.ktp_upload.window_seconds', '600',
   'Jendela waktu batas upload dokumen KTP dalam detik.', 'security'),
  ('rate_limit.public_tracking.max', '20',
   'Batas jumlah pelacakan resi publik per IP dalam satu jendela waktu.', 'security'),
  ('rate_limit.public_tracking.window_seconds', '60',
   'Jendela waktu batas pelacakan resi publik dalam detik.', 'security')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Sengaja tidak menghapus baris. Menghapus batas akan memindahkan nilai dari
-- tempat yang bisa diaudit ke default kode; rollback mengembalikan perilaku
-- tanpa menghapus catatan operator.
SELECT 1;
-- +goose StatementEnd
