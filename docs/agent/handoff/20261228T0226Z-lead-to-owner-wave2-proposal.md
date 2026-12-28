# Handoff — usulan pembagian Gelombang 2 (tiga berkas merchant)

Dari: lead (area B) · Untuk: owner
Waktu: 2026-12-28T02:26Z
Status: **menunggu persetujuan owner. Belum ada kode yang dipecah.**

Dasar aturan: `GOAL-LINE-BUDGET.md` §"Gelombang 2" — *"Baca isinya dulu, usulkan nama file, lalu tunggu
persetujuan owner."* Syarat mulainya sudah terpenuhi: LB-000 sampai LB-005 COMPLETE
(`4dd39796`, `ac243313`, `e2dd577f`, `58a5e8e4`, `20b68460`, `3b3e1159`, diverifikasi LB-002 di
`d1ba6ff8`).

## Ukuran sekarang (VERIFIED, metode gate: `wc -l`)

| Berkas | Baris | Deklarasi top-level | Baseline |
|---|---|---|---|
| `backend/merchant-service/internal/service/merchant_menu_service.go` | 1179 | 39 | 1179 |
| `backend/merchant-service/internal/service/merchant_access_service.go` | 388 | 17 | 388 |
| `backend/merchant-service/internal/service/merchant_order_service.go` | 379 | 15 | 379 |

Baris dihitung dengan metode gate (`scripts/line_budget.py` → `splitlines()`), sama dengan
`wc -l`. Jumlah deklarasi dari pemindaian `^(func|type|const|var)` pada berkas yang sama.
Ketiga angka **sama persis** dengan baseline, jadi belum ada yang menyusut dan belum ada yang tumbuh.

Ketiganya **bukan** bagian LB-004: LB-004 memecah `merchant_service.go` (kini 40 baris) dan delapan
berkas turunannya sudah ≤300. Ketiga berkas ini adalah sisa yang tercatat di baseline sejak sebelum split,
jadi memecahnya menurunkan baseline, bukan menaikkannya.

## Usulan 1 — `merchant_menu_service.go` (1180 → 6 berkas)

| Berkas baru | Rentang asal | Isi (dari pembacaan deklarasi) | ±baris |
|---|---|---|---|
| `merchant_menu_service.go` | 1-29 + 273-423 | header/import; helper bersama: `slugifyMenuCategory`, `resolveMenuCategory`, `validateMenuImageInput`, `buildMenuImages`, `buildMenuSchedules`, `validMenuLifecycleStatus`, `valueOrEmpty`, `categoryIDPtr` | 181 |
| `merchant_menu_outlet.go` | 30-210 | `requireMenuGovernance`, `requireMenuOutletOverrideRepository`, `resolveMenuOutletScope`, `validateMenuOutletOverrideRequest`, `menuOutletOverrideFingerprint`, `ListMenuItemOutletOverrides`, `UpsertMenuItemOutletOverride` | 181 |
| `merchant_menu_catalog.go` | 211-272 + 802-918 | `GetCatalogReadiness`, `ListCatalogPublications`, `PublishCatalog`, `RollbackCatalog`; kategori (`CreateMenuCategory`, `ListMenuCategories`, `UpdateMenuCategory`); `ModerateMenuItem` | 179 |
| `merchant_menu_item.go` | 424-643 | `CreateMenuItem`, `UpdateMenuItem`, `DeleteMenuItem` | 220 |
| `merchant_menu_inventory.go` | 644-801 | `SetMenuItemAvailability`, `UpdateMenuInventory`, `nextInventoryReset`, `ListMenuItems`, `GetMenuItemVariants`, `ReplaceMenuItemVariants` | 158 |
| `merchant_menu_csv.go` | 919-1180 | `ImportMenuCSV`, `PreviewMenuCSV`, `importMenuCSV`, `normalizeCSVColumn`, `firstCSVColumn`, `csvValue` | 262 |

Alasan pengelompokan: outlet override, katalog/kategori, item, inventaris, dan CSV adalah lima alur yang
berbeda dan tidak saling memanggil kecuali lewat helper bersama — helper itulah yang tinggal di berkas
induk. `ModerateMenuItem` digabung dengan katalog karena ia satu-satunya jalur moderasi dan hanya 24 baris;
memisahkannya menghasilkan berkas yang terlalu kecil untuk sepadan.

## Usulan 2 — `merchant_access_service.go` (389 → 5 berkas)

| Berkas baru | Rentang asal | Isi | ±baris |
|---|---|---|---|
| `merchant_access_service.go` | 1-122 | struct, `NewMerchantAccessService`, `ownerMerchant`, `CreateBranch`, `ListBranches`, `portalCapabilities` | 122 |
| `merchant_access_portal.go` | 123-229 | `GetPortalContext` | 107 |
| `merchant_access_branch.go` | 230-280 | `UpdateBranch`, `AssignStaffBranches`, `ListStaffBranches` | 51 |
| `merchant_access_session.go` | 281-345 | `newSessionToken`, `CreateDeviceSession`, `authorizeFromContext`, `AuthorizeDeviceSession`, `RevokeDeviceSession` | 65 |
| `merchant_access_approval.go` | 346-389 | `CreateSecurityApproval`, `ApproveSecurityApproval` | 44 |

Catatan: `CreateBranch` dan `ListBranches` sengaja tetap di berkas induk bersama `ownerMerchant`, karena
keduanya memakai helper otorisasi itu; `UpdateBranch` dan sisanya butuh helper yang sama lewat method
receiver, jadi tetap sah dipisah ke berkas lain dalam paket yang sama.

## Usulan 3 — `merchant_order_service.go` (380 → 4 berkas)

| Berkas baru | Rentang asal | Isi | ±baris |
|---|---|---|---|
| `merchant_order_service.go` | 1-182 | header; `AcceptOrder`, `RejectOrder`, `CancelOrder`, `cancelFoodOrderThroughOrderService`, `MarkReady`, `triggerOrderMatching` | 182 |
| `merchant_order_reject.go` | 183-249 | `rejectReasonEnum`, `normalizeRejectReason`, `rejectReasonLabel`, `triggerRefundOnMerchantReject` | 67 |
| `merchant_order_notify.go` | 250-326 | `notifyCustomerAccepted`, `notifyCustomerRejected` | 77 |
| `merchant_order_query.go` | 327-380 | `ListOrders`, `GetOrderCounts`, `GetOrderDetail` | 54 |

`triggerRefundOnMerchantReject` menyentuh uang → berkas `merchant_order_reject.go` perlu tag
`[REVIEW:money]` saat commit, dan `merchant_access_*` (sesi perangkat, persetujuan keamanan) perlu
`[REVIEW:authz]`.

## Aturan yang akan saya patuhi saat mengeksekusi

1. **Pindah kode saja.** Tanpa rename simbol publik, tanpa ubah logika, tanpa merapikan. Paket tetap
   `package service`, jadi import pemanggil tidak berubah.
2. Satu berkas sumber = satu TASK-ID (`LB-006`, `LB-007`, `LB-008`) = satu claim = satu commit.
3. Sebelum mengubah: jalankan `go build ./... && go vet ./... && go test ./...` di `merchant-service` dan
   catat hasilnya. Kalau sudah merah, saya laporkan dulu, tidak menambal.
4. Daftar deklarasi sebelum/sesudah harus identik (dibuktikan dengan pemindaian nama + jumlah).
5. `bash scripts/check-line-budget.sh` harus menurunkan baseline untuk ketiga berkas ini, dan
   `--update` dijalankan agar entri ikut turun.
6. Bug yang ketemu dicatat sebagai FOLLOW_UP, tidak diperbaiki di task ini.

## Yang perlu Anda putuskan

1. Setuju dengan pembagian di atas, atau ada berkas yang ingin dikelompokkan berbeda?
2. Boleh saya menggabungkan usulan 3 (`merchant_order_service.go`, 4 berkas) dan usulan 2
   (`merchant_access_service.go`, 5 berkas) dalam satu ronde, atau dikerjakan satu per satu menunggu
   review?
3. Untuk `merchant_menu_service.go` (6 berkas, menyentuh CSV import dan moderasi) — mau dipisah per
   commit kecil (outlet → katalog → item → inventaris → CSV) atau satu commit pemecahan penuh?
