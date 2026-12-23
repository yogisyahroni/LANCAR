-- Seed batas rate limit auth-service ke system_configs.
--
-- Sebelumnya keempat kebijakan ditulis sebagai literal di
-- `auth-service/internal/middleware/rate_limiter.go` dan dibaca sekali saat
-- paket diinisialisasi. Itu melanggar AGENTS.md §6.1: nilai yang mengatur biaya
-- dan keamanan harus bisa diubah tanpa deploy.
--
-- Mengapa ini bukan kosmetik: permintaan OTP mengirim SMS berbayar. Serangan
-- SMS pumping dan OTP bombing memakai tepat endpoint ini, dan keduanya bergerak
-- lebih cepat daripada siklus rilis. Operator harus bisa mengetatkan batas pada
-- menit serangan berlangsung, bukan setelah build berikutnya.
--
-- Batas per-IP dan per-nomor sengaja dipisahkan. Dua pola serangan itu berbeda:
-- penyapu nomor muncul sebagai banyak IP dengan masing-masing sedikit percobaan,
-- sedangkan OTP bombing menghantam satu nomor dari mana saja.
--
-- Nilai di bawah SAMA PERSIS dengan literal yang digantikan:
--   global per-IP   100 / 60 detik
--   OTP kirim (IP)    3 / 300 detik
--   OTP kirim (nomor) 3 / 300 detik
--   OTP verifikasi    5 / 600 detik
--   auth per-IP      20 / 60 detik
-- Jadi migrasi ini tidak mengubah perilaku siapa pun — yang berubah hanya siapa
-- yang berwenang mengubahnya.
--
-- ON CONFLICT DO NOTHING: nilai yang sudah disunting operator tidak boleh
-- ditimpa saat migrasi dijalankan ulang.

-- +goose Up
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('rate_limit.global_ip.max', '100',
   'Batas jumlah request global per IP (semua endpoint publik). Default sama dengan literal lama.', 'security'),
  ('rate_limit.global_ip.window_seconds', '60',
   'Jendela waktu batas global per IP dalam detik.', 'security'),
  ('rate_limit.auth_ip.max', '20',
   'Batas jumlah percobaan endpoint autentikasi per IP. Menahan credential stuffing dan brute force.', 'security'),
  ('rate_limit.auth_ip.window_seconds', '60',
   'Jendela waktu batas endpoint autentikasi per IP dalam detik.', 'security'),
  ('rate_limit.otp_send_ip.max', '3',
   'Batas pengiriman OTP per IP. Menahan penyapu nomor yang memakai banyak IP.', 'security'),
  ('rate_limit.otp_send_ip.window_seconds', '300',
   'Jendela waktu batas pengiriman OTP per IP dalam detik.', 'security'),
  ('rate_limit.otp_send_phone.max', '3',
   'Batas pengiriman OTP per nomor telepon. Menahan OTP bombing terhadap satu nomor. Default sama dengan perilaku sebelum pemisahan dari batas per-IP.', 'security'),
  ('rate_limit.otp_send_phone.window_seconds', '300',
   'Jendela waktu batas pengiriman OTP per nomor dalam detik.', 'security'),
  ('rate_limit.otp_verify_ip.max', '5',
   'Batas percobaan verifikasi OTP per IP. Jendelanya lebih panjang daripada TTL OTP.', 'security'),
  ('rate_limit.otp_verify_ip.window_seconds', '600',
   'Jendela waktu batas verifikasi OTP per IP dalam detik.', 'security')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
-- Sengaja tidak menghapus baris. Sebuah batas yang hilang akan membuat limiter
-- kembali ke default di dalam kode, sehingga rollback justru memindahkan nilai
-- dari tempat yang bisa diaudit ke tempat yang tidak. Membiarkannya berarti
-- rollback mengembalikan perilaku tanpa menghapus catatan operator.
SELECT 1;
-- +goose StatementEnd
