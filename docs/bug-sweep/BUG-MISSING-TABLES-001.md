# BUG-MISSING-TABLES-001 — dua tabel dipakai kode, tidak pernah dibuat migrasi

**Status:** FIXED (migrasi + test regresi, dibuktikan dua arah)
**Ditemukan:** 2026-12-21, oleh gerbang PREPARE (`scripts/ci/prepare-all-guard.mjs`)
**Tingkat:** Tinggi — dua fitur tidak pernah berjalan sama sekali
**Berkas:**
`backend/auth-service/internal/repository/postgres_repository.go` (`LogLocalSecurityEvent`),
`backend/order-service/internal/repository/notification_repo.go` (`GetPreferences`, `UpdatePreferences`),
`database/migrations/20261221000003_courier_local_security_logs_and_user_notification_preferences.sql`

## Gejala

```
42P01: relation "courier_local_security_logs" does not exist
42P01: relation "user_notification_preferences" does not exist
```

Kedua pernyataan ditolak Postgres **sebelum eksekusi**, sehingga:

| Jalur | Akibat bagi pengguna |
|---|---|
| `LogLocalSecurityEvent` | Setiap aksi keamanan lokal kurir (panic button, kunci sesi) tidak meninggalkan jejak audit sama sekali |
| `GetPreferences` / `UpdatePreferences` | Preferensi notifikasi pengguna tidak pernah tersimpan; semua pengguna selalu memakai default |

## Akar masalah

Dua tabel dipakai kode tetapi **tidak dibuat oleh migrasi mana pun**. Semua
berkas migrasi disisir: tidak ada satu pun yang menyebut kedua nama itu. Ini
kelas cacat yang tidak terlihat dari kompilasi, tidak terlihat dari test yang
memakai mock, dan tidak terlihat dari review tipe — hanya muncul ketika
Postgres benar-benar mem-parsing pernyataannya.

Satu jebakan yang saya periksa sebelum menulis migrasi: tabel
`notification_preferences` **sudah ada**, tetapi skemanya per-kategori
(`category`, `push_enabled`, `in_app_enabled`, ...) dan **tidak dipakai kode Go
mana pun** (nol referensi). Kebutuhan kode ini per-pengguna
(`SELECT * ... WHERE user_id = $1`), jadi keduanya bukan tabel yang sama dan
membuat `user_notification_preferences` bukan duplikasi.

Hal yang sama untuk `courier_id`: `AuthService.LogLocalSecurityEvent` mengisinya
dari `GetProfileByUserID(...).ID`, yaitu **`courier_profiles.id`**, bukan
`users.id`. FK di migrasi mengikuti itu.

## Perbaikan

Migrasi `20261221000003`:

- `courier_local_security_logs(id, courier_id → courier_profiles(id) ON DELETE
  CASCADE, action_type, method, order_id, created_at)`, plus index
  `(courier_id, created_at DESC)` untuk pola baca riwayat per kurir.
- `user_notification_preferences(user_id PRIMARY KEY → users(id), email_enabled,
  push_enabled, sms_enabled, whatsapp_enabled, updated_at)`.

`user_id` dijadikan PRIMARY KEY karena itulah yang dituntut
`ON CONFLICT (user_id)` dan yang sudah diandaikan kode (satu baris per pengguna).
Kolomnya sengaja persis seperti struct `domain.UserNotificationPreference`:
`GetPreferences` memakai `SELECT *`, jadi kolom tambahan yang tidak terpetakan
akan menggagalkannya.

## Test regresi — dibuktikan dua arah

| Test | Berkas |
|---|---|
| `TestUserNotificationPreferencesRoundTrip` | `backend/order-service/internal/repository/notification_preferences_integration_test.go` |
| `TestLogLocalSecurityEventPersistsRow` | `backend/auth-service/internal/repository/courier_local_security_log_test.go` |

Keduanya mengeksekusi jalur nyata ke Postgres lalu **membaca kembali barisnya** —
bukan sekadar menuntut tidak ada galat. Test preferensi juga memanggil simpanan
kedua dan menuntut tepat **satu** baris, membuktikan `ON CONFLICT (user_id)`
benar-benar memperbarui alih-alih menggandakan.

| Keadaan skema | Hasil |
|---|---|
| Dengan migrasi `20261221000003` | **PASS** (kedua test) |
| Kedua tabel dihapus (`DROP TABLE`) | **FAIL** — `42P01 relation "user_notification_preferences" does not exist` dan `42P01 relation "courier_local_security_logs" does not exist` |
| Migrasi diterapkan kembali (`goose down` lalu `up`) | **PASS** lagi |

Cleanup: kedua test menghapus baris buatannya sendiri (log → profil → user;
preferensi → user) dan tidak menyisakan data.

## Dampak lintas lapisan

| Permukaan | Status | Alasan |
|---|---|---|
| Database / migrasi | **MUST_CHANGE** | Dua tabel baru |
| Backend — auth (`LogLocalSecurityEvent`) | **MUST_CHANGE** | Kini benar-benar menulis jejak audit |
| Backend — order-service (preferensi notifikasi) | **MUST_CHANGE** | Kini benar-benar menyimpan preferensi |
| Admin web / customer web / merchant web | NO_IMPACT | Memanggil endpoint yang sama; kontrak respons tidak berubah |
| Android | NO_IMPACT | Idem |
| Notifications (template/trigger) | NO_IMPACT | Preferensi hanya dibaca saat pengiriman; alurnya tidak berubah |
| Observability | NO_IMPACT | Galat `42P01` yang selama ini muncul akan hilang dengan sendirinya |

## Sisa pekerjaan

`UpdatePreferences` memakai `NamedExecContext` gaya sqlx. Gate PREPARE
mengecualikan literal ber-parameter bernama `:name` secara tertulis (karena driver
menulis ulangnya menjadi `$N`), sehingga pernyataan itu **tidak** diverifikasi
gate; yang membuktikan jalurnya adalah test integrasi di atas. Itu sudah memadai,
tetapi dicatat supaya tidak terbaca sebagai "sudah dicek gate".
