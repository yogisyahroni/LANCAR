# **TEMBUS FLEET — DATABASE DESIGN, ERD & POSTGRESQL MIGRATION** 

Versi 1.0 · Database Architecture · 3 Desember 2026 

# **Metadata Detail** 

Produk Project Tembus — Fleet Motor & Fleet Mobil Database PostgreSQL Backend Go Schema fleet Integrasi Identity, Ride, Financial, Notification Pendekatan Relational database, immutable financial records, effective-dated policies Status Draft untuk engineering review 

# **1. Database Design Principles** 

# **1.1 Database ownership** 

Schema fleet hanya menyimpan data yang menjadi tanggung jawab Fleet. 

|**Domain**|**Data owner**|**Ketentuan**|
|---|---|---|
|Identity|Identity|User ID, credential, autentikasi, profil personal|
|Ride|Ride|Order, trip, dispatch, pricing, payment lifecycle|
|Fleet|Fleet|Vendor, kendaraan, Fleet Unit, driver assignment, target|
|Financial|Financial|Wallet, ledger, settlement, journal|
|Notification|Notification|Notifikasi dan delivery status|
|Audit|Platform Audi i   i|f t Aktivitas dan perubahan penting|



**Penting:** jika semua domain berada di satu database PostgreSQL, foreign key lintas schema dapat digunakan. Jika domain dipisah menjadi service/database berbeda di kemudian hari, referensi lintas domain harus berubah menjadi application-level reference dan event contract. 

# **1.2 Konvensi database** 

- Primary key: UUID. 

- Timestamp: TIMESTAMPTZ. 

- Nominal uang: BIGINT dalam satuan rupiah. 

- Persentase: basis points (10000 = 100%). 

- Status: VARCHAR dengan CHECK constraint. 

- Data historis penting: tidak dihapus permanen. 

- Soft delete: hanya untuk data yang memang boleh dinonaktifkan. 

- Financial transaction: immutable setelah posting. 

- Waktu operasional: disimpan UTC, tanggal bisnis ditentukan berdasarkan timezone wilayah operasional. 

- Semua tabel tenant-owned memiliki vendor_id untuk mendukung isolasi data. 

# **1.3 Struktur schema** 

PostgreSQL 

│ 

- ├── identity 

- │   └── users 

- │ 

- ├── ride 

- │   └── trips │ 

- ├── financial 

- │   └── shared financial ledger 

- │ 

- ├── fleet 

- │   ├── fleet_vendors 

- │   ├── fleet_vendor_users 

- │   ├── fleet_vehicle_categories 

- │   ├── fleet_vehicles 

- │   ├── fleet_vehicle_documents 

- │   ├── fleet_units 

- │   ├── fleet_driver_profiles 

- │   ├── fleet_driver_registration_requests 

- │   ├── fleet_driver_assignments 

- │   ├── fleet_driver_change_requests 

- │   ├── fleet_target_policies 

- │   ├── fleet_daily_obligations 

- │   ├── fleet_monetization_contracts 

- │   ├── fleet_trip_snapshots 

- │   ├── fleet_maintenance_records 

- │   └── fleet_audit_logs 

- │ 

└── platform 

└── shared audit / event infrastructure 

# **2. Entity Relationship Diagram (ERD)** 

# **2.1 Core Fleet ERD** 

erDiagram 

USERS ||--o{ FLEET_VENDOR_USERS : belongs_to 

FLEET_VENDORS ||--o{ FLEET_VENDOR_USERS : has_members 

FLEET_VENDORS ||--o{ FLEET_VEHICLES : manages 

FLEET_VEHICLE_CATEGORIES ||--o{ FLEET_VEHICLES : categorizes 

FLEET_VEHICLES ||--o{ FLEET_VEHICLE_DOCUMENTS : has_documents 

FLEET_VEHICLES ||--o| FLEET_UNITS : represented_by 

FLEET_VENDORS ||--o{ FLEET_UNITS : owns 

FLEET_UNITS ||--o{ FLEET_DRIVER_ASSIGNMENTS : has_history 

USERS ||--o{ FLEET_DRIVER_PROFILES : has_profile 

USERS ||--o{ FLEET_DRIVER_ASSIGNMENTS : assigned_to 

FLEET_VENDORS ||--o{ FLEET_DRIVER_ASSIGNMENTS : manages 

FLEET_DRIVER_ASSIGNMENTS ||--o{ FLEET_DAILY_OBLIGATIONS : generates 

FLEET_TARGET_POLICIES ||--o{ FLEET_DAILY_OBLIGATIONS : determines 

FLEET_VENDORS ||--o{ FLEET_MONETIZATION_CONTRACTS : selects 

FLEET_UNITS ||--o{ FLEET_TRIP_SNAPSHOTS : records 

FLEET_DRIVER_ASSIGNMENTS ||--o{ FLEET_TRIP_SNAPSHOTS : snapshots 

FLEET_VEHICLES ||--o{ FLEET_MAINTENANCE_RECORDS : maintained 

- FLEET_VENDORS ||--o{ FLEET_MAINTENANCE_RECORDS : manages 

- FLEET_UNITS ||--o{ FLEET_DRIVER_CHANGE_REQUESTS : changes 

# **2.2 Driver Registration dan Replacement ERD** 

# **erDiagram** 

**FLEET_VENDORS ||--o{ FLEET_DRIVER_REGISTRATION_REQUESTS : creates USERS o|--o{ FLEET_DRIVER_REGISTRATION_REQUESTS : existing_account FLEET_UNITS ||--o{ FLEET_DRIVER_REGISTRATION_REQUESTS : requested_for USERS ||--o{ FLEET_DRIVER_PROFILES : has_profile** 

**FLEET_DRIVER_REGISTRATION_REQUESTS ||--o| FLEET_DRIVER_ASSIGNMENTS : may_create FLEET_DRIVER_ASSIGNMENTS ||--o{ FLEET_DRIVER_CHANGE_REQUESTS : old_assignment USERS ||--o{ FLEET_DRIVER_CHANGE_REQUESTS : replacement_driver** 

**FLEET_UNITS ||--o{ FLEET_DRIVER_CHANGE_REQUESTS : replacement_for** 

# **2.3 Financial Integration ERD** 

# **erDiagram** 

**FLEET_VENDORS ||--o{ FLEET_MONETIZATION_CONTRACTS : subscribes** 

**FLEET_UNITS ||--o{ FLEET_TRIP_SNAPSHOTS : generates** 

**FLEET_TRIP_SNAPSHOTS ||--o{ FLEET_ALLOCATION_RECORDS : allocated** 

**FLEET_DAILY_OBLIGATIONS ||--o{ FLEET_OBLIGATION_ENTRIES : has_entries** 

**FLEET_ALLOCATION_RECORDS ||--o{ FLEET_OBLIGATION_ENTRIES : contributes** 

**FLEET_VENDORS ||--o{ FLEET_SUBSCRIPTION_INVOICES : billed** 

**FLEET_MONETIZATION_CONTRACTS ||--o{ FLEET_SUBSCRIPTION_INVOICES : creates** 

# **2.4 Relasi utama** 

|**Parent**|**Child**|**Relasi**|**Aturan**|
|---|---|---|---|
|**Vendor**|**Vendor Users**|**1:N**|**Banyak user dapat mengelola vendor**|
|**Vendor**|**Vehicle**|**1:N**|**Vendor mengelola banyak kendaraan**|
|**Vehicle Category **|**Vehicle**|**1:N**|**Satu kategori untuk banyak kendaraan**|
|**Vehicle**|**Vehicle Documents**|**1:N**|**Kendaraan memiliki banyak dokumen**|
|**Vehicle**|**Fleet Unit**|**1:0..1 **|**Satu kendaraan satu Fleet Unit**|
|**Fleet Unit**|**Driver Assignment**|**1:N**|**Satu kendaraan memiliki histori driver**|
|**Driver User**|**Assignment**|**1:N**|**Driver dapat memiliki histori assignment**|



|**Assignment**|**Daily Obligation**<br>**1:N**|**Assignment memiliki kewajiban harian**|
|---|---|---|
|**Vendor**|**Monetization Contract 1:N**|**Kontrak memiliki periode berlaku**|
|**Fleet Unit**|**Trip Snapshot**<br>**1:N**|**Unit memiliki histori perjalanan**|
|**Fleet Unit**|**Maintenance**<br>**1:N**|**Kendaraan memiliki histori perawatan**|



**3. Database Tables Specification** 

# **3.1 fleet.fleet_vendors** 

**Menyimpan informasi vendor Fleet.** 

**Column Type Constraint id UUID PK legal_name VARCHAR(200) NOT NULL display_name VARCHAR(200) NOT NULL business_type VARCHAR(50) NOT NULL tax_identifier VARCHAR(100) NULL status VARCHAR(30) NOT NULL created_at TIMESTAMPTZ NOT NULL updated_at TIMESTAMPTZ NOT NULL** 

# **3.2 fleet.fleet_vendor_users** 

# **Relasi user dengan vendor.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id **|**UUID**|**FK**|
|**user_id**|**UUID**|**FK Identity**|
|**role**|**VARCHAR(40) **|**NOT NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|



**created_at TIMESTAMPTZ NOT NULL** 

**Satu user dapat memiliki lebih dari satu relasi vendor apabila kebijakan platform mengizinkannya. 3.3 fleet.fleet_vehicle_categories** 

# **Master kategori kendaraan.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|



**code VARCHAR(50) UNIQUE name VARCHAR(100) NOT NULL vehicle_type VARCHAR(20) NOT NULL description TEXT NULL is_active BOOLEAN NOT NULL created_at TIMESTAMPTZ NOT NULL** 

# **Contoh kategori:** 

|**Code**|**Name**|**Vehicle Type**|
|---|---|---|
|**MOTOR**|**Motor**|**MOTOR**|
|**MOTOR_PREMIUM **|**Motor Premium**|**MOTOR**|
|**CITY_CAR**|**City Car**|**CAR**|
|**SEDAN**|**Sedan**|**CAR**|
|**MPV**|**MPV**|**CAR**|
|**PREMIUM_MPV**|**Premium MPV**|**CAR**|



# **3.4 fleet.fleet_vehicles** 

# **Master kendaraan.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**category_id**|**UUID**|**FK**|
|**plate_number**|**VARCHAR(20) **|**NOT NULL**|
|**brand**|**VARCHAR(100)**|**NOT NULL**|
|**model**|**VARCHAR(100)**|**NOT NULL**|
|**manufacture_year **|**SMALLINT**|**NOT NULL**|
|**ownership_type**|**VARCHAR(30) **|**NOT NULL**|
|**registration_status **|**VARCHAR(30) **|**NOT NULL**|
|**created_at**|**TIMESTAMPTZ **|**NOT NULL**|
|**updated_at**|**TIMESTAMPTZ **|**NOT NULL**|



# **3.5 fleet.fleet_vehicle_documents** 

# **Dokumen kendaraan.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vehicle_id**|**UUID**|**FK**|
|**document_type**|**VARCHAR(40) **|**NOT NULL**|
|**storage_key**|**TEXT**|**NOT NULL**|
|**document_number **|**VARCHAR(100)**|**NULL**|
|**issued_at**|**DATE**|**NULL**|
|**expires_at**|**DATE**|**NULL**|
|**verification_status **|**VARCHAR(30) **|**NOT NULL**|
|**verified_by**|**UUID**|**NULL**|
|**verified_at**|**TIMESTAMPTZ **|**NULL**|
|**created_at**|**TIMESTAMPTZ **|**NOT NULL**|



# **3.6 fleet.fleet_units** 

# **Identitas operasional kendaraan.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**vehicle_id**|**UUID**|**FK UNIQUE**|
|**fleet_code**|**VARCHAR(50) **|**NOT NULL**|
|**service_type**|**VARCHAR(20) **|**NOT NULL**|
|**operational_status **|**VARCHAR(30) **|**NOT NULL**|
|**created_by**|**UUID**|**NOT NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|
|**updated_at**|**TIMESTAMPTZ**|**NOT NULL**|



**current_assignment_id sebaiknya tidak dijadikan sumber kebenaran kedua. Assignment aktif dapat diperoleh dari tabel assignment menggunakan constraint dan query yang terindeks. Jika nantinya diperlukan cache pointer untuk performa, implementasikan sebagai data turunan dengan konsistensi transaksional.** 

# **3.7 fleet.fleet_driver_profiles** 

# **Profil operasional driver.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**user_id**|**UUID**|**FK Identity, UNIQUE**|
|**verification_status **|**VARCHAR(30) **|**NOT NULL**|
|**eligibility_status**|**VARCHAR(30) **|**NOT NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|
|**updated_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.8 fleet.fleet_driver_registration_requests** 

# **Permintaan pendaftaran driver.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**fleet_unit_id**|**UUID**|**FK**|
|**registration_type **|**VARCHAR(30) **|**NOT NULL**|
|**existing_user_id **|**UUID**|**NULL**|
|**invited_phone**|**VARCHAR(30) **|**NULL**|
|**invited_email**|**VARCHAR(200)**|**NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**requested_by**|**UUID**|**NOT NULL**|
|**reviewed_by**|**UUID**|**NULL**|
|**expires_at**|**TIMESTAMPTZ **|**NULL**|
|**created_at**|**TIMESTAMPTZ **|**NOT NULL**|
|**updated_at**|**TIMESTAMPTZ **|**NOT NULL**|



# **3.9 fleet.fleet_driver_assignments** 

# **Histori assignment driver.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|



|**fleet_unit_id**|**UUID**|**FK**|
|---|---|---|
|**driver_user_id**|**UUID**|**FK Identity**|
|**registration_request_id**|**UUID**|**FK nullable**|
|**start_at**|**TIMESTAMPTZ**|**NOT NULL**|
|**end_at**|**TIMESTAMPTZ**|**NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**target_policy_version_id **|**UUID**|**FK nullable**|
|**contract_reference**|**TEXT**|**NULL**|
|**created_by**|**UUID**|**NOT NULL**|
|**ended_by**|**UUID**|**NULL**|
|**end_reason**|**TEXT**|**NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.10 fleet.fleet_driver_change_requests** 

# **Permintaan penggantian driver.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**fleet_unit_id**|**UUID**|**FK**|
|**old_assignment_id**|**UUID**|**FK**|
|**new_driver_user_id **|**UUID**|**FK Identity**|
|**reason_code**|**VARCHAR(50) **|**NOT NULL**|
|**reason_description **|**TEXT**|**NULL**|
|**review_mode**|**VARCHAR(30) **|**NOT NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**effective_at**|**TIMESTAMPTZ**|**NULL**|
|**requested_by**|**UUID**|**NOT NULL**|
|**reviewed_by**|**UUID**|**NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|
|**updated_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.11 fleet.fleet_target_policies** 

# **Konfigurasi target setoran.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**category_id**|**UUID**|**FK**|
|**region_id**|**UUID nullable **|**Referensi master wilayah**|
|**daily_target_amount **|**BIGINT**|**NOT NULL**|
|**effective_from**|**DATE**|**NOT NULL**|
|**effective_until**|**DATE**|**NULL**|
|**version**|**INTEGER**|**NOT NULL**|
|**status**|**VARCHAR(20) **|**NOT NULL**|
|**created_by**|**UUID**|**NOT NULL**|
|**created_at**<br>**3.12 fleet.fleet_daily_i**<br>**Kewajiban target per**<br>|**TIMESTAMPTZ**<br>**llobligations**<br>**assignment dan**<br>|**NOT NULL**<br>**tanggal bisnis.**<br>|
|**Column**|**Type**|**Constraint**|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**fleet_unit_id**|**UUID**|**FK**|
|**assignment_id**|**UUID**|**FK**|
|**business_date**|**DATE**|**NOT NULL**|
|**timezone**|**VARCHAR(6**|**4) NOT NULL**|
|**target_amount**|**BIGINT**|**NOT NULL**|
|**collected_amount**|**BIGINT**|**NOT NULL**|
|**shortfall_amount**|**BIGINT**|**NOT NULL**|
|**status**|**VARCHAR(3**|**0) NOT NULL**|
|**target_policy_version**|**_id UUID**|**FK**|
|**created_at**|**TIMESTAM**|**PTZ NOT NULL**|
|**updated_at**|**TIMESTAM**|**PTZ NOT NULL**|



# **3.12 fleet.fleet_daily_obligations** 

# **Kewajiban target per assignment dan tanggal bisnis.** 

# **Unique key: satu kewajiban per assignment dan tanggal bisnis.** 

# **3.13 fleet.fleet_monetization_contracts** 

# **Paket monetisasi vendor.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**plan_type**|**VARCHAR(30) **|**NOT NULL**|
|**revenue_share_rate_bps **|**INTEGER**|**NULL**|
|**subscription_amount**|**BIGINT**|**NULL**|
|**billing_period**|**VARCHAR(20) **|**NOT NULL**|
|**effective_from**|**DATE**|**NOT NULL**|
|**effective_until**|**DATE**|**NULL**|
|**status**|**VARCHAR(20) **|**NOT NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.14 fleet.fleet_trip_snapshots** 

# **Snapshot perjalanan dari Ride.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**ride_trip_id**|**UUID**|**NOT NULL**|
|**vendor_id**|**UUID**|**FK**|
|**fleet_unit_id**|**UUID**|**FK**|
|**vehicle_id**|**UUID**|**FK**|
|**driver_user_id**|**UUID**|**FK Identity**|
|**assignment_id**|**UUID**|**FK**|
|**service_type**|**VARCHAR(20) **|**NOT NULL**|
|**pricing_snapshot **|**JSONB**|**NOT NULL**|
|**payment_status **|**VARCHAR(30) **|**NOT NULL**|
|**trip_status**|**VARCHAR(30) **|**NOT NULL**|
|**completed_at**|**TIMESTAMPTZ**|**NULL**|



# **ingested_at TIMESTAMPTZ NOT NULL** 

**ride_trip_id harus unik agar event trip yang sama tidak diproses menjadi snapshot ganda.** 

# **3.15 fleet.fleet_allocation_records** 

**Catatan hasil kalkulasi alokasi Fleet dari transaksi Ride. Ini merupakan catatan perhitungan Fleet, bukan pengganti ledger utama.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**trip_snapshot_id**|**UUID**|**FK**|
|**vendor_id**|**UUID**|**FK**|
|**assignment_id**|**UUID**|**FK**|
|**allocation_type**|**VARCHAR(40) **|**NOT NULL**|
|**amount**|**BIGINT**|**NOT NULL**|
|**currency**|**CHAR(3)**|**NOT NULL**|
|**calculation_version**|**VARCHAR(30) **|**NOT NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**financial_journal_reference **|**UUID**|**NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.16 fleet.fleet_obligation_entries** 

**Detail pergerakan kewajiban setoran, termasuk carry-forward dan adjustment.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**obligation_id**|**UUID**|**FK**|
|**source_obligation_id **|**UUID nullable **|**FK self-reference**|



**allocation_record_id UUID nullable FK** 

|**entry_type**|**VARCHAR(30) **|**NOT NULL**|
|---|---|---|
|**amount**|**BIGINT**|**NOT NULL**|
|**description**|**TEXT**|**NULL**|
|**created_by**|**UUID**|**NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|



**Entry bersifat append-only. Jangan mengedit catatan yang sudah diposting.** 

# **3.17 fleet.fleet_subscription_invoices** 

# **Tagihan subscription vendor.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**contract_id**|**UUID**|**FK**|
|**billing_period_start **|**DATE**|**NOT NULL**|
|**billing_period_end **|**DATE**|**NOT NULL**|
|**subtotal_amount**|**BIGINT**|**NOT NULL**|
|**tax_amount**|**BIGINT**|**NOT NULL**|
|**total_amount**|**BIGINT**|**NOT NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**financial_reference **|**UUID**|**NULL**|
|**issued_at**|**TIMESTAMPTZ**|**NOT NULL**|
|**due_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.18 fleet.fleet_maintenance_records** 

# **Histori perawatan kendaraan.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID**|**FK**|
|**vehicle_id**|**UUID**|**FK**|
|**maintenance_type **|**VARCHAR(50) **|**NOT NULL**|
|**description**|**TEXT**|**NULL**|
|**cost_amount**|**BIGINT**|**NULL**|
|**scheduled_at**|**TIMESTAMPTZ**|**NULL**|
|**completed_at**|**TIMESTAMPTZ**|**NULL**|
|**status**|**VARCHAR(30) **|**NOT NULL**|
|**created_by**|**UUID**|**NOT NULL**|
|**created_at**|**TIMESTAMPTZ**|**NOT NULL**|



# **3.19 fleet.fleet_audit_logs** 

# **Audit aktivitas Fleet.** 

|**Column**|**Type**|**Constraint**|
|---|---|---|
|**id**|**UUID**|**PK**|
|**vendor_id**|**UUID nullable **|**FK**|
|**actor_user_id **|**UUID nullable **|**Referensi Identity**|
|**action**|**VARCHAR(100)**|**NOT NULL**|
|**resource_type **|**VARCHAR(100)**|**NOT NULL**|
|**resource_id**|**UUID**|**NOT NULL**|
|**old_values**|**JSONB**|**NULL**|
|**new_values**|**JSONB**|**NULL**|
|**reason**|**TEXT**|**NULL**|
|**correlation_id **|**UUID**|**NULL**|
|**created_at**|**TIMESTAMPTZ **|**NOT NULL**|



# **4. SQL Migration PostgreSQL** 

**Bagian ini menggunakan asumsi bahwa schema identity dan tabel identity.users sudah tersedia di Project Tembus.** 

**Jika nama schema atau tabel Identity di repository berbeda, sesuaikan referensi foreign key sebelum migration dijalankan. Schema Ride dan Financial tidak dibuat ulang oleh migration Fleet.** 

**4.1 Migration 001_create_fleet_schema.up.sql** 

**BEGIN;** 

**CREATE EXTENSION IF NOT EXISTS pgcrypto; CREATE EXTENSION IF NOT EXISTS btree_gist;** 

**CREATE SCHEMA IF NOT EXISTS fleet;** 

**-- =====================================================** 

**-- 1. VENDORS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_vendors ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), legal_name VARCHAR(200) NOT NULL, display_name VARCHAR(200) NOT NULL, business_type VARCHAR(50) NOT NULL, tax_identifier VARCHAR(100), status VARCHAR(30) NOT NULL DEFAULT 'PENDING', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT chk_fleet_vendor_status** 

**CHECK (status IN ( 'PENDING', 'ACTIVE', 'SUSPENDED', 'CLOSED' )) );** 

**-- =====================================================** 

**-- 2. VENDOR USERS -- ===================================================== CREATE TABLE fleet.fleet_vendor_users ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, user_id UUID NOT NULL, role VARCHAR(40) NOT NULL, status VARCHAR(30) NOT NULL DEFAULT 'INVITED', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_vendor_users_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_vendor_users_identity FOREIGN KEY (user_id) REFERENCES identity.users(id),** 

**CONSTRAINT uq_vendor_user** 

**UNIQUE (vendor_id, user_id),** 

**CONSTRAINT chk_vendor_user_role** 

**CHECK (role IN (** 

**'OWNER', 'MANAGER', 'FINANCE' )),** 

**CONSTRAINT chk_vendor_user_status** 

**CHECK (status IN (** 

**'INVITED', 'ACTIVE', 'REVOKED' )) );** 

**-- =====================================================** 

**-- 3. VEHICLE CATEGORIES** 

**-- =====================================================** 

# **CREATE TABLE fleet.fleet_vehicle_categories (** 

**id UUID PRIMARY KEY DEFAULT gen_random_uuid(), code VARCHAR(50) NOT NULL UNIQUE, name VARCHAR(100) NOT NULL, vehicle_type VARCHAR(20) NOT NULL, description TEXT, is_active BOOLEAN NOT NULL DEFAULT TRUE, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT chk_vehicle_category_type CHECK (vehicle_type IN ('MOTOR', 'CAR')) );** 

**-- ===================================================== -- 4. VEHICLES** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_vehicles ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, category_id UUID NOT NULL, plate_number VARCHAR(20) NOT NULL, brand VARCHAR(100) NOT NULL, model VARCHAR(100) NOT NULL, manufacture_year SMALLINT NOT NULL, ownership_type VARCHAR(30) NOT NULL, registration_status VARCHAR(30) NOT NULL DEFAULT 'PENDING', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_vehicle_vendor FOREIGN KEY (vendor_id)** 

**REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_vehicle_category** 

**FOREIGN KEY (category_id) REFERENCES fleet.fleet_vehicle_categories(id),** 

**CONSTRAINT uq_vehicle_vendor_id** 

**UNIQUE (vendor_id, id),** 

**CONSTRAINT chk_vehicle_ownership** 

**CHECK (ownership_type IN (** 

**'OWNED', 'FINANCED',** 

**'LEASED' )),** 

**CONSTRAINT chk_vehicle_registration_status** 

**CHECK (registration_status IN (** 

**'PENDING', 'VERIFIED', 'REJECTED',** 

**'EXPIRED' )),** 

# **CONSTRAINT chk_vehicle_year** 

**CHECK (** 

**manufacture_year >= 1900 AND manufacture_year <= 2200** 

**)** 

**);** 

**-- Nomor polisi unik secara platform. -- Jika kebijakan bisnis mengizinkan nomor sama pada -- konteks wilayah berbeda, desain unique key perlu diubah. CREATE UNIQUE INDEX uq_fleet_vehicle_plate_number ON fleet.fleet_vehicles (UPPER(plate_number));** 

**-- =====================================================** 

**-- 5. VEHICLE DOCUMENTS -- =====================================================** 

**CREATE TABLE fleet.fleet_vehicle_documents ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vehicle_id UUID NOT NULL, document_type VARCHAR(40) NOT NULL, storage_key TEXT NOT NULL, document_number VARCHAR(100), issued_at DATE, expires_at DATE, verification_status VARCHAR(30) NOT NULL DEFAULT 'PENDING', verified_by UUID, verified_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_vehicle_document FOREIGN KEY (vehicle_id) REFERENCES fleet.fleet_vehicles(id),** 

**CONSTRAINT fk_vehicle_document_verifier FOREIGN KEY (verified_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_vehicle_document_status CHECK (verification_status IN (** 

**'PENDING', 'VERIFIED', 'REJECTED', 'EXPIRED' )),** 

**CONSTRAINT chk_vehicle_document_dates** 

**CHECK ( expires_at IS NULL OR issued_at IS NULL OR expires_at >= issued_at ) );** 

**-- ===================================================== -- 6. FLEET UNITS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_units ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, vehicle_id UUID NOT NULL, fleet_code VARCHAR(50) NOT NULL, service_type VARCHAR(20) NOT NULL, operational_status VARCHAR(30) NOT NULL DEFAULT 'DRAFT', created_by UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_fleet_unit_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_fleet_unit_vehicle_vendor FOREIGN KEY (vendor_id, vehicle_id) REFERENCES fleet.fleet_vehicles(vendor_id, id),** 

**CONSTRAINT fk_fleet_unit_creator FOREIGN KEY (created_by) REFERENCES identity.users(id),** 

**CONSTRAINT uq_fleet_unit_vehicle** 

**UNIQUE (vehicle_id),** 

**CONSTRAINT uq_fleet_unit_vendor_code UNIQUE (vendor_id, fleet_code),** 

**CONSTRAINT uq_fleet_unit_vendor_id UNIQUE (vendor_id, id),** 

**CONSTRAINT chk_fleet_unit_service_type CHECK (service_type IN ('MOTOR', 'CAR')),** 

**CONSTRAINT chk_fleet_unit_status** 

**CHECK (operational_status IN ( 'DRAFT', 'ACTIVE', 'INACTIVE', 'SUSPENDED' ))** 

**);** 

**-- =====================================================** 

**-- 7. DRIVER PROFILES** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_driver_profiles ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(),** 

**user_id UUID NOT NULL UNIQUE, verification_status VARCHAR(30) NOT NULL DEFAULT 'PENDING', eligibility_status VARCHAR(30) NOT NULL DEFAULT 'RESTRICTED', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_fleet_driver_identity FOREIGN KEY (user_id) REFERENCES identity.users(id),** 

**CONSTRAINT chk_driver_verification** 

**CHECK (verification_status IN ( 'PENDING', 'VERIFIED', 'REJECTED' )),** 

**CONSTRAINT chk_driver_eligibility** 

**CHECK (eligibility_status IN ( 'ELIGIBLE', 'RESTRICTED', 'SUSPENDED' ))** 

**);** 

**-- =====================================================** 

**-- 8. DRIVER REGISTRATION REQUESTS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_driver_registration_requests ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, fleet_unit_id UUID NOT NULL, registration_type VARCHAR(30) NOT NULL, existing_user_id UUID, invited_phone VARCHAR(30), invited_email VARCHAR(200), status VARCHAR(30) NOT NULL DEFAULT 'DRAFT', requested_by UUID NOT NULL, reviewed_by UUID, expires_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_registration_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_registration_fleet_unit FOREIGN KEY (vendor_id, fleet_unit_id) REFERENCES fleet.fleet_units(vendor_id, id),** 

**CONSTRAINT fk_registration_existing_user FOREIGN KEY (existing_user_id)** 

**REFERENCES identity.users(id),** 

**CONSTRAINT fk_registration_requester** 

**FOREIGN KEY (requested_by) REFERENCES identity.users(id),** 

**CONSTRAINT fk_registration_reviewer FOREIGN KEY (reviewed_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_registration_type** 

**CHECK (registration_type IN (** 

**'EXISTING_ACCOUNT', 'NEW_ACCOUNT'** 

**)),** 

**CONSTRAINT chk_registration_status** 

**CHECK (status IN (** 

**'DRAFT',** 

**'INVITED',** 

**'PENDING_VERIFICATION',** 

**'APPROVED',** 

**'REJECTED',** 

**'EXPIRED',** 

**'CANCELLED'** 

**)),** 

**CONSTRAINT chk_registration_identity** 

**CHECK ( (** 

**registration_type = 'EXISTING_ACCOUNT'** 

**AND existing_user_id IS NOT NULL ) OR ( registration_type = 'NEW_ACCOUNT' AND existing_user_id IS NULL AND ( invited_phone IS NOT NULL OR invited_email IS NOT NULL ) ) ) );** 

**-- ===================================================== -- 9. DRIVER ASSIGNMENTS -- =====================================================** 

**CREATE TABLE fleet.fleet_driver_assignments ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, fleet_unit_id UUID NOT NULL, driver_user_id UUID NOT NULL, registration_request_id UUID, start_at TIMESTAMPTZ NOT NULL, end_at TIMESTAMPTZ, status VARCHAR(30) NOT NULL DEFAULT 'PENDING', target_policy_version_id UUID, contract_reference TEXT, created_by UUID NOT NULL, ended_by UUID,** 

# **end_reason TEXT,** 

**created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_assignment_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_assignment_fleet_unit** 

**FOREIGN KEY (vendor_id, fleet_unit_id) REFERENCES fleet.fleet_units(vendor_id, id),** 

**CONSTRAINT fk_assignment_driver FOREIGN KEY (driver_user_id) REFERENCES identity.users(id),** 

**CONSTRAINT fk_assignment_registration** 

**FOREIGN KEY (registration_request_id) REFERENCES fleet.fleet_driver_registration_requests(id),** 

**CONSTRAINT fk_assignment_creator** 

**FOREIGN KEY (created_by) REFERENCES identity.users(id),** 

**CONSTRAINT fk_assignment_ender** 

**FOREIGN KEY (ended_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_assignment_status** 

**CHECK (status IN (** 

**'PENDING', 'ACTIVE',** 

**'ENDED', 'REJECTED', 'CANCELLED' )),** 

**CONSTRAINT chk_assignment_dates CHECK ( end_at IS NULL OR end_at > start_at ) );** 

**-- ===================================================== -- 10. DRIVER CHANGE REQUESTS -- =====================================================** 

**CREATE TABLE fleet.fleet_driver_change_requests ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, fleet_unit_id UUID NOT NULL, old_assignment_id UUID NOT NULL, new_driver_user_id UUID NOT NULL, reason_code VARCHAR(50) NOT NULL, reason_description TEXT, review_mode VARCHAR(30) NOT NULL DEFAULT 'AUTO', status VARCHAR(30) NOT NULL DEFAULT 'SUBMITTED', effective_at TIMESTAMPTZ, requested_by UUID NOT NULL, reviewed_by UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_change_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_change_fleet_unit** 

**FOREIGN KEY (vendor_id, fleet_unit_id) REFERENCES fleet.fleet_units(vendor_id, id),** 

**CONSTRAINT fk_change_old_assignment** 

**FOREIGN KEY (old_assignment_id) REFERENCES fleet.fleet_driver_assignments(id),** 

**CONSTRAINT fk_change_new_driver** 

**FOREIGN KEY (new_driver_user_id) REFERENCES identity.users(id),** 

**CONSTRAINT fk_change_requester FOREIGN KEY (requested_by) REFERENCES identity.users(id),** 

**CONSTRAINT fk_change_reviewer FOREIGN KEY (reviewed_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_change_review_mode** 

**CHECK (review_mode IN ('AUTO', 'PLATFORM_REVIEW')),** 

**CONSTRAINT chk_change_status** 

**CHECK (status IN ( 'SUBMITTED',** 

**'VALIDATING', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'COMPLETED', 'CANCELLED' )) );** 

**-- ===================================================== -- 11. TARGET POLICIES** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_target_policies ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), category_id UUID NOT NULL, region_id UUID, daily_target_amount BIGINT NOT NULL, effective_from DATE NOT NULL, effective_until DATE, version INTEGER NOT NULL, status VARCHAR(20) NOT NULL DEFAULT 'DRAFT', created_by UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_target_category FOREIGN KEY (category_id) REFERENCES fleet.fleet_vehicle_categories(id),** 

**CONSTRAINT fk_target_creator FOREIGN KEY (created_by)** 

# **REFERENCES identity.users(id),** 

# **CONSTRAINT chk_target_amount** 

**CHECK (daily_target_amount >= 0),** 

**CONSTRAINT chk_target_dates CHECK ( effective_until IS NULL OR effective_until >= effective_from ),** 

# **CONSTRAINT chk_target_status** 

**CHECK (status IN ('DRAFT', 'ACTIVE', 'RETIRED')),** 

# **CONSTRAINT uq_target_version** 

**UNIQUE ( category_id, region_id, version ) );** 

**-- ===================================================== -- 12. DAILY OBLIGATIONS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_daily_obligations ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, fleet_unit_id UUID NOT NULL, assignment_id UUID NOT NULL,** 

**business_date DATE NOT NULL, timezone VARCHAR(64) NOT NULL, target_amount BIGINT NOT NULL, collected_amount BIGINT NOT NULL DEFAULT 0, shortfall_amount BIGINT NOT NULL DEFAULT 0, status VARCHAR(30) NOT NULL DEFAULT 'OPEN', target_policy_version_id UUID NOT NULL, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_obligation_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_obligation_unit FOREIGN KEY (vendor_id, fleet_unit_id) REFERENCES fleet.fleet_units(vendor_id, id),** 

**CONSTRAINT fk_obligation_assignment FOREIGN KEY (assignment_id) REFERENCES fleet.fleet_driver_assignments(id),** 

**CONSTRAINT fk_obligation_policy FOREIGN KEY (target_policy_version_id) REFERENCES fleet.fleet_target_policies(id),** 

**CONSTRAINT uq_obligation_assignment_date UNIQUE (assignment_id, business_date),** 

# **CONSTRAINT chk_obligation_amounts** 

**CHECK (** 

**target_amount >= 0 AND collected_amount >= 0 AND shortfall_amount >= 0 ),** 

**CONSTRAINT chk_obligation_status** 

**CHECK (status IN (** 

**'OPEN', 'PARTIAL', 'MET', 'CARRIED', 'SETTLED' )) );** 

**-- ===================================================== -- 13. MONETIZATION CONTRACTS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_monetization_contracts ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, plan_type VARCHAR(30) NOT NULL, revenue_share_rate_bps INTEGER, subscription_amount BIGINT, billing_period VARCHAR(20) NOT NULL DEFAULT 'MONTHLY', effective_from DATE NOT NULL, effective_until DATE, status VARCHAR(20) NOT NULL DEFAULT 'DRAFT', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_monetization_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

# **CONSTRAINT chk_monetization_plan** 

**CHECK (plan_type IN (** 

# **'REVENUE_SHARE',** 

**'SUBSCRIPTION' )),** 

**CONSTRAINT chk_monetization_rate** 

**CHECK (** 

**revenue_share_rate_bps IS NULL OR revenue_share_rate_bps BETWEEN 0 AND 10000 ),** 

**CONSTRAINT chk_monetization_amount** 

**CHECK ( subscription_amount IS NULL OR subscription_amount >= 0 ),** 

**CONSTRAINT chk_monetization_plan_fields CHECK ( ( plan_type = 'REVENUE_SHARE' AND revenue_share_rate_bps IS NOT NULL AND subscription_amount IS NULL ) OR (** 

**plan_type = 'SUBSCRIPTION'** 

**AND subscription_amount IS NOT NULL AND revenue_share_rate_bps IS NULL** 

**) ),** 

**CONSTRAINT chk_monetization_period** 

**CHECK ( effective_until IS NULL OR effective_until >= effective_from ),** 

**CONSTRAINT chk_monetization_status** 

**CHECK (status IN (** 

**'DRAFT', 'ACTIVE', 'EXPIRED', 'TERMINATED' )) );** 

**-- =====================================================** 

**-- 14. TRIP SNAPSHOTS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_trip_snapshots ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), ride_trip_id UUID NOT NULL UNIQUE, vendor_id UUID NOT NULL, fleet_unit_id UUID NOT NULL, vehicle_id UUID NOT NULL,** 

**driver_user_id UUID NOT NULL, assignment_id UUID NOT NULL, service_type VARCHAR(20) NOT NULL, pricing_snapshot JSONB NOT NULL, payment_status VARCHAR(30) NOT NULL, trip_status VARCHAR(30) NOT NULL, completed_at TIMESTAMPTZ, ingested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_snapshot_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_snapshot_unit** 

**FOREIGN KEY (vendor_id, fleet_unit_id) REFERENCES fleet.fleet_units(vendor_id, id),** 

**CONSTRAINT fk_snapshot_vehicle FOREIGN KEY (vehicle_id) REFERENCES fleet.fleet_vehicles(id),** 

**CONSTRAINT fk_snapshot_driver FOREIGN KEY (driver_user_id) REFERENCES identity.users(id),** 

**CONSTRAINT fk_snapshot_assignment FOREIGN KEY (assignment_id) REFERENCES fleet.fleet_driver_assignments(id),** 

# **CONSTRAINT chk_snapshot_service_type** 

**CHECK (service_type IN ('MOTOR', 'CAR')),** 

**CONSTRAINT chk_snapshot_payment_status** 

**CHECK (payment_status IN (** 

**'PENDING', 'CAPTURED', 'FAILED', 'REFUNDED', 'PARTIALLY_REFUNDED', 'DISPUTED' )) );** 

**-- ===================================================== -- 15. ALLOCATION RECORDS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_allocation_records ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), trip_snapshot_id UUID NOT NULL, vendor_id UUID NOT NULL, assignment_id UUID NOT NULL, allocation_type VARCHAR(40) NOT NULL, amount BIGINT NOT NULL, currency CHAR(3) NOT NULL DEFAULT 'IDR', calculation_version VARCHAR(30) NOT NULL, status VARCHAR(30) NOT NULL DEFAULT 'PENDING', financial_journal_reference UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_allocation_snapshot FOREIGN KEY (trip_snapshot_id)** 

**REFERENCES fleet.fleet_trip_snapshots(id),** 

# **CONSTRAINT fk_allocation_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_allocation_assignment FOREIGN KEY (assignment_id) REFERENCES fleet.fleet_driver_assignments(id),** 

**CONSTRAINT chk_allocation_amount** 

**CHECK (amount >= 0),** 

**CONSTRAINT chk_allocation_status** 

**CHECK (status IN (** 

**'PENDING', 'POSTED', 'REVERSED',** 

**'FAILED' ))** 

**);** 

**-- ===================================================== -- 16. OBLIGATION ENTRIES** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_obligation_entries ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), obligation_id UUID NOT NULL, source_obligation_id UUID, allocation_record_id UUID,** 

**entry_type VARCHAR(30) NOT NULL,** 

**amount BIGINT NOT NULL,** 

# **description TEXT,** 

**created_by UUID,** 

**created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_entry_obligation FOREIGN KEY (obligation_id) REFERENCES fleet.fleet_daily_obligations(id),** 

**CONSTRAINT fk_entry_source_obligation** 

**FOREIGN KEY (source_obligation_id) REFERENCES fleet.fleet_daily_obligations(id),** 

**CONSTRAINT fk_entry_allocation** 

**FOREIGN KEY (allocation_record_id) REFERENCES fleet.fleet_allocation_records(id),** 

**CONSTRAINT fk_entry_creator FOREIGN KEY (created_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_entry_type** 

**CHECK (entry_type IN ( 'COLLECTION',** 

**'CARRY_FORWARD', 'ADJUSTMENT',** 

**'REVERSAL',** 

**'SETTLEMENT'** 

**)),** 

# **CONSTRAINT chk_entry_amount** 

**CHECK (amount >= 0)** 

**);** 

**-- ===================================================== -- 17. SUBSCRIPTION INVOICES** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_subscription_invoices ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, contract_id UUID NOT NULL, billing_period_start DATE NOT NULL, billing_period_end DATE NOT NULL, subtotal_amount BIGINT NOT NULL, tax_amount BIGINT NOT NULL DEFAULT 0, total_amount BIGINT NOT NULL, status VARCHAR(30) NOT NULL DEFAULT 'DRAFT', financial_reference UUID, issued_at TIMESTAMPTZ NOT NULL, due_at TIMESTAMPTZ NOT NULL,** 

**CONSTRAINT fk_invoice_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_invoice_contract FOREIGN KEY (contract_id) REFERENCES fleet.fleet_monetization_contracts(id),** 

# **CONSTRAINT chk_invoice_amounts** 

**CHECK (** 

**subtotal_amount >= 0 AND tax_amount >= 0 AND total_amount = subtotal_amount + tax_amount ),** 

**CONSTRAINT chk_invoice_period** 

**CHECK (billing_period_end >= billing_period_start),** 

**CONSTRAINT chk_invoice_status** 

**CHECK (status IN (** 

**'DRAFT', 'ISSUED', 'PAID', 'OVERDUE', 'VOID', 'CANCELLED' )) );** 

**-- ===================================================== -- 18. MAINTENANCE RECORDS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_maintenance_records ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID NOT NULL, vehicle_id UUID NOT NULL, maintenance_type VARCHAR(50) NOT NULL, description TEXT, cost_amount BIGINT,** 

**scheduled_at TIMESTAMPTZ,** 

**completed_at TIMESTAMPTZ, status VARCHAR(30) NOT NULL DEFAULT 'SCHEDULED',** 

**created_by UUID NOT NULL,** 

**created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_maintenance_vendor** 

**FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_maintenance_vehicle_vendor** 

**FOREIGN KEY (vendor_id, vehicle_id) REFERENCES fleet.fleet_vehicles(vendor_id, id),** 

**CONSTRAINT fk_maintenance_creator** 

**FOREIGN KEY (created_by) REFERENCES identity.users(id),** 

**CONSTRAINT chk_maintenance_cost** 

**CHECK (** 

**cost_amount IS NULL** 

**OR cost_amount >= 0 ),** 

**CONSTRAINT chk_maintenance_status** 

**CHECK (status IN (** 

**'SCHEDULED',** 

**'IN_PROGRESS', 'COMPLETED', 'CANCELLED' ))** 

**);** 

**-- =====================================================** 

**-- 19. FLEET AUDIT LOGS** 

**-- =====================================================** 

**CREATE TABLE fleet.fleet_audit_logs ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), vendor_id UUID, actor_user_id UUID, action VARCHAR(100) NOT NULL, resource_type VARCHAR(100) NOT NULL, resource_id UUID NOT NULL, old_values JSONB, new_values JSONB, reason TEXT, correlation_id UUID, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**CONSTRAINT fk_audit_vendor FOREIGN KEY (vendor_id) REFERENCES fleet.fleet_vendors(id),** 

**CONSTRAINT fk_audit_actor** 

**FOREIGN KEY (actor_user_id) REFERENCES identity.users(id)** 

**);** 

# **COMMIT;** 

**Catatan: migration ini merupakan baseline struktur tabel. Sebelum dipakai langsung, perlu disesuaikan dengan nama tabel Identity aktual, tipe UUID aktual, serta standar migration dan schema yang sudah digunakan repository Project Tembus.** 

# **4.2 Migration 002_fleet_constraints_and_indexes.up.sql** 

**Migration kedua menambahkan constraint operasional yang lebih ketat dan index untuk query yang sering digunakan.** 

# **A. Assignment tidak boleh overlap pada Fleet Unit** 

**Ini salah satu constraint paling penting. Satu kendaraan tidak boleh dipegang oleh dua driver pada periode yang tumpang tindih.** 

# **BEGIN;** 

**ALTER TABLE fleet.fleet_driver_assignments** 

**ADD CONSTRAINT ex_fleet_assignment_unit_period** 

**EXCLUDE USING GIST (** 

**fleet_unit_id WITH =,** 

**tstzrange(** 

**start_at, COALESCE(end_at, 'infinity'::timestamptz), '[)' ) WITH &&** 

**)** 

**WHERE (status IN ('ACTIVE', 'ENDED'));** 

# **COMMIT;** 

# **Dengan constraint tersebut:** 

- **Assignment lama dapat berakhir tepat ketika assignment baru dimulai.** 

- **Dua assignment tidak dapat aktif untuk kendaraan yang sama dalam periode yang sama.** 

- **Riwayat assignment tetap dapat disimpan.** 

- **Assignment yang dibatalkan atau ditolak tidak mengunci periode kendaraan.** 

**Contoh periode yang valid:** 

**Driver A: [1 Jan 08:00, 15 Jan 08:00) Driver B: [15 Jan 08:00, infinity) Contoh periode tidak valid:** 

**Driver A: [1 Jan 08:00, 20 Jan 08:00)** 

**Driver B: [15 Jan 08:00, infinity)** 

# **B. Kontrak monetisasi tidak boleh overlap** 

**Vendor tidak boleh memiliki dua kontrak monetisasi aktif pada periode yang sama. ALTER TABLE fleet.fleet_monetization_contracts** 

**ADD CONSTRAINT ex_vendor_monetization_period** 

**EXCLUDE USING GIST (** 

**vendor_id WITH =,** 

**daterange(** 

**effective_from, COALESCE(effective_until + 1, 'infinity'::date), '[)'** 

**) WITH && )** 

**WHERE (status = 'ACTIVE');** 

**Jika paket monetisasi perlu diganti, kontrak lama harus ditutup dengan tanggal efektif yang jelas sebelum kontrak baru diaktifkan.** 

**C. Index untuk query operasional** 

**-- Vendor** 

**CREATE INDEX idx_fleet_vendors_status** 

**ON fleet.fleet_vendors(status);** 

**-- Vendor users** 

**CREATE INDEX idx_fleet_vendor_users_user** 

**ON fleet.fleet_vendor_users(user_id);** 

**CREATE INDEX idx_fleet_vendor_users_vendor_status** 

**ON fleet.fleet_vendor_users(vendor_id, status);** 

**-- Vehicle** 

**CREATE INDEX idx_fleet_vehicles_vendor** 

**ON fleet.fleet_vehicles(vendor_id);** 

**CREATE INDEX idx_fleet_vehicles_category ON fleet.fleet_vehicles(category_id);** 

**CREATE INDEX idx_fleet_vehicles_registration ON fleet.fleet_vehicles(registration_status);** 

**-- Vehicle documents CREATE INDEX idx_vehicle_documents_vehicle ON fleet.fleet_vehicle_documents(vehicle_id);** 

**CREATE INDEX idx_vehicle_documents_expiry ON fleet.fleet_vehicle_documents(expires_at) WHERE expires_at IS NOT NULL;** 

**CREATE INDEX idx_vehicle_documents_verification ON fleet.fleet_vehicle_documents(verification_status);** 

# **-- Fleet units** 

**CREATE INDEX idx_fleet_units_vendor_status ON fleet.fleet_units(vendor_id, operational_status);** 

**CREATE INDEX idx_fleet_units_service_type ON fleet.fleet_units(service_type);** 

**-- Driver** 

**CREATE INDEX idx_fleet_driver_profiles_eligibility ON fleet.fleet_driver_profiles(eligibility_status);** 

**-- Registration requests** 

**CREATE INDEX idx_driver_registration_vendor_status ON fleet.fleet_driver_registration_requests(** 

**vendor_id, status, created_at DESC );** 

**CREATE INDEX idx_driver_registration_existing_user ON fleet.fleet_driver_registration_requests(existing_user_id) WHERE existing_user_id IS NOT NULL;** 

**-- Assignments CREATE INDEX idx_driver_assignments_unit_history ON fleet.fleet_driver_assignments(** 

**fleet_unit_id, start_at DESC );** 

**CREATE INDEX idx_driver_assignments_driver_history ON fleet.fleet_driver_assignments(** 

**driver_user_id, start_at DESC** 

# **);** 

**CREATE INDEX idx_driver_assignments_vendor_status ON fleet.fleet_driver_assignments(** 

**vendor_id,** 

**status** 

# **);** 

**CREATE INDEX idx_driver_assignments_active ON fleet.fleet_driver_assignments(fleet_unit_id) WHERE status = 'ACTIVE';** 

# **-- Change requests** 

**CREATE INDEX idx_driver_change_requests_vendor_status ON fleet.fleet_driver_change_requests(** 

**vendor_id,** 

**status,** 

**created_at DESC );** 

**CREATE INDEX idx_driver_change_requests_review ON fleet.fleet_driver_change_requests(status, created_at) WHERE status = 'PENDING_REVIEW';** 

# **-- Target policies** 

**CREATE INDEX idx_target_policy_category_period** 

**ON fleet.fleet_target_policies(** 

**category_id,** 

**effective_from, effective_until** 

# **);** 

**CREATE INDEX idx_target_policy_active ON fleet.fleet_target_policies(category_id, status) WHERE status = 'ACTIVE';** 

# **-- Daily obligations** 

**CREATE INDEX idx_daily_obligations_vendor_date ON fleet.fleet_daily_obligations(** 

**vendor_id,** 

**business_date DESC** 

**);** 

**CREATE INDEX idx_daily_obligations_unit_date** 

**ON fleet.fleet_daily_obligations(** 

**fleet_unit_id, business_date DESC** 

**);** 

**CREATE INDEX idx_daily_obligations_status ON fleet.fleet_daily_obligations(status, business_date);** 

# **-- Monetization** 

**CREATE INDEX idx_monetization_vendor_status** 

**ON fleet.fleet_monetization_contracts(vendor_id, status);** 

# **-- Trip snapshots** 

**CREATE INDEX idx_trip_snapshots_vendor_completed ON fleet.fleet_trip_snapshots(** 

**vendor_id, completed_at DESC** 

# **);** 

# **CREATE INDEX idx_trip_snapshots_unit_completed** 

**ON fleet.fleet_trip_snapshots(** 

**fleet_unit_id,** 

**completed_at DESC** 

# **);** 

# **CREATE INDEX idx_trip_snapshots_driver_completed** 

**ON fleet.fleet_trip_snapshots(** 

**driver_user_id, completed_at DESC** 

# **);** 

**CREATE INDEX idx_trip_snapshots_assignment ON fleet.fleet_trip_snapshots(assignment_id);** 

**CREATE INDEX idx_trip_snapshots_payment_status ON fleet.fleet_trip_snapshots(payment_status);** 

**-- JSONB pricing lookup only when required CREATE INDEX idx_trip_snapshots_pricing_gin ON fleet.fleet_trip_snapshots USING GIN(pricing_snapshot);** 

# **-- Allocation** 

**CREATE INDEX idx_allocation_vendor_created ON fleet.fleet_allocation_records(** 

**vendor_id, created_at DESC** 

# **);** 

**CREATE INDEX idx_allocation_assignment ON fleet.fleet_allocation_records(assignment_id);** 

**CREATE INDEX idx_allocation_status ON fleet.fleet_allocation_records(status);** 

**-- Obligation entries CREATE INDEX idx_obligation_entries_obligation ON fleet.fleet_obligation_entries(** 

**obligation_id,** 

**created_at** 

# **);** 

**CREATE INDEX idx_obligation_entries_source** 

**ON fleet.fleet_obligation_entries(source_obligation_id) WHERE source_obligation_id IS NOT NULL;** 

**-- Subscription invoices** 

**CREATE INDEX idx_subscription_invoices_vendor_status** 

**ON fleet.fleet_subscription_invoices(** 

**vendor_id,** 

# **status,** 

**due_at** 

# **);** 

# **-- Maintenance** 

**CREATE INDEX idx_maintenance_vehicle_status** 

**ON fleet.fleet_maintenance_records(** 

# **vehicle_id,** 

**status** 

# **);** 

**CREATE INDEX idx_maintenance_vendor_schedule** 

**ON fleet.fleet_maintenance_records(** 

**vendor_id,** 

**scheduled_at** 

# **);** 

# **-- Audit** 

**CREATE INDEX idx_fleet_audit_resource** 

**ON fleet.fleet_audit_logs(** 

**resource_type,** 

# **resource_id,** 

**created_at DESC** 

# **);** 

# **CREATE INDEX idx_fleet_audit_vendor_created** 

**ON fleet.fleet_audit_logs(** 

**vendor_id,** 

**created_at DESC** 

# **);** 

# **CREATE INDEX idx_fleet_audit_correlation** 

**ON fleet.fleet_audit_logs(correlation_id)** 

**WHERE correlation_id IS NOT NULL;** 

# **D. Catatan penggunaan index** 

**Jangan membuat index secara berlebihan. Index di atas adalah baseline untuk query utama Fleet. Setelah production pilot, evaluasi menggunakan:** 

- **EXPLAIN (ANALYZE, BUFFERS).** 

- **Query latency.** 

- **Index hit ratio.** 

- **Table scan frequency.** 

- **Index size.** 

- **Write amplification.** 

**Index JSONB hanya diperlukan apabila aplikasi benar-benar melakukan pencarian berdasarkan isi pricing_snapshot. Jika tidak, index tersebut dapat dihilangkan.** 

# **5. Integritas Relasi Lintas Tabel** 

**Foreign key saja belum cukup untuk menjamin semua data konsisten. Ada sejumlah hubungan yang harus diperiksa lebih ketat.** 

# **5.1 Fleet Unit dan Vehicle Category** 

**fleet_units.service_type harus konsisten dengan kategori kendaraan yang terhubung melalui fleet_vehicles.category_id.** 

# **Contoh:** 

- **Fleet Unit MOTOR tidak boleh mengacu ke kategori CAR.** 

 **Fleet Unit CAR tidak boleh mengacu ke kategori MOTOR.** 

**Validasi ini perlu dilakukan dalam service layer atau trigger database. Rekomendasi utama adalah service layer dengan transaksi database, ditambah constraint tambahan apabila diperlukan.** 

**5.2 Assignment dan Vendor** 

**Assignment harus memenuhi kondisi: assignment.vendor_id = fleet_unit.vendor_id** 

**assignment.fleet_unit_id = fleet_unit.id Foreign key komposit pada migration sudah membantu memastikan vendor dan Fleet Unit cocok. Untuk mencegah mismatch antara assignment dan driver snapshot, tambahkan unique key dan composite FK.** 

**ALTER TABLE fleet.fleet_driver_assignments** 

**ADD CONSTRAINT uq_assignment_snapshot_reference** 

**UNIQUE (** 

**id,** 

**vendor_id, fleet_unit_id,** 

**driver_user_id** 

**);** 

**Kemudian tambahkan constraint pada snapshot:** 

**ALTER TABLE fleet.fleet_trip_snapshots** 

**ADD CONSTRAINT fk_snapshot_assignment_context** 

**FOREIGN KEY (** 

**assignment_id, vendor_id, fleet_unit_id, driver_user_id )** 

**REFERENCES fleet.fleet_driver_assignments ( id,** 

**vendor_id, fleet_unit_id,** 

**driver_user_id );** 

**Dengan begitu, snapshot tidak bisa menyimpan kombinasi vendor, unit, dan driver yang berbeda dari assignment sebenarnya.** 

# **5.3 Snapshot Vehicle Consistency** 

**Snapshot harus merujuk kendaraan yang sama dengan Fleet Unit. ALTER TABLE fleet.fleet_units** 

**ADD CONSTRAINT uq_fleet_unit_vehicle_context** 

**UNIQUE (** 

**id, vendor_id, vehicle_id** 

# **);** 

**ALTER TABLE fleet.fleet_trip_snapshots** 

**ADD CONSTRAINT fk_snapshot_unit_vehicle_context** 

**FOREIGN KEY (** 

**fleet_unit_id,** 

**vendor_id,** 

**vehicle_id** 

**)** 

**REFERENCES fleet.fleet_units (** 

**id,** 

**vendor_id, vehicle_id** 

# **);** 

# **5.4 Target Policy Snapshot** 

**Target harian tidak boleh mengikuti perubahan target terbaru secara otomatis. Setiap fleet_daily_obligations harus menyimpan:** 

- **target_policy_version_id.** 

- **target_amount saat kewajiban dibuat.** 

- **business_date.** 

- **timezone.** 

- **assignment_id.** 

**Dengan cara ini, jika target kategori kendaraan berubah pada bulan berikutnya, histori kewajiban bulan sebelumnya tetap menggunakan nominal yang berlaku saat itu.** 

# **6. Database Transaction Rules** 

# **6.1 Driver Assignment Creation** 

**Pembuatan assignment harus dijalankan dalam satu transaksi database.** 

**Urutan yang direkomendasikan:** 

**1. Lock Fleet Unit.** 

**2. Validasi status Fleet Unit.** 

**3. Validasi driver eligibility.** 

**4. Validasi dokumen kendaraan.** 

**5. Validasi tidak ada assignment aktif.** 

**6. Validasi persetujuan driver.** 

**7. Buat assignment.** 

**8. Update status terkait.** 

**9. Simpan audit event.** 

**10. Commit.** 

**Contoh pola SQL:** 

**BEGIN;** 

**SELECT id, operational_status FROM fleet.fleet_units WHERE id = $1 AND vendor_id = $2 FOR UPDATE;** 

**-- Validasi dilakukan di application service.** 

**INSERT INTO fleet.fleet_driver_assignments (** 

**vendor_id, fleet_unit_id, driver_user_id, start_at, status, created_by ) VALUES (** 

**$2, $1, $3, $4, 'ACTIVE', $5 );** 

# **COMMIT;** 

**FOR UPDATE penting agar dua request bersamaan tidak berhasil membuat assignment aktif untuk kendaraan yang sama.** 

**Database exclusion constraint tetap menjadi lapisan proteksi terakhir.** 

# **6.2 Driver Replacement** 

**Pergantian driver tidak boleh dilakukan dengan langsung mengubah driver_user_id pada assignment lama.** 

# **Gunakan transaksi:** 

**1. Lock Fleet Unit.** 

**2. Lock assignment lama.** 

**3. Validasi permintaan pergantian.** 

**4. Pastikan tidak ada trip aktif.** 

**5. Pastikan review telah selesai jika diperlukan.** 

**6. Akhiri assignment lama.** 

**7. Buat assignment baru.** 

**8. Catat hasil rekonsiliasi.** 

**9. Catat audit log.** 

**10. Commit.** 

**Jika satu langkah gagal, seluruh perubahan harus rollback.** 

# **6.3 Trip Event Ingestion** 

**Saat Ride mengirim event ride.trip.completed:** 

**1. Validasi event ID.** 

**2. Validasi trip ID.** 

**3. Validasi snapshot assignment.** 

**4. Simpan snapshot.** 

**5. Proses allocation calculation sesuai kebijakan.** 

**6. Simpan allocation record.** 

**7. Kirim event ke proses Financial melalui transactional outbox.** 

**8. Tandai event telah diproses.** 

**Duplicate event tidak boleh menghasilkan snapshot atau alokasi kedua.** 

# **7. Event Inbox, Outbox dan Idempotency** 

**Karena Fleet terhubung dengan Ride dan Financial, sistem membutuhkan mekanisme agar event tidak hilang dan tidak diproses berulang.** 

# **7.1 fleet_event_inbox** 

**Mencatat event eksternal yang sudah diterima Fleet.** 

**CREATE TABLE fleet.fleet_event_inbox (** 

**id UUID PRIMARY KEY DEFAULT gen_random_uuid(),** 

**source VARCHAR(50) NOT NULL,** 

**event_id VARCHAR(150) NOT NULL,** 

**event_type VARCHAR(100) NOT NULL,** 

**payload JSONB NOT NULL,** 

**status VARCHAR(30) NOT NULL DEFAULT 'RECEIVED',** 

**received_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**processed_at TIMESTAMPTZ, error_message TEXT,** 

**CONSTRAINT uq_fleet_event_source_id** 

**UNIQUE (source, event_id),** 

**CONSTRAINT chk_fleet_inbox_status** 

**CHECK (status IN ( 'RECEIVED', 'PROCESSING', 'PROCESSED', 'FAILED', 'DEAD_LETTER'** 

**)) );** 

**CREATE INDEX idx_fleet_event_inbox_status ON fleet.fleet_event_inbox(status, received_at);** 

**CREATE INDEX idx_fleet_event_inbox_type ON fleet.fleet_event_inbox(event_type, received_at DESC); 7.2 fleet_outbox_events Mencatat event yang harus dipublikasikan Fleet ke domain lain. CREATE TABLE fleet.fleet_outbox_events ( id UUID PRIMARY KEY DEFAULT gen_random_uuid(), aggregate_type VARCHAR(100) NOT NULL, aggregate_id UUID NOT NULL, event_type VARCHAR(100) NOT NULL, payload JSONB NOT NULL, status VARCHAR(30) NOT NULL DEFAULT 'PENDING', retry_count INTEGER NOT NULL DEFAULT 0, next_retry_at TIMESTAMPTZ, created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),** 

**published_at TIMESTAMPTZ,** 

**CONSTRAINT chk_fleet_outbox_status** 

**CHECK (status IN (** 

**'PENDING', 'PUBLISHING', 'PUBLISHED',** 

**'FAILED', 'DEAD_LETTER' )),** 

**CONSTRAINT chk_fleet_outbox_retry** 

**CHECK (retry_count >= 0)** 

**);** 

**CREATE INDEX idx_fleet_outbox_pending** 

**ON fleet.fleet_outbox_events(next_retry_at, created_at) WHERE status IN ('PENDING', 'FAILED');** 

**7.3 fleet_idempotency_keys** 

**Mencegah request yang sama membuat operasi berulang. CREATE TABLE fleet.fleet_idempotency_keys (** 

**id UUID PRIMARY KEY DEFAULT gen_random_uuid(), idempotency_key VARCHAR(150) NOT NULL, scope VARCHAR(100) NOT NULL, request_hash VARCHAR(128) NOT NULL, response_status INTEGER,** 

**response_body JSONB,** 

**status VARCHAR(20) NOT NULL DEFAULT 'PROCESSING', created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), expires_at TIMESTAMPTZ,** 

# **CONSTRAINT uq_fleet_idempotency_scope** 

**UNIQUE (scope, idempotency_key),** 

**CONSTRAINT chk_fleet_idempotency_status** 

**CHECK (status IN (** 

**'PROCESSING',** 

**'COMPLETED',** 

**'FAILED'** 

**))** 

**);** 

# **CREATE INDEX idx_fleet_idempotency_expiry** 

**ON fleet.fleet_idempotency_keys(expires_at)** 

**WHERE expires_at IS NOT NULL;** 

# **Aturan idempotency:** 

- **Request dengan key dan payload yang sama harus mengembalikan hasil sebelumnya.** 

- **Request dengan key sama tetapi payload berbeda harus ditolak.** 

- **Key harus memiliki scope yang jelas, misalnya vendor dan endpoint.** 

- **Key tidak boleh dihapus sebelum masa retensi yang ditetapkan.** 

- **Operasi finansial harus menggunakan idempotency key yang dapat ditelusuri sampai Financial Ledger.** 

# **8. Database Immutability dan Audit Protection** 

# **Ada data yang tidak boleh berubah setelah transaksi final.** 

|**Tabel**|**Kebijakan**|
|---|---|
|**fleet_trip_snapshots**|**Immutable setelah dibuat**|
|**fleet_allocation_records**|**Tidak boleh mengubah hasil posting; gunakan reversal**|
|**fleet_obligation_entries**|**Append-only**|
|**fleet_audit_logs**|**Append-only**|
|**fleet_driver_assignments**|**Tidak boleh menghapus histori; perubahan melalui lifecycle**|
|**fleet_target_policies**|**Versi historis tidak boleh ditimpa**|



**fleet_monetization_contracts Perubahan menggunakan versi atau periode baru** 

**Contoh trigger proteksi snapshot:** 

**CREATE OR REPLACE FUNCTION fleet.prevent_trip_snapshot_mutation()** 

**RETURNS TRIGGER** 

**LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'Fleet trip snapshots are immutable'; END; $$; CREATE TRIGGER trg_trip_snapshot_immutable BEFORE UPDATE OR DELETE ON fleet.fleet_trip_snapshots FOR EACH ROW EXECUTE FUNCTION fleet.prevent_trip_snapshot_mutation(); Contoh proteksi obligation entries: CREATE OR REPLACE FUNCTION fleet.prevent_obligation_entry_mutation() RETURNS TRIGGER LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'Obligation entries are append-only'; END; $$; CREATE TRIGGER trg_obligation_entry_immutable BEFORE UPDATE OR DELETE ON fleet.fleet_obligation_entries** 

# **FOR EACH ROW** 

**EXECUTE FUNCTION fleet.prevent_obligation_entry_mutation();** 

**Catatan: proteksi trigger bukan pengganti database permission. Akun aplikasi tidak boleh memiliki hak untuk menonaktifkan trigger atau mengubah tabel secara langsung di production. Proses koreksi harus melalui fungsi bisnis yang berwenang.** 

# **9. Row-Level Security dan Tenant Isolation** 

**Tembus Fleet merupakan sistem multi-tenant. Data satu vendor tidak boleh dapat diakses vendor lainnya.** 

**Ada dua lapisan perlindungan:** 

**1. Authorization di backend Go.** 

**2. Row-Level Security (RLS) di PostgreSQL sebagai pertahanan tambahan.** 

**RLS dapat diaktifkan setelah strategi koneksi dan transaction context di backend sudah disiapkan.** 

**Contoh penerapan untuk tabel kendaraan:** 

**ALTER TABLE fleet.fleet_vehicles** 

**ENABLE ROW LEVEL SECURITY;** 

**ALTER TABLE fleet.fleet_vehicles FORCE ROW LEVEL SECURITY;** 

**CREATE POLICY fleet_vehicle_vendor_isolation ON fleet.fleet_vehicles** 

**USING (** 

**vendor_id = NULLIF( current_setting('app.current_vendor_id', true), '' )::UUID )** 

**WITH CHECK (** 

**vendor_id = NULLIF( current_setting('app.current_vendor_id', true), ''** 

# **)::UUID** 

# **);** 

**Contoh pengaturan context dari backend:** 

# **BEGIN;** 

**SELECT set_config(** 

**'app.current_vendor_id',** 

**$1, true );** 

**true** 

# **SELECT *** 

**FROM fleet.fleet_vehicles;** 

# **COMMIT;** 

**set_config(..., true) mengatur nilai untuk transaksi saat ini. Pastikan backend selalu menggunakan transaksi dan mengatur context sebelum query tenant dijalankan. Ini penting ketika menggunakan connection pooling.** 

**Penerapan RLS harus diperluas ke seluruh tabel tenant-owned, termasuk vendor users, Fleet Units, assignments, obligations, snapshots, dan maintenance.** 

**Untuk tabel yang tidak mempunyai vendor_id secara langsung, tenant harus diturunkan melalui relasi atau tabel tersebut harus diberi vendor_id secara eksplisit.** 

**Peringatan: jangan mengandalkan nilai session yang dapat diatur oleh user aplikasi tanpa validasi. Gunakan database role dengan hak terbatas, jangan berikan akses superuser atau BYPASSRLS kepada aplikasi, dan uji skenario connection pooling serta pergantian tenant.** 

**10. Migration Rollback** 

**Setiap migration wajib mempunyai pasangan .down.sql.** 

**10.1 003_fleet_support_tables.down.sql** 

**BEGIN;** 

**DROP TABLE IF EXISTS fleet.fleet_idempotency_keys;** 

**DROP TABLE IF EXISTS fleet.fleet_outbox_events;** 

**DROP TABLE IF EXISTS fleet.fleet_event_inbox;** 

# **COMMIT;** 

**10.2 002_fleet_constraints_and_indexes.down.sql** 

**BEGIN;** 

**ALTER TABLE fleet.fleet_driver_assignments DROP CONSTRAINT IF EXISTS fk_snapshot_assignment_context;** 

**ALTER TABLE fleet.fleet_trip_snapshots** 

**DROP CONSTRAINT IF EXISTS fk_snapshot_unit_vehicle_context;** 

**ALTER TABLE fleet.fleet_units DROP CONSTRAINT IF EXISTS uq_fleet_unit_vehicle_context;** 

**ALTER TABLE fleet.fleet_driver_assignments** 

**DROP CONSTRAINT IF EXISTS uq_assignment_snapshot_reference;** 

**ALTER TABLE fleet.fleet_monetization_contracts** 

**DROP CONSTRAINT IF EXISTS ex_vendor_monetization_period;** 

**ALTER TABLE fleet.fleet_driver_assignments** 

**DROP CONSTRAINT IF EXISTS ex_fleet_assignment_unit_period;** 

# **COMMIT;** 

**Jika index dibuat melalui migration kedua, tambahkan juga DROP INDEX IF EXISTS untuk seluruh index yang dibuat di migration tersebut. Jangan menghapus index atau constraint yang telah dimiliki migration lain.** 

**10.3 001_create_fleet_schema.down.sql** 

**BEGIN;** 

**DROP SCHEMA IF EXISTS fleet CASCADE;** 

**COMMIT;** 

**Migration pertama hanya boleh di-rollback pada lingkungan development atau jika seluruh data Fleet memang boleh dihapus. Jangan menjalankan DROP SCHEMA ... CASCADE pada production sebagai prosedur rollback biasa.** 

**Untuk production, gunakan forward migration yang aman dan prosedur restore yang telah diuji. 11. Database Migration Execution Order** 

**Urutan migration yang direkomendasikan:** 

|**Uruta**|**n Migration**|**Fungsi**|
|---|---|---|
|**001**|**create_fleet_schema**|**Membuat schema dan tabel inti**|
|**002**|**fleet_constraints_and_indexes**|**l Menambahkan constraint dan index**|
|**003**|**fleet_event_support**|**Inbox, outbox, idempotency**|
|**004**|**fleet_immutability**|**Trigger proteksi histori**|
|**005**|**fleet_rls**|**Tenant isolation di database**|
|**006**|**fleet_seed_vehicle_categories **|**Master kategori kendaraan**|
|**007**|**fleet_reporting_views**|**View dan query reporting**|



**Contoh struktur folder:** 

# **migrations/** 

**│** 

- **├── 001_create_fleet_schema.up.sql** 

- **├── 001_create_fleet_schema.down.sql │** 

- **├── 002_fleet_constraints_and_indexes.up.sql** 

- **├── 002_fleet_constraints_and_indexes.down.sql │** 

- **├── 003_fleet_event_support.up.sql** 

- **├── 003_fleet_event_support.down.sql │** 

- **├── 004_fleet_immutability.up.sql** 

- **├── 004_fleet_immutability.down.sql │** 

- **├── 005_fleet_rls.up.sql** 

**├── 005_fleet_rls.down.sql** 

**│** 

- **├── 006_fleet_seed_vehicle_categories.up.sql** 

- **├── 006_fleet_seed_vehicle_categories.down.sql** 

**│** 

- **├── 007_fleet_reporting_views.up.sql** 

**└── 007_fleet_reporting_views.down.sql** 

**Jangan menggabungkan migration yang sudah pernah dijalankan di environment bersama menjadi satu migration baru. Buat migration tambahan agar riwayat perubahan database tetap dapat ditelusuri.** 

**12. Seed Data Kategori Kendaraan** 

**Kategori berikut merupakan master awal. Target setoran tidak dimasukkan di seed ini karena nominalnya belum final.** 

**INSERT INTO fleet.fleet_vehicle_categories (** 

**code,** 

**name,** 

**vehicle_type, description** 

**)** 

# **VALUES** 

**(** 

**'MOTOR',** 

**'Motor',** 

**'MOTOR',** 

**'Kategori kendaraan motor standar'** 

**),** 

**(** 

**'MOTOR_PREMIUM',** 

**'Motor Premium',** 

**'MOTOR',** 

**'Kategori kendaraan motor premium'** 

**),** 

**( 'CITY_CAR', 'City Car', 'CAR', 'Kategori mobil city car' ), ( 'SEDAN', 'Sedan', 'CAR', 'Kategori kendaraan sedan' ), ( 'MPV', 'MPV', 'CAR', 'Kategori kendaraan multi-purpose vehicle' ), ( 'PREMIUM_MPV', 'Premium MPV', 'CAR', 'Kategori kendaraan premium MPV' ) ON CONFLICT (code) DO NOTHING; Seed ini aman dijalankan ulang karena menggunakan ON CONFLICT. 13. Query Operasional Utama Query berikut merupakan contoh kebutuhan utama backend Fleet. 13.1 Mendapatkan Fleet Unit dan Driver Aktif SELECT** 

**fu.id AS fleet_unit_id, fu.fleet_code, fu.operational_status, fv.plate_number, fv.brand, fv.model, fa.id AS assignment_id, fa.driver_user_id, fa.start_at FROM fleet.fleet_units fu JOIN fleet.fleet_vehicles fv ON fv.id = fu.vehicle_id LEFT JOIN fleet.fleet_driver_assignments fa ON fa.fleet_unit_id = fu.id AND fa.status = 'ACTIVE' WHERE fu.vendor_id = $1 ORDER BY fu.created_at DESC; 13.2 Riwayat Pergantian Driver SELECT fa.id AS assignment_id, fa.driver_user_id, fa.start_at, fa.end_at, fa.status, fa.end_reason FROM fleet.fleet_driver_assignments fa WHERE fa.fleet_unit_id = $1 ORDER BY fa.start_at DESC; 13.3 Ringkasan Target Harian SELECT** 

**business_date,** 

**target_amount, collected_amount, shortfall_amount, status FROM fleet.fleet_daily_obligations WHERE vendor_id = $1 AND business_date BETWEEN $2 AND $3 ORDER BY business_date DESC; 13.4 Trip Driver Berdasarkan Assignment SELECT** 

**ride_trip_id, fleet_unit_id, driver_user_id, assignment_id, service_type, payment_status, completed_at FROM fleet.fleet_trip_snapshots WHERE assignment_id = $1 ORDER BY completed_at DESC; 13.5 Dokumen Kendaraan yang Mendekati Kedaluwarsa** 

# **SELECT** 

**fv.plate_number, fvd.document_type, fvd.expires_at, fvd.verification_status FROM fleet.fleet_vehicle_documents fvd JOIN fleet.fleet_vehicles fv ON fv.id = fvd.vehicle_id WHERE fvd.expires_at IS NOT NULL AND fvd.expires_at <= CURRENT_DATE + INTERVAL '30 days'** 

# **AND fvd.verification_status = 'VERIFIED'** 

# **ORDER BY fvd.expires_at ASC;** 

# **14. Database Testing Requirements** 

# **Sebelum migration dinyatakan siap, QA harus menguji integritas database.** 

|**ID**<br>**Skenario**|**Hasil yang diharapkan**|
|---|---|
|**DB-001 Membuat vendor valid**|**Berhasil**|
|**DB-002 Membuat Fleet Unit tanpa kendaraan**|**Gagal**|
|**DB-003 Membuat dua Fleet Unit untuk satu kendaraan**|**Gagal**|
|**DB-004 Fleet Unit vendor A memakai kendaraan vendor B**|**Gagal**|
|**DB-005 Dua assignment aktif pada kendaraan yang sama**|**Gagal**|
|**DB-006 Dua assignment dengan periode overlap**|**Gagal**|
|**DB-007**<sup>**Assignment baru dimulai tepat saat assignment lama**</sup><br>**berakhir**|**Berhasil**|
|**DB-008 Driver ID tidak ditemukan di Identity**|**Gagal**|
|**DB-009**<sup>**Trip snapshot memakai driver yang berbeda dari**</sup><br>**assignment**|**Gagal**|
|**DB-010 Trip ID duplikat**|**Gagal**|
|**DB-011 Target harian negatif**|**Gagal**|
|**DB-012 Nilai uang menggunakan pecahan**|**Tidak didukung oleh tipe**<br>**BIGINT**|
|**DB-013 Kontrak monetisasi overlap**|**Gagal**|
|**DB-014 Vendor A membaca data Vendor B**|**Ditolak**|
|**DB-015 Update snapshot final**|**Gagal**|
|**DB-016 Menghapus obligation entry**|**Gagal**|
|**DB-017 Event Ride dikirim dua kali**|**Hanya diproses sekali**|
|**DB-018 Rollback transaksi assignment**|**Tidak ada perubahan parsial**|
|**14.1 Integration Testing**||
|**Pengujian harus melibatkan tiga domain:**||
|**Identity**||
|**|**<br>**v**||



# **Fleet** 

**| +------ Ride |** 

**+------ Financial** 

**Skenario wajib:** 

   **1. Driver baru dibuat melalui Fleet dan akun tercipta melalui Identity.** 

   **2. Driver yang sudah ada dapat dihubungkan ke Fleet Unit.** 

   **3. Driver menyetujui assignment.** 

   **4. Ride menerima Fleet Unit dan driver aktif untuk dispatch.** 

   **5. Trip selesai dan Ride menerbitkan event.** 

   **6. Fleet menerima snapshot dengan assignment yang benar.** 

   **7. Financial memproses alokasi berdasarkan kebijakan.** 

   **8. Pergantian driver tidak mengubah histori trip.** 

   **9. Refund menghasilkan adjustment finansial.** 

   **10. Vendor tidak dapat mengakses data vendor lain.** 

**15. Catatan Desain yang Harus Diselesaikan Sebelum Production** 

**Ada beberapa bagian yang sengaja belum dikunci di migration baseline.** 

|**Area**|**Hal yang perlu diputuskan**|
|---|---|
|**Wilayah**|**Referensi region_id harus menggunakan master wilayah Project Tembus yang**<br>**sebenarnya**|
|**Identity**|**Nama schema, tabel, dan tipe ID harus disamakan dengan Identity aktual**|
|**Ride**|**Referensi trip dan event contract harus disamakan dengan Ride aktual**|
|**Financial**|**Referensi journal harus menggunakan ID dan kontrak ledger yang sudah ada**|
|**Target**|**Aturan target saat driver berganti di tengah hari**|
|**Assignment **|**Apakah satu driver boleh mengoperasikan lebih dari satu Fleet Unit**|
|**Vendor**|**Apakah nomor polisi unik global atau berdasarkan wilayah/negara**|
|**Monetisasi **|**Apakah kontrak berlaku di tingkat vendor atau dapat berbeda per Fleet Unit**|
|**Dokumen**|**Daftar dokumen wajib per kategori dan jenis kepemilikan kendaraan**|
|**RLS**|**Strategi tenant context pada koneksi PostgreSQL dan connection pool**|
|**Dua perhati**|**ian khusus:**|



- **Constraint assignment di migration ini mengunci satu assignment aktif per Fleet Unit. Belum ada larangan global bahwa satu driver tidak boleh memiliki assignment pada beberapa Fleet Unit, karena aturan operasional tersebut masih perlu dikonfirmasi.** 

- **Paket monetisasi di baseline ini berlaku pada tingkat vendor. Jika nantinya vendor boleh memilih paket berbeda untuk kendaraan yang berbeda, kontrak harus diubah menjadi relasi yang memiliki cakupan Fleet Unit.** 

# **16. Definition of Done — Database Layer** 

# **Database Fleet dapat dinyatakan siap untuk tahap backend implementation jika:** 

- **Semua tabel inti berhasil dibuat.** 

- **Semua foreign key dan unique constraint aktif.** 

- **Assignment overlap ditolak oleh database.** 

- **Monetization contract overlap ditolak.** 

- **Tenant isolation berhasil diuji.** 

- **Snapshot trip dan financial record memiliki perlindungan histori.** 

- **Index untuk query utama tersedia.** 

- **Event inbox/outbox dan idempotency tersedia.** 

- **Migration up dan down diuji di database development.** 

- **Migration dapat dijalankan secara konsisten pada staging.** 

- **Tidak ada foreign key yang mengarah ke tabel atau schema yang belum tersedia.** 

- **Integration test Identity, Ride, Fleet, dan Financial lulus.** 

- **Backup dan restore database berhasil diuji.** 

# **17. Rekomendasi Struktur Repository Backend Go** 

# **project-tembus/** 

# **│** 

- **├── internal/** 

- **│   │** 

- **│   ├── fleet/** 

- **│   │   ├── domain/** 

- **│   │   │   ├── vendor.go** 

- **│   │   │   ├── vehicle.go** 

- **│   │   │   ├── fleet_unit.go** 

- **│   │   │   ├── driver.go** 

- **│   │   │   ├── assignment.go** 

- **│   │   │   ├── obligation.go** 

- **│   │   │   └── monetization.go** 

- **│   │   │** 

- **│   │   ├── application/** 

- **│   │   │   ├── vendor_service.go** 

- **│   │   │   ├── vehicle_service.go** 

- **│   │   │   ├── driver_service.go** 

- **│   │   │   ├── assignment_service.go** 

- **│   │   │   ├── obligation_service.go** 

- **│   │   │   └── monetization_service.go** 

**│   │   │** 

- **│   │   ├── infrastructure/** 

- **│   │   │   ├── postgres/** 

- **│   │   │   │   ├── vendor_repository.go** 

- **│   │   │   │   ├── vehicle_repository.go** 

- **│   │   │   │   ├── assignment_repository.go** 

- **│   │   │   │   └── obligation_repository.go** 

- **│   │   │   │** 

- **│   │   │   ├── events/** 

- **│   │   │   └── outbox/** 

- **│   │   │** 

- **│   │   ├── transport/** 

- **│   │   │   └── http/ │   │   │** 

- **│   │   └── tests/ │   │ │   └── ... │** 

- **├── migrations/** 

- **│   └── fleet/** 

- **│       ├── 001_create_fleet_schema.up.sql** 

- **│       ├── 001_create_fleet_schema.down.sql** 

- **│       ├── 002_fleet_constraints_and_indexes.up.sql** 

- **│       ├── 002_fleet_constraints_and_indexes.down.sql** 

- **│       ├── 003_fleet_event_support.up.sql** 

- **│       └── 003_fleet_event_support.down.sql** 

- **│** 

**└── ...** 

# **18. Kesimpulan Arsitektur Database** 

**Database Fleet dibangun dengan empat prinsip utama:** 

**1. Stable vehicle identity: Fleet Unit tetap sama walaupun driver berganti.** 

**2. Historical integrity: assignment, trip, target, dan transaksi historis tidak berubah karena pergantian konfigurasi.** 

**3. Financial integrity: perhitungan Fleet tidak menggantikan Financial Ledger utama Tembus.** 

**4. Tenant isolation: setiap vendor hanya dapat mengakses data yang menjadi kewenangannya.** 

**Dokumen ini menjadi baseline untuk implementasi database Fleet, tetapi belum merupakan migration production-ready sampai referensi Identity, Ride, Financial, wilayah, dan kebijakan operasional aktual diselaraskan.** 

# **14. Integration test specification** 

# **14.1 Tujuan pengujian** 

**Integration test harus membuktikan bahwa:** 

**1. Seluruh modul Fleet bekerja dengan PostgreSQL menggunakan migration sebenarnya.** 

**2. Business rules tetap berlaku ketika beberapa request berjalan bersamaan.** 

**3. Transaction rollback tidak meninggalkan data parsial.** 

**4. Event yang dikirim berulang tidak menghasilkan transaksi ganda.** 

**5. Integrasi Ride, Identity, Payment, dan Financial Ledger menangani kegagalan dengan aman.** 

**6. Tenant A tidak dapat mengakses data Tenant B.** 

**7. Data finansial dan snapshot historis tidak dapat dimodifikasi secara sembarangan.** 

# **14.2 Testing pyramid** 

|**flowchart TB**|||
|---|---|---|
|**A["End-to-End Tests**|**"]**||
|**B["Integration Tests"**|**i ]**||
|**C["Contract Tests"]**|||
|**D["Unit Tests"]**|||
|**A --> B**|||
|**B --> C**|||
|**B --> D**|||
|**Jenis**|**Cakupan**|**Infrastruktur**|
|**Unit test**|**Domain rules, calculation, validation**|**Mock/fake**|
|**Repository integration **|**Query, constraint, transaction**|**PostgreSQL**|
|**Service integration**|**Use case lintas repository**|**PostgreSQL + test adapters**|
|**API integration**|**HTTP, middleware, DTO, auth**|**Test server + PostgreSQL**|
|**Event integration**|**Inbox, outbox, retry**|**PostgreSQL + broker/test broker**|
|**Contract test**|**Kesamaan kontrak antardomain**|**Schema/event fixtures**|
|**End-to-end**|**Alur Fleet sampai Ride/Payment/Ledge**|**r Staging environment**|



**Ketentuan: mock tidak boleh menjadi satu-satunya pengujian repository. Constraint PostgreSQL, RLS, locking, dan transaksi harus benar-benar diuji pada PostgreSQL.** 

**14.3 Test environment** 

**Rekomendasi stack Go:** 

|**Komponen**|**Pilihan**|
|---|---|
|**Test framework **|**testing bawaan Go**|
|**Assertion**|**testify**|
|**PostgreSQL**|**Testcontainers PostgreSQL**|
|**HTTP**|**httptest**|
|**Mock interface **|**gomock atau fake adapter**|
|**Migration**|**Migration runner project**|



**Event broker Testcontainers sesuai broker yang digunakan** 

**Race detection go test -race** 

**Coverage go test -coverprofile** 

**Versi dependency harus mengikuti standar repository Project Tembus. Jangan memasang library baru sebelum memeriksa dependency yang sudah tersedia.** 

**Contoh konfigurasi:** 

**type IntegrationTestEnvironment struct {** 

**DB          *sql.DB** 

# **TxManager   TxManager** 

# **Repositories Repositories** 

# **Services    Services** 

# **EventBroker EventBroker** 

# **Cleanup     func()** 

# **}** 

# **Setiap test harus:** 

- **Memulai dari schema hasil migration.** 

- **Memiliki fixture yang terisolasi.** 

- **Menggunakan data tenant berbeda untuk test isolasi.** 

- **Membersihkan resource setelah test.** 

- **Tidak bergantung pada urutan test.** 

- **Tidak menggunakan data produksi.** 

# **15. Test scenario per modul** 

# **15.1 Vendor Management** 

|**ID**<br>**Skenario**|**Expected result**|
|---|---|
|**VEN-001 Membuat vendor dengan data valid**|**Vendor PENDING_REVIEW**|
|**VEN-002 Nama legal kosong**|**Validation error**|
|**VEN-003 Email tidak valid**|**Validation error**|
|**VEN-004 Vendor dengan identitas legal duplikat**|**Conflict sesuai uniqueness policy**|
|**VEN-005 Vendor mengaktifkan dirinya sendiri**|**Forbidden**|
|**VEN-006 Super Admin mengaktifkan vendor valid **|**Status ACTIVE**|
|**VEN-007 Vendor disuspend**|**Status berubah dan audit tercatat**|



# **VEN-008 Vendor suspended membuat assignment Ditolak** 

**VEN-009 Vendor A membaca detail Vendor B Tidak dapat mengakses VEN-010 Aktivasi vendor dan outbox insert gagal Seluruh transaksi rollback** 

# **15.2 Vendor Membership** 

**ID Skenario Expected result MEM-001 Owner mengundang Fleet Manager Invitation dibuat MEM-002 Undangan diterima oleh pengguna yang benar Membership aktif MEM-003 Undangan diterima oleh pengguna berbeda Ditolak MEM-004 Owner mengubah role anggota Role berubah dan audit tercatat MEM-005 Fleet Manager mencoba mengubah Owner Forbidden MEM-006 Owner terakhir dinonaktifkan Ditolak MEM-007 Membership vendor A digunakan ke vendor B Forbidden MEM-008 Undangan yang sudah kedaluwarsa diterima Ditolak** 

**15.3 Vehicle dan Document** 

**ID Skenario Expected result VEH-001 Registrasi kendaraan valid Kendaraan dibuat VEH-002 Nomor kendaraan duplikat Conflict VEH-003 Kategori tidak ditemukan Not found/validation error VEH-004**<sup>**Kategori motor dipasangkan dengan service**</sup> **Ditolak mobil VEH-005 Kendaraan financed tanpa dokumen wajib Tidak dapat diaktifkan VEH-006 Dokumen valid disetujui Status dokumen APPROVED VEH-007 Dokumen kedaluwarsa Kendaraan tidak eligible sesuai policy VEH-008 Kendaraan memiliki Fleet Unit kedua Unique constraint mencegah VEH-009 Kendaraan vendor A diubah vendor B Ditolak Order baru diblokir; trip aktif ditangani VEH-010 Kendaraan suspend dengan trip aktif Ride** 

**15.4 Fleet Unit** 

**ID Skenario** 

**Expected result** 

|**UNIT-00**<br>**UNIT-00**<br>|**1 Membuat Fleet Unit dari kendaraan eli**<br>**2 Membuat Fleet Unit dari kendaraan be**<br>|**gible**<br>**lum eligible**<br>|**Fleet Unit dibuat**<br>  **Ditolak**<br>**l**|
|---|---|---|---|
|**UNIT-00**|**3 Membuat dua Fleet Unit dari kendaraa**|**n sama**|**Conflict**|
|**UNIT-00**|**4 Fleet Unit suspend**||**Tidak menerima assignment baru**|
|**UNIT-00**|**5 Fleet Unit diaktifkan kembali**||**Eligible jika seluruh syarat terpenuhi**|
|**UNIT-00**|**6 Ganti driver**||**ID Fleet Unit tetap**|
|**UNIT-00**|**7 Ganti driver**||**Assignment lama tetap tersimpan**|
|**15.5 Driv**|**er Management**|||
|**ID**|**Skenario**||**Expected result**|
|**DRV-00**<br>**1**|**Vendor memilih driver Tembus yang elig**|**ible**|**Driver dapat dipilih**|
|**DRV-00**<br>**2**|**Vendor memilih driver tidak verified**||**Ditolak**|
|**DRV-00**<br>**3**|**Vendor mengundang driver baru**||**Identity invitation dibuat**|
|**DRV-00**<br>**4**|**Identity gagal merespons**||**Request tidak dianggap berhasil**|
|**DRV-00**|**Identity invitation berhasil tetapi Fleet g**|**i i    agal**|**Dapat dipulihkan melalui**<br>**i**|
|**5**|**menyimpan status**||**reconciliation**|
|**DRV-00**<br>**6**|**Driver suspended setelah memiliki assig**|**nment**|**Eligibility dicabut sesuai kebijakan**|
|**DRV-00**<br>**7**|**Data pencarian driver**||**Tidak menampilkan data identitas**<br>**sensitif**|
|**DRV-00**<br>**8**<br>**15.6 Ass**|**Vendor mencari driver di luar scope yan**<br>**ignment dan Driver Replacement**|**g diizinkan**|**Tidak dapat melihat data privat**|
|**ID**|**Skenario**|**Expected**|**result**|
|**ASN-001**|**Assignment valid**|**Assignme**|**nt dibuat**|
|**ASN-002**|<sup>**Fleet Unit sudah memiliki assignment**</sup><br>**aktif**|**Conflict**||
|**ASN-003  i**|**Driver tidak eligible**|**Ditolak**||
|**ASN-004**|**Vendor dan Fleet Unit berbeda tenant**|**Ditolak**||
|**ASN-005**|**Dua request assignment bersamaan**|**Maksimal   i**|**satu assignment aktif**|



**ASN-006 Assignment berakhir Status dan waktu akhir tercatat Assignment lama ditutup, assignment baru ASN-007 Driver replacement valid dibuat ASN-008 Driver replacement dengan trip aktif Tidak langsung dieksekusi ASN-009 Driver pengganti tidak eligible Replacement ditolak ASN-010 Outbox gagal ditulis Assignment dan perubahan driver rollback ASN-011 Event assignment dikirim ulang Ride tidak membuat perubahan ganda ASN-012 Pergantian driver Snapshot trip lama tidak berubah ASN-013 Shortfall driver lama Tidak otomatis menjadi kewajiban driver baru ASN-014 Effective time bertabrakan Conflict** 

**Concurrency test wajib: jalankan minimal dua goroutine yang membuat assignment untuk Fleet Unit sama. Pastikan database hanya mengizinkan satu assignment aktif.** 

# **15.7 Target Policy dan Daily Obligation** 

|**ID**|**Skenario**|**Expected result**|
|---|---|---|
|**TGT-00**<br>**1**|**Membuat target policy valid**|**Draft dibuat**|
|**TGT-00**<br>**2**|**Nominal target nol/negatif**|**Ditolak**|
|**TGT-00**<br>**3**|**Policy overlap untuk scope yang**<br>**sama**|**Conflict**|
|**TGT-00**<br>**4**|**Publish policy**|**Policy aktif sesuai effective date**|
|**TGT-00**<br>**5**|**Generate obligation dua kali**|**Hanya satu obligation per business key**|
|**TGT-00**<br>**6**|**Policy berubah setelah obligation**<br>**dibuat**|**Snapshot lama tidak berubah**|
|**TGT-00**<br>**7**|**Driver berganti di tengah hari**|**Pembagian kewajiban mengikuti effective time dan**<br>**aturan kontrak**|
|**TGT-00**<br>**8**|**Carry-forward**|**Dicatat sebagai entry terpisah**|
|**TGT-00**<br>**9**|**Adjustment tanpa otorisasi**|**Forbidden**|



|**TGT-01**<br>**0**<br>**A i**|**djustment finalized**<br>**Me**|**nghasilkan entry koreksi, bukan overwrite**|
|---|---|---|
|**15.8 Monii  i**|**etization dan Allocation**||
|**ID**|**Skenario**|**Expected result**|
|**MON-00**|**1 Membuat revenue share contract**|**Kontrak valid**|
|**MON-00  i**|**2 Membuat subscription contract**|**Kontrak valid**|
|**MON-00   i**|**3 Kedua plan aktif pada periode sama**|**Ditolak**|
|**MON-00**|**4 Kontrak baru berlaku ke depan**|**Transaksi lama tetap menggunakan kontrak**<br>**lama**|
|**MON-00**|**5 Trip tanpa collected amount**|**Tidak diposting sebagai alokasi collected**|
|**ALC-001**|**Completed trip valid**|**Snapshot dibuat**|
|**ALC-002**|**Completed trip duplikat**|**Snapshot dan allocation tidak diduplikasi**|
|**ALC-003**|**Pricing snapshot tidak valid**|**Event dikarantina/gagal diproses**|
|**ALC-004**|**Trip dengan pickup fee**|**Mengikuti breakdown dan kebijakan Ride**|
|**ALC-005**|**Tip driver**|**Tidak salah dihitung sebagai revenue share**|
|**ALC-006**|**Subscription plan**|**Tidak membebankan revenue share**<br>**tambahan**|
|**ALC-007**|**Ledger timeout**|**Allocation tetap pending**|
|**ALC-008**|**Ledger sudah posting tetapi respons**<br>**timeout**|**i**<br>**Inquiry sebelum retry**|
|**ALC-009**|**Allocation reversal**|**Jurnal reversal, data original tetap**|
|**ALC-010**|**Refund sebagian**|**Adjustment sesuai refund breakdown**|
|**ALC-011**|**Dua event completion paralel**|**Hanya satu allocation original**|
|**ALC-012**|**Total allocation melebihi collected fu**|**i   nds Ditolak**|
|**15.9 Subsi**|**cription Billing dan Payment**||
|**ID**|**Skenario**|**Expected result**|
|**SUB-001 **|**Generate invoice**|**Satu invoice per billing period**|
|**SUB-002 **|**Generate invoice berulang**|**Tidak ada invoice duplikat**|
|**SUB-003 **|**Payment berhasil**|**Invoice menjadi PAID**|
|**SUB-004 **|**Payment gagal**|**Invoice tetap belum lunas**|
|**SUB-005 **|**Callback Payment duplikat**|**Tidak ada update ganda**|



# **SUB-006 Callback dengan signature tidak valid Ditolak** 

**SUB-007 Pembayaran sebagian PARTIALLY_PAID SUB-008 Refund pembayaran Status dan saldo disesuaikan SUB-009 Invoice tenant A dibaca tenant B Forbidden/not found 15.10 Maintenance dan Reporting ID Skenario Expected result MNT-001 Buat maintenance record Record dibuat MNT-002 Complete maintenance Status selesai MNT-003 Unit dalam maintenance berat Tidak eligible menerima order MNT-004 Odometer mundur dari nilai terakhir Ditolak atau masuk review RPT-001 Vendor membaca dashboard sendiri Hanya data vendor RPT-002**<sup>**Vendor membaca laporan vendor**</sup> **Tidak dapat mengakses lain RPT-003 Filter tanggal Hasil sesuai timezone operasional RPT-004 Export besar Diproses asynchronous RPT-005 Export gagal Status gagal dan alasan aman tersedia Cocok dengan sumber ledger setelah RPT-006 Laporan finansial reconciliation 16. Critical integration test: alur end-to-end Fleet Selain test per modul, ada beberapa alur yang wajib diuji dari awal sampai akhir.** 

**16.1 Onboarding vendor sampai kendaraan siap beroperasi** 

# **flowchart TD** 

**A["Create Vendor"] --> B["Review Vendor"] B --> C["Activate Vendor"] C --> D["Register Vehicle"]** 

**D --> E["Upload Documents"] E --> F["Review Documents"] F --> G["Create Fleet Unit"]** 

**G --> H["Select Existing Driver / Invite New Driver"]** 

**H --> I["Verify Driver Eligibility"]** 

**I --> J["Create Assignment"]** 

**J --> K["Sync Assignment to Ride"] K --> L["Fleet Ready"]** 

# **Acceptance:** 

- **Vendor harus aktif.** 

- **Dokumen kendaraan wajib disetujui.** 

- **Fleet Unit harus valid.** 

- **Driver harus eligible.** 

- **Assignment harus aktif.** 

- **Ride harus menerima perubahan eligibility sebelum unit dianggap siap menerima order.** 

**16.2 Trip selesai sampai allocation posted** 

# **flowchart TD** 

**A["Ride Trip Completed"] --> B["Fleet Receives Event"] B --> C["Validate Event and Assignment Snapshot"] C --> D["Persist Inbox and Trip Snapshot"]** 

**D --> E["Resolve Applicable Contract"] E --> F["Create Allocation Intent"] F --> G["Post to Financial Ledger"] G --> H{"Posting Confirmed?"} H -->|Yes| I["Allocation POSTED"] H -->|No| J["Pending / Retry / Reconciliation"]** 

**J --> G** 

# **Acceptance:** 

- **Event completion diproses maksimal satu kali secara bisnis.** 

- **Snapshot menyimpan identitas driver dan Fleet Unit pada waktu trip.** 

- **Kontrak yang dipakai sesuai effective date.** 

- **Komponen harga mengikuti breakdown Ride.** 

- **Posting menggunakan external reference yang unik.** 

- **Ledger timeout tidak membuat jurnal ganda.** 

- **Status POSTED hanya diberikan setelah konfirmasi yang dapat diverifikasi.** 

# **16.3 Pergantian driver saat unit sedang beroperasi** 

**Acceptance:** 

**1. Driver baru lolos verifikasi.** 

**2. Assignment lama teridentifikasi.** 

**3. Trip aktif diperiksa.** 

**4. Jika ada trip aktif, proses menunggu sampai kondisi aman sesuai kebijakan Ride.** 

**5. Kewajiban assignment lama direkonsiliasi.** 

**6. Assignment lama ditutup.** 

**7. Assignment baru dibuat.** 

**8. Ride menerima perubahan eligibility.** 

**9. Trip historis tetap menunjuk driver lama.** 

**10. Tidak ada transfer otomatis shortfall ke driver baru.** 

# **16.4 Kegagalan lintas sistem** 

**Kondisi** 

# **Perilaku wajib** 

**Identity timeout saat invitation Tandai pending/failed, jangan klaim driver sudah terdaftar Jangan mengeksekusi pergantian yang membutuhkan hasil Ride timeout saat cek trip aktif cek tersebut** 

**Broker tidak tersedia Outbox tetap tersimpan** 

**Consumer crash setelah commit Redelivery aman melalui inbox sebelum ACK Ledger timeout Allocation pending, lakukan inquiry sebelum retry Payment callback duplikat Tidak mengubah saldo dua kali Object storage gagal Dokumen tidak dianggap berhasil diunggah Database deadlock Retry terbatas dengan idempotency yang sama** 

# **17. Contoh implementasi Go** 

**Contoh di bagian ini adalah pola implementasi referensi. Nama package, library, dan tipe database perlu disesuaikan dengan struktur Project Tembus yang sebenarnya.** 

# **17.1 Struktur package** 

# **internal/** 

# **└── fleet/** 

- **├── domain/** 

- **│   ├── vendor.go** 

- **│   ├── vehicle.go** 

- **│   ├── fleet_unit.go** 

- **│   ├── driver.go** 

- **│   ├── assignment.go** 

- **│   ├── target_policy.go** 

- **│   ├── obligation.go** 

- **│   ├── monetization.go** 

- **│   ├── trip_snapshot.go** 

- **│   ├── allocation.go** 

- **│   └── errors.go** 

# **│** 

- **├── application/** 

- **│   ├── commands/** 

- **│   ├── queries/** 

- **│   ├── services/** 

- **│   ├── ports/** 

- **│   └── dto/** 

# **│** 

- **├── infrastructure/** 

- **│   ├── persistence/** 

- **│   │   ├── postgres/** 

- **│   │   └── migrations/** 

- **│   ├── identity/** 

- **│   ├── ride/** 

- **│   ├── payment/** 

- **│   ├── ledger/** 

- **│   └── messaging/ │** 

**├── transport/** 

- **│   └── http/** 

- **│       ├── handlers/** 

- **│       ├── middleware/** 

- **│       ├── requests/** 

- **│       └── responses/** 

**│** 

**└── bootstrap/** 

- **├── dependencies.go** 

- **└── routes.go** 

**Pemisahan ini bertujuan menjaga domain Fleet agar tidak bergantung langsung pada Gin, Echo, Fiber, GORM, atau implementasi broker tertentu.** 

**17.2 Repository menggunakan transaction handle** 

**Contoh interface database:** 

**type DBTX interface {** 

**ExecContext(** 

**ctx context.Context,** 

**query string,** 

**args ...any,** 

**) (sql.Result, error)** 

**QueryContext(** 

**ctx context.Context, query string, args ...any, ) (*sql.Rows, error)** 

**QueryRowContext( ctx context.Context, query string, args ...any, ) *sql.Row } Repository:** 

**type assignmentRepository struct{}** 

**func (r *assignmentRepository) LockActiveByFleetUnit( ctx context.Context, db DBTX, fleetUnitID uuid.UUID, ) (*Assignment, error) { const query = ` SELECT id, vendor_id, fleet_unit_id, driver_id, starts_at, ends_at, status FROM fleet.fleet_driver_assignments WHERE fleet_unit_id = $1** 

**AND status = 'ACTIVE' FOR UPDATE `** 

**var assignment Assignment** 

**err := db.QueryRowContext( ctx, query, fleetUnitID, ).Scan( &assignment.ID, &assignment.VendorID, &assignment.FleetUnitID, &assignment.DriverID, &assignment.StartsAt, &assignment.EndsAt, &assignment.Status, )** 

**if errors.Is(err, sql.ErrNoRows) {** 

**return nil, nil }** 

**if err != nil {** 

**return nil, mapDatabaseError(err) }** 

**return &assignment, nil }** 

**Nama tabel dan kolom pada contoh harus diselaraskan dengan migration final. Jika tabel menggunakan soft delete atau status historis, query juga harus memperhitungkan aturan tersebut. 17.3 HTTP handler** 

**type AssignmentHandler struct { service AssignmentService }** 

**func (h *AssignmentHandler) Create( w http.ResponseWriter, r *http.Request, ) { var req CreateAssignmentRequest** 

**if err := json.NewDecoder(r.Body).Decode(&req); err != nil { writeError(w, ErrInvalidRequest) return }** 

**if err := validate.Struct(req); err != nil { writeError(w, NewValidationError(err)) return }** 

**principal, ok := PrincipalFromContext(r.Context()) if !ok { writeError(w, ErrUnauthenticated) return }** 

**cmd := CreateAssignmentCommand{ VendorID:    principal.ActiveVendorID, FleetUnitID: uuid.MustParse(req.FleetUnitID), DriverID:    uuid.MustParse(req.DriverID), StartsAt:    req.StartsAt, ActorID:     principal.UserID, RequestID:   RequestIDFromContext(r.Context()), }** 

**result, err := h.service.Create(r.Context(), cmd)** 

**if err != nil {** 

**writeError(w, err) return** 

**}** 

# **writeJSON(w, http.StatusCreated, result)** 

**}** 

**Catatan implementasi:** 

- **Parsing UUID sebaiknya menggunakan fungsi yang mengembalikan validation error, bukan uuid.MustParse untuk input user.** 

- **ActiveVendorID harus berasal dari tenant context yang telah diverifikasi, bukan sekadar pilihan client.** 

- **Middleware harus memeriksa permission sebelum handler memanggil service.** 

- **Idempotency key perlu diteruskan ke command untuk operasi yang diwajibkan menggunakannya.** 

# **17.4 Outbox publisher** 

# **type OutboxPublisher interface {** 

**Publish(** 

**ctx context.Context, event EventEnvelope[json.RawMessage], ) error** 

**}** 

# **func (w *OutboxWorker) ProcessBatch(** 

**ctx context.Context,** 

**batchSize int,** 

**) error {** 

**events, err := w.repo.ClaimPending(ctx, batchSize) if err != nil {** 

**return err** 

**}** 

**for _, event := range events { publishErr := w.publisher.Publish(ctx, event.Envelope)** 

**if publishErr != nil { if err := w.repo.MarkRetryableFailure(** 

**ctx, event.ID, publishErr, ); err != nil { return err } continue }** 

**if err := w.repo.MarkPublished(ctx, event.ID); err != nil {** 

**return err } }** 

**return nil** 

**}** 

**Implementasi produksi harus menggunakan mekanisme claim yang aman untuk beberapa worker, misalnya FOR UPDATE SKIP LOCKED, lease/claim expiration, dan batas jumlah percobaan. Jika proses mati setelah broker menerima event tetapi sebelum status outbox berubah menjadi published, event akan dikirim ulang. Karena itu consumer wajib idempotent.** 

# **17.5 Consumer inbox** 

**func (c *TripCompletedConsumer) Handle(** 

**ctx context.Context, event EventEnvelope[TripCompletedPayload], ) error {** 

**return c.tx.WithinTransaction(ctx, func(** 

**txCtx context.Context, tx Tx, ) error { inserted, err := c.inbox.InsertIfAbsent( txCtx, tx, event.EventID, event.EventType, ) if err != nil { return err } if !inserted { return nil }** 

**cmd, err := c.validator.ToCommand(event) if err != nil { return c.inbox.MarkRejected(txCtx, tx, event.EventID, err) }** 

**if err := c.tripService.ProcessCompletedTrip( txCtx, tx, cmd, ); err != nil { return err }** 

**return nil** 

# **})** 

# **}** 

**Jika validasi gagal secara permanen, simpan status rejected beserta error code yang aman agar event tidak diproses tanpa henti. Jika terjadi kegagalan sementara, rollback transaksi sehingga event dapat dicoba ulang.** 

# **18. API security dan data protection tests** 

# **Selain test fungsional, wajib ada pengujian keamanan.** 

|**ID**<br>**Pengujian**|**Kriteria lulus**|
|---|---|
|**SEC-001 Tidak ada token**|**401**|
|**SEC-002 Token expired**|**401**|
|**SEC-003 Role tidak punya permission**|**403**|
|**SEC-004 Tenant A membaca data Tenant B**|**Tidak ada data bocor**|
|**SEC-005 Tenant A mengubah ID resource milik Tena**|**nt B Ditolak**|
|**SEC-006 Manipulasi vendor_id di request body**|**Tidak mengubah tenant context**|
|**SEC-007 IDOR pada document endpoint**|**Ditolak**|
|**SEC-008 SQL injection pada filter/sort**|**Tidak dieksekusi**|
|**SEC-009 Replay request finansial**|**Tidak ada posting ganda**|
|**SEC-010 Payload terlalu besar**|**Ditolak dengan aman**|
|**SEC-011 Invalid event signature jika digunakan**|**Event ditolak**|
|**SEC-012 Sensitive field pada response**|**Tidak diekspos**|
|**SEC-013 Sensitive field pada log**|**Tidak dicatat**|
|**SEC-014 Akses Super Admin**|**Tercatat dalam audit**|
|**SEC-015 RLS tanpa tenant context**|**Tidak mengakses data tenant**|



# **18.1 RLS test** 

# **Pengujian wajib dilakukan dengan database role aplikasi yang benar-benar digunakan di runtime.** 

**Jangan menjalankan seluruh test sebagai database superuser karena superuser dapat melewati RLS dan membuat test tenant isolation tampak berhasil padahal tidak.** 

**Minimal:** 

- **Test tanpa app.current_vendor_id.** 

- **Test dengan Vendor A.** 

- **Test dengan Vendor B.** 

- **Test query menggunakan vendor ID yang dimanipulasi.** 

- **Test transaction rollback setelah SET LOCAL.** 

- **Test koneksi pool dipakai bergantian oleh dua tenant.** 

# **19.2 Quality gate** 

|**Gate**|**Persyaratan**|
|---|---|
|**Formatting**|**gofmt bersih**|
|**Static analysis**|**Tidak ada temuan kritis**|
|**Unit tests**|**Seluruhnya lulus**|
|**Integration tests**|**Seluruh skenario wajib lulus**|
|**Migration**|**Up/down teruji pada schema test**|
|**Tenant isolation**|**Tidak ada akses lintas tenant**|
|**Financial integrity **|**Tidak ada duplicate posting**|
|**Race detector**|**Tidak ada data race**|
|**API contract**|**OpenAPI tervalidasi**|
|**Event contract**|**Schema compatibility tervalidasi**|
|**Security**|**Tidak ada vulnerability kritis yang belum ditangani**|



**Target coverage awal:** 

- **Domain/business logic: minimal 85%.** 

- **Application service: minimal 80%.** 

- **Repository: coverage query dan cabang penting, bukan sekadar persentase.** 

- **Security-critical dan financial-critical path: seluruh skenario wajib memiliki test eksplisit.** 

**Coverage bukan pengganti pengujian perilaku. Test yang sekadar menjalankan baris kode tanpa membuktikan hasil bisnis tidak memenuhi quality gate.** 

# **19.3 Contoh perintah CI** 

**gofmt -w .** 

**go vet ./... go test ./... go test -race ./...** 

**go test -coverprofile=coverage.out ./...** 

**Jalankan migration test terhadap database PostgreSQL yang bersih dan database dengan versi schema sebelumnya. Migration harus aman untuk proses deployment bertahap.** 

# **20. Deployment dan backward compatibility** 

# **20.1 Strategi deployment** 

**Fleet harus diaktifkan secara bertahap agar tidak mengganggu Ride dan modul finansial yang sudah berjalan.** 

|**Fase**|**Aktivitas**|**Kriteria selesai**|
|---|---|---|
|**1. Foundation**|**Schema, migration, repository, tenant contex**|**i   t Database siap**|
|**2. Vendor & Vehicle**|**Vendor, membership, kendaraan, dokumen**|**Onboarding siap**|
|**3. Fleet Operations**|**Fleet Unit, driver, assignment**|**Operasional siap**|
|**4. Target & Obligation**|**Target policy, kewajiban, adjustment**|**Perhitungan tervalidasi**|
|**5. Ride Integration**|**Assignment sync dan trip snapshot**|**Event berjalan**|
|**6. Financial Integration **|**Allocation, ledger, reconciliation**|**Posting dapat direkonsiliasi**|
|**7. Subscription**|**Invoice dan Payment integration**|**Billing siap**|
|**8. Reporting**|**Dashboard dan export**|**Laporan tervalidasi**|
|**9. Production Rollout**|**Pilot vendor, monitoring, perluasan**|**Siap scale**|
|**20.2 Backward compati**|**ibility**||



# **Aturan untuk perubahan API:** 

- **Field baru harus dibuat optional terlebih dahulu jika memungkinkan.** 

- **Field yang sudah digunakan client tidak boleh langsung dihapus.** 

- **Perubahan breaking harus menggunakan API version baru.** 

- **Perubahan event payload harus menggunakan event version baru jika consumer lama tidak kompatibel.** 

- **Database migration menggunakan pola expand-migrate-contract.** 

- **Jangan menghapus kolom lama sebelum seluruh aplikasi dan consumer berpindah.** 

- **Mobile app lama harus tetap dapat beroperasi selama periode kompatibilitas yang ditentukan.** 

# **20.3 Database migration deployment** 

# **Contoh:** 

**Release A:** 

- **Add new nullable columns.** 

- **Add new tables and indexes.** 

- **Deploy backend that supports old and new schema.** 

# **Release B:** 

- **Backfill historical records.** 

- **Validate data consistency.** 

- **Switch application reads/writes.** 

# **Release C:** 

- **Stop using old columns.** 

- **Verify no remaining consumers.** 

- **Remove obsolete columns in a separate migration.** 

**Untuk index PostgreSQL yang besar, pertimbangkan CREATE INDEX CONCURRENTLY di migration terpisah karena tidak dapat dijalankan di dalam transaction block biasa.** 

# **21. Definition of Done** 

**Satu modul Fleet tidak boleh dianggap selesai hanya karena endpoint-nya sudah tersedia.** 

# **21.1 Functional DoD** 

- **Endpoint sesuai API contract.** 

- **Request dan response DTO terdokumentasi.** 

- **Validasi input lengkap.** 

- **Business rules diterapkan pada service/domain.** 

- **Repository tidak melewati tenant scope.** 

- **State transition terdokumentasi.** 

- **Error code konsisten.** 

- **Audit untuk perubahan kritis tersedia.** 

- **Idempotency diterapkan pada operasi yang diwajibkan.** 

- **OpenAPI specification tersedia.** 

# **21.2 Technical DoD** 

- **Unit test lulus.** 

- **PostgreSQL integration test lulus.** 

- **Transaction rollback teruji.** 

- **Concurrency test lulus.** 

- **RLS test lulus.** 

- **Event inbox/outbox berjalan.** 

- **Contract test antardomain lulus.** 

- **Observability tersedia.** 

- **Migration up/down teruji.** 

- **Tidak ada dependency circular antarmodul.** 

# **21.3 Financial DoD** 

- **Tidak ada perhitungan uang menggunakan floating point.** 

- **Semua nominal menggunakan integer IDR.** 

- **Trip snapshot immutable.** 

- **Kontrak monetization historis terjaga.** 

- **Tidak ada double allocation.** 

- **Tidak ada double journal posting.** 

- **Reversal dan adjustment dapat ditelusuri.** 

- **Allocation tidak melebihi dana yang benar-benar dapat dialokasikan.** 

- **Rekonsiliasi Fleet dan Financial Ledger lulus.** 

# **21.4 Operational DoD** 

- **Dashboard monitoring tersedia.** 

- **Alert kegagalan outbox tersedia.** 

- **Alert allocation pending tersedia.** 

- **Event gagal dapat di-replay secara terkontrol.** 

- **Backup dan recovery diuji.** 

- **Runbook incident tersedia.** 

- **Rollback deployment terdokumentasi.** 

- **Pilot vendor selesai sebelum rollout luas.** 

# **22. Keputusan teknis yang masih perlu dikunci** 

**Ada beberapa dependensi yang tidak boleh diasumsikan sudah tersedia di backend Project Tembus. Ini harus diperiksa sebelum implementasi final.** 

|**No.**|**Area**|**Hal yang perlu dipastikan**|**Dampak**|
|---|---|---|---|
|**1**|**Identity**|**Struktur user, driver profile, dan verifikasi**|**Integrasi driver**|
|**2**|**Ride**|**Struktur trip dan assignment snapshot**|**Konsistensi trip**|



- **3 Ride Pricing Breakdown tarif dan eligible revenue share base Akurasi allocation** 

- **4 Payment Status collected, partial payment, refund Validitas dana Journal API, external reference, reversal,** 

- **5 Financial Ledger Integritas finansial idempotency** 

- **Target policy dan** 

- **6 Region Master ID wilayah dan timezone kewajiban** 

- **Event** 

- **7 Broker, registry, retry, DLQ Event delivery Infrastructure** 

- **8 File Storage Upload dan akses dokumen kendaraan Document management 9 Authorization Permission registry yang sudah digunakan RBAC** 

- **10 Existing Database Tipe ID dan schema aktual Kesesuaian migration** 

**Rekomendasi: jangan mulai mengimplementasikan allocation dan subscription billing sebelum kontrak Ride Pricing, Payment, dan Financial Ledger sudah diverifikasi. Modul operasional Fleet bisa dibangun lebih dahulu.** 

# **23. Final architecture reference** 

# **flowchart TB** 

**Client["Mobile / Web Client"]** 

**API["Go HTTP API"]** 

**AUTH["Authentication & Authorization"]** 

**subgraph FLEET["Fleet Domain"]** 

**V["Vendor & Membership"]** 

**VH["Vehicle & Documents"]** 

**FU["Fleet Unit"]** 

**DR["Driver Management"]** 

**AS["Assignment"]** 

**TG["Target & Obligation"]** 

**MO["Monetization"]** 

**TS["Trip Snapshot"]** 

**AL["Allocation"]** 

**SB["Subscription Billing"]** 

**MT["Maintenance"] RP["Reporting"] end subgraph SHARED["Shared Platform Domains"] ID["Identity"] RIDE["Ride & Pricing"] PAY["Payment"] LED["Financial Ledger"] NOTIF["Notification"] FILE["File Storage"] end DB[("PostgreSQL")] OUT["Transactional Outbox"] BUS["Event Broker"] IN["Consumer Inbox"]** 

**Client --> API API --> AUTH AUTH --> API API --> FLEET** 

**V --> DB VH --> DB FU --> DB DR --> DB AS --> DB TG --> DB MO --> DB TS --> DB** 

**AL --> DB SB --> DB MT --> DB RP --> DB DR <--> ID VH <--> FILE AS <--> RIDE TS <-- RIDE AL <--> LED SB <--> PAY SB --> NOTIF** 

**DB --> OUT OUT --> BUS BUS --> IN IN --> FLEET BUS <--> RIDE BUS <--> ID BUS <--> PAY** 

**BUS <--> LED24. Kesimpulan arsitektur** 

**Implementasi Fleet sebaiknya tetap berada di dalam backend Go Project Tembus sebagai modular monolith, dengan batas domain yang jelas.** 

**Lima keputusan teknis terpenting:** 

**1. Fleet Unit adalah identitas operasional kendaraan, bukan akun bersama.** 

**2. Assignment adalah sumber histori penugasan driver, bukan atribut driver permanen di kendaraan.** 

**3. Ride adalah sumber kebenaran trip dan pricing, sedangkan Fleet menyimpan snapshot dan mengelola alokasi berdasarkan kontrak.** 

**4. Financial Ledger adalah sumber kebenaran uang, sedangkan Fleet mengelola instruksi alokasi dan rekonsiliasi.** 

**5. Transactional outbox/inbox dan idempotency adalah kewajiban, bukan fitur tambahan.** 

**Dokumen ini sudah membentuk baseline API, service, repository, event, dan testing Fleet. Namun, statusnya masih spesifikasi implementasi; belum bisa disebut migration atau API production-ready sebelum diselaraskan dengan schema dan kontrak aktual backend Go Project Tembus.** 

