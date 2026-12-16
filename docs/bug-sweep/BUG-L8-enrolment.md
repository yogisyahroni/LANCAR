# BUG-L8 — pendaftaran jaminan sosial kurir tidak pernah bisa terjadi

Status: **FIXED** (4 akar masalah, 5 test)

L8 adalah butir dari `docs/decisions/LEGAL-RIDE-2026.md` §7.2: jaminan sosial pengemudi
(kesehatan, kecelakaan kerja, kematian) sesuai Pasal 14. Goal menetapkan L8 harus selesai **sebelum**
aturan "pengemudi terluka tidak ditanggung" ditampilkan kepada pengemudi.

Alasannya jelas begitu cacatnya terlihat: memberi tahu pengemudi bahwa ia tidak ditanggung,
sementara tidak ada jalan baginya untuk mendaftar jaminan, berarti memindahkan risiko kepadanya
tanpa jaring yang dijanjikan.

## Empat akar masalah, ditemukan berurutan

### 1. Handler-nya stub — pendaftaran tidak pernah terjadi

`insurance_handler.go`:

```go
// Insurance provider (BPJSTK API adapter) belum terhubung.
middleware.WriteError(w, http.StatusServiceUnavailable, "FEATURE_COMING_SOON", ...)
```

Handler berhenti setelah memvalidasi header. Ia **tidak pernah memanggil** `EnrollBPJSTK`, padahal
service dan repository-nya sudah lengkap dan berfungsi. Stub itu terbaca seperti "menunggu integrasi
provider", bukan "belum ada sama sekali" — sehingga tidak ada yang menyadarinya.

### 2. Tidak ada pemetaan user → `courier_profiles.id`

`EnrollBPJSTK` menerima `courierID`, sedangkan header gateway hanya membawa `X-User-ID`. Tanpa
pemetaan, pendaftaran akan menulis polis milik profil yang salah. Pemetaannya sudah ada
(`domain.OrderRepository.GetCourierIDByUserID`, AUDIT-FIX m5, dipakai via `a.pgRepo`) — jadi
perbaikan ini memakai jalur yang ada, bukan mekanisme baru.

### 3. Kolom `status` terlalu pendek — INSERT selalu gagal (ditemukan saat mencoba menulis baris nyata)

```text
courier_insurance.status  varchar(20)
domain.InsuranceStatusPendingProviderActivation = "pending_provider_activation"  (27 karakter)
```

INSERT dengan nilai status yang service sendiri tulis selalu gagal:
`value too long for type character varying(20)`. Artinya **sekalipun** jalur kode dihubungkan,
pendaftaran tetap tidak akan bisa tersimpan. Cacat ini tidak terlihat dari pembacaan kode; ia muncul
ketika baris sungguhan dicoba ditulis ke database.

### 4. Tidak ada batas jumlah pendaftaran — dan setelah constraint dipasang, pendaftaran ulang gagal

Tidak ada constraint unik pada (`courier_id`, `type`), sehingga setiap pendaftaran menambah baris —
dan setiap baris membawa premi bulanan. Kurir yang menekan tombol tiga kali akan tampak punya tiga
polis dengan tiga kali potongan.

Setelah constraint ditambahkan, muncul cacat turunan yang saya buat sendiri: `CreateCourierInsurance`
memakai `INSERT` biasa, sehingga pendaftaran **kedua** gagal dengan `duplicate key` alih-alih
memperbarui. Kurir yang melakukan retry menerima error padahal ia sudah terdaftar, dan aplikasi tidak
bisa membedakan "sudah terdaftar" dari "gagal mendaftar".

## Perbaikan

| Berkas | Perubahan |
|---|---|
| `database/migrations/20261216000001_courier_insurance_enrolment_unique.sql` | `status` → `varchar(40)`; `UNIQUE(courier_id, type)` dengan pengaman `IF NOT EXISTS` |
| `internal/handler/insurance_handler.go` | `courierLookup` + `NewInsuranceHandlerWithCourierLookup`; handler memetakan user→courier, menolak non-kurir 403, memanggil service, dan tidak menyamarkan kegagalan penyimpanan |
| `internal/repository/insurance_repo.go` | `INSERT ... ON CONFLICT (courier_id, type) DO UPDATE` — pendaftaran ulang memperbarui baris yang sama |
| `cmd/api/phase_handlers.go` | wiring `NewInsuranceHandlerWithCourierLookup(a.insuranceSvc, a.pgRepo)` |

Konstruktor lama `NewInsuranceHandler` dibiarkan utuh agar test lain tidak patah.

## Bukti test

**Handler** (`internal/handler/insurance_enrolment_test.go`, 4 test):

```text
--- PASS: TestEnrollBPJSTKEnrolsTheAuthenticatedCourier
--- PASS: TestEnrollBPJSTKRejectsNonCourier
--- PASS: TestEnrollBPJSTKRejectsInvalidIdentity
--- PASS: TestEnrollBPJSTKReportsStorageFailure
```

Sebelum perbaikan, `go vet` gagal dengan `undefined: NewInsuranceHandlerWithCourierLookup` — yaitu
test tidak bisa berjalan sama sekali karena jalur pendaftaran belum ada.

**Idempotensi** (`internal/repository/insurance_enrolment_integration_test.go`, Postgres nyata):

```text
# SEBELUM upsert
--- FAIL: TestEnrolmentIsIdempotentPerCourierAndType
    pendaftaran ulang tidak boleh gagal; kurir sudah terdaftar dan hanya perlu diperbarui:
    pq: duplicate key value violates unique constraint "courier_insurance_courier_type_unique"

# SESUDAH upsert
--- PASS: TestEnrolmentIsIdempotentPerCourierAndType
ok  tembus/order-service/internal/repository
```

Test itu menegakkan tiga hal sekaligus: pendaftaran ulang **tidak gagal**, jumlah baris tetap **1**,
dan nilai terbaru benar-benar tersimpan (`coverage_idr` berubah 50 jt → 75 jt pada baris yang sama).

**Constraint** diverifikasi langsung di Postgres sebelum kode diubah:

```text
INSERT pertama  -> INSERT 0 1
INSERT kedua    -> ERROR: duplicate key value violates unique constraint
                   "courier_insurance_courier_type_unique"
```

**Suite**: `go test ./...` order-service → 14 paket ok, 0 FAIL.

## Yang tetap terbuka, dan tidak diklaim

1. **Integrasi provider BPJSTK belum ada.** Pendaftaran kini tersimpan dengan status
   `pending_provider_activation`, yang **jujur**: polis belum aktif di BPJS sampai provider
   mengonfirmasi. Tidak ada nomor polis, tidak ada pengakuan eksternal — dan itu tidak dikarang.
2. **Bantuan iuran (CompanyShareIDR) hanya angka konfigurasi.** Pembagian premi perusahaan/kurir
   (`bpjstk_company_share_idr`, `bpjstk_courier_share_idr`) tersimpan sebagai nilai polis, tetapi
   **tidak** ada alur pembayaran atau potongan otomatis. Apakah perusahaan benar-benar menyetor
   bagiannya adalah pertanyaan operasional, bukan sesuatu yang bisa dibuktikan dari kode.
3. **Angka iuran UNVERIFIED.** Default (Rp 16.800/bulan, coverage Rp 50 jt) berasal dari konfigurasi
   yang sudah ada di repo, bukan dari teks PP 50/2025 yang tidak dapat saya baca. Tidak ada akses web.
4. **Aturan "pengemudi terluka tidak ditanggung" masih belum boleh tampil.** L8 kini punya jalur
   pendaftaran yang berfungsi, tetapi jaminan belum *aktif* sampai provider terhubung. Menampilkan
   aturan itu sekarang masih berarti memindahkan risiko ke pengemudi tanpa jaring yang berjalan.
   Urutannya tetap seperti yang ditetapkan goal.
