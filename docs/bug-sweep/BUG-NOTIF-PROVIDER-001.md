# BUG-NOTIF-PROVIDER-001 — jalur vendor notifikasi belum pernah aktif

Status: **PARTIAL** — idempotensi sisi klien ditutup 2026-12-19; jalur vendor tetap
`UNVERIFIED` dan tidak dapat diverifikasi dari repo ini.

## Kenapa dokumen ini ada

Saat menyambungkan retry ke klien HTTP (`AUD-009` butir 2), `notification/http_provider.go`
satu-satunya klien yang saya **tolak** diberi retry. Alasannya berbeda dari klien lain, dan
perlu dicatat terpisah karena menyangkut biaya nyata.

## Temuan 1 — retry sudah ada di lapisan atas, menambah retry akan memperburuk

`communication_delivery_worker.go` sudah melakukan siklus kirim-ulang sendiri:

```go
err := w.provider.Deliver(providerCtx, *item.NotificationID, ...)
if err == nil { receipt(...) } else {
    w.fail(ctx, item, err.Error(), isPermanentProviderError(err.Error()))
    // → RecordDeliveryFailure(ctx, item.ID, reason, permanent || item.Attempts >= 7)
}
```

Menambahkan `resilience.WithRetry` (3 percobaan) di dalam `Deliver` menghasilkan **3 × 7 = 21
percobaan** untuk satu notifikasi. Untuk SMS/WhatsApp yang berbayar per pesan, itu membakar
biaya 21× saat vendor sedang gangguan — kebalikan dari yang hendak diperbaiki. Karena itu
retry **tidak** ditambahkan di sana, dan alasan itu ditulis di kode.

## Temuan 2 — kegagalan yang tidak terlihat: vendor memproses, kita tidak tahu

Retry worker menutup gangguan biasa, tetapi tidak menutup kasus ini: vendor **sudah**
memproses pesan, koneksi putus sebelum respons diterima, `Deliver` mengembalikan galat, worker
menganggap gagal, lalu mengirim ulang. Pengguna menerima pesan yang sama dua kali; untuk kanal
berbayar, biayanya juga dua kali.

**Perbaikan yang diterapkan (2026-12-19):** `http_provider.go` kini mengirim

```go
req.Header.Set("Idempotency-Key", notif.ID.String())
```

`NotificationID` stabil per notifikasi — bukan per percobaan — sehingga vendor yang mendukung
header ini mengabaikan kiriman kedua, dan vendor yang tidak mendukungnya mengabaikan header
itu (tidak ada perilaku yang rusak).

Bukti, dua arah (`http_provider_idempotency_test.go`, 3 test):

```text
# dengan header dihapus sementara — test menangkapnya
--- FAIL: TestDeliverSendsStableIdempotencyKey
    percobaan 1: Idempotency-Key tidak dikirim; kiriman ulang akan menggandakan pesan dan biaya

# sesudah dipulihkan
ok  tembus/order-service/internal/infrastructure/notification  1.1s
```

Dua test lain ikut ditambahkan karena keduanya mudah salah: kanal `in_app` **tidak** boleh
memanggil vendor (notifikasi in-app sudah ditangani notification-service, memanggil vendor di
sana akan menggandakan), dan kanal tanpa endpoint harus gagal dengan pesan `not_configured`
alih-alih diam-diam sukses atau panic.

## Temuan 3 — jalur vendor belum pernah aktif sama sekali (UNVERIFIED)

`http_provider.go` membaca lima pasangan URL/token dari environment:

```
NOTIFICATION_PUSH_PROVIDER_URL / _TOKEN
NOTIFICATION_EMAIL_PROVIDER_URL / _TOKEN
NOTIFICATION_SMS_PROVIDER_URL / _TOKEN
NOTIFICATION_WHATSAPP_PROVIDER_URL / _TOKEN
NOTIFICATION_WEBSOCKET_PROVIDER_URL / _TOKEN
```

Tidak satu pun dari sepuluh variabel itu ada di `.env.example`, dan nol kemunculan di
`docker-compose.yml` maupun `docker-compose.prod.yml`.

**Konsekuensinya, dinyatakan apa adanya:** di lingkungan mana pun saat ini jalur vendor ini
tidak terkonfigurasi, sehingga setiap panggilan ke kanal push/email/SMS/WhatsApp/WebSocket
mengembalikan `notification_provider_<kanal>_not_configured`. Notifikasi yang benar-benar
sampai ke pengguna saat ini **hanya kanal in-app**, lewat `notification-service` internal yang
tidak butuh vendor.

Klaim "notifikasi berjalan" karena itu hanya benar untuk in-app. Untuk kanal eksternal, status
sebenarnya adalah **belum pernah dijalankan**, bukan "sudah diuji dan lulus".

## Yang TIDAK dapat saya buktikan dari sini

- **Dukungan vendor terhadap `Idempotency-Key`.** Tidak ada dokumentasi vendor di repo ini, dan
  saya tidak punya akses web untuk memeriksanya. Jaminan dedup di sisi vendor tetap
  **UNVERIFIED** — yang terbukti hanyalah bahwa kita **mengirim** kuncinya secara stabil.
- **Nomor pengirim, tarif per pesan, dan kepatuhan kanal.** Semua milik pemilik akun vendor.
- **Perilaku vendor saat gangguan.** `isPermanentProviderError` memetakan galat berdasarkan
  teks pesan; klasifikasi itu belum pernah diuji terhadap galat vendor sungguhan.

## Tindakan yang menunggu pemilik

1. Menyediakan akun vendor dan mengisi sepuluh variabel environment di atas untuk minimal satu
   kanal (SMS atau WhatsApp), sehingga jalur ini bisa diuji nyata.
2. Memutuskan apakah kebijakan percobaan 7× itu memang diinginkan. Saran saya: batasi lebih
   kecil dengan jeda lebih panjang, karena biaya per pesan jauh lebih mahal daripada waktu
   tunggu.
3. Meminta vendor mengonfirmasi dukungan `Idempotency-Key`. Kalau tidak didukung, kunci itu
   tidak berbahaya tetapi juga tidak menolong — dan duplikat pesan hanya bisa dicegah dengan
   memeriksa status pengiriman di sisi vendor sebelum mengirim ulang.
