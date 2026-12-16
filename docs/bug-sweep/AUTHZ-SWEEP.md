# AUTHZ-SWEEP — sapuan otorisasi seluruh service

Status: **IN_PROGRESS** — setiap service sudah punya baris, tidak ada "belum diperiksa".
Satu temuan berisiko tinggi sudah ditutup dengan test.

Dihasilkan dengan `scripts/authz-route-inventory.sh` (inventaris) **dan** verifikasi tangan
untuk setiap service yang dilaporkan tanpa gate. Angka dari skrip saja tidak pernah saya
pakai sebagai kesimpulan — lihat §Metode.

## Ringkasan per service

| Service | Rute | Gate di pendaftaran | Gate di handler | Status |
|---|---:|---:|---:|---|
| order-service | 202 | 184 | ya | Ditutup 2026-12-16 (commit `75893b96`), test regresi ada |
| auth-service | 50 | 16 | ya | 16 pakai `PermissionChain`/`Permission2FAChain`; sisanya endpoint publik (login/OTP/register) |
| payment-service | 31 | 11 | ya | 15 rute `/api/internal/*` memakai `RequireInternalAPIKey` di handler |
| integration-gateway | 20 | 15 | — | **2 temuan**, lihat §Temuan 1 |
| merchant-service | 85 | 0 | ya (11 rujukan identitas) | Autentikasi di api-gateway; handler memakai `X-User-ID`/`X-User-Role` |
| ads-service | 19 | 0 | ya (2) | `X-User-Role` diperiksa di handler; **temuan UUID nol ditutup**, lihat §Temuan 3 |
| search-service | 11 | 0 | ya (12) | `adminOnly()` memeriksa role untuk 4 rute admin |
| notification-service | 5 | 0 | ya (6) | Ketiga rute data memakai `requireInternalKey` |
| developer-platform-service | 4 | 0 | ya (8) | `Authorization` + `ERR_INTERNAL_UNAUTHORIZED` |
| support-ai-service | 3 | 0 | ya (4) | `X-User-ID` wajib; 401 bila kosong |
| routing-service | 2 | 0 | tidak | Hanya `/health` + `/api/v1/routing/model` (komputasi rute, tanpa PII/uang) |
| api-gateway | (gerbang) | — | — | Lihat §Temuan 2 |

## Metode, dan kenapa angka skrip saja tidak cukup

Deteksi otomatis saya **salah tiga kali** sebelum laporan ini, dan setiap kesalahan akan
menghasilkan temuan palsu bila langsung ditulis:

1. **Mencocokkan guard pada baris yang sama** dengan pendaftaran rute. Middleware di repo ini
   sering multi-baris, sehingga seluruh 50 rute auth-service terlihat "tanpa gate".
2. **Kosakata kurang.** `PermissionChain`, `Permission2FAChain`, `authMiddleware`, dan
   `adminOnly` tidak dikenali, sehingga integrasi-gateway dilaporkan 0 dari 20 padahal 15
   terbungkus.
3. **Gate di dalam handler.** payment-service memanggil `RequireInternalAPIKey` di helper
   handler, bukan di pendaftaran rute. Skrip melaporkan 15 rute internal "tanpa gate";
   pembacaan langsung menunjukkan kelimanya punya kunci internal pada baris 28–45.

Karena itu setiap service yang dilaporkan 0 diverifikasi tangan sebelum ditulis di tabel.

## Klasifikasi jaminan akses yang dipakai repo ini

| Kelas | Mekanisme | Contoh |
|---|---|---|
| publik | tanpa gate, dengan alasan tertulis | `/health`, `/ready`, `/api/v1/auth/otp/send`, `/api/v1/routing/model` |
| login biasa | `AuthMiddleware` | endpoint customer/kurir |
| kepemilikan | `domain.OwnershipOf`/`MayRead` di handler | detail order, cancel ride |
| peran tertentu | `RequireRoles`, `RoleCheck`, `PermissionChain`, `adminOnly` | seluruh `/admin/` |
| kunci internal | `RequireInternalAPIKey`, `requireInternalKey`, `InternalKeyMiddleware` | `/api/internal/*` |

**Tidak ada mekanisme baru yang dibuat.** Seluruh perbaikan memakai salah satu dari lima kelas
di atas.

## Temuan 1 — integration-gateway: kunci internal gagal-TERBUKA (DITUTUP)

**Tingkat: tinggi.** Middleware kunci internal berbunyi:

```go
expectedKey := os.Getenv("INTERNAL_API_KEY")
if expectedKey != "" {          // ← bila kosong, pemeriksaan DILEWATI
    ... periksa ...
}
```

Konsekuensinya, satu variabel lingkungan yang lupa diisi — atau terhapus saat deploy — membuka
seluruh rute `/api/internal/*` tanpa autentikasi. Rute itu termasuk:

- `/api/internal/payment/disburse` — memindahkan uang ke rekening merchant
- `/api/internal/otp/send-wa` dan `/api/internal/otp/send-sms` — membakar biaya OTP
- `/api/internal/logistics/create-order` — membuat order di provider

Tidak ada validasi saat start: `INTERNAL_API_KEY` tidak pernah diperiksa, jadi
`os.Getenv` yang kosong tidak menggagalkan apa pun.

**Perbaikan.** Middleware diekstrak ke `internal/authz/internal_auth.go` (sebelumnya closure di
`main.go`, tidak dapat diuji), lalu diubah menjadi gagal-tertutup: kunci kosong menjawab **503**
(salah konfigurasi server, bukan kredensial pemanggil) dan perbandingan memakai
`subtle.ConstantTimeCompare`.

**Bukti test** (`internal/authz/internal_auth_test.go`, 3 test):

```text
# sebelum perbaikan
--- FAIL: TestEmptyConfiguredKeyMustNotOpenInternalRoutes
    kunci internal kosong meloloskan permintaan ke rute internal; konfigurasi yang
    hilang mengubah gateway menjadi tanpa autentikasi
--- PASS: TestWrongKeyIsRejected
--- PASS: TestCorrectKeyPassesThrough

# sesudah perbaikan
--- PASS: TestEmptyConfiguredKeyMustNotOpenInternalRoutes
--- PASS: TestWrongKeyIsRejected
--- PASS: TestCorrectKeyPassesThrough
ok  tembus/integration-gateway/internal/authz
```

**Rute yang memang tanpa middleware** (4 dari 20), dengan alasan:

| Rute | Alasan |
|---|---|
| `/api/v1/logistics/webhook`, `/api/v1/logistics/webhook/` | Webhook provider; diautentikasi tanda tangan provider di `webhook_common.go`, bukan kunci internal |
| `/health`, `/ready` | Probe infrastruktur |

## Temuan 2 — api-gateway: header identitas dari klien

**Tingkat: tidak ada celah ditemukan.** Ini diperiksa karena payment-service dan merchant-service
mempercayai `X-User-ID` mentah; bila gateway meneruskannya, identitas bisa dipalsukan.

Yang diverifikasi:

1. `stripInternalIdentityHeaders` terpasang di `index.ts:539`, **sebelum** autentikasi, dan
   menghapus `x-user-id`, `x-user-role`, `x-user-full-name`, `x-totp-verified`, serta header
   tanda tangan internal (`internalAuth.ts:44-50`).
2. `x-user-id` hanya diisi setelah JWT terverifikasi, dengan **algorithm pinning** (`HS256`
   saja — menolak `none`/`RS256`) dan validasi `iss` (`index.ts`, `authenticateJWT`).
3. `/api/v1/internal/*` dijaga `createInternalApiKeyGate`, yang menolak 403 tanpa kunci yang
   benar, dengan perbandingan `timingSafeEqual`.

**Sisa risiko yang dicatat, bukan diklaim aman:** service downstream (payment, merchant,
support-ai) mempercayai header begitu saja. Itu wajar selama mereka **tidak** dapat dijangkau
langsung dari luar jaringan internal. Topologi jaringan tempat klaim itu berlaku belum saya
verifikasi dari konfigurasi deploy — jadi ini **UNVERIFIED**.

## Test regresi yang ada — diklasifikasikan per NAMA test, bukan per kemunculan kata kunci

Versi pertama tabel ini salah dua kali. Pertama saya menulis "4 dari 11" karena hanya memeriksa
service yang saya sentuh; lalu hitungan berbasis kata kunci memberi "9 dari 11", tetapi saat nama
test-nya dibaca satu per satu, empat di antaranya bukan test otorisasi (merchant yang cocok ternyata
mutation-audit, developer-platform menguji kredensial). Karena itu tabel ini menyebut **nama test**,
supaya pembaca dapat memverifikasi sendiri tanpa mempercayai saya.

| Service | Bukti | Kelas |
|---|---|---|
| order-service | `admin_money_authz_test.go` (TestAdminMoney*) — 5 rute uang menolak peran non-admin, dan **membaca berkas rute** sehingga rute baru tanpa guard menggagalkan test | authz nyata |
| integration-gateway | `internal/authz/internal_auth_test.go` — kunci kosong/salah/benar | authz nyata |
| ads-service | `ads_authz_test.go` — peran non-admin 403, admin diterima, identitas tak sah 401 (termasuk UUID nol) | authz nyata |
| payment-service | `authz_guard_test.go` — identitas wallet tak sah ditolak, kunci internal kosong/salah ditolak | authz nyata |
| auth-service | `middleware/rbac_test.go` — `TestPermissionMiddleware`, `TestEnforce2FAMiddleware` | authz nyata |
| notification-service | `api/handler_test.go` — `TestEnqueueRequiresInternalKey`, `TestEnqueueFailsClosedWithoutConfiguredKey` | authz nyata |
| support-ai-service | `handler/handler_test.go` — `TestSendMessageRequiresIdentity`, `TestGetConversationScopedToCaller` | authz nyata + kepemilikan |
| merchant-service | `merchant_authorization_matrix_test.go` — `TestMerchantPermissionMatrixIsServerAuthoritative`, `TestMerchantStepUpRequiresGatewayVerifiedTOTP` | authz nyata |
| search-service | `handler/authz_test.go` — `TestAdminOnlyRejectsNonAdminRoles`, `TestAdminOnlyToleratesRoleCapitalisation` *(ditambahkan ronde ini)* | authz nyata |
| developer-platform-service | `policy_test.go` menguji kredensial dan tanda tangan webhook; pemeriksaan `ERR_INTERNAL_UNAUTHORIZED` ada di handler tetapi **tidak** terkunci test | berdekatan, bukan authz peran |
| routing-service | tidak ada; hanya dua rute (`/health`, `/api/v1/routing/model`) tanpa PII atau uang | tidak ada, beralasan |

**Delapan service punya test otorisasi nyata**, satu berdekatan, satu tanpa dan beralasan.

## Temuan 3 — ads-service: UUID nol lolos sebagai identitas admin (DITUTUP)

**Tingkat: menengah.** Ini ditemukan **oleh test regresi, bukan oleh pembacaan kode**: test itu
saya tulis untuk mengunci perilaku yang sudah ada, dan satu kasusnya gagal.

`actorID` memanggil `uuid.Parse` dan hanya menolak bila parse gagal. UUID nol
(`00000000-0000-0000-0000-000000000000`) **berhasil** di-parse, sehingga identitas hantu lolos
`actorID` → `merchantActor` → `adminActor` selama header peran berisi peran admin.

Dampaknya pada `/api/v1/admin/ads/campaigns/{id}/billing-adjustment` dan rute suspend/moderation
yang mencatat `actor`: baris audit dan attribusi kampanye tercatat atas identitas yang tidak ada,
sehingga tindakan penagihan tidak dapat dipertanggungjawabkan ke operator mana pun.

Kelas cacat yang **sudah pernah diperbaiki di payment-service** (`S2-PS-01`, "financial mutations on
a ghost wallet with a zero UUID"). Ads-service tertinggal. Ditutup dengan menolak `uuid.Nil` secara
eksplisit; bukti test di `BUG-AUTHZ-ads-service.md`.

## Sisa pekerjaan

1. **developer-platform-service belum punya test otorisasi peran.** Pemeriksaan
   `ERR_INTERNAL_UNAUTHORIZED` ada di handler, tetapi tidak ada test yang menguncinya — satu-satunya
   service berisiko yang masih bergantung pembacaan tangan. routing-service tidak memerlukannya
   (dua rute, tanpa PII/uang) dan alasannya sudah tertulis.
2. **Verifikasi topologi jaringan.** Klaim "downstream tidak dapat dijangkau langsung" bergantung
   pada konfigurasi compose/ingress yang belum diperiksa.
3. **Rute `/api/v1/routing/model` tanpa identitas.** Risiko rendah (komputasi rute, tanpa PII
   atau uang), tetapi belum ada alasan tertulis di kode tentang mengapa ia publik.
4. **`internal/*` pada order-service** belum dipetakan ulang setelah 20 rute admin ditutup.
