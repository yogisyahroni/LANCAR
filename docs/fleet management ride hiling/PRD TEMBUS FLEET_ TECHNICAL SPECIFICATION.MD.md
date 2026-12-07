# **TEMBUS FLEET — TECHNICAL SPECIFICATION** 

Versi 1.0 · Draft Technical Review · 3 Desember 2026 

# **Informasi Dokumen** 

- **Produk:** Project Tembus — Fleet Motor & Fleet Mobil 

- **Dokumen:** Technical Specification 

- **Versi:** 1.0 

- **Backend:** Go 

- **Database:** PostgreSQL 

- **Arsitektur:** Modular Monolith 

- **Status:** Draft untuk technical review dan implementation planning 

# **1. Tujuan dan Ruang Lingkup** 

Dokumen ini menerjemahkan keputusan bisnis Tembus Fleet menjadi spesifikasi teknis yang dapat digunakan oleh backend engineer, frontend/mobile engineer, QA, dan AI coding agent. 

Tembus Fleet adalah modul manajemen kendaraan operasional milik vendor yang terintegrasi dengan ekosistem Tembus Ride. 

Fleet bertanggung jawab atas: 

- Vendor dan pengelolaan armada. 

- Identitas Fleet Unit untuk setiap kendaraan. 

- Pendaftaran dan pengelolaan akun driver. 

- Assignment driver ke kendaraan. 

- Target setoran harian. 

- Perhitungan kewajiban vendor berdasarkan paket monetisasi. 

- Rekonsiliasi transaksi Ride dengan kewajiban Fleet. 

- Maintenance dan status operasional kendaraan. 

- Dashboard, laporan, audit, dan pengendalian risiko. 

**Batasan utama:** Fleet tidak boleh membuat ulang sistem dispatch, order, pricing, maupun lifecycle perjalanan yang sudah dimiliki Tembus Ride. 

# **2. Keputusan Produk yang Dikunci** 

Keputusan berikut menjadi acuan implementasi dan tidak boleh diubah oleh asumsi teknis tanpa persetujuan Product Owner. 

|**ID**|**Keputusan**|**Status**|
|---|---|---|
|DEC-|Vendor dapat memilih driver yang sudah memiliki akun Tembus Driver|Approved|



# FLT-001 

|DEC-<br>FLT-002|Vendor dapat mendaftarkan driver baru sekaligus membuat akun Tembus<br>Driver|Approved|
|---|---|---|
|DEC-<br>FLT-003|Vendor dapat mengelola penggantian driver melalui sistem dengan validasi<br>otomatis|Approved|
|DEC-<br>FLT-004|Tembus tetap memiliki kewenangan review, pembatasan, dan suspend driver<br>atau Fleet Unit|Approved|
|DEC-<br>FLT-005|Satu kendaraan memiliki satu identitas Fleet Unit yang stabil|Approved|
|DEC-<br>FLT-006|Akun Driver merupakan akun personal dan tidak melekat permanen pada<br>kendaraan|Approved|



# **2.1 Prinsip Identitas Kendaraan dan Driver** 

Terdapat dua entitas yang berbeda: 

- **Fleet Unit:** identitas operasional permanen untuk satu kendaraan. 

- **Driver Account:** identitas personal seseorang yang dapat berganti assignment. 

Contoh: 

Vendor A 

| 

+-- Fleet Unit: FLT-001 

- |      | |      +-- Vehicle: B 1234 XYZ 

- |      | 

- |      +-- Driver A (1 Januari - 15 Januari) 

- |      | 

- |      +-- Driver B (16 Januari - seterusnya) 

- | 

+-- Fleet Unit: FLT-002 

| 

+-- Vehicle: B 5678 ABC 

| 

+-- Driver C 

Pergantian driver tidak membuat Fleet Unit baru. 

Riwayat kendaraan, transaksi, target setoran, dan performa driver sebelumnya harus tetap tersimpan. 

# **2.2 Pendaftaran Driver** 

Tersedia dua jalur pendaftaran. 

# **Jalur A — Menghubungkan akun yang sudah ada** 

1. Vendor membuka menu Fleet Unit. 

2. Vendor memilih kendaraan. 

3. Vendor memilih opsi Hubungkan Driver. 

4. Vendor memasukkan identitas akun Driver, misalnya nomor telepon terdaftar. 

5. Sistem mencari akun yang cocok. 

6. Sistem memeriksa status akun, verifikasi identitas, kelayakan operasional, dan persyaratan layanan. 

7. Driver menerima permintaan persetujuan assignment. 

8. Setelah persetujuan dan seluruh validasi terpenuhi, assignment dapat diaktifkan. 

Vendor tidak boleh mengambil alih akun atau mengganti kredensial akun personal driver. 

# **Jalur B — Mendaftarkan driver baru** 

1. Vendor memilih Tambah Driver Baru. 

2. Vendor mengisi data identitas dan kontak. 

3. Sistem melakukan pemeriksaan duplikasi. 

4. Sistem membuat undangan aktivasi akun. 

5. Driver menyelesaikan proses verifikasi identitas dan persetujuan ketentuan. 

6. Sistem mengaktifkan akun setelah persyaratan wajib terpenuhi. 

7. Vendor dapat mengajukan assignment ke Fleet Unit. 

Vendor tidak boleh membuat akun aktif atas nama orang lain tanpa proses verifikasi dan persetujuan pemilik identitas. 

# **2.3 Penggantian Driver** 

Penggantian driver mendukung dua jalur operasional: 

- **Penggantian normal oleh vendor:** vendor dapat memulai dan menyelesaikan proses penggantian setelah semua validasi sistem terpenuhi. 

- **Penggantian dengan review Tembus:** kasus yang berisiko, melanggar kebijakan, atau memerlukan pemeriksaan tambahan dapat ditahan untuk review Tembus. 

Dengan demikian, penggantian tidak selalu memerlukan persetujuan manual Super Admin. Namun Tembus tetap dapat melakukan review dan pembatasan. 

Sistem wajib mendukung: 

- Alasan penggantian. 

- Tanggal dan waktu efektif. 

- Persetujuan atau acknowledgment pihak terkait sesuai kebijakan kontrak. 

- Rekonsiliasi assignment lama. 

- Pemeriksaan perjalanan aktif. 

- Pemeriksaan kewajiban finansial. 

- Riwayat audit. 

- Proses keberatan atau dispute jika diperlukan. 

Driver lama tidak otomatis kehilangan hak atas pembayaran atau kewajiban yang sudah timbul. Penggantian driver juga tidak otomatis memindahkan kekurangan setoran driver lama ke driver baru. 

# **3. Arsitektur Sistem** 

# **3.1 Prinsip Arsitektur** 

Implementasi awal menggunakan modular monolith di backend Go yang sudah berjalan. 

Tidak diperlukan backend Fleet terpisah pada tahap pertama. Namun batas domain harus jelas agar modul dapat diekstrak menjadi service tersendiri apabila skala dan kebutuhan operasional membenarkannya. 

Project Tembus Backend 

# │ 

- ├── Identity & Access 

- │   ├── User 

- │   ├── Authentication 

- │   ├── Driver Profile 

- │   └── RBAC 

- │ 

- ├── Tembus Ride 

- │   ├── Ride Motor 

- │   ├── Ride Mobil 

- │   ├── Dispatch 

- │   ├── Pricing 

- │   ├── Trip Lifecycle 

- │   └── Payment Integration 

- │ 

- ├── Tembus Fleet 

- │   ├── Vendor Management 

- │   ├── Fleet Unit 

- │   ├── Vehicle Management 

- │   ├── Driver Registration 

- │   ├── Driver Assignment 

- │   ├── Daily Target 

- │   ├── Maintenance 

- │   ├── Fleet Monetization 

- │   └── Fleet Reporting 

- │ 

- ├── Shared Financial Domain 

- │   ├── Wallet 

- │   ├── Ledger 

- │   ├── Settlement 

- │   ├── Reconciliation 

- │   └── Refund & Reversal │ └── Platform Services 

- ├── Notification 

- ├── Document Storage 

- ├── Audit Log 

- └── Risk & Compliance 

# **3.2 Domain Ownership** 

**Domain Pemilik data dan proses** Identity Identitas akun dan autentikasi Ride Order, dispatch, trip, pricing, fare breakdown 

Fleet Vendor, Fleet Unit, assignment, target, maintenance 

Financial Ledger, wallet, settlement, transaksi finansial 

Notification Pengiriman notifikasi 

Audit Jejak perubahan dan aktivitas penting 

Fleet tidak boleh mengubah data transaksi Ride secara langsung. Integrasi dilakukan melalui internal application service atau domain event dengan kontrak yang terdefinisi. 

# **4. Model Data dan Database** 

Semua tabel menggunakan PostgreSQL. Gunakan UUID atau ID internal yang konsisten dengan standar database Project Tembus. 

Contoh di bawah menggunakan UUID. 

# **4.1 fleet_vendors** 

Menyimpan profil vendor. 

**Kolom Tipe Keterangan** id UUID Primary key legal_name VARCHAR(200) Nama legal vendor display_name VARCHAR(200) Nama tampilan business_type VARCHAR(50) Bentuk badan usaha tax_identifier VARCHAR(100) Identitas perpajakan jika diwajibkan status VARCHAR(30) PENDING, ACTIVE, SUSPENDED, CLOSED created_at TIMESTAMPTZ Waktu pembuatan updated_at TIMESTAMPTZ Waktu perubahan 

# **4.2 fleet_vendor_users** 

Relasi akun pengguna dengan vendor. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor|
|user_id|UUID|Akun pengguna|
|role|VARCHAR(40)|OWNER, MANAGER, FINANCE|
|status|VARCHAR(30)|ACTIVE, INVITED, REVOKED|



created_at TIMESTAMPTZ Waktu pembuatan 

Satu vendor dapat memiliki beberapa pengguna dengan hak akses berbeda. 

# **4.3 fleet_vehicles** 

Menyimpan data kendaraan. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Pemilik/pengelola kendaraan|
|plate_number|VARCHAR(20)|Nomor polisi|
|brand|VARCHAR(100)|Merek|
|model|VARCHAR(100)|Model|
|manufacture_year|SMALLINT|Tahun kendaraan|
|vehicle_type|VARCHAR(20)|MOTOR atau CAR|
|category_id|UUID|Kategori kendaraan|
|ownership_type|VARCHAR(30)|OWNED, FINANCED, LEASED|
|registration_status|VARCHAR(30)|Status verifikasi dokumen|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



Nomor polisi harus memiliki validasi duplikasi sesuai kebijakan platform. Perubahan nomor polisi harus masuk audit log. 

# **4.4 fleet_vehicle_documents** 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vehicle_id|UUID|Kendaraan|
|document_type|VARCHAR(40)|STNK, BPKB, INSURANCE, OTHER|
|storage_key|TEXT|Referensi penyimpanan|
|document_number|VARCHAR(100)|Nomor dokumen jika diperlukan|
|issued_at|DATE|Tanggal terbit|
|expires_at|DATE|Tanggal kedaluwarsa|
|verification_status|VARCHAR(30)|PENDING, VERIFIED, REJECTED, EXPIRED|
|verified_by|UUID|Petugas pemeriksa|
|verified_at|TIMESTAMPTZ|Waktu verifikasi|



Untuk kendaraan leasing atau pembiayaan, sistem dapat meminta dokumen tambahan atau bukti hak penggunaan komersial sesuai ketentuan yang berlaku. 

# **4.5 fleet_units** 

Fleet Unit merupakan identitas operasional kendaraan di Fleet. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor|
|vehicle_id|UUID|Kendaraan|
|fleet_code|VARCHAR(50)|Kode unik Fleet Unit|
|service_type|VARCHAR(20)|MOTOR atau CAR|
|operational_status|VARCHAR(30)|DRAFT, ACTIVE, INACTIVE, SUSPENDED|
|current_assignment_id|UUID nullable|Assignment aktif|
|created_by|UUID|Pembuat|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



Constraint: 

- Satu kendaraan hanya boleh memiliki satu Fleet Unit aktif. 

- Fleet Unit tidak dihapus permanen setelah pernah memiliki transaksi. 

- Pergantian driver tidak membuat Fleet Unit baru. 

- Kendaraan yang tidak memenuhi syarat dokumen tidak dapat diaktifkan. 

# **4.6 fleet_driver_profiles** 

Menyimpan informasi operasional driver khusus Fleet, dengan tetap merujuk akun personal pada Identity. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|user_id|UUID|Akun Tembus Driver|
|verification_status|VARCHAR(30)|PENDING, VERIFIED, REJECTED|
|eligibility_status|VARCHAR(30)|ELIGIBLE, RESTRICTED, SUSPENDED|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



Jangan menduplikasi password, credential, atau data autentikasi di tabel Fleet. 

# **4.7 fleet_driver_assignments** 

Mencatat riwayat hubungan driver dengan kendaraan. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor|
|fleet_unit_id|UUID|Fleet Unit|
|driver_user_id|UUID|Akun Driver|
|start_at|TIMESTAMPTZ|Awal assignment|
|end_at|TIMESTAMPTZ null|able Akhir assignment|
|status|VARCHAR(30)|PENDING, ACTIVE, ENDED, REJECTED|
|target_policy_version_|id UUID|Snapshot kebijakan target|
|contract_reference|TEXT nullable|Referensi perjanjian|
|created_by|UUID|Pembuat|
|ended_by|UUID nullable|Pengakhiran|
|end_reason|TEXT nullable|Alasan pengakhiran|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



Aturan: 

- Satu Fleet Unit hanya boleh memiliki satu assignment aktif pada satu waktu. 

- Driver tidak boleh memiliki dua assignment aktif yang bertentangan dengan aturan eksklusivitas operasional. 

- Assignment lama tidak boleh ditimpa atau dihapus. 

- Pengakhiran assignment wajib mencatat alasan dan waktu efektif. 

- Trip yang sudah dimulai tetap merujuk assignment saat trip tersebut dimulai. 

Gunakan PostgreSQL exclusion constraint atau mekanisme transaksi dan locking yang setara untuk mencegah assignment aktif yang saling bertabrakan. 

# **4.8 fleet_driver_registration_requests** 

Mencatat proses pendaftaran driver melalui dua jalur. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor pengaju|
|registration_type|VARCHAR(30)|EXISTING_ACCOUNT, NEW_ACCOUNT|
|existing_user_id|UUID nullable|Akun yang sudah ada|



|invited_phone|VARCHAR(30)<br>nullable|Kontak undangan|
|---|---|---|
|invited_email|VARCHAR(200)<br>nullable|Email undangan|
|status|VARCHAR(30)|DRAFT, INVITED, PENDING_VERIFICATION, APPROVED,<br>REJECTED, EXPIRED|
|requested_by|UUID|Pengaju|
|reviewed_by|UUID nullable|Pemeriksa jika diperlukan|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



Data identitas sensitif harus disimpan di domain Identity/KYC sesuai kebijakan keamanan, bukan disalin secara bebas ke Fleet. 

# **4.9 fleet_driver_change_requests** 

Mencatat permintaan pergantian driver. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor|
|fleet_unit_id|UUID|Fleet Unit|
|old_assignment_id|UUID|Assignment lama|
|new_driver_user_id|UUID|Driver pengganti|
|reason_code|VARCHAR(50)|Alasan|
|reason_description|TEXT|Penjelasan|
|review_mode|VARCHAR(30)|AUTO, PLATFORM_REVIEW|
|status|VARCHAR(30)|SUBMITTED, VALIDATING, PENDING_REVIEW, APPROVED,<br>REJECTED, COMPLETED|
|effective_at|TIMESTAMPTZ<br>nullable|Waktu efektif|
|requested_by|UUID|Pengaju|
|reviewed_by|UUID nullable|Petugas Tembus|
|created_at|TIMESTAMPTZ|Waktu pembuatan|



# **4.10 fleet_target_policies** 

Menyimpan aturan target setoran. 

**Kolom Tipe Keterangan** 

|id|UUID|Primary key|
|---|---|---|
|category_id|UUID|Kategori kendaraan|
|region_id|UUID nullable|Wilayah|
|daily_target_amount|BIGINT|Target dalam rupiah|
|effective_from|DATE|Mulai berlaku|
|effective_until|DATE nullable|Akhir berlaku|
|version|INTEGER|Versi kebijakan|
|status|VARCHAR(20)|DRAFT, ACTIVE, RETIRED|
|created_by|UUID|Admin|



Target harus memiliki effective date. Perubahan target tidak boleh mengubah target historis yang sudah berlaku. 

# **4.11 fleet_daily_obligations** 

Mencatat kewajiban setoran harian per assignment. 

|**Kolom**|**Tipe**|**Keterangan**|
|---|---|---|
|id|UUID|Primary key|
|vendor_id|UUID|Vendor|
|fleet_unit_id|UUID|Kendaraan|
|assignment_id|UUID|Assignment yang berlaku|
|business_date|DATE|Tanggal operasional|
|target_amount|BIGINT|Target hari tersebut|
|collected_amount|BIGINT|Nilai yang telah diperhitungkan|
|shortfall_amount|BIGINT|Kekurangan|
|status|VARCHAR(30)|OPEN, PARTIAL, MET, CARRIED, SETTLED|
|target_policy_version_|id UUID|Versi kebijakan|



target_policy_version_id UUID 

created_at TIMESTAMPTZ Waktu pembuatan 

Kekurangan harus dicatat terpisah dari utang yang secara hukum dapat ditagih. Status carry-forward tidak otomatis menjadi pengakuan utang personal driver. 

# **4.12 fleet_monetization_contracts** 

**Kolom Tipe Keterangan** 

|id|UUID|Primary key|
|---|---|---|
|vendor_id|UUID|Vendor|
|plan_type|VARCHAR(30)|REVENUE_SHARE, SUBSCRIPTION|
|revenue_share_rate_bps|INTEGER nullable|Tarif dalam basis points|
|subscription_amount|BIGINT nullable|Nilai langganan|
|billing_period|VARCHAR(20)|MONTHLY|
|effective_from|DATE|Mulai berlaku|
|effective_until|DATE nullable|Akhir berlaku|
|status|VARCHAR(20)|DRAFT, ACTIVE, EXPIRED, TERMINATED|



Satu vendor hanya boleh mempunyai satu paket monetisasi aktif pada periode yang sama. 

# **4.13 fleet_trip_snapshots** 

Snapshot transaksi Ride yang dikonsumsi Fleet. 

|**Kolom**<br>**Tipe**|**Keterangan**|
|---|---|
|id<br>UUID|Primary key|
|ride_trip_id<br>UUID|ID trip Ride|
|vendor_id<br>UUID|Vendor|
|fleet_unit_id<br>UUID|Fleet Unit|
|vehicle_id<br>UUID|Kendaraan|
|driver_user_id<br>UUID|Driver saat trip|
|assignment_id<br>UUID|Assignment saat trip|
|service_type<br>VARCHAR(20)|MOTOR atau CAR|
|pricing_snapshot<br>JSONB|Breakdown harga dari Ride|
|monetization_contract_id UUID nullable|Kontrak yang berlaku|
|trip_status<br>VARCHAR(30)|Status trip|
|completed_at<br>TIMESTAMPTZ nullable|Waktu selesai|
|ingested_at<br>TIMESTAMPTZ|Waktu diterima Fleet|



Snapshot harus immutable setelah finalisasi. Koreksi dilakukan melalui adjustment atau reversal, bukan mengubah histori. 

# **5. Spesifikasi Proses Pendaftaran Driver** 

# **5.1 Existing Account** 

Endpoint: 

POST /api/v1/fleet/vendors/{vendor_id}/driver-registration/existing 

Contoh request: 

{ "driver_user_id": "uuid", "fleet_unit_id": "uuid" } 

Proses: 

1. Validasi hak akses vendor. 

2. Pastikan akun Driver ditemukan. 

3. Pastikan akun tidak suspended atau restricted. 

4. Pastikan identitas dan persyaratan layanan terpenuhi. 

5. Pastikan Fleet Unit aktif dan memenuhi persyaratan. 

6. Buat registration request. 

7. Kirim permintaan persetujuan kepada driver. 

8. Setelah disetujui, buat assignment melalui proses assignment standar. 

# **5.2 New Account** 

# Endpoint: 

POST /api/v1/fleet/vendors/{vendor_id}/driver-registration/new 

Contoh request: 

{ "full_name": "Nama Driver", "phone": "08xxxxxxxxxx", "email": "driver@example.com", "fleet_unit_id": "uuid" } 

# Proses: 

1. Validasi vendor. 

2. Validasi kelengkapan data. 

3. Cek apakah nomor telepon atau email sudah terdaftar. 

4. Jika sudah ada akun, arahkan ke alur existing account. 

5. Jika belum ada, buat invitation. 

6. Driver menerima tautan aktivasi yang aman. 

7. Driver menyelesaikan verifikasi identitas dan persetujuan. 

8. Identity membuat akun personal. 

9. Fleet membuat profil operasional. 

10. Assignment dilakukan setelah kelayakan diverifikasi. 

Akun baru tidak boleh otomatis mendapatkan status eligible hanya karena dibuat oleh vendor. 

# **6. Spesifikasi Proses Pergantian Driver** 

# **6.1 Alur Normal** 

Vendor memilih Fleet Unit 

| v 

Memilih Ganti Driver 

| v Memilih Driver Pengganti | v Validasi Sistem | +---- Tidak memenuhi syarat ---> Ditolak / Perbaiki Data | v 

Cek Trip Aktif | +---- Ada trip aktif ----------> Tunggu Trip Selesai | v 

Cek Rekonsiliasi Assignment Lama 

| v 

Cek Kebutuhan Review Tembus 

| 

+---- Perlu review ------------> Pending Review 

| v 

Tutup Assignment Lama 

| 

v 

Aktifkan Assignment Baru 

| 

v 

Fleet Unit tetap sama 

# **6.2 Validasi Wajib** 

Sebelum pergantian diselesaikan, sistem memeriksa: 

- Driver baru berstatus eligible. 

- Akun driver telah diverifikasi. 

- Dokumen kendaraan masih valid. 

- Fleet Unit tidak suspended. 

- Tidak terdapat assignment aktif yang bertabrakan. 

- Tidak ada trip aktif yang belum selesai. 

- Kewajiban assignment lama sudah dihitung atau ditandai pending reconciliation. 

- Kontrak dan persetujuan yang diwajibkan telah terpenuhi. 

- Tidak ada pembatasan platform yang melarang assignment. 

# **6.3 Mode Review** 

Sistem menentukan mode review berdasarkan rule engine yang dapat dikonfigurasi. 

Contoh kondisi yang dapat memicu review: 

- Driver lama atau baru sedang dalam pemeriksaan kepatuhan. 

- Ada laporan fraud atau penyalahgunaan akun. 

- Ada sengketa pembayaran yang material. 

- Ada dugaan pemalsuan dokumen. 

- Ada perubahan kepemilikan atau hak penggunaan kendaraan yang belum jelas. 

- Vendor atau kendaraan sedang dibatasi oleh Tembus. 

Review harus memiliki: 

- Petugas penanggung jawab. 

- Alasan review. 

- Status dan SLA penanganan. 

- Catatan keputusan. 

- Bukti pendukung. 

- Audit trail. 

Tembus tidak boleh menggunakan mekanisme review untuk menahan penggantian tanpa alasan dan tanpa proses penanganan yang jelas. 

# **7. Integrasi Tembus Ride** 

# **7.1 Source of Truth** 

Ride adalah sumber kebenaran untuk: 

- Order. 

- Dispatch. 

- Tarif perjalanan. 

- Biaya penjemputan. 

- Customer service fee. 

- Diskon. 

- Tip. 

- Refund. 

- Pembatalan. 

- Status perjalanan. 

- Pembayaran. 

Fleet hanya mengonsumsi hasil transaksi dan mengalokasikannya berdasarkan kontrak dan assignment yang berlaku. 

# **7.2 Trip Event** 

Event internal yang disarankan: 

ride.trip.completed Payload minimum: { "event_id": "uuid", 

"trip_id": "uuid", "driver_id": "uuid", "vehicle_id": "uuid", "fleet_unit_id": "uuid", "vendor_id": "uuid", "assignment_id": "uuid", "service_type": "MOTOR", "completed_at": "2026-12-03T10:00:00+07:00", "pricing_breakdown": { "trip_fare": 25000, "pickup_fee": 3000, "customer_service_fee": 5000, "discount": 0, "tip": 2000, "refund": 0 }, "payment_status": "CAPTURED", "currency": "IDR" } 

Angka di atas hanya contoh struktur payload, bukan ketetapan tarif atau dasar pembagian pendapatan. 

Ride wajib menyediakan snapshot assignment dan komponen harga yang digunakan pada saat transaksi. Fleet tidak boleh menebak vendor atau driver berdasarkan assignment terbaru. 

# **7.3 Definisi Dasar Komisi** 

Perhitungan komisi harus mengikuti kontrak dan definisi komponen yang disepakati. 

eligible_commission_base = eligible_trip_fare_components 

Komponen seperti pickup fee, customer service fee, tip, diskon, pajak, refund, dan biaya gateway harus memiliki perlakuan eksplisit dalam kebijakan finansial. 

Jika pickup fee merupakan hak driver, Fleet tidak boleh memasukkannya sebagai pendapatan vendor atau dasar komisi Tembus tanpa dasar kontrak yang sah. Sebelum produksi, definisi eligible_commission_base wajib disetujui oleh Product, Finance, dan pemilik domain Ride. 

# **7.4 Penanganan Transaksi** 

# **Kondisi Ride** 

# **Perlakuan Fleet** 

|Trip completed dan pembayaran captured|Dapat masuk perhitungan setelah validasi|
|---|---|
|Trip completed tetapi pembayaran pending|Belum dianggap dana diterima|
|Trip canceled|Tidak masuk pendapatan trip yang selesai|
|Refund penuh|Reversal alokasi terkait|
|Refund sebagian|Adjustment sesuai nominal refund|
|Payment failed|Tidak boleh dialokasikan|
|Duplicate event|Tidak boleh membuat transaksi ganda|
|Trip dispute|Masuk status pending sesuai kebijakan|



# **8. Perhitungan Setoran Harian** 

# **8.1 Target** 

Target ditentukan berdasarkan kombinasi: 

- Kategori kendaraan. 

- Wilayah operasional. 

- Periode efektif. 

- Kontrak vendor. 

- Assignment yang berlaku. 

Nilai target awal Rp300.000 per hari merupakan asumsi bisnis, bukan angka final. 

Contoh kategori: 

- Motor. 

- Motor Premium. 

- City Car. 

- Sedan. 

- MPV. 

- Premium MPV. 

Nominal tiap kategori harus dikonfigurasi oleh Admin dan melalui validasi kelayakan ekonomi. 

# **8.2 Perhitungan** 

daily_shortfall = max(daily_target - eligible_collected_amount, 0) 

daily_surplus = max(eligible_collected_amount - daily_target, 0) 

Definisi eligible_collected_amount harus ditentukan oleh kebijakan bisnis: misalnya setoran dari komponen pendapatan yang benar-benar diterima dan dapat diperhitungkan untuk target. 

Jangan mencampur: 

- Nilai bruto order. 

- Dana yang berhasil diterima. 

- Hak driver. 

- Hak vendor. 

- Pendapatan platform. 

- Kekurangan setoran. 

- Utang kontraktual. 

# **8.3 Carry-forward** 

Jika carry-forward diaktifkan dalam kontrak: 

- Kekurangan dicatat pada periode asal. 

- Carry-forward dicatat sebagai transaksi terpisah. 

- Assignment dan driver asal tetap direkam. 

- Driver pengganti tidak otomatis menanggung kewajiban lama. 

- Vendor dapat melihat rincian sumber kekurangan. 

- Koreksi wajib menggunakan adjustment dengan audit log. 

# **9. Monetisasi Vendor** 

Vendor memilih salah satu paket aktif. 

# **9.1 Revenue Sharing** 

- Tembus mengenakan persentase atas basis transaksi yang memenuhi syarat. 

- Contoh awal: 20%, masih perlu validasi komersial. 

- Tidak ada biaya langganan Fleet untuk periode yang sama. 

- Komponen yang masuk basis komisi ditentukan dalam kontrak. 

# **9.2 Subscription** 

- Vendor membayar biaya langganan per Fleet Unit per bulan. 

- Contoh awal Rp2.000.000 per kendaraan per bulan, masih perlu validasi. 

- Tidak ada tambahan komisi 20% atas trip Fleet yang tercakup dalam paket. 

- Kewajiban setoran harian vendor tetap berjalan. 

# **9.3 Aturan Anti-stacking** 

Sistem wajib menolak: 

- Revenue share dan subscription aktif bersamaan pada unit/periode yang sama. 

- Penghitungan komisi dua kali. 

- Perubahan paket yang berlaku surut tanpa mekanisme adjustment yang disetujui. 

- Penggunaan kontrak yang sudah expired. 

Pergantian paket harus memiliki effective date dan aturan prorata yang eksplisit. 

# **10. API Specification** 

Seluruh endpoint menggunakan autentikasi platform dan otorisasi berdasarkan tenant/vendor. 

|**Metho**|**d Endpoint**|**Fungsi**|
|---|---|---|
|POST|/api/v1/fleet/vendors|Membuat vendor|
|GET|/api/v1/fleet/vendors/{id}|Detail vendor|
|POST|/api/v1/fleet/vehicles|Registrasi kendaraan|
|GET|/api/v1/fleet/vehicles/{id}|Detail kendaraan|
|POST|/api/v1/fleet/units|Membuat Fleet Unit|
|GET|/api/v1/fleet/units|Daftar Fleet Unit|
|POST|/api/v1/fleet/units/{id}/activate|Aktivasi Fleet Unit|
|POST|/api/v1/fleet/driver-registration/existing|Hubungkan akun driver|
|POST|/api/v1/fleet/driver-registration/new|Undang driver baru|
|POST|/api/v1/fleet/assignments|Membuat assignment|
|POST|/api/v1/fleet/assignments/{id}/end|Mengakhiri assignment|
|POST|/api/v1/fleet/driver-change-requests|Mengajukan penggantian|
|GET|/api/v1/fleet/driver-change-requests/{id}|Detail permintaan|
|POST|/api/v1/fleet/driver-change-requests/{id}/rev|liew Review Tembus|
|GET|/api/v1/fleet/targets|Melihat kebijakan target|
|GET|/api/v1/fleet/obligations|Melihat kewajiban setoran|
|GET|/api/v1/fleet/reports/summary|Ringkasan performa|
|Semua|operasi perubahan wajib:||
||Memvalidasi authorization.||
||Memvalidasi tenant ownership.||
||Mendukung idempotency untuk operasi yang d|apat menghasilkan transaksi.|
||Mencatat actor dan timestamp.||



- Mengembalikan error code yang konsisten. 

# **11. Financial Ledger dan Settlement** 

Fleet tidak boleh membuat sistem saldo paralel yang tidak terhubung dengan financial ledger utama Tembus. 

Gunakan ledger bersama untuk pencatatan finansial. 

Prinsip wajib: 

1. Double-entry bookkeeping. 

2. Nominal menggunakan integer rupiah, bukan floating point. 

3. Transaksi final tidak boleh diubah langsung. 

4. Koreksi menggunakan reversal atau adjustment. 

5. Semua event finansial memiliki idempotency key. 

6. Transaksi hanya dapat dialokasikan setelah memenuhi status penerimaan dana yang ditentukan. 

7. Rekonsiliasi antara Ride, Payment, Fleet, dan Ledger harus tersedia. 

8. Saldo tidak boleh dihitung hanya dari hasil penjumlahan data dashboard yang tidak bersumber dari ledger. 

Contoh alur: 

Ride Trip Completed 

| v 

Payment Captured 

| v 

Financial Ledger Posting 

| 

v 

Fleet Allocation Calculation 

| v 

Vendor / Driver / Platform Allocation 

| 

v 

Settlement & Reconciliation 

Pembagian akhir harus mengikuti kontrak vendor dan aturan hak driver. Tidak boleh mengasumsikan seluruh pendapatan trip merupakan milik vendor. 

# **12. Security dan Authorization** 

# **12.1 Role** 

|**Role**|**Hak akses**|
|---|---|
|Super Admin|Akses platform sesuai kewenangan|
|Fleet Ops Admin|Operasional Fleet lintas vendor|
|Finance Admin|Keuangan, settlement, rekonsiliasi|
|Vendor Owner|Pengelolaan penuh vendor|
|Vendor Fleet Manager|Kendaraan, driver, assignment|
|Vendor Finance|Laporan dan keuangan vendor|
|Driver|Profil, assignment, informasi kewajiban dan pendapatan pribadi|



# **12.2 Tenant Isolation** 

Setiap query yang mengakses data vendor wajib menerapkan filter vendor_id berdasarkan identitas dan otorisasi pengguna. 

Jangan menerima vendor_id dari request sebagai satu-satunya dasar otorisasi. 

Pengujian wajib mencakup: 

- Vendor A tidak dapat melihat data Vendor B. 

- Manager tidak dapat mengubah konfigurasi finansial tanpa hak. 

- Driver tidak dapat melihat data pribadi driver lain. 

- Driver lama tidak dapat mengakses order baru melalui assignment yang sudah berakhir. 

- Vendor tidak dapat mengubah histori trip. 

- Admin operasional tidak dapat melakukan perubahan ledger tanpa kewenangan Finance. 

# **12.3 Audit** 

Catat sekurang-kurangnya: 

- Pendaftaran kendaraan. 

- Perubahan dokumen. 

- Aktivasi dan suspend Fleet Unit. 

- Pendaftaran driver. 

- Persetujuan assignment. 

- Penggantian driver. 

- Perubahan target. 

- Perubahan kontrak. 

- Adjustment finansial. 

- Perubahan status vendor. 

Audit record harus mencatat actor, action, resource, timestamp, reason, dan correlation ID. 

# **13. Background Jobs dan Event Processing** 

Proses asynchronous yang diperlukan: 

|**Job/Event**|**Fungsi**|
|---|---|
|Driver invitation expiry|Menutup undangan kedaluwarsa|
|Vehicle document expiry|Menandai dokumen kedaluwarsa|
|Daily obligation calculation|Menghitung target harian|
|Ride event ingestion|Menerima event transaksi Ride|
|Fleet reconciliation|Memeriksa kesesuaian transaksi|
|Subscription billing|Membuat tagihan langganan|
|Settlement processing|Memproses pembayaran sesuai aturan|
|Driver assignment expiry|Memproses assignment yang berakhir|
|Notification delivery|Mengirim notifikasi|



Gunakan transactional outbox untuk publikasi event dari transaksi database. 

Consumer harus idempotent dan mampu menangani event yang datang terlambat atau tidak berurutan. 

# **14. Non-functional Requirements** 

Target awal untuk perencanaan engineering, bukan klaim performa sistem yang sudah diuji: 

- API availability: target 99,9% untuk layanan inti. 

- Tidak ada kebocoran data antar-vendor. 

- Operasi finansial harus konsisten dan dapat direkonsiliasi. 

- Semua nominal IDR menggunakan integer. 

- Semua timestamp disimpan dalam UTC dan ditampilkan sesuai zona waktu operasional. 

- Operasi kritis memiliki audit log. 

- Proses asynchronous memiliki retry policy dan dead-letter handling. 

- Backup database dan pengujian pemulihan harus dijadwalkan. 

- Dokumen identitas harus dienkripsi dan aksesnya dibatasi. 

- Data pribadi mengikuti kebijakan retensi dan penghapusan yang berlaku. 

# **15. QA dan Acceptance Criteria** 

# **15.1 Pendaftaran Driver** 

- Vendor dapat menghubungkan akun Driver yang sudah ada. 

- Driver wajib menyetujui assignment. 

- Vendor dapat mengundang driver baru. 

- Akun baru tidak aktif sebelum verifikasi. 

- Nomor telepon atau email duplikat tidak membuat akun ganda. 

- Akun suspended tidak dapat diaktifkan melalui Fleet. 

- Vendor tidak dapat mengakses credential personal driver. 

# **15.2 Penggantian Driver** 

- Vendor dapat mengajukan penggantian. 

- Sistem menjalankan validasi otomatis. 

- Penggantian normal dapat selesai tanpa review manual jika semua rule terpenuhi. 

- Kasus yang memerlukan review ditahan. 

- Tembus dapat menyetujui atau menolak dengan alasan. 

- Trip aktif tidak terputus akibat penggantian. 

- Assignment lama tetap tersimpan. 

- Assignment baru menggunakan tanggal efektif yang benar. 

- Driver lama tidak otomatis kehilangan hak finansial. 

- Kekurangan driver lama tidak otomatis dibebankan ke driver baru. 

# **15.3 Fleet Unit** 

- Satu kendaraan hanya memiliki satu Fleet Unit aktif. 

- Pergantian driver tidak mengganti ID Fleet Unit. 

- Kendaraan dengan dokumen wajib yang belum valid tidak dapat diaktifkan. 

- Kendaraan dapat berstatus inactive atau suspended tanpa menghapus histori. 

# **15.4 Ride Integration** 

- Trip snapshot menyimpan driver, kendaraan, Fleet Unit, vendor, dan assignment. 

- Pickup fee tidak salah dialokasikan. 

- Event duplikat tidak menghasilkan alokasi ganda. 

- Refund menghasilkan adjustment yang sesuai. 

- Trip yang belum dibayar tidak dianggap sebagai dana diterima. 

- Perubahan assignment tidak mengubah snapshot trip sebelumnya. 

# **15.5 Financial Integrity** 

- Setiap transaksi finansial seimbang. 

- Tidak ada nominal pecahan floating point. 

- Reversal mempertahankan histori transaksi asal. 

- Settlement dapat direkonsiliasi. 

- Tidak ada komisi ganda antara paket subscription dan revenue sharing. 

# **16. Rekomendasi Tahapan Implementasi** 

# **Tahap Modul Output** 

- 1 Foundation Vendor, RBAC, tenant isolation 

- 2 Vehicle & Fleet Unit Registrasi kendaraan dan dokumen 

- 3 Driver Management Existing account dan new account 

- 4 Assignment Penugasan, pergantian, riwayat 5 Ride Integration Trip snapshot dan event ingestion 6 Financial Target, alokasi, ledger integration 7 Monetization Revenue share dan subscription 8 Dashboard Operasional, performa, laporan 9 Maintenance Jadwal perawatan dan status kendaraan 10 Hardening Security, load test, reconciliation, UAT 

Jangan mengaktifkan perhitungan finansial produksi sebelum definisi basis komisi, hak pickup fee, aturan setoran, dan mekanisme settlement disetujui Finance serta pemilik domain Ride. 

# **17. Open Decisions Sebelum Production** 

Keputusan berikut belum boleh dianggap final hanya berdasarkan contoh angka atau asumsi teknis: 

1. Nominal target setoran per kategori kendaraan dan wilayah. 

2. Definisi komponen yang dihitung sebagai setoran harian. 

3. Definisi pasti basis 20% revenue sharing. 

4. Nilai subscription final dan aturan prorata. 

5. Ketentuan carry-forward serta kapan kekurangan menjadi kewajiban kontraktual. 

6. Dokumen tambahan untuk kendaraan leasing atau pembiayaan. 

7. Kriteria pasti yang memicu review manual Tembus. 

8. SLA review penggantian driver. 

9. Mekanisme pembagian hak pendapatan driver dan vendor. 

10. Perlakuan pajak, biaya gateway, refund, dan dispute. 

# **18. Definition of Done** 

Tembus Fleet dapat dinyatakan siap untuk production pilot apabila: 

- Vendor dapat onboard dan mengelola kendaraan. 

- Fleet Unit memiliki identitas stabil. 

- Vendor dapat menggunakan kedua jalur pendaftaran driver. 

- Vendor dapat mengganti driver melalui kedua jalur pengendalian. 

- Seluruh assignment memiliki histori dan audit. 

- Integrasi Ride menghasilkan snapshot transaksi yang benar. 

- Target harian dan carry-forward bekerja sesuai kontrak. 

- Paket monetisasi tidak dapat ditumpuk. 

- Ledger dan settlement dapat direkonsiliasi. 

- Tenant isolation dan seluruh security test lulus. 

- QA menyelesaikan pengujian alur normal, edge case, dan kegagalan integrasi. 

- UAT vendor dan tim operasional Tembus selesai. 

- Tidak ada critical atau high severity defect yang belum diselesaikan. 

# **19. Catatan Implementasi** 

Dokumen ini merupakan spesifikasi implementasi, bukan bukti bahwa fitur sudah dibangun atau diuji. 

Seluruh keputusan bisnis yang masih berstatus _open decision_ harus diselesaikan sebelum konfigurasi finansial dan operasional diaktifkan di production. 

**Dokumen:** Tembus Fleet Technical Specification v1.0 **Status:** Draft untuk technical review. 

