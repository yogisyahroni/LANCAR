# GOAL PROD READINESS — PROGRES

**Branch:** `staging` · **Mulai:** 2026-12-26 · **Peran:** LEAD + BUILDER (bekerja sendiri)

Keputusan pemilik 2026-12-17 tentang cadence commit/push (AGENTS.md §5) berlaku: commit kecil
per butir, push per ronde. Berkas ini mencatat deviasi dari cadence yang lebih ketat bila ada.

---

## FASE 0 — INVENTARIS

| Butir | Keadaan | Bukti |
|---|---|---|
| `docs/PRODUCTION-READINESS-MATRIX.md` | **ADA** | Baris per fitur/vertikal, kolom per permukaan, party matrix §15.2 |
| Definisi siap-produksi per fitur | **ADA** (diacu dari checklist lama, bukan diduplikasi) | Enam checklist yang sudah ada dirujuk di matriks |
| Inventaris rute backend | **ADA (heuristik)** | `scripts/authz-route-inventory.sh`: order 184/166, merchant 85/0, auth 50/16, payment 31/11, gateway 20/16, ads 19/0, search 11/0, notification 5/0, developer 4/0, support-ai 3/0, routing 2/0 |
| Inventaris spec OpenAPI | **ADA** | auth + order (dibangkitkan), developer + ride (tangan); **tujuh service belum punya spec** |
| Inventaris klien | **ADA (hitungan)** | Android customer 135 endpoint, kurir 88, merchant 77, admin-dashboard 44, customer web 12, merchant web 2 |

### Yang TIDAK saya klaim selesai

- Matriks fitur terisi **NC (NOT_CHECKED)** untuk hampir semua sel klien. Backend, kontrak, dan
  skala klien sudah diukur; per-sel belum diperiksa satu per satu. Itu pekerjaan Fase 1–2.
- Cakupan test skenario multi-pihak (`make test-scenarios`) **belum diinventaris**.
- Legal/hukum Fase 4.6 **belum disentuh**.

---

## Temuan awal yang menentukan urutan kerja

1. **`merchant-service`: 85 rute, 0 gate terdeteksi skrip.** Ini bisa berarti pola guard-nya
   berbeda, atau memang ada rute tanpa authz. Skrip inventaris sendiri mencatat pernah salah tiga
   kali dengan cara yang persis begini, jadi **verifikasi tangan dulu** sebelum menyebutnya celah.
2. **`merchant-web`: hanya 2 panggilan** untuk 85 rute merchant-service. Salah satu dari dua hal:
   merchant web masih kerangka, atau panggilannya lewat jalur yang tidak terdeteksi pola saya.
   Perlu diperiksa sebelum dipakai sebagai bukti paritas.
3. **Tidak ada satu service pun yang punya gerbang CI spec-vs-handler.** Dua spec yang
   dibangkitkan (auth, order) akan menyimpang tanpa ada yang tahu.
4. **Paritas klien tidak diasumsikan**: customer web 12 panggilan vs Android customer 135 endpoint.
   Bukan berarti fitur hilang dari web — tetapi tidak boleh diklaim setara tanpa dibandingkan.

---

## Status Fase

| Fase | Keadaan | Catatan |
|---|---|---|
| 0. Inventaris | **SELESAI** | matriks + progres ada, angka nyata, celah dinyatakan |
| 1. Konsistensi FE–BE–API | **BELUM** | butuh ekstraksi panggilan klien dan pencocokan dengan rute |
| 2. Tutup celah per fitur | **BELUM** | menunggu verifikasi authz pada lima service |
| 3. Lintas-fitur dan operasional | **BELUM** | |
| 4. Market launch readiness | **BELUM** (OWNER OVERRIDE, boleh fitur baru) | syarat: semua P0 Fase 2 selesai dulu |
| 5. Penutup | **BELUM** | |

---

## Catatan lingkungan

- `AGENTS.md` diubah pemilik dan **belum di-commit** saat ronde ini dimulai. Saya tidak menyentuhnya
  dan tidak men-stage-nya; commit saya hanya berkas milik pekerjaan ini.
- Commit `96c0f2bb` (POD geofence, pekerjaan agent lain) tertinggal di lokal saat ronde dimulai;
  push ronde ini membawanya ikut, yang memang diinginkan agar `staging` tidak menyimpang jauh.
