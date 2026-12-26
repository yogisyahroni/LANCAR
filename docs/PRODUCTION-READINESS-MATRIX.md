# PRODUCTION READINESS MATRIX — LANCAR

Status: **FASE 0, pengukuran pertama.** Kolom yang belum diperiksa ditulis `NOT_CHECKED`,
bukan dikosongkan dan bukan diberi tanda aman. Matriks ini adalah alat kerja, bukan sertifikat.

**Tanggal pengukuran:** 2026-12-26
**Branch:** `staging` (HEAD `96c0f2bb`)
**Sumber angka:** `scripts/authz-route-inventory.sh` (heuristik, lihat peringatan di bawah),
hitungan panggilan klien, dan pembacaan spec yang ada di repo.

---

## Peringatan tentang angka rute

`scripts/authz-route-inventory.sh` menyatakan dirinya heuristik dan mencatat bahwa deteksi
ad-hoc sebelumnya **tiga kali** salah: guard dicocokkan pada baris yang sama padahal pembungkusnya
multi-baris, kosakata guard tidak lengkap, dan guard yang terpasang beberapa baris di bawah
dilaporkan "tanpa gate". Artinya kolom **GATED = 0 tidak otomatis berarti tanpa autentikasi** —
ia berarti skrip tidak menemukan pola guard yang dikenalnya. Setiap baris GATED 0 yang mengenai
uang, identitas, atau keselamatan wajib diverifikasi tangan sebelum dilaporkan sebagai celah.

---

## Rute dan gerbang (heuristik, perlu verifikasi)

| Service | Rute | Terdeteksi ber-gate | Catatan |
|---|---|---|---|
| order-service | 184 | 166 | 18 sisanya perlu diperiksa tangan; banyak yang memang rute publik (tracking, katalog) |
| merchant-service | 85 | **0** | **Prioritas verifikasi**: 85 rute dengan nol pola guard dikenali. Kemungkinan besar pola guard-nya berbeda, tetapi ini juga bentuk persis dari temuan palsu yang dulu terjadi |
| auth-service | 50 | 16 | sisanya endpoint publik (OTP, login) yang wajar |
| payment-service | 31 | 11 | rute internal memakai `RequireInternalAPIKey` di dalam handler |
| integration-gateway | 20 | 16 | |
| ads-service | 19 | 0 | perlu verifikasi |
| search-service | 11 | 0 | kandidat publik, perlu verifikasi |
| notification-service | 5 | 0 | perlu verifikasi |
| developer-platform-service | 4 | 0 | memakai kuota per klien, bukan pola guard yang dikenali skrip |
| support-ai-service | 3 | 0 | perlu verifikasi |
| routing-service | 2 | 0 | perlu verifikasi |

**Tindakan Fase 2:** verifikasi tangan pada `merchant-service`, `ads-service`, `notification-service`,
`support-ai-service`, `routing-service` sebelum menyimpulkan ada atau tidaknya authz.

---

## Kontrak API (OpenAPI)

| Service | Spec | Keadaan |
|---|---|---|
| auth-service | `backend/auth-service/internal/handler/docs/swagger.yaml` | ADA (dibangkitkan dari anotasi) |
| order-service | `backend/order-service/internal/handler/docs/swagger.yaml` | ADA (dibangkitkan) |
| developer-platform-service | `docs/developer/openapi.yaml` | ADA (ditulis tangan) |
| ride (order-service) | `docs/ride-hailing/openapi.yaml` | ADA (ditulis tangan) |
| payment-service | — | **BELUM** |
| merchant-service | — | **BELUM** |
| integration-gateway | — | **BELUM** |
| routing, notification, search, ads, support-ai, datalake | — | **BELUM** |
| admin-service (TypeScript) | — | **BELUM** |
| api-gateway (TypeScript) | — | **BELUM** |

Gerbang CI yang membandingkan handler dengan spec: **BELUM ADA** untuk semua service.
Tanpa gerbang itu, spec yang ada akan menyimpang tanpa ada yang tahu.

---

## Permukaan klien (jumlah deklarasi panggilan, bukan jumlah rute unik)

| Klien | Panggilan/endpoint | Catatan |
|---|---|---|
| `frontend/` (customer web) | 12 pemanggilan | jauh lebih sedikit dari permukaan backend — kemungkinan besar banyak fitur hanya ada di Android |
| `admin-dashboard/` | 44 pemanggilan | |
| `merchant-web/` | 2 pemanggilan | mencurigakan kecil untuk 85 rute merchant-service; **perlu verifikasi** apakah merchant-web memang masih kerangka |
| `landing-page/` | 6 pemanggilan | statis, wajar |
| `android-app/` (kurir) | 88 deklarasi Retrofit | |
| `android-app-customer/` | 135 deklarasi Retrofit | klien terbesar |
| `android-app-merchant/` | 77 deklarasi Retrofit | |

Perbedaan skala ini (Android customer 135 vs customer web 12) berarti **paritas web dan Android
bukan hal yang diasumsikan tercapai** — perlu dibandingkan per fitur sebelum menyimpulkan.

---

## Matriks fitur (status per permukaan)

Kolom: B=backend, O=OpenAPI, CW=customer web, AD=admin dashboard, MW=merchant web,
AK=Android kurir, AC=Android customer, AM=Android merchant.
`NC` = NOT_CHECKED pada pengukuran ini.

| Fitur | B | O | CW | AD | MW | AK | AC | AM | Prioritas |
|---|---|---|---|---|---|---|---|---|---|
| Auth & OTP | ADA (`auth-service`) | ADA | NC | NC | NC | NC | NC | NC | **P0** |
| Onboarding & KYC kurir | ADA (`auth-service`) | ADA | NC | NC | — | NC | — | — | **P0** |
| Dispatch | ADA (`order-service`) | ADA | NC | NC | — | NC | NC | — | **P0** |
| Tracking | ADA (`order-service`) | ADA | NC | NC | — | NC | NC | NC | **P0** |
| Pembayaran & dompet | ADA (`payment-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | **P0** |
| Refund & settlement | ADA (`payment-service`, `order-service`) | **BELUM** | — | NC | NC | — | — | — | **P0** |
| Notifikasi | ADA (`notification-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| SOS & keselamatan | NC | **BELUM** | NC | NC | — | NC | NC | — | **P0** |
| Dukungan | ADA (`support-ai-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| Admin keuangan | NC | **BELUM** | — | NC | — | — | — | — | **P0** |
| Iklan | ADA (`ads-service`) | **BELUM** | NC | NC | NC | — | NC | NC | P2 |
| Pencarian | ADA (`search-service`) | **BELUM** | NC | NC | NC | — | NC | NC | P2 |
| Developer platform | ADA | ADA | — | — | — | — | — | — | P2 |
| ML | ADA (`ml-service`) | **BELUM** | — | — | — | — | — | — | P2 |
| Ride | ADA (`order-service`) | ADA (`docs/ride-hailing`) | NC | NC | — | NC | NC | — | **P0** |
| Paket on-demand | ADA | ADA | NC | NC | — | NC | NC | — | **P0** |
| Makanan | ADA (`merchant-service`) | **BELUM** | NC | NC | NC | NC | NC | NC | P1 |
| Tambal ban | NC | **BELUM** | NC | NC | NC | NC | NC | — | P1 |
| Towing | NC | **BELUM** | NC | NC | NC | NC | NC | — | P1 |
| Agregator 3PL | ADA (`integration-gateway`) | **BELUM** | NC | NC | — | NC | NC | — | P1 |
| Market launch readiness | ADA (sebagian) | **BELUM** | NC | NC | NC | NC | NC | NC | FASE 4 |

Angka `NC` di atas adalah keadaan sebenarnya pengukuran ini: matriks baru mengukur **backend,
kontrak, dan skala klien**. Sel klien belum diperiksa satu per satu, dan itu berarti pekerjaan
Fase 1 dan 2 masih di depan — bukan sudah selesai.

---

## Party matrix (AGENTS.md §15.2)

| Alur | Para pihak |
|---|---|
| Ride | customer, driver, admin/ops, webhook pembayaran |
| Paket P2P | pengirim, kurir, penerima, admin |
| Makanan | customer, merchant, kurir, admin |
| Tambal ban & towing | customer, provider driver, admin |
| Agregator 3PL | customer, Tembus, webhook 3PL, admin |

Cakupan test skenario (`*_scenario_test.go`, `make test-scenarios`): **NOT_CHECKED** —
perlu diinventaris apakah berkas skenario sudah ada.

---

## Checklist yang dipakai ulang (bukan dibuat baru)

- `docs/LANCAR — Production Checklist.md`
- `docs/PRODUCTION_SECURITY_VERIFICATION_CHECKLIST.md`
- `docs/MOBILE_SMOKE_TEST_CHECKLIST.md`
- `docs/on-demand-fcm-staging-checklist.md`
- `docs/ROADMAP_EXTERNAL_ACCESS_CHECKLIST.md`
- `docs/accessibility/wcag-2.1-aa-web-checklist.md`

---

## Langkah berikut (Fase 1)

1. Verifikasi tangan authz pada lima service ber-GATED nol.
2. Ekstrak panggilan API dari klien dan cocokkan dengan daftar rute → `docs/bug-sweep/FE-BE-API-DRIFT.md`.
3. Bangkitkan spec untuk `payment-service` dan `merchant-service` lebih dulu (dua permukaan uang),
   lalu tambahkan gerbang CI yang gagal bila handler dan spec menyimpang.
