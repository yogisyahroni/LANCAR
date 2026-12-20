---
task_id: PUSH-CI-RUNTIME-QA
status: PARTIAL

# status_note: "Status tidak pernah dinyatakan di badan dokumen, sehingga tidak dapat disimpulkan COMPLETE; PARTIAL dipakai sebagai nilai paling jujur."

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
# Bukti Push & Verifikasi CI — Batch UX Audit

**Tanggal:** 2026-12-09
**Branch:** `staging` (direct push sesuai kontrak repo)

## Push 1 — audit + kode

- `e52d5ea1` docs(ux): audit penuh + evidence 20 task
- `0f699d19` fix(customer-app): batch UX (kode + 41 test baru)
- `git rev-parse HEAD` == `git rev-parse origin/staging` == `0f699d19e66b…` ✅

## CI untuk `0f699d19` (via API, bukan `gh run list --commit`)

| Workflow | Conclution |
|---|---|
| Task Evidence Gate | ✅ success |
| 🔒 Security Scan Pipeline | ✅ success |
| Coverage Gate | ✅ success |
| CI/CD Staging | ✅ success (deploy staging jalan) |
| **Mobile Apps CI/CD** | ❌ failure — **pre-existing**, bukan dari push ini |

### Analisis kegagalan Mobile Apps CI/CD (run 48138287545)

Job yang gagal: **Create Combined Release**. Error aktual (dikutip dari log job
147746477162):

```
Missing required Merchant release asset: release-assets/tembus-merchant-release.apk
```

- **Build Customer-App: success** — kode batch UX terkompilasi dan lulus di CI.
- Run sebelum push yang sama juga gagal dengan error identik:
  `48061983837` (a7f8a9a4, 12:40), `48048404042` (ea92fd9c), `48020709652`
  (d7649156), `48014684178` (65c8c0f5) — semua "Create Combined Release" /
  missing merchant asset. Berarti kegagalan pipeline combined-release sudah
  ada sepanjang hari, bukan regresi batch ini.
- **Aksi owner yang dibutuhkan** (di luar kewenangan agent — merchant release
  menyentuh signing/owner-only): pastikan job merchant build menghasilkan
  `tembus-merchant-release.apk` + `.aab` (kemungkinan ke secret signing
  merchant atau merchant tidak masuk build matrix), atau sesuaikan job
  "Create Combined Release" agar tidak menuntut asset merchant saat
  "Detect affected apps" hanya mendeteksi customer.

## QA Runtime Emulator (follow-up poin 2)

Emulator `emulator-5554` (Pixel 6 Pro) ditemukan aktif; `:app:installDebug`
(BASE_URL staging HTTPS) terpasang. Vision tool tidak tersedia (HTTP 403),
jadi QA memakai dump hierarki uiautomator — objektif dan terukur:

- Home pasca sweep tipografi+token: semua section render sehat; "Cari
  layanan…" (SRC-1) dan tile "Cari" (SRC-3) live.
- Search no-match (SRC-2): ketik "zzzqqq" → `Tidak ada hasil untuk "zzzqqq"`
  + chip saran intent tampil (dump 04).
- Filter Aktivitas (HIST-1): "Berlangsung" → PESANAN AKTIF tampil & RIWAYAT
  disembunyikan; "Selesai" → sebaliknya + empty state jelas (dump 08–09).
- Food home (46 warna dikonvergensikan) & Aggregator: render penuh tanpa
  crash (dump 12, 14).
- Anomali "teks 8px" saat dump pertama = artifact item masuk viewport;
  setelah scroll render normal (h=84px).

Screenshot + dump: `docs/ux-audit-runtime/` (di-commit `065cf56b`).

## Push 2 — bukti QA runtime

- `065cf56b` docs(ux): QA runtime emulator

## Perbaikan `Create Combined Release` (2026-12-09)

Akar masalah: job `create-release` menuntut `tembus-merchant-release.apk/.aab`
tanpa syarat, sedangkan `prepare-build-matrix` hanya membangun app yang berubah.
Nama release juga hardcode "Courier, Customer & Merchant", dan pattern unduh
artifact `*-android-*` ikut menarik artifact symbols internal ke aset publik.

Perubahan:

- `.github/workflows/android-apps.yml`
  - `prepare-build-matrix` mengekspos output `selected` (slug dipisah koma) dan
    `app_names` untuk judul release.
  - `create-release` memakai `needs: [build-android, prepare-build-matrix]` dan
    guard `has_builds == 'true'`, sehingga tidak ada release kosong.
  - Pattern unduh menjadi `*-android-[0-9]*` agar artifact
    `tembus-<app>-android-symbols-<run>` tidak masuk aset publik.
  - Verifikasi aset memanggil `scripts/mobile/verify_release_assets.py` untuk app
    yang benar-benar dibangun; minimal satu app wajib terpilih.
- `scripts/mobile/verify_release_assets.py` (baru) dan
  `scripts/mobile/test_release_asset_gate.py` (baru, contract test).
- Gate kontrak test dijalankan di job `mobile-performance-policy`.
- `scripts/mobile/validate_mobile_release_contract.py` mendaftarkan kedua script
  baru sebagai artifact gate wajib.

Verifikasi lokal:

```
python scripts/mobile/test_release_asset_gate.py
release asset gate contract PASS
exit=0

python scripts/mobile/test_performance_gate.py ; perf_exit=0
python scripts/mobile/validate_mobile_static_contracts.py
MOBILE STATIC CONTRACT PASS: startup, location, workers, network, offline cache and update boundaries verified

python scripts/mobile/validate_mobile_release_contract.py
MOBILE RELEASE CONTRACT PASS: courier/customer/merchant modules wired
```

Kasus yang diuji contract test: customer-only dengan aset customer = lolos;
courier+customer dengan aset courier hilang = gagal; seleksi kosong = gagal;
slug tidak dikenal = gagal; file 0 byte = dianggap hilang.
