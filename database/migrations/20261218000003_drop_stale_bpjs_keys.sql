-- Hapus kunci BPJS yang sudah tidak dibaca kode.
--
-- `bpjstk_premium_monthly_idr` dan `bpjstk_company_share_idr` adalah angka total
-- dan bagian perusahaan yang DULU dibaca langsung. Keduanya kini diturunkan dari
-- tarif (JKK %, JKM rupiah, keringanan, jendela bulan), dan `company_share_idr`
-- dihitung sebagai selisih — jadi tidak boleh ada konfigurasi untuk angka yang
-- seharusnya merupakan hasil.
--
-- Selama barisnya dibiarkan:
--   - admin dapat mengubah 16.800 dan tidak terjadi apa pun, karena tidak ada yang
--     membacanya;
--   - seorang pembaca berikutnya akan menyimpulkan angka itulah yang dipakai.
-- Keduanya lebih berbahaya daripada tidak punya baris sama sekali.
--
-- ALASAN DIHAPUS, BUKAN DIBIARKAN: menghapus satu-satunya jalan agar angka mati
-- tidak bisa diubah siapa pun. Nilai kebijakan yang SAH — porsi kurir — tetap ada
-- di `bpjstk_courier_share_idr`.
--
-- Down mengembalikan baris dengan nilai lama, bukan nilai turunan: rollback harus
-- mengembalikan keadaan sebelumnya, bukan menebak keadaan yang "lebih benar".

-- +goose Up
-- +goose StatementBegin
DELETE FROM system_configs
WHERE key IN ('bpjstk_premium_monthly_idr', 'bpjstk_company_share_idr');
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
INSERT INTO system_configs (key, value, description, category) VALUES
  ('bpjstk_premium_monthly_idr', '16800',
   'Dihapus: total iuran kini diturunkan dari tarif JKK/JKM dan keringanan.', 'insurance'),
  ('bpjstk_company_share_idr', '10000',
   'Dihapus: bagian perusahaan kini dihitung sebagai selisih dari total.', 'insurance')
ON CONFLICT (key) DO NOTHING;
-- +goose StatementEnd
