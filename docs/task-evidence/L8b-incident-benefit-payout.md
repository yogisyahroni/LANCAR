---
task_id: L8b-incident-benefit-payout
status: COMPLETE

# frontmatter_added_retroactively: 2026-12-20 — status disalin dari badan dokumen, bukan diverifikasi ulang.

reality_2026_003: PARTIAL
reality_2026_011: PARTIAL
implementation_ref: NONE
tests: PARTIAL
integration: PARTIAL
e2e: PARTIAL
migration: N/A
migration_na_reason: "Tidak ada perubahan skema yang diklaim berkas ini."
observability: PARTIAL
security_privacy: PARTIAL
rollback_recovery: NOT_RUN
task_scope_external_proof_required: false
external_runtime_validation: PARTIAL
unproven_requirements: "Lihat bagian bukti di badan dokumen; berkas ini tidak memisahkan secara eksplisit mana yang terbukti dan mana yang belum."
known_blockers: "Tidak dicatat sebagai blocker terpisah di berkas ini."
locally_actionable_remaining: "Lihat badan dokumen; sisa pekerjaan disebut dalam narasi, bukan sebagai daftar terpisah."
unblock_condition: "Tidak dinyatakan."
dependency_chain_blocked: false
next_eligible_task: NONE
updated_at: 2026-12-20
---
# L8b — santunan kematian: dari konstanta kode menjadi data yang dapat diaudit

Status: **COMPLETE di sisi mekanisme** — sisa satu pekerjaan yang bukan milik lapisan ini, lihat
§Yang belum.

Keputusan pemilik 2026-12-17: `InsidenDefaultsDeathBenefitIDR` **tidak boleh** tetap hardcode.
Alasannya bukan gaya penulisan kode, melainkan tiga kebutuhan yang tidak bisa dijawab konstanta:

1. **Bukti penyerahan** — apakah santunan sudah diserahkan ke penerima atau belum, dan apa buktinya.
2. **Cashflow** — uang keluar yang harus terlihat di laporan per periode.
3. **Manajemen risiko** — eksposur perusahaan bila terjadi kematian.

Ketiganya butuh baris data dengan relasi ke driver, bukan angka di source.

## Yang dibangun

### 1. Besaran santunan jadi konfigurasi

`system_configs.incident_death_benefit_idr` (seed 1.000.000, sama dengan konstanta lama sehingga
tidak ada perubahan perilaku). Dibaca lewat `IncidentBenefitService.Policy()`.

**Nol tidak diganti default.** Pada aturan insiden, nol berarti "belum diatur" dan diperlakukan
sebagai **perlu ditinjau manusia**, bukan "tidak ada santunan". Perbedaan itu menentukan apakah
keluarga korban menerima apa pun — `TestProposeRejectsWhenBenefitNotConfigured` menguncinya.

### 2. Tabel peristiwa penyerahan

`incident_benefit_payouts`: relasi ke `safety_incidents`, `courier_profiles`, dan `users` (penerima
bisa keluarga korban bila kurir meninggal), plus nominal, status, bukti, dan pelaku.

Tiga aturan ditegakkan **database**, bukan hanya kode:

| Constraint | Alasan |
|---|---|
| `received` wajib `proof_url` + `received_at` | status "diterima" tanpa bukti adalah klaim yang tidak bisa dipertanggungjawabkan |
| `disbursed` wajib `disbursed_at` | laporan cashflow butuh tanggal |
| `UNIQUE(incident_id, courier_id)` | santunan ganda pada orang yang sama adalah kerugian langsung |

`policy_version` **disalin**, bukan dirujuk: bila besaran berubah tahun depan, baris lama tetap
menunjukkan angka yang benar-benar dibayarkan.

### 3. Permukaan admin (end-to-end, sesuai aturan §6.1 poin 4)

| Lapisan | Berkas |
|---|---|
| Domain | `internal/domain/incident_benefit_payout.go` |
| Service | `internal/service/incident_benefit_service.go` |
| Repository | `internal/repository/incident_benefit_repository.go` |
| Handler + rute | `internal/handler/incident_benefit_handler.go`, `cmd/api/phase_routes.go` |
| Pengaturan | panel Wallet & Fees → *Incident Death Benefit (IDR)* |
| Halaman admin | `admin-dashboard/src/pages/IncidentBenefits.tsx` (`/incident-benefits`) |

Tiga rute memakai `adminMoneyRoles` karena memindahkan uang:
`GET /admin/incidents/{id}/benefits`, `POST .../benefits/{id}/disburse`,
`POST .../benefits/{id}/receive`.

## Bukti

**Database** (dijalankan langsung di Postgres, bukan diasumsikan):

```text
received TANPA bukti        -> ditolak: violates check constraint "..._received_needs_proof"
received DENGAN bukti       -> INSERT 0 1
disbursed TANPA disbursed_at -> ditolak
```

**Service** (5 test):

```text
--- PASS: TestProposeRejectsWhenBenefitNotConfigured   (nol = tinjau manusia, tidak membuat baris 0)
--- PASS: TestProposeUsesConfiguredAmount              (nominal dari config, bukan konstanta)
--- PASS: TestMarkReceivedRequiresProof                (bukti wajib)
--- PASS: TestMarkReceivedRequiresDisbursedFirst       (tidak bisa melompati pencairan)
--- PASS: TestBenefitLifecycleWithProof                (pending -> disbursed -> received)
```

**Handler** (5 test): bukti kosong ditolak **422 sebelum menyentuh service**, bukti & pelaku
diteruskan saat valid, tanpa identitas ditolak 401, dan error domain dipetakan ke 404/422/409/400 —
bukan 500 generik.

**Frontend**: `npx tsc -b` OK, `npx eslint` OK. Tombol "Tandai diterima" nonaktif selama bukti
kosong, dan server menolaknya juga — dua lapisan, bukan satu.

**Suite**: order-service 14 paket, 0 FAIL. Validator lulus.

## Kesalahan saya sendiri selama mengerjakan ini

Tiga, semuanya tertangkap sebelum claim selesai:

1. `payout.PreviousStatus` dirujuk repository padahal field-nya belum ada — build gagal.
2. `NewIncidentBenefitRepository(a.db)` padahal konstruktor menuntut `*sqlx.DB`, sementara
   `a.writeDB` sudah tersedia — build gagal.
3. `import { Link } from 'react-router-dom'` padahal paket yang dipakai adalah `react-router` —
   `tsc` menangkapnya; ESLint tidak, karena ia tidak memeriksa resolusi modul.

## Jalur insiden: celah "Propose tidak punya pemanggil" sudah ditutup

Sebelumnya `Propose` punya logika dan permukaan admin untuk mencairkan, tetapi **tidak ada apa pun
yang memicunya**: domain `SafetyIncident` lengkap namun tidak dipakai satu jalur produksi pun, dan
tabel `safety_incidents` hanya bisa diisi lewat SQL manual.

Sekarang rantainya utuh:

| Lapisan | Berkas |
|---|---|
| Repository insiden | `internal/repository/safety_incident_repository.go` |
| Service pelaporan | `internal/service/safety_incident_service.go` |
| Handler + rute | `internal/handler/safety_incident_handler.go`, `POST /api/v1/admin/incidents` |

Urutan yang disengaja: **insiden disimpan lebih dulu**, baru aturan tanggung jawab ditanyakan. Bila
pembuatan santunan gagal, catatan insidennya tetap ada — kehilangan insiden jauh lebih buruk daripada
kehilangan baris santunan yang masih bisa dibuat ulang.

`victim` dan `outcome` **wajib** dikirim, tidak disimpulkan dari `category`: "EMERGENCY_SOS" tidak
mengatakan apakah korban meninggal, dan menebaknya berarti menebak apakah keluarga korban menerima
santunan. Saat tidak ada santunan, respons memuat `benefit: null` **beserta `benefit_reason`**, karena
null tanpa alasan terbaca seperti kegagalan yang disembunyikan.

Dua cacat ditemukan oleh test integrasi, bukan oleh pembacaan kode:

1. `SafetyIncident` tidak punya tag `db`, sehingga sqlx gagal dengan
   `missing destination name reporter_id` — insiden bisa **ditulis** tetapi tidak bisa **dibaca balik**.
2. Seed test memakai peran `admin` yang ditolak `users_role_check`.

Bukti: 5 test unit (kematian menghasilkan santunan, luka tidak, kegagalan santunan tidak menghapus
insiden, insiden tidak valid ditolak sebelum tersimpan, jalur tanpa layanan santunan), 2 test
integrasi repository, dan 1 test rantai penuh yang membuat insiden nyata lalu **membaca baris
santunan dari Postgres** (nominal dari config, status `pending`, `policy_version` tercatat).
Mutasi yang membuat pelaporan ikut gagal saat santunan gagal memerahkan dua test.

## Yang belum, dan bukan milik lapisan ini

2. **`InsidenDefaultsDeathBenefitIDR` masih ada di domain** sebagai default bila config belum diisi.
   Konsumen produksinya nol (hanya test), jadi membiarkannya tidak berbahaya; yang penting
   angka yang **berlaku** kini dari database.

3. **Angka Rp1.000.000 adalah keputusan pemilik 2026-12-15**, bukan hasil verifikasi saya terhadap
   regulasi. Tidak ada akses web. Angka itu tidak saya ubah; yang saya ubah adalah tempatnya.
