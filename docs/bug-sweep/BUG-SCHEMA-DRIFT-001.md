# BUG-SCHEMA-DRIFT-001 — query menyebut kolom/tabel yang tidak ada di skema

**Status:** PARTIAL — diperbaiki dan terverifikasi lewat gate, **tetapi belum punya
test regresi per query**
**Ditemukan:** 2026-12-21, oleh gerbang PREPARE (`scripts/ci/prepare-all-guard.mjs`)
**Tingkat:** Tinggi — beberapa jalur operasional tidak pernah bisa berjalan
**Berkas:** lihat tabel di bawah

## Ringkasan

Empat perbaikan dalam satu kelas cacat yang sama: query menyebut kolom atau tabel
yang **tidak pernah ada** di skema, sehingga Postgres menolaknya sebelum eksekusi.
Semuanya ditemukan gerbang PREPARE dan hilang dari laporan setelah diperbaiki
(baseline 29 → 24 kegagalan).

| # | Berkas | Galat | Akibat bagi pengguna |
|---|---|---|---|
| 1 | `merchant-service/.../postgres_merchant_staff_repository.go` | 42703 `users.name` | Nama staf selalu kosong |
| 2 | `order-service/.../tracking_repo.go` (heartbeat) | 42703 `courier_profiles.last_active_at` | Heartbeat kurir gagal |
| 3 | `order-service/.../tracking_repo.go` (`GetIdleCouriers`) | 42703 `last_active_at` | Kurir idle tidak pernah terdeteksi |
| 4 | `order-service/.../sos_repo.go` (`GetFCMTokensByUserIDs`) | 42P01 `user_devices`, 42703 `device_token`, `last_active_at` | Token FCM untuk SOS tidak pernah terkirim |
| 5 | `order-service/.../food_batch_repository.go` | 42703 `orders.dropoff_lng`/`dropoff_lat` | Pencarian batch food selalu gagal |
| 6 | `auth-service/.../google_auth_repository.go` (`RecordOTPDelivery`) | 42601 `RETURNING` sebelum `ON CONFLICT`, lalu 42703 `updated_at` | Pencatatan setiap pengiriman OTP selalu gagal |
| 7 | `order-service/.../sos_repo.go` (`SetPriorityMultiplier`), `availability_repository.go`, `internal/worker/tier_evaluator.go` | 42P01 `couriers`; 42703 `orders.courier_id` | Pengali prioritas SOS tidak pernah diterapkan, sisa waktu order aktif gagal dihitung, evaluasi tier kurir gagal |

## Akar masalah per kasus

### 1. Nama staf: `users.name`

Tabel `users` tidak punya kolom `name`; kolomnya `full_name`. Query lama gagal
`42703`, dan galatnya **ditelan `continue`**:

```go
if err != nil {
    continue // best-effort; jangan gagal list karena nama kosong
}
```

Jadi daftar staf tetap tampil, tetapi dengan nama kosong untuk semua orang. Tidak
ada galat yang terlihat pengguna, tidak ada log yang menonjol.

### 2 & 3. `last_active_at` yang tidak pernah ada

`courier_profiles` menyimpan `last_location_at` dan `is_online`, bukan
`last_active_at`. Pada heartbeat, `last_active_at = NOW()` bahkan menumpang pada
assignment `last_location_at = NOW()` tepat di baris sebelumnya. Mengganti nama
kolom begitu saja akan menghasilkan *multiple assignments to same column*; karena
itu assignment duplikatnya dihapus dan pembandingnya (`GetIdleCouriers`) memakai
`last_location_at`.

### 4. Tabel device token yang salah nama

Tabel yang benar adalah `user_device_tokens`, dengan kolom `token` dan
`last_seen_at`, bukan `user_devices`/`device_token`/`last_active_at`. Query lama
gagal `42P01`, sehingga notifikasi SOS tidak pernah punya tujuan.

Perbaikan ini juga menambahkan `invalid_at IS NULL`, karena tabel menyimpan token
yang sudah tidak valid.

### 5. Koordinat dropoff yang disimpan sebagai geometry

`orders` tidak punya `dropoff_lng`/`dropoff_lat`; koordinatnya ada di
`dropoff_location` (geometry). Query lama gagal `42703`, sehingga pencarian batch
food selalu gagal — bukan mengembalikan nol kandidat, melainkan error.

### 6. Tiga cacat pada satu pernyataan OTP

`RecordOTPDelivery` menumpuk **tiga** cacat sekaligus, dan masing-masing cukup
untuk menggagalkan pencatatan pengiriman OTP:

1. `RETURNING id, created_at` ditaruh **sebelum** `ON CONFLICT`. Postgres
   mensyaratkan `RETURNING` sebagai klausa terakhir, jadi ini galat sintaks
   (`42601`). Ditemukan gate PREPARE.
2. `DO UPDATE SET ... updated_at = NOW()` — `customer_otp_deliveries` **tidak
   punya** kolom `updated_at` (`42703`). Ini **tidak** tertangkap gate, karena
   PREPARE hanya mem-parsing; baru muncul saat pernyataannya dieksekusi.
3. Karena kedua hal di atas, tidak ada satu pun pengiriman OTP yang tercatat.

Karena itu perbaikan #1 saja tidak cukup: sesudah `RETURNING` dipindah, probe
eksekusi masih gagal pada `updated_at`. Keduanya diperbaiki, dan `DO UPDATE`
kini hanya menulis ulang kolom yang memang ada (`status`, `error_code`,
`sent_at`, `delivered_at`, `failed_at`).

Unique index parsial yang menopang `ON CONFLICT (provider, provider_message_id)
WHERE provider_message_id IS NOT NULL` **sudah ada**
(`uidx_customer_otp_deliveries_provider_msgid`), jadi tidak perlu migrasi baru —
berbeda dari kasus `merchant_documents` di `BUG-MERCHANT-DOCUMENT-UPSERT-001.md`.

Bukti eksekusi: dua insert dengan `provider_message_id` sama menghasilkan
**1 baris** dengan status terbaru (`failed`), bukan dua baris.

### 7. `couriers` dan `orders.courier_id` yang tidak ada

`priority_multiplier_until` ada di `courier_profiles`, bukan di tabel `couriers`
yang tidak pernah dibuat migrasi mana pun (42P01). Dua query lain memakai
`orders.courier_id`, padahal `orders` **tidak** punya kolom itu: kurir pada order
tercatat di `order_legs.courier_id`, yang ber-FK ke `users`.

Perbaikannya memakai `order_legs` sebagai sumber kurir. Pada `tier_evaluator`,
`orders.courier_rating` memang ada sehingga rating tetap diambil dari `orders`,
sementara identitas kurir dan `GROUP BY` diambil dari `order_legs`.

Setelah ketujuh perbaikan, angka gate menjadi **20 kegagalan (16 identitas
unik)**, dengan 42703 tinggal 2 dan 42P01 tinggal 2 — dari 31 saat ronde dimulai.

## Verifikasi

- Gate PREPARE: kelima galat hilang dari laporan; baseline diperbarui
  29 → 24 kegagalan (20 identitas unik).
- `make test` (semua DSN terisi): **PASS**.
- `make lint`: 0 error.
- `go test ./internal/repository/ ./internal/worker/` untuk order-service dan
  `./internal/repository/` untuk merchant-service: PASS.

Bukti ini adalah bukti **parse + suite tidak regresi**. Itu bukan bukti bahwa
kelima jalur benar-benar berjalan pada data sungguhan.

## Sisa pekerjaan — disebut apa adanya

**Tidak ada test regresi khusus untuk kelima query ini.** Yang membuktikan
perbaikan hanyalah gerbang PREPARE (sebelum: galat; sesudah: lolos) dan suite
yang tidak regresi. Itu lebih lemah daripada test integrasi yang mengeksekusi
jalur nyatanya, seperti yang ada untuk `merchant_documents`
(`BUG-MERCHANT-DOCUMENT-UPSERT-001.md`).

Karena itu status dokumen ini **PARTIAL**, bukan FIXED. Test yang layak:

- `postgres_merchant_staff_repository` — daftar staf dengan nama terisi.
- `PostgresTrackingRepo` — heartbeat menulis `last_location_at`, `GetIdleCouriers`
  mengembalikan kurir yang memang idle.
- `PostgresSosRepo.GetFCMTokensByUserIDs` — mengembalikan token valid dan
  mengabaikan yang `invalid_at` terisi.
- `food_batch` — mengembalikan kandidat dengan jarak yang masuk akal.
- `RecordOTPDelivery` — pengiriman tercatat, dan kiriman ulang memperbarui baris
  yang sama alih-alih menggandakannya.
