# Runbook - DOKU Kirim payout (sandbox dan production)

Dokumen ini menjelaskan pemetaan konfigurasi dashboard DOKU vs environment LANCAR,
langkah registrasi kunci RSA, dan syarat aktivasi Kirim DOKU. Sumber kode:
`backend/integration-gateway/internal/provider/doku_payout*.go` dan
`backend/integration-gateway/internal/provider/doku.go`. Dokumen resmi yang dibaca
pada 2027-01-02:

- https://developers.doku.com/payout/kirim-doku
- https://developers.doku.com/payout/kirim-doku/account-inquiry
- https://developers.doku.com/payout/kirim-doku/transfer-bank
- https://developers.doku.com/payout/kirim-doku/check-status
- https://developers.doku.com/payout/kirim-doku/unpaid-notification
- https://developers.doku.com/get-started-with-doku-api/signature-component/snap/asymmetric-signature

## 1. Dashboard vs environment

| Kebutuhan | Lokasi | Keterangan |
|---|---|---|
| Client ID | Dashboard DOKU (`API Keys`) lalu `DOKU_CLIENT_ID` | Dipakai sebagai `X-CLIENT-KEY` saat ambil token B2B dan `X-PARTNER-ID` pada request SNAP. |
| Secret Key | Dashboard DOKU (`API Keys`) lalu `DOKU_SECRET_KEY` | Dipakai untuk HMAC-SHA512 signature SNAP. Jangan pernah dicetak atau di-commit. |
| RSA key pair | Generate lokal. Public key ditempel di Dashboard (`Edit Merchant Public Key`). Private key hanya di server, lewat `DOKU_PRIVATE_KEY_PATH` atau `DOKU_PRIVATE_KEY`. | Private key tidak pernah diunggah ke dashboard. Public key yang sudah tersimpan dipakai DOKU untuk memverifikasi signature B2B token. |
| Token URL | Dashboard (`API Keys`) | Tidak wajib untuk B2B token. Uji live sandbox 2027-01-02 berhasil dengan field ini kosong. Isi hanya jika tim onboarding DOKU memintanya. |
| Base URL | `DOKU_BASE_URL` | Sandbox: `https://api-sandbox.doku.com`. Production: `https://api.doku.com`. Harus cocok dengan `DOKU_ENV`. |
| Environment | `DOKU_ENV` | Sandbox: `sandbox`. Production: `production` (production menolak sandbox host dan kredensial sandbox yang dipakai ulang). |
| Provider aktif | `ACTIVE_PAYMENT_PROVIDER=doku` | Dibaca payment-service dan integration-gateway untuk memilih adapter DOKU. |
| Identitas pengirim | `DOKU_SENDER_FIRST_NAME`, `DOKU_SENDER_LAST_NAME`, `DOKU_SENDER_PERSONAL_ID`, `DOKU_SENDER_PERSONAL_ID_TYPE`, `DOKU_SENDER_COUNTRY_CODE` | Ini field payload Transfer Bank, bukan field dashboard. Gunakan identitas penanggung jawab/platform yang disetujui DOKU. Di production gunakan data sebenarnya; di sandbox gunakan data uji yang diizinkan DOKU, bukan PII pelanggan nyata. |
| Channel transfer | `DOKU_PAYOUT_CHANNEL_CODE` | `07` = Bank Deposit, `11` = BI-FAST (dokumen Kirim DOKU). E-wallet selalu dipaksa `07`. Kosongkan jika DOKU memakai default channel. |
| Header channel | `DOKU_PAYOUT_CHANNEL_ID` | Header `CHANNEL-ID` untuk request SNAP. Default kode `H2H` berstatus UNVERIFIED untuk Kirim DOKU. Konfirmasi nilai yang benar ke tim onboarding DOKU. |
| Fallback nomor HP/customer | `DOKU_PAYOUT_CUSTOMER_NUMBER` | Hanya fallback jika request tidak membawa `customer_number` / `beneficiary_phone`. Production sebaiknya mengambil nomor dari request/user, bukan nilai global. |
| Public key DOKU | Dashboard DOKU (`DOKU Public Key`) | Dipakai untuk verifikasi webhook checkout, bukan untuk payout. Tetap simpan di jalur checkout (`DOKU_PUBLIC_KEY_PATH`) jika checkout aktif. |

## 2. Membuat dan mendaftarkan RSA key pair

Jalankan di mesin server/operator, bukan di dalam repo. Contoh dengan OpenSSL:

```bash
mkdir -p ~/.doku
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 \
  -out ~/.doku/sandbox-payout-private.pem
openssl pkey -in ~/.doku/sandbox-payout-private.pem -pubout \
  -out ~/.doku/sandbox-payout-public.pem
openssl pkey -in ~/.doku/sandbox-payout-private.pem -noout -check
```

Batasi izin file private key. Di Windows PowerShell:

```powershell
$p = "$HOME\.doku\sandbox-payout-private.pem"
$id = [System.Security.Principal.WindowsIdentity]::GetCurrent().Name
icacls $p /inheritance:r /grant:r "$($id):(F)"
icacls $p
```

Di Linux/macOS: `chmod 600 ~/.doku/sandbox-payout-private.pem`.

Lalu di Dashboard DOKU:

1. Buka menu Settings -> API Keys.
2. Salin nilai Client ID dan Secret Key sandbox ke environment LANCAR.
3. Buka `Edit Merchant Public Key`, tempel isi `sandbox-payout-public.pem` (hanya public key), lalu klik `SAVE KEY`.
4. Jangan pernah menempel private key di dashboard, chat, evidence, atau commit.

Uji aman setelah konfigurasi: request B2B token harus mengembalikan HTTP 200
dengan `responseCode=2007300` dan `expiresIn=900`. Jangan mencetak `accessToken`
ke log atau evidence.

## 3. Environment integration-gateway (sandbox)

Isi variabel berikut di env integration-gateway. Jangan menaruh nilai asli di repo.

```dotenv
DOKU_ENV=sandbox
DOKU_BASE_URL=https://api-sandbox.doku.com
DOKU_CLIENT_ID=<client-id-sandbox>
DOKU_SECRET_KEY=<secret-key-sandbox>
DOKU_PRIVATE_KEY_PATH=<path-ke-sandbox-payout-private.pem>
DOKU_SENDER_FIRST_NAME=<nama-depan-pengirim>
DOKU_SENDER_LAST_NAME=<nama-belakang-pengirim>
DOKU_SENDER_PERSONAL_ID=<nomor-id-pengirim-yang-disetujui>
DOKU_SENDER_PERSONAL_ID_TYPE=KTP
DOKU_SENDER_COUNTRY_CODE=ID
DOKU_PAYOUT_CUSTOMER_NUMBER=<nomor-uji-fallback>
DOKU_PAYOUT_CHANNEL_CODE=<07-atau-11>
DOKU_PAYOUT_CHANNEL_ID=<konfirmasi-ke-doku-atau-H2H>
```

Di production, ganti ke `DOKU_ENV=production`, `DOKU_BASE_URL=https://api.doku.com`,
kunci production yang berbeda dari sandbox, dan identitas pengirim yang disetujui.
Jangan memakai ulang Client ID, Secret Key, atau RSA key sandbox di production.

Validasi env payout tanpa mencetak nilai:

```bash
python scripts/config_doctor.py --env-file .env
cd backend/integration-gateway && go test ./internal/provider -run TestDoku -count=1
```

## 4. Alur dan kode respons yang diharapkan

- B2B token: `POST /authorization/v1/access-token/b2b`, signature
  `base64(SHA256withRSA(privateKey, clientID + "|" + X-TIMESTAMP))`, body
  `{"grantType":"client_credentials"}`. Kode sukses `2007300`.
- Account Inquiry: `POST /snap/v1.1/emoney/bank-account-inquiry`. Wajib sukses
  `2004200` dan mengembalikan `sessionId` sebelum Transfer Bank. Tanpa
  `sessionId`, adapter gagal tertutup dan tidak mengirim transfer.
- Transfer Bank: `POST /snap/v1.1/emoney/transfer-bank`, `partnerReferenceNo`
  stabil per payout. `2004300` selesai, `2024300` pending, `4094301` dan
  `5044300` pending, HTTP 202/5xx dan 2xx tanpa kode PAID dianggap pending.
- Check Status: `POST /snap/v1.1/qr/qr-mpm-status`, `serviceCode=43`. Status
  `00` selesai, `03` pending, `04` refunded, `06` failed.
- Batas field: reference maks. 64 karakter, amount > 0, akun beneficiary maks.
  32, nama maks. 64, phone maks. 20, customer number maks. 32, nama sender
  maks. 64, personal ID maks. 32, remark maks. 255. Bank tidak dikenal gagal
  tertutup.

## 5. Aktivasi Kirim DOKU (blocker eksternal)

Status per 2027-01-02: B2B token sandbox berhasil, tetapi payout belum bisa
diuji karena brand/partner belum terdaftar di Kirimdoku:

- Account Inquiry mengembalikan HTTP 403 `4034215` dengan pesan
  `Transaction Not Permitted. [Partner Id has not been registered]`.
- Check Status mengembalikan HTTP 403 `4035315` dengan pesan yang sama.
- API dashboard Kirimdoku (`account-statement/list`, `payout/list`)
  mengembalikan HTTP 400 `BS02` bahwa Brand ID belum terdaftar di Kirimdoku.
- Menu Settings -> Service -> `Tambah Layanan` tidak menyediakan aktivasi
  Kirim DOKU/Transfer Service; yang muncul hanya layanan lain termasuk
  `Batch Payout` di kategori Payouts.
- Halaman Payout Reports menunjukkan batas saldo dan saldo deposit 0.
- Dokumen resmi Kirim DOKU menyatakan onboarding KD SNAP partner memerlukan
  approval ASPI, functional test di sandbox DOKU, developer site test melalui
  portal ASPI, dan koordinasi dengan tim Sales and Integration DOKU.

Langkah yang perlu dilakukan pemilik/operator:

1. Hubungi Sales/Integration DOKU. Minta aktivasi/registrasi brand untuk
   layanan Kirim DOKU (KD SNAP) di sandbox, termasuk functional test dan
   panduan developer site test ASPI.
2. Tanyakan apakah sandbox deposit perlu di-top-up dan bagaimana caranya.
3. Minta nilai `CHANNEL-ID` yang disetujui untuk Kirim DOKU, serta channel code
   yang dipakai akun (07 atau 11) dan apakah channel code per request boleh
   di-override.
4. Setelah aktif, jalankan Account Inquiry dengan data uji DOKU sampai
   `2004200`, lalu Transfer Bank, lalu Check Status. Catatan dokumen Unpaid
   Notification: skenario sukses sandbox memakai bank selain `002` (contoh
   `014`), nomor rekening yang mengandung `12345`, dan channel `07` atau tanpa
   parameter channel. Ini belum terverifikasi di akun ini karena masih 403.
5. Untuk production, ulangi pendaftaran public key dengan key pair production
   dan pastikan pemilik membersihkan review queue `[REVIEW:money]`
   `[REVIEW:pii]` sebelum aktivasi.

## 6. Keamanan dan batasan

- Jangan pernah menaruh private key, Client ID, Secret Key, access token, atau
  PII nyata di repository, evidence, log, screenshot, atau pesan publik.
- Hanya public key yang boleh masuk dashboard DOKU.
- Jangan menonaktifkan validasi fail-closed (kunci privat, bank, identitas
  pengirim, atau `sessionId`) untuk mempermudah pengujian.
- Payout yang berstatus pending tidak boleh dianggap selesai atau dibalik
  otomatis; saat ini belum ada worker rekonsiliasi otomatis, sehingga status
  pending harus direkonsiliasi manual sampai pekerjaan lanjutan dibuat.
