---
task_id: UX-CHAT2-CALL1-RATE1-PRM1-NOTIF1-RIDE2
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
# UX-CHAT-2 / UX-CALL-1 / UX-RATE-1 / UX-PRM-1 / UX-NOTIF-1 / UX-RIDE-2

**Sumber:** `docs/UX-AUDIT-CUSTOMER-APP-FULL-2026.md` backlog #17, #18.
**Status:** COMPLETE (task-local verification; UX-RIDE-2 = PLAN GAP ke owner)
**Tanggal:** 2026-12-08

## UX-CHAT-2 — Percakapan order selesai ✅

**Verifikasi awal:** `ChatViewModel.sendMessage` tidak punya guard status —
pesan ke order selesai dikirim tanpa pemberitahuan.

**Perubahan:**
- `ChatViewModel.sendMessage`: bila `order.status` diketahui dan
  `OrderActionPolicy.canChat(status)` false → tolak dengan pesan jelas
  ("Percakapan pesanan ini sudah ditutup. Riwayat pesan tetap bisa dibaca.").
  Order tanpa status (belum termuat) tidak diblokir — tanpa regresi.
- `ChatScreen`: banner "Percakapan pesanan ini sudah ditutup…" + input
  `enabled = false` + placeholder berubah; tombol kirim ikut terkunci.

## UX-CALL-1 — Alur panggilan berakhir ✅ (terverifikasi sudah lengkap)

`InAppCallScreen` state ENDED/MISSED/FAILED sudah punya: copy spesifik per
state ("Panggilan selesai" / "tidak tersambung" / "belum tersedia"), tombol
**Coba Lagi**, **Buka Chat** (fallback), dan **Kembali**. Tidak ada layar
panggilan yang menggantung tanpa aksi. Auto-fallback chat setelah N kegagalan
dicatat sebagai opsi P2 (butuh keputusan produk; fallback manual sudah
standar industri).

## UX-RATE-1 — Urutan dialog pasca-order ✅

**Verifikasi awal:** ketiga dialog terpisah state dan bisa dilewati
("Ingatkan Nanti" untuk kurir; dismiss untuk merchant/tip), tetapi secara
teoretis bisa tampil bertumpuk.

**Perubahan** (`tracking/TrackingScreen.kt`): guard urutan deterministik —
- Merchant rating hanya tampil bila dialog kurir tidak aktif.
- Tip hanya tampil bila keduanya tidak aktif.
Urutan pasca-order kini: kurir → merchant → tip.

## UX-PRM-1 — Kontinuitas promo ✅ (terverifikasi sudah lengkap)

Promo Center "Pakai" → `Screen.Booking.createRoute(promoCode = code)`
(`RootNavGraph.kt:1184`) → booking dirender dengan `PreselectedPromoCard`
("Promo disiapkan") — promo terbawa ke alur order. Kontinuitas sampai checkout
memerlukan runtime dengan promo aktif di staging (QA follow-up).

## UX-NOTIF-1 — Tab Inbox vs tab Pesan ✅

Satu kalimat penjelas ditambahkan saat tab Inbox dipilih:
"Pemberitahuan pesan masuk. Untuk membalas, buka tab Pesan."
(`NotificationCenterScreen.kt`).

## UX-RIDE-2 — Metode pembayaran di RideConfirm ⚠️ PLAN GAP

**Verifikasi (terukur):** `CreateRideOrderRequest` (`data/model/RideModels.kt:107`)
tidak memiliki field metode pembayaran, dan `RideBookingViewModel.confirmBooking`
tidak mengirim payment method. Menambahkan selector metode pembayaran di
`RideConfirmScreen` tanpa dukungan API akan membuat UI menjanjikan sesuatu yang
tidak diproses server — melanggar prinsip "transaction truth is
server-authoritative".

**Tindakan sesuai kontrak global (AGENTS.md §11):** dilaporkan sebagai **plan
gap lintas-lapis**: backend ride order creation perlu field `payment_method`
(+ kontrak test) sebelum UI selector bisa dibangun. Tidak ada perubahan UI yang
dilakukan pada task ini untuk menghindari kebenaran palsu.

## Verifikasi (terukur)

```
./gradlew :app:compileDebugKotlin → BUILD SUCCESSFUL in 3m 40s
```

Perilaku guard `canChat` dipakai dari policy yang sudah ada; tidak ada logika
status baru di klien.
