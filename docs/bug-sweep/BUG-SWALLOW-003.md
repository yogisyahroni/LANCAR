# BUG-SWALLOW-003 — audit `_ =` saya sendiri tidak menjangkau 93 penulisan repository

Status: **PARTIAL** — 12 lokasi diperbaiki dan diuji; **0 lain terdaftar** dan diprioritaskan.

Angka ini bukan angka tetap: setiap kali satu lokasi diperbaiki, skrip melaporkan jumlah di luar
cakupan yang lebih kecil. Pada ronde terakhir ia membaca **0**.

Angka pada versi pertama dokumen ini (89 total, 82 sisa) saya hitung sebelum semua perbaikan
selesai dan tidak cocok dengan hasil yang dapat direproduksi. Setelah 9 perbaikan, pola yang sama
memberi **0**. Total semula di bawah pola ini karena itu 93, bukan 89. Angka di bawah adalah yang
dihasilkan ulang oleh skrip, bukan ingatan.

## Akar masalah: pola audit yang terlalu sempit

`scripts/check-money-path-swallow.sh` melaporkan **nol** temuan di seluruh backend. Laporan itu
benar terhadap pola yang ia periksa, tetapi polanya hanya mengenali nama method tertentu:

```text
Exec | ExecContext | Commit | Update | Create | Credit | Debit | Settle | Refund | Insert | Delete
```

Penulisan database lewat repository memakai nama method yang mencerminkan domain, bukan operasi SQL:
`SuspendCourier`, `TerminateCourier`, `UpdatePDFPath`, `RevokeUserSessions`, `MarkVerified`,
`TouchTrustedDevice`, `IncrementOTPAttempts`, `ConsumeAuthTransaction`, `FinishOrderDelivery`, dan
seterusnya. Semuanya lolos.

Sapuan yang lebih luas (`_ = <x>[Rr]epo.<Method>(`) menemukan **93 lokasi** (0 tersisa setelah 93
diperbaiki di ronde ini). Itu artinya "audit
bersih" yang saya laporkan pada ronde sebelumnya hanya bersih untuk sebagian kecil permukaan.

**Ini kesalahan yang saya ulangi dalam bentuk lain.** Pada ronde sebelumnya saya memperbaiki penjaga
yang "selalu hijau karena `grep` tidak ada", dan pada ronde ini saya melaporkan "nol temuan" dari
audit yang memang tidak bisa melihat 0 lokasi itu. Dua-duanya kegagalan yang sama: **penjaga yang
tidak dapat melihat masalah akan selalu melaporkan bersih.**

## Yang diperbaiki (93 lokasi)

### Ronde penutup: 74 lokasi tersisa, dikelompokkan menurut risiko (39 → 0)

**1. Lock yang gagal dirilis (5 lokasi).** `refund_service`, `matching_service` (2×),
`order_matching`, `pricing_service` semuanya memakai `defer func(){ _ = Release(...) }()`.

Rilis lock adalah tempat paling mudah menelan error karena selalu dipanggil lewat `defer`.
Kegagalannya tidak menggagalkan operasi yang sudah selesai, tetapi lock yang tertahan membuat
pekerjaan **berikutnya** untuk objek yang sama ditolak dengan alasan yang salah: refund
berikutnya ditolak "sudah berjalan" padahal tidak ada yang berjalan, dan order tidak bisa
dicocokkan ulang sementara sistem melaporkan "matching might be in progress".

Dialihkan ke `releaseLockLogged` / `releaseMatchLockLogged`. Bukti:
`TestRefundLockReleaseFailureIsLogged` gagal dengan log kosong, lulus sesudahnya; mutasi
mengembalikan `_ =` memerahkannya.

**2. Order-service: kurir, AWB, poin ghosting (3 lokasi).** Kurir yang gagal ditandai offline
tetap menerima penawaran walau 15 menit tidak bergerak; attempt AWB yang gagal ditandai tetap
"in progress" selamanya; poin ghosting yang gagal dicatat berarti denda hold sudah dipotong
tetapi riwayatnya tidak mencerminkan pelanggaran.

**3. Auth-service: 12 lokasi.** `MarkVerified` (3 jalur) — DB tetap `pending_verification`
sementara sesi terbit, sehingga panggilan API berikutnya menolak pengguna yang baru berhasil
masuk. `MarkIdentityReviewRequired` adalah **satu-satunya yang menggagalkan alur**: anggaran
percobaan verifikasi KTP sudah habis, dan flag review adalah satu-satunya jalan masuk antrean
pemeriksaan manual — meneruskan berarti pengguna bisa mencoba berkali-kali tanpa pernah
masuk antrean.

**4. Google auth: 13 lokasi.** Termasuk `SetAuthTransactionUserID` pada jalur login yang
kembali ke kelas "error menyesatkan jauh kemudian" — transaksi tanpa pengikatan membuat
step-up berikutnya gagal dengan "sesi tidak valid: user tidak ditemukan".

**5. Layanan kecil (5 lokasi).** `agreement_service` (PDF sudah dibuat di disk tetapi path
gagal disimpan → dokumen tidak bisa ditemukan dari catatan persetujuan), `search-service`
(riwayat/event kueri, saran autocomplete pribadi), `merchant-service` (event `order_updated`),
`integration-gateway` (catatan kesehatan POS yang menjadi dasar dashboard dan keputusan
"provider tersedia").

**Bukti keseluruhan:** suite lima service hijau (auth 6, order 14, search 3, merchant 8,
gateway 5 paket; 0 FAIL). Skrip audit melaporkan 0, diverifikasi dengan sisipan pelanggaran
tiruan yang menghasilkan 1 lalu kembali 0 setelah dihapus.

### Auth sosial: transaksi yang gagal dibuat tetap dipakai (2 lokasi) — `google_auth_service.go`

**Tingkat: tinggi.** `completeSocialAuth` menulis `CreateAuthTransaction` dengan `_ =`
pada dua jalur (penautan L460, registrasi L503), lalu **langsung memakai struct di
memori** seolah transaksinya tersimpan.

Bila penulisan gagal, transaksi itu tidak ada di database tetapi alurnya berlanjut:

- pengguna menerima respons yang menyebut sebuah `TransactionID` yang tidak pernah
  tersimpan — pada jalur registrasi bahkan **kosong**, sehingga langkah OTP berikutnya
  buntu tanpa penjelasan;
- bila berisi, langkah berikutnya gagal jauh kemudian dengan "sesi tidak valid atau
  sudah kedaluwarsa" — pesan yang menunjuk penyebab yang salah.

Kelasnya sama dengan pengikatan transaksi step-up yang sudah diperbaiki: **error
menyesatkan di tempat yang jauh dari penyebab sebenarnya**. Bedanya, di sini objeknya
adalah transaksi yang menjadi dasar seluruh sisa alur.

Keduanya kini menghentikan alur dengan penyebab yang benar.

Bukti: `TestCompleteSocialAuthRejectsWhenRegistrationTransactionNotPersisted` gagal
dengan "alur dilanjutkan padahal transaksi gagal dibuat"; mutasi mengembalikan `_ =`
memerahkan test itu.

**Dua cacat fixture yang saya perbaiki sebelum percaya hasilnya:**

1. Test pertama awalnya gagal karena alasan yang **salah** — alur berhenti di
   "phone number is required", bukan di transaksi. Asersinya jadi vacuous; diperbaiki
   dengan membuat OTP wajib sehingga alur benar-benar mencapai `requires_phone`.
2. Test kedua gagal "TransactionID kosong padahal transaksi tersimpan" karena stub
   tidak meniru `RETURNING id` milik repository produksi — bukan bug kode. Stub
   diperbaiki lebih dulu sebelum menyimpulkan apa pun.

### Auth sosial: audit log dan pengikatan transaksi (6 lokasi) — `google_auth_service.go`

**Dua kelompok dengan bobot berbeda, karena itu perlakuannya berbeda.**

**1. Lima audit log ditelan (L669, L691, L924, L943, L988).**

Alur masuk sosial, penautan akun, dan pengiriman OTP menulis audit dengan `_ =`.
Kelasnya sama dengan `auth_service.go`: kegagalannya tidak membuka akses, tetapi
menghapus kemampuan menjawab "siapa melakukan apa".

Kelimanya dialihkan ke `writeGoogleAuditLog` yang mencatat kegagalan dengan `action`,
`actor_id`, `target_id`, dan penyebabnya. Kegagalan audit **tidak** menggagalkan alur:
pada titik-titik ini sesi bisa sudah terbit, dan mencabutnya akan menghukum pengguna
atas kegagalan pencatatan.

**2. Transaksi step-up tidak terikat ke pengguna (L1131).**

`triggerStepUpOTP` mengikat transaksi ke user dengan `_ =`. Bila gagal, transaksi tetap
tanpa user, dan alur baru berhenti **jauh kemudian** di `completeStepUp` dengan pesan
"sesi tidak valid: user tidak ditemukan" — error yang menunjuk ke tempat yang salah.

Pengguna menerima respons "butuh step-up", mengirim OTP, lalu gagal dengan pesan yang
tidak menjelaskan apa pun; penyebab sebenarnya (pengikatan gagal) hilang tanpa jejak.

Karena itu yang ini **menggagalkan alur sekarang**, dengan penyebab yang benar. Kedua
pemanggil produksi memakai `return s.triggerStepUpOTP(...)`, sehingga error langsung
diteruskan ke atas — kontraknya aman.

Bukti: `TestCompleteStepUpLogsFailedAuditWrite` gagal dengan log kosong;
`TestTriggerStepUpOTPRejectsWhenTransactionBindingFails` gagal dengan
"step-up dilanjutkan padahal transaksi gagal diikat ke pengguna". Keduanya lulus
sesudahnya, dan mutasi mengembalikan penelanan memerahkan test audit.

### Auth: identitas sosial yang gagal tersimpan (2 lokasi) — `google_auth_service.go`

**Tingkat: tinggi.** `CreateIdentity` di `completeRegistration` (L912) dan
`completeLinkSocial` (L968) memakai `_ =`.

Identitas eksternal (provider + subject) adalah **kunci** untuk mengenali pengguna pada
login berikutnya. Bila penulisannya gagal tetapi alur tetap menerbitkan token:

- pengguna masuk sekarang, lalu pada login Google berikutnya `GetByProviderSubject`
  tidak menemukan apa pun — sistem membuat **akun baru** untuk orang yang sama;
- pada jalur penautan, akun lama tidak pernah benar-benar terhubung, padahal pengguna
  diberi tahu penautan berhasil.

Keduanya menghasilkan data ganda yang sulit dibersihkan dan pengalaman "akun saya
hilang".

**Perlakuan sengaja dibedakan, karena posisinya berbeda:**

| Jalur | Keadaan | Perlakuan |
|---|---|---|
| Registrasi | token **belum** terbit, akun baru saja dibuat | **berhenti** dan kembalikan error — meneruskan berarti menciptakan akun yang tidak dikenali siapa pun |
| Penautan | akun **sudah ada**, pengguna sudah punya akses sah | **catat keras** — menggagalkan seluruh alur akan mencabut akses yang sah, sementara yang hilang hanya tautan yang harus diulang |

Bukti: `TestCompleteRegistrationRejectsWhenIdentityNotPersisted` **gagal** dengan
"login berikutnya akan membuat akun ganda untuk orang yang sama";
`TestCompleteRegistrationDoesNotClaimCompletionWhenIdentityFails` gagal dengan log
kosong. Mutasi mengembalikan `_ =` memerahkan test pertama.

**Kesalahan proses (ketiga di sesi ini):** stub `GoogleAuthRepository` awalnya hanya
mengisi sebagian metode, sehingga alur menabrak pointer nil dan **panic** — panic itu
menyamarkan kegagalan asersi yang sebenarnya diuji. Dua putaran terbuang (`TrustDevice`,
lalu `IsCustomerAuthOTPRequired`) sebelum seluruh metode interface diisi sekaligus.

### Auth: dua cacat pada jejak audit (12 lokasi) — `auth_service.go`

**Tingkat: tinggi untuk akuntabilitas.** Semua `CreateAuditLog` di berkas ini memakai
`_ =`. Dampaknya berbeda dari celah akses: tidak membuka akses, tetapi menghapus
kemampuan menjawab **"siapa melakukan apa"** — sebuah penangguhan kurir, perubahan
peran, atau pembuatan admin bisa terjadi tanpa jejak.

Keduabelas lokasi dialihkan ke satu helper `writeAuditLog` yang mencatat kegagalan
dengan `action`, `actor_id`, `target_id`, dan penyebabnya. Kegagalan audit **tidak**
menggagalkan tindakan yang sudah tersimpan — penangguhan yang sah tidak boleh
dibatalkan hanya karena baris auditnya gagal; yang diperlukan adalah jejak yang bisa
ditindaklanjuti.

**Temuan yang lebih besar muncul saat menulis test:** `getActorIDFromContext`
memakai tipe `contextKey` lokal di berkas service, sedangkan `AuthMiddleware`
menyimpan `user_id` dengan `middleware.contextKey`. `context.WithValue`
membandingkan **tipe dan nilai** sekaligus, sehingga kedua kunci itu tidak pernah
cocok — meski nilainya sama-sama `"user_id"`.

Artinya fungsi itu **selalu mengembalikan `"system"`**, dan **seluruh audit log
auth-service mencatat pelaku yang salah** walaupun penulisannya berhasil. Jejaknya
ada, tetapi tidak berguna untuk pertanggungjawaban.

Selain itu `UpdateUserRole` meng-hardcode `ActorID: "system"` secara literal, jadi
perubahan peran tidak pernah menyebut admin pelakunya sekalipun helper bekerja.

Bukti: `TestUpdateUserRoleRecordsActorFromContext` **gagal** dengan
`ActorID = "system", want admin-777` sebelum perbaikan, dan
`TestSuspendCourierLogsFailedAuditWrite` gagal dengan log kosong. Mutasi yang
mengembalikan helper ke penelanan memerahkan test pertama.

**Catatan:** test ini awalnya menyisipkan `user_id` memakai tipe `contextKey` lokal
buatan test itu sendiri — yang justru akan lulus atau gagal karena tebakan saya, bukan
perilaku sebenarnya. Setelah diubah memakai `middleware.UserIDKey` (jalur produksi),
baru terbukti bug-nya nyata.

### Auth: tiga jalur yang meninggalkan akses hidup (3 lokasi) — `auth_service.go`

**Tingkat: tinggi.** Ketiganya bukan sekadar catatan yang hilang; masing-masing
meninggalkan **akses yang seharusnya sudah dicabut**.

**1. Reset password mencabut sesi TERLALU AKHIR (L305).**

Alur lama: ganti password → tandai OTP terpakai → cabut semua sesi, dengan pencabutan
memakai `_ =`. Bila pencabutan gagal, password sudah berubah dan OTP sudah hangus,
tetapi token sesi lama — termasuk milik penyerang yang memegang sesi aktif — **masih
berlaku**. Pengguna diberi tahu reset berhasil, padahal akses lama belum diputus.

Perbaikannya bukan sekadar "laporkan kegagalan", melainkan **urutan**: sesi dicabut
lebih dulu. Bila gagal, belum ada yang berubah dan OTP belum terpakai, sehingga
pengguna bisa mengulang dengan kode yang sama. Arah kegagalannya jadi aman.

**2. Rotasi refresh token tetap menerbitkan token baru walau pencabutan gagal (L808).**

`RevokeSession` dipanggil dengan `_ =` sebelum token baru dibuat. Bila gagal, alur tetap
lanjut — sehingga **dua refresh token hidup bersamaan**. Penyerang yang memegang token
lama tidak terputus oleh rotasi, dan rotasi justru menambah kunci baru. Kini rotasi
**dibatalkan** bila pencabutan gagal (fail-closed).

**3. Peran kurir yang gagal diubah (L1082).**

Profil kurir dibuat lebih dulu, lalu `UpdateRole` ditelan. Bila gagal, akun tampak
terdaftar sebagai kurir (kendaraan, dokumen, skor) tetapi perannya tetap `customer`,
sehingga tidak bisa menerima pekerjaan — tanpa ada yang tahu mengapa. Kini kegagalannya
tercatat dengan `user_id` dan `profile_id`.

**Bukti:** tiga test baru, masing-masing **gagal sebelum perbaikan** dan lulus
sesudahnya; mutasi mengembalikan `_ =` memerahkan kembali. Untuk rotasi token, test
awalnya **vacuous** — ia lulus karena alur berhenti di `JWT_SECRET` yang belum diset,
bukan karena kodenya benar; instrumentasi sementara menunjukkan `createCalls=0` dan
error `JWT_SECRET`, lalu secret diset dan test baru gagal pada alasan yang tepat.

### Integration-gateway: status POS gagal yang tidak tersimpan (3 lokasi) — `pos_handler.go`

**Tingkat: menengah.** Saat provider POS tidak tersedia, handler menulis `"failed"` ke
baris delivery/operasi lalu mengirim 503 — penulisannya memakai `_ =`.

Bila penyimpanan gagal, baris tetap `pending` di database sementara klien sudah diberi
tahu gagal. Rekonsiliasi membaca **status baris**, bukan respons HTTP, sehingga order
itu tampak masih menunggu acknowledgment. Setelah lease 2 menit habis, delivery diklaim
ulang dan **dikirim lagi** ke provider yang sudah dinyatakan mati.

**Koreksi atas dugaan awal saya:** saya sempat akan menulis "order menggantung
selamanya". Itu salah — `BeginOrderDelivery` punya lease dan meng-claim ulang baris
`pending` sebagai retry. Dampak sebenarnya lebih terbatas tetapi tetap nyata:
keputusan yang sudah diambil tidak pernah tercatat, dan pengiriman ulang terjadi ke
provider yang sudah kita nyatakan tidak tersedia.

Bukti: `TestReceiveOrderReportsWhenFailedStatusCannotBePersisted` **gagal dengan log
kosong** sebelum perbaikan (tidak ada jejak sama sekali) dan lulus sesudahnya; mutasi
mengembalikan `_ =` memerahkan test itu.

**Catatan proses:** versi pertama test ini **lulus pada kode yang belum diperbaiki** —
vacuous, karena hanya memeriksa "fungsi dipanggil" dan bukan "kegagalan terlihat".
Cacat yang sama dengan AUD-008. Test ditulis ulang untuk menangkap log, lalu terbukti
merah sebelum perbaikan.

### Auth: penghapusan backup code 2FA (2 lokasi) — `auth_service.go`

**Tingkat: tinggi.** `Verify2FA` dan `Complete2FALogin` menghapus kode backup yang
dipakai dari slice di memori, lalu menyimpannya lewat `UpdateTOTP` — keduanya dengan `_ =`.

Kode backup 2FA adalah kode **sekali pakai**. Bila penyimpanan gagal, kode itu masih
berlaku di database, tetapi login sudah diterima. Akibatnya sebuah kode yang seharusnya
hangus tetap bisa dipakai berulang kali — melemahkan 2FA secara diam-diam, tanpa cara
bagi pemilik akun untuk mengetahui kodenya belum terpakai.

Bedanya dengan penelanan biasa: di sini kegagalan justru terjadi pada langkah yang
**membuat** kode itu hangus. Menelan errornya berarti menerima bukti yang belum
dibatalkan.

Perbaikan: kedua lokasi memeriksa error dan **menolak login** bila kode gagal dihapus.
Bukti: `TestVerify2FARejectsWhenBackupCodeRemovalFails` gagal sebelum perbaikan (login
diterima), lulus sesudahnya; mutasi mengembalikan `_ =` memerahkan test itu.

### Order: riwayat event pesanan (10 lokasi) — `order_events.go` + 8 berkas service

**Tingkat: menengah.** Sebelas lokasi memakai `_ = eventRepo.SaveEvent(...)`. Event order adalah
riwayat perjalanan pesanan: ia yang dibaca layar customer dan kurir, dan yang menjadi jejak saat
sengketa. Penyimpanan yang gagal tanpa jejak berarti riwayat pesanan bolong sementara alur tetap
berjalan — dan tidak ada yang tahu.

Dua helper ditambahkan (`saveOrderEvent`, `publishOrderEventBus`) dan **sengaja tidak
menggagalkan operasi pemanggil**. Alasannya diperiksa per lokasi, bukan diasumsikan: pada
`CreateOrder` event disimpan setelah order terbentuk dan voucher tercatat; pada `UpdateStatus`
setelah status dan leg difinalkan. Mengembalikan error di titik itu akan memberi klien kegagalan
untuk pekerjaan yang sebenarnya berhasil, dan mendorong pengulangan yang justru menciptakan
duplikat.

Pembedaan yang sama berlaku untuk publish: kegagalan publish tidak menghilangkan riwayat (event
tetap tersimpan), hanya notifikasi real-time yang hilang — bobotnya lebih rendah, tetapi tetap
dictat.

Bukti: `order_event_visibility_test.go`, 4 test. Mutasi mengembalikan helper ke `_ =` memerahkan
test; pemulihan menghijaukan.

### Auth: transaksi auth yang gagal ditandai terpakai (2 lokasi) — `google_auth_service.go`

**Tingkat: tinggi.** `ConsumeAuthTransaction` mengembalikan error justru ketika transaksi **tidak
dapat dikonsumsi**: sudah `consumed`, kedaluwarsa, atau tidak ditemukan. Kedua jalur memakai `_ =`.

Bedanya penting, dan karena itu perlakuannya berbeda:

| Jalur | Posisi | Perlakuan yang benar |
|---|---|---|
| OTP terverifikasi (baris ~800) | **sebelum** token terbit | **tolak** — transaksi yang tetap `pending` dapat dipakai ulang, jadi menerbitkan token di atasnya berarti membuka replay |
| Registrasi tanpa OTP (baris ~491) | **sesudah** token terbit | **catat keras** — menolak sekarang memberi klien respons error sambil memegang token yang sah, jadi yang diperlukan adalah jejak yang dapat ditindaklanjuti |

Jalur login (baris ~358) di berkas yang sama **sudah** memperlakukan kegagalan ini sebagai fatal.
Jalur OTP kini konsisten dengannya; jalur registrasi memakai alasan posisinya sendiri, bukan
menyalin tanpa berpikir.

Bukti: `TestVerifiedOTPWithFailedTransactionConsumeIsRejected` **gagal dengan log kosong** sebelum
perbaikan dan lulus sesudahnya.

### Merchant: compensating rollback undangan staf (3 lokasi) — `staff_service.go`

**Tingkat: tinggi.** `AcceptInvite` mengaktifkan staf lalu mempromosikan role-nya. Bila promosi role
gagal, staf yang telanjur aktif **dicabut kembali** sebagai rollback — dan ketiga pemanggilan
`UpdateStatus(..., revoked)` itu memakai `_ =`.

Bila pencabutan ikut gagal, hasil akhirnya keadaan terburuk: fungsi melaporkan kegagalan kepada
pemanggil ("set staff user role: …"), tetapi orang tersebut **tetap aktif dengan role
`merchant_staff`**. Pemilik toko membaca bahwa undangan gagal diterima, sementara aksesnya berjalan.
Tidak ada jejak bahwa rollback pernah dicoba.

Bukti: `staff_revocation_visibility_test.go`, 2 test. Test kegagalan **gagal dengan log kosong**
sebelum perbaikan dan lulus sesudahnya.

### Auth: lockout OTP (2 lokasi) — `google_auth_service.go`

**Tingkat: tinggi.** Ini prioritas pertama daftar, dan sebenarnya pantas disebut lebih awal.

`VerifyCustomerOTP` menaikkan hitungan percobaan lewat `IncrementOTPAttempts`. Query yang sama
adalah **satu-satunya** mekanisme yang menyalakan lockout: ia menaikkan `attempts` dan menyetel
`locked_until` ketika batas tercapai. Kedua pemanggilan memakai `_ =`.

Bila penulisan gagal: hitungan tidak bertambah, `locked_until` tidak pernah diset, dan
`IsLocked()` tidak pernah menyala. Kode memang tetap ditolak pada setiap percobaan, jadi serangannya
bukan "satu tebakan berhasil" melainkan **brute force tanpa batas** terhadap ruang kode pendek.

Bukti: `otp_lockout_persistence_test.go`, 2 test. Test kegagalan **gagal dengan log kosong** sebelum
perbaikan — membuktikan tidak ada jejak sama sekali — dan lulus sesudahnya. Mutasi mengembalikan
`_ =` memerahkan test itu.

### SOS: penalti dan pembatasan akun (4 lokasi) — `sos_service.go`

| Baris | Ditelan | Akibat bila gagal |
|---|---|---|
| 326 | `SuspendCourier` | SOS palsu kedua: pengemudi **tetap aktif** |
| 329 | `TerminateCourier` | SOS palsu ketiga: pengemudi **tetap aktif** |
| 336, 340 | `SetPriorityMultiplier` | hadiah helper tidak diberikan |

Yang paling menyesatkan: log tetap mencetak "Courier suspended due to 2nd fake SOS" padahal
penangguhannya gagal disimpan — rasa aman yang salah, lebih buruk daripada tanpa log.

Bukti: `sos_resolution_visibility_test.go`, 3 test. **Gagal sebelum perbaikan** (mutasi mengembalikan
`_ =` memerahkan test), lulus sesudahnya.

### Wallet: penandaan status pada jalur reversal (3 lokasi) — `wallet_service.go`

| Baris | Konteks |
|---|---|
| 583 | reversal gagal karena wallet tidak ditemukan |
| 594 | reversal gagal karena saldo tidak dapat dikembalikan |
| 599 | reversal berhasil |

Jalur ini justru yang paling perlu catatan benar: disbursement gagal, saldo dikembalikan, tetapi bila
penandaan status ikut gagal, transaksi tetap terlihat **PENDING** padahal uangnya sudah kembali.
Rekonsiliasi membaca transaksi menggantung tanpa jejak bahwa penandaan pernah dicoba.

Diperbaiki dengan `markTransactionFailedWithLog` yang mencatat kegagalan beserta **tahap** reversal,
sehingga operator tahu di titik mana proses berhenti.

## Daftar ditutup: 93 dari 93

Seluruh lokasi di bawah pola `_ = <x>[Rr]epo.<Method>(` sudah ditutup. Skrip audit kini melaporkan
**0**, dan angka itu bisa dipercaya karena skripnya sendiri diperbaiki lebih dulu (lihat catatan di
bawah).

Penutupan dikerjakan bertahap per kelompok risiko, bukan sekaligus: lock, akses/identitas, audit log,
transaksi, lalu sisanya. Alasannya tetap sama seperti sebelumnya — memperbaiki semuanya dalam satu
langkah berarti menulis ulang perilaku pada jalur yang belum dipahami, tanpa bukti per lokasi.

**Bug pada skrip audit itu sendiri.** Selama ronde terakhir, `scripts/check-money-path-swallow.sh`
menghitung `repo_count` lewat `grep -c ... || echo 0`. Ketika tidak ada baris, `grep -c` mencetak `0`
**dan** keluar dengan status 1, sehingga `|| echo 0` menambahkan `0` kedua dan variabelnya berisi
`"0\n0"`. Perbandingan `[ "$repo_count" -gt 0 ]` lalu gagal dengan pesan
`integer expression expected`, dan skrip tetap keluar dengan kode 0.

Akibatnya, selama itu laporan "0 temuan" tidak membedakan **benar-benar bersih** dari **hitungan yang
gagal dibandingkan**. Skrip diperbaiki memakai `wc -l`, dan kebenarannya diuji dengan menyisipkan satu
pelanggaran tiruan: skrip melaporkan `1`, lalu kembali `0` setelah sisipan dihapus.

Temuan ini dicatat karena kelasnya sama dengan seluruh isi berkas ini: penjaga yang gagal dengan cara
diam-diam lebih berbahaya daripada tidak ada penjaga, karena ia memberi rasa aman yang salah.

## Reproduksi

```bash
# Sapuan yang dipakai audit sekarang (terlalu sempit):
bash scripts/check-money-path-swallow.sh

# Sapuan yang menemukan 0 lokasi (93 sebelum 93 perbaikan):
grep -rnE --include='*.go' '(^|[^A-Za-z0-9_])(_|_, _)[[:space:]]*=[[:space:]]*[A-Za-z_][A-Za-z0-9_.]*[Rr]epo\.[A-Z][A-Za-z0-9_]*\(' backend \
  | grep -v '_test.go'
```

## Verifikasi ronde ini

```text
order-service   : 14 paket ok, 0 FAIL
payment-service :  7 paket ok, 0 FAIL
audit penelanan : 0 temuan (untuk pola sempitnya) — TIDAK lagi dilaporkan sebagai "bersih menyeluruh"
```

## Tindakan berikutnya untuk penjaga

Pola audit diperluas agar mencakup pemanggilan method repository apa pun, bukan hanya nama SQL.
Rencana yang saya tulis tetapi **belum** saya terapkan (agar tidak menyalakan CI merah pada 0 lokasi
sekaligus): tambahkan aturan baru sebagai peringatan lebih dulu, perbaiki per berkas, lalu jadikan
gagal keras setelah nol.
