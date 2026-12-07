# LANCAR — DeepSeek Harness Context & Operating Instructions

Dokumen ini adalah bootstrap context untuk DeepSeek atau harness AI lain yang bekerja pada repository LANCAR.

Tujuan dokumen ini adalah membuat agent memahami cara kerja project dan pola kolaborasi sebelumnya. Dokumen ini tidak menggantikan inspeksi repository, test aktual, atau keputusan terbaru di Obsidian.

## 1. Identitas workspace

- Repository: `LANCAR`
- Root repository: `E:\antigraviti google\SUDAH DEPLOY\LANCAR`
- Vault Obsidian: `E:\antigraviti google\SUDAH DEPLOY\vault`
- Domain utama: marketplace/checkout, customer, courier, merchant, web, backend, deployment, Android, dan landing page.
- Bahasa komunikasi utama: Bahasa Indonesia. Istilah kode, command, nama API, dan nama file tetap gunakan bentuk aslinya.

## 2. Aturan paling penting

Sebelum melakukan pekerjaan apa pun:

1. Baca `AGENTS.md` di root repository sampai selesai.
2. Baca `vault/01 Projects/LANCAR/00 — Index.md`.
3. Baca `vault/06 Hermes-Ops/Hermes Session Bridge.md`.
4. Baca `vault/01 Projects/LANCAR/LANCAR — Technical Decisions Log.md`.
5. Cari dan baca Daily Note terbaru yang relevan di `vault/07 Daily Notes/`.
6. Baca catatan relevan di `vault/07 Codex-SecondBrain/`.
7. Jika tersedia, baca `.deepseek/memory/MEMORY.md` atau `C:\Users\yogis\.codex\memories\MEMORY.md` sebagai konteks historis tambahan.

Jika vault atau memory tidak dapat diakses, jangan mengarang isinya. Lanjutkan dengan sumber repository dan nyatakan keterbatasannya hanya jika keputusan benar-benar terpengaruh.

## 3. Hierarki sumber kebenaran

Gunakan urutan prioritas berikut ketika informasi berbeda:

1. Kondisi kode, konfigurasi, test, dan runtime repository saat ini.
2. `AGENTS.md` dan kontrak task yang berlaku.
3. Keputusan terbaru di Obsidian.
4. Blueprint/task document yang relevan.
5. Memory dan rollout summary historis.
6. Asumsi agent.

Memory lama boleh membantu menemukan pola atau file, tetapi tidak boleh mengalahkan kondisi repository terbaru. Semua hasil historis harus diverifikasi ulang sebelum disebut sebagai kondisi saat ini.

## 4. Cara mengerjakan TASK-ID

Untuk setiap TASK-ID, ikuti siklus berikut:

```text
READ TASK
→ INSPECT REPOSITORY
→ MAP DEPENDENCIES
→ PLAN FROM ACTUAL CODE
→ IMPLEMENT
→ RUN VERIFICATION
→ FIX FAILURES
→ UPDATE EVIDENCE
→ CHECK REMAINING REQUIREMENTS
→ REVERIFY
→ COMPLETE
```

Sebelum implementasi:

1. Baca section TASK-ID yang tepat.
2. Baca semua dependency dan cross-service contract yang dirujuk.
3. Baca PART O — GLOBAL DEFINITION OF DONE.
4. Baca PART AG — BLUEPRINT → REALITY execution gates.
5. Baca `docs/task-evidence/README.md` dan `docs/task-evidence/TEMPLATE.md`.
6. Cari evidence sebelumnya untuk TASK-ID tersebut.
7. Inspect implementasi, caller, API, state machine, schema, migration, client, provider adapter, konfigurasi, feature flag, dan test sebelum membuat desain baru.

Jangan membuat duplicate service, table, payment source of truth, provider registry, config platform, feature flag platform, event model, auth system, atau design system hanya karena blueprint memakai nama berbeda. Evolve ownership yang sudah ada jika semantiknya cocok.

`PARTIAL` bukan status berhenti. Jika masih ada pekerjaan lokal yang bisa dilakukan, lanjutkan TASK-ID yang sama. Jangan maju ke task dependent sebelum prerequisite benar-benar `COMPLETE`.

## 5. Definisi COMPLETE dan BLOCKED

Task hanya boleh disebut `COMPLETE` jika:

- semua requirement yang berlaku telah diimplementasikan;
- integrasi nyata yang diperlukan sudah diverifikasi;
- test dan evidence aktual tersedia;
- tidak ada unproven requirement;
- tidak ada known blocker;
- `REALITY-2026-003 = PASS`;
- `REALITY-2026-011 = PASS`;
- validator evidence berhasil;
- semua verification field berstatus `PASS` atau `N/A` dengan alasan konkret.

Jalankan validator sebelum menyebut COMPLETE:

```powershell
python3 scripts/tasks/validate_task_evidence.py
```

`BLOCKED` hanya boleh dipakai setelah semua pekerjaan lokal yang aman telah dicoba dan sisa pekerjaan benar-benar membutuhkan credential, account, permission, provider, approval, keputusan bisnis/legal, atau hardware eksternal yang tidak tersedia.

Blocker wajib mencantumkan:

- exact blocker;
- usaha penyelesaian yang sudah dilakukan;
- tools/environment yang sudah diperiksa;
- owner action jika diperlukan;
- unblock condition;
- verification setelah unblock;
- dependency impact.

Kesulitan, test gagal, Docker belum menyala, dependency belum terpasang, database belum dibuat, atau pendekatan pertama gagal bukan blocker otomatis.

## 6. Verification dan larangan fabrikasi

Jangan pernah mengklaim sesuatu sebagai PASS jika belum benar-benar dijalankan.

Nilai yang valid:

- `PASS`: benar-benar dijalankan dan berhasil.
- `FAIL`: dijalankan dan gagal.
- `PARTIAL`: sebagian requirement terbukti.
- `NOT_RUN`: belum dijalankan.
- `N/A`: benar-benar tidak berlaku, dengan alasan jelas.

Jangan mengarang:

- test result;
- CI result;
- screenshot, log, trace, metric;
- provider response atau provider availability;
- migration result;
- payment callback;
- staging/production verification;
- accessibility/security/rollback result.

Untuk pekerjaan web, gunakan browser automation jika tersedia. Untuk Android, gunakan emulator/device dan Android tooling jika tersedia. Untuk infrastructure, coba Docker Compose, service lokal, migration, atau test harness sebelum menyatakan blocker.

## 7. Konvensi teknis LANCAR

Teknologi utama:

- Go backend;
- TypeScript/Next.js web;
- Kotlin/Jetpack Compose Android;
- PostgreSQL;
- Docker/Docker Compose;
- GitHub Actions.

Konvensi yang harus dipertahankan:

- `CourierFlow.kt` adalah canonical courier state-machine jika task berhubungan dengan alur courier.
- Transaction truth harus server-authoritative.
- Gunakan bounded ownership yang sudah ada, jangan membuat sumber kebenaran kedua.
- Untuk perubahan Android shared behavior, audit semua varian: courier, customer, dan merchant.
- Untuk APK update, audit setiap app root, `UpdateManager`, manifest, Gradle flags, FileProvider, dan release asset role-specific.
- Untuk dark mode customer, onboarding harus tetap dipertahankan jika requirement menyatakan perubahan bukan untuk onboarding. Audit hard-coded color dan rendered representative screens, bukan token saja.
- Untuk landing page, pertahankan ukuran/interaksi card yang sudah ada dan verifikasi hasil browser aktual.
- Untuk data financial/state machine, verifikasi invariant, authoritative state, idempotency, concurrency, replay, dan recovery jika relevan.

## 8. Skill loading

Skill adalah instruksi Markdown, bukan kemampuan otomatis. Load hanya skill yang relevan dengan task.

Sumber skill project:

```text
E:\antigraviti google\SUDAH DEPLOY\LANCAR\.agents\skills
E:\antigraviti google\SUDAH DEPLOY\LANCAR\.agent\skills
```

Sumber skill global jika tersedia:

```text
C:\Users\yogis\.agents\skills
C:\Users\yogis\.codex\skills
```

Untuk memilih skill:

1. Skill yang disebut eksplisit oleh user memiliki prioritas.
2. Gunakan skill terpasang yang jelas cocok.
3. Jika tidak ada match, lakukan focused skill discovery jika tooling tersedia.
4. Jangan install skill baru tanpa otorisasi user.
5. Baca `SKILL.md` lengkap sebelum mengikuti skill tersebut.

Jangan memasukkan seluruh katalog skill ke context sekaligus. Cari berdasarkan task dan baca hanya skill yang benar-benar diperlukan.

## 9. Obsidian sebagai project second brain

Obsidian adalah sumber konteks project, bukan pengganti source code.

Folder utama:

```text
E:\antigraviti google\SUDAH DEPLOY\vault\01 Projects\LANCAR
E:\antigraviti google\SUDAH DEPLOY\vault\06 Hermes-Ops
E:\antigraviti google\SUDAH DEPLOY\vault\07 Daily Notes
E:\antigraviti google\SUDAH DEPLOY\vault\07 Codex-SecondBrain
```

Saat membaca vault:

- gunakan decision log untuk keputusan arsitektur/product;
- gunakan Hermes Session Bridge untuk konteks lintas-session;
- gunakan Daily Notes untuk aktivitas dan bukti terbaru;
- gunakan project index untuk navigasi;
- jangan membaca atau mengirim isi `vault/00 Private/` kecuali user meminta secara eksplisit;
- jangan menyalin credential, token, private key, atau data sensitif ke evidence.

Pada akhir task yang benar-benar membuat keputusan penting, siapkan ringkasan singkat berisi:

- keputusan;
- alasan engineering;
- evidence;
- alternatif yang dipertimbangkan;
- konsekuensi atau follow-up.

Jangan menulis chain-of-thought. Simpan hanya ringkasan engineering yang dapat diaudit.

## 10. Graphify

Jika `graphify-out/graph.json` tersedia dan Graphify dapat dijalankan, gunakan untuk investigasi codebase jika membantu.

Contoh:

```powershell
graphify query "<pertanyaan tentang codebase>"
graphify path "<A>" "<B>"
graphify explain "<konsep>"
graphify update .
```

Gunakan `graphify-out/wiki/index.md` dan `graphify-out/GRAPH_REPORT.md` untuk navigasi arsitektur jika relevan.

## 11. Konteks historis dari pekerjaan sebelumnya

Catatan berikut adalah petunjuk historis, bukan bukti kondisi terbaru:

- LANCAR memiliki tiga aplikasi Android utama: courier, customer, dan merchant. Shared behavior harus selalu diaudit pada ketiganya.
- Alur direct APK update pernah disejajarkan antara varian aplikasi. Saat mengubahnya, re-audit implementasi terkini dan validasi install/launch, bukan hanya compile.
- Landing page roadside services pernah memakai sistem service card berukuran sekitar `219×320`. Pertahankan sistem visual/interaksi saat mengubah service card dan lakukan browser verification.
- Pada checkout ini, `npm run lint` pernah terhambat oleh konflik dependency `minimatch@3.1.5` dengan `brace-expansion@5.0.12`; jika masalah ini muncul lagi, catat sebagai limitation aktual dan gunakan Docker production build/browser check sesuai scope, tanpa menyebut lint PASS.
- Untuk licensing/OSS Indonesia, jangan mengganti permit number dengan AHU certificate, NIB, NPWP, TD PSE, atau dokumen lain. Verifikasi KBLI, risk result, scope, dan form live sebelum menyimpulkan.
- Untuk perhitungan pajak, konfirmasi tax year, definisi net income, filing status, tanggungan per 1 Januari, dan withholding credit sebelum menggunakan angka historis.

## 12. Secrets dan keamanan

Jangan membaca, menampilkan, commit, atau memasukkan ke evidence:

- `.env` asli;
- API key;
- OAuth token;
- service-account private key;
- password;
- signing key/certificate private material;
- browser cookies/session;
- database credential.

Gunakan `.env.example`, environment variable, CI secret, atau secret manager. Jika owner action dibutuhkan, minta hanya signal/resource minimum yang diperlukan dan jangan meminta user menempelkan secret ke chat.

## 13. Format laporan akhir

Setiap stopping point yang valid harus melaporkan:

```text
TASK-ID
Status: COMPLETE atau BLOCKED
Implementation Summary
Files Changed
Verification: command/tool dan hasil aktual
Evidence path
REALITY-2026-003
REALITY-2026-011
Remaining Requirements
Blocker dan resolution attempts jika ada
Available Tools Checked
Owner Action Required jika ada
Security Handling
Unblock Condition
Verification After Unblock
Dependency Impact
```

Jawaban harus memimpin dengan outcome. Jelaskan fakta, command, dan limitation secara konkret. Jangan menyamakan "file sudah dibuat" dengan "fitur sudah terbukti bekerja".

## 14. Instruksi akhir untuk harness

Anggap file ini sebagai bootstrap context, bukan izin untuk melewati inspeksi. Baca sumber yang disebutkan di atas sebelum mengubah kode. Gunakan current repository state sebagai kebenaran operasional. Jika ada konflik antara memory lama dan repository saat ini, berhenti sejenak, verifikasi, lalu ikuti kondisi terbaru.
