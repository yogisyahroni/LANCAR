# KEPUTUSAN DIPERLUKAN — Sumber Kepemilikan Kurir untuk Order Ride

**Status:** MENUNGGU KEPUTUSAN PEMILIK
**Dibuka oleh:** RH-024 (tercatat 2026-12-10), kini memblokir RH-017 no-show/cancel di stack hidup
**Tanggal:** 2026-12-11

---

## 1. Masalah, dibuktikan hidup (bukan teori)

Uji hidup RH-017 (2026-12-11, `docs/task-evidence/RH-017.md`) menemukan:

1. `POST /api/v1/couriers/orders/accept?id=...` **berhasil** mengubah status ke `accepted`,
   tetapi **penugasan kurir tidak tersimpan di mana pun** yang bisa dibaca read model:
   - `orders` tidak punya kolom `courier_id`;
   - `order_legs` untuk order ride **kosong** (0 baris);
   - Transisi accept hanya menjalankan `UPDATE order_legs ... WHERE order_id = $2` —
     tanpa baris, UPDATE itu **no-op senyap**.
2. Akibatnya `order.CourierID` selalu NULL untuk order ride baru, sehingga **semua
   pemeriksaan kepemilikan kurir menolak semua kurir**:
   - `POST /api/v1/ride/orders/{id}/no-show` → 403 `RIDE_NO_SHOW_FORBIDDEN`
   - `POST /api/v1/ride/orders/{id}/cancel` (jalur driver) → terblokir sama
   - detail order untuk kurir (`MayRead`) → terblokir sama
3. Bukti historis: `git log -G "INSERT INTO order_legs"` — **tidak ada satu pun kode
   produksi yang membuat baris leg**. Semua INSERT ada di test fixture dan satu
   migration perbaikan. 29 baris leg yang ada berasal dari data seed/lama.

Ini bukan hanya soal ride: **setiap order baru dari vertikal mana pun** kemungkinan
besar lahir tanpa leg, dan leg adalah sumber `courier_id` untuk read model,
feed kurir, join merchant-service, dan pemicu earnings (`order_legs` punya 6 trigger
earnings/enforcement).

## 2. Fakta skema yang relevan

| Fakta | Detail |
|---|---|
| `order_legs` | `leg_number` (hanya 1 yang pernah terpakai), `courier_id` (berisi **users.id**), `status`, `assigned_fee_idr`, `assigned_at` |
| Pemicu di `order_legs` | 6 trigger: earnings ledger, incentive, enforcement finalize, snapshot earning |
| `orders.preferred_courier_id` | Ada (FK `users.id`, ter-index, migration 2026-07-31), **tidak dibaca/ditulis oleh kode Go mana pun** — kolom mati |
| Read model | `order.CourierID` di-resolve dari subquery `order_legs` (leg 1) di order-service (4 titik) dan join `merchant-service` |
| `GetActiveCourierOrder` | Menanyakan `orders.courier_id` — **kolom tidak ada** (bug 42703, error ditelan sebagai "no chainable trip") |

## 3. Opsi

### Opsi A — `order_legs` sebagai satu-satunya sumber; leg dibuat saat order dibuat *(REKOMENDASI)*

Order creation (repo create) menyisipkan `order_legs (order_id, leg_number=1, status='searching',
assigned_fee_idr=0)` di transaksi yang sama dengan INSERT orders. Accept tetap `UPDATE`
leg (sudah ada), ditambah **guard keras**: jika baris leg tidak ada, transisi gagal
lengkap dengan error eksplisit — bukan no-op senyap.

- **Pro:** single source of truth; read model, feed kurir, merchant join, dan trigger
  earnings tidak berubah; schema sudah dirancang untuk ini (test fixture RH-003/AUD-002
  selalu membuat leg); perubahan paling kecil.
- **Kon:** butuh backfill untuk order aktif yang lahir tanpa leg; bug `GetActiveCourierOrder`
  tetap harus diperbaiki terpisah (join ke leg).

### Opsi B — Denormalisasi: tambah kolom `orders.courier_id`

Accept men-stamp `orders.courier_id` seperti `assigned_at`/`driver_arrived_at`; read
model berpindah ke kolom ini.

- **Pro:** membunuh subquery join; `GetActiveCourierOrder` langsung benar.
- **Kon:** dua sumber kebenaran (`orders.courier_id` vs `order_legs.courier_id`) yang
  harus disinkronkan; trigger earnings tetap memakai leg, jadi sinkronisasi wajib;
  migrasi lebih besar; melanggar prinsip "no duplicate sources of truth".

### Opsi C — Pakai `orders.preferred_courier_id` sebagai kolom penugasan

- **Kon fatal:** makna kolom ini adalah *preferensi pelanggan* (fitur "minta kurir
  favorit"), bukan hasil dispatch. Menyalahgunakan kolom akan membuat fitur preferensi
  mustahil ditambahkan dan menyesatkan pembaca skema. **Tidak disarankan.**

### Opsi D — Tabel assignment baru

- **Kon:** over-engineering untuk MVP (aturan modular-first); duplikat peran `order_legs`.

## 4. Dampak per lapisan bila Opsi A dipilih

| Lapisan | Dampak |
|---|---|
| DB | Migration backfill: buat leg leg-1 untuk semua order pada status aktif (`searching`, `accepted`, `driver_arrived`, `on_trip`, `preparing`, `picked_up`, `in_transit`) yang belum punya leg; rollback = hapus leg yang dibuat migration (ditandai) |
| Backend order-service | INSERT leg di create repo; guard keras di `transitionOrderTx` saat `request.CourierID != ""` dan leg absen; perbaiki `GetActiveCourierOrder` (JOIN order_legs) |
| Backend lain | merchant-service: NO_IMPACT (sudah join leg); admin/earnings: NO_IMPACT |
| Admin web | NO_IMPACT |
| Customer web / merchant-web | NO_IMPACT |
| Android (3 app) | NO_IMPACT pada kontrak API; setelah fix, flow accept di perangkat otomatis menghasilkan penugasan yang terbaca |
| Notifikasi | NO_IMPACT |
| Test | Test integrasi: leg tercipta saat create; accept mengisi courier; no-show/cancel ownership lolos tanpa seed |

## 5. Pertanyaan yang perlu dijawab pemilik

1. **Pilih opsi?** Rekomendasi: **A**.
2. **Nominal biaya batal/no-show (brief 2.9)** — masih nol; diputuskan kapan?
3. **Sumber penugasan untuk multi-leg masa depan** (pickup → dropoff terfragmentasi):
   leg 1 saja untuk sekarang cukup?

Setelah keputusan, pekerjaan implementasinya kecil (± 1 hari termasuk backfill dan
test) dan membuka blokir verifikasi perangkat untuk RH-017, RH-024, RH-027, RH-028.
