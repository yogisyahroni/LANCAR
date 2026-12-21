# Smoke repository ride (order-service)

**Tanggal:** 2026-12-21
**Test:** `backend/order-service/internal/repository/ride_repository_smoke_test.go`,
`ride_pricing_vehicle_smoke_test.go`, `ride_abuse_smoke_test.go`
**Perintah:**
```
TEMBUS_ORDER_SERVICE_TEST_DATABASE_URL=postgres://... \
  go test ./internal/repository/ -run 'TestRide.*Smoke' -count=1 -v
```

## Mengapa smoke ini ada

Sebagian besar test repository ride hanya memakai `sqlmock`, yang mencocokkan SQL
sebagai regex dan **tidak pernah mengirim pernyataan ke Postgres**. Itu sebabnya
seluruh kelas galat skema — kolom tidak ada, tipe tidak cocok, pelanggaran FK,
constraint — tidak terlihat sama sekali dari test yang hijau.

Smoke ini memanggil metode repository ke Postgres sungguhan dengan fixture sah.
Enam jalur dieksekusi dan **semuanya PASS** pada database bermigrasi penuh:

```
--- PASS: TestRideAbuseAppealRepositorySmoke (0.74s)
--- PASS: TestRidePricingRepositorySmoke (0.07s)
--- PASS: TestRideVehicleRepositorySmoke (0.04s)
--- PASS: TestRideAudioRepositorySmoke (0.50s)
--- PASS: TestRideBookedPassengerRepositorySmoke (0.55s)
--- PASS: TestRideLostItemRepositorySmoke (0.43s)
```

## Cakupan per repository

| Repository | Metode yang dieksekusi | Bukti sebelumnya | Sekarang |
|---|---|---|---|
| `ride_abuse_appeal_repository.go` | `RecordRideAbuseEscalation`, `GetRideAbuseEscalation`, `CreateRideAbuseAppeal`, `GetRideAbuseAppeal`, `ListPendingRideAbuseAppeals`, `DecideRideAbuseAppeal` | mock saja | **integrasi PASS** |
| `ride_pricing_repository.go` | `CurrentPolicy`, `PublishPolicy`, `UpsertTariffBand`, `TariffBand`, `ListTariffBands`, `RecentConfigAudit`, `SetPromoBudget`, `PromoBudget` | mock saja | **integrasi PASS** |
| `ride_vehicle_repository.go` | `CatalogModels`, `CurrentServiceClassRules`, `RideEligibleVehicles`, `AddCatalogModel`, `DeclaredAccessibilityForCouriers`, `ClassifyAndStore`, `OverrideServiceClass`, `SetVerificationStatus` (test terpisah) | mock saja | **integrasi PASS** |
| `ride_audio_repository.go` | `OpenRideAudioSession`, `SaveRideAudioConsent`, `ListRideAudioConsents`, `StoreRideAudioUpload`, `GetRideAudioRecording`, `LoadRideAudioCiphertext`, `AttachRideAudioIncident`, `WriteRideAudioAudit`, `PurgeExpiredRideAudio` | tidak ada | **integrasi PASS** |
| `ride_booked_passenger_repository.go` | `SaveRideBookedPassenger`, `GetRideBookedPassenger`, `MarkRideBookedPassengerNotified`, `PurgeRideBookedPassengerPhone`, `PurgeExpiredRideBookedPassengerPhones` | mock saja | **integrasi PASS** |
| `ride_lost_item_repository.go` | `CreateRideLostItemCase` | mock saja | **integrasi PASS** |

Semua metode publik pada tujuh berkas `ride_*` kini tercakup, kecuali satu:
`ride_lost_item_repository.go` punya satu metode publik (`CreateRideLostItemCase`) dan tercakup
penuh. `ride_waiting_contract_sweep_repository.go` berisi **fungsi paket** berbasis `*sql.Tx`
(bukan metode repository) yang sudah punya integration test ber-DB
(`ride_waiting_contract_sweep_integration_test.go`).

`AttachRideAudioIncident` dan dua metode vehicle (`ClassifyAndStore`,
`OverrideServiceClass`) awalnya belum tercakup smoke ini. Ketiganya ditambahkan setelah
run CI pertama hijau — bukan karena ada bug, tetapi karena objektifnya "setiap metode
publik", dan menutupnya dengan setengah cakupan akan membuat dokumen ini salah.

`ClassifyAndStore` menuntut katalog yang cocok dengan rule aktif: `RH_MOTOR_NYAMAN`
mensyaratkan `engine_cc >= 150`, `RH_MOTOR_HEMAT` `<= 149`. Tanpa `engine_cc` pada
katalog, tidak ada rule yang cocok dan repository menolak dengan
"matches no service class rule" — fixture yang kurang, bukan bug.

## Cleanup fixture: dibuktikan, bukan diasumsikan

Versi pertama cleanup ini menyebut tiga tabel yang **tidak pernah ada**
(`ride_lost_item_cases`, `ride_audio_uploads`, `ride_audio_sessions`) dan menelan
galatnya dengan `_, _ =`. Akibatnya baris fixture tidak pernah terhapus, dan hal itu
tidak terlihat di lokal. Yang menemukannya justru gate PREPARE, sebagai `42P01` di CI
(run `8bae4677`).

Setelah nama tabel diperbaiki (`disputes`, `ride_audio_recordings`) dan rantai FK
dilengkapi (`merchant_statement_entries`, `refunds`, `order_events`), cleanup diuji
pada **database bersih** yang baru dimigrasi penuh + seed:

| Tabel | Sisa baris setelah run |
|---|---:|
| `orders` (`rsm-%`) | 0 |
| `users` (`Ride Smoke%`) | 0 |
| `merchants` | 0 |
| `disputes` | 0 |
| `ride_audio_recordings` | 0 |
| `ride_booked_passengers` | 0 |
| `order_legs` | 0 |
| `ride_tariff_bands` (`SMK01`) | 0 |

Keenam smoke PASS pada database itu, dan tidak satu pun baris fixture tertinggal.

## Tidak ada bug repository yang ditemukan — dan itu bukan alasan untuk puas

Keenam smoke lulus setelah fixture diperbaiki. Kegagalan yang muncul **semuanya
kekurangan fixture saya sendiri**, dan dicatat supaya tidak terbaca sebagai bug:

| Gejala | Penyebab sebenarnya |
|---|---|
| `orders_canonical_service_category_check` | `service_category` untuk ride harus `ride_hailing`, bukan `ride` |
| `orders_service_sub_type_check` | tidak ada subtipe ride; nilainya harus `NULL` |
| `ride_audio_recordings_courier_id_fkey` | FK menunjuk `users`, bukan `courier_profiles` |
| `ride_lost_item: category must be "barang_hilang"` | konstanta domain, bukan teks bebas |
| `ride_audio_recordings_sha256_check` | wajib hex 64 karakter |
| `ride vehicle_type "motor" is not supported` | konstanta bernilai `"MOTOR"`/`"CAR"` |
| `zone_code must be 1-8 characters` | `smoke-zone` terlalu panjang |
| `requires source_ref unless it is a fixture` | jalur sahnya `IsFixture: true`, bukan memalsukan verifikasi |
| `matches no service class rule` | katalog butuh `engine_cc` agar cocok dengan rule aktif |

Kolom terakhir sengaja memakai `IsFixture: true` yang memang disediakan domain.
Memalsukan `source_ref`/`verified_by` hanya agar test lulus akan menulis klaim
verifikasi palsu ke dalam data.

## Tinjauan evidence task ride berstatus COMPLETE

Diperiksa: `docs/task-evidence/UX-RIDE-2026-003.md`,
`UX-AUTH1-2-AGG1-RIDE1.md`, `UX-CHAT2-CALL1-RATE1-PRM1-NOTIF1-RIDE2.md`.

**Tidak ada status yang diturunkan.** Ketiganya mengklaim pekerjaan **klien**
(Android/Kotlin: `OrderViewModel`, `ChatViewModel`, `OrderActionPolicy`, `BUILD
SUCCESSFUL`), dan tidak ada satu pun yang mengklaim bukti dari repository ride Go.
Dua di antaranya hanya *menyebut* backend sebagai catatan atau gap
(`payment_method` belum ada di backend; funnel runtime event butuh backend
analitik) — itu pernyataan tentang kekurangan, bukan bukti test yang salah.

Karena tidak ada klaim backend-repository di evidence ride mana pun, tidak ada
yang perlu diturunkan. Seandainya nanti ada evidence yang mengklaim perilaku
repository ride berdasarkan `sqlmock`, smoke inilah pengganti buktinya.
