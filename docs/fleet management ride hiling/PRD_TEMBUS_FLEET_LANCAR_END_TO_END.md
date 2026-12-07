# TEMBUS FLEET (LANCAR) — Deep-Dive End-to-End PRD, Architecture & Implementation Blueprint

> **Versi:** 3.0 (Deep-Dive Production Specification — Adapted to LANCAR Codebase)  
> **Tanggal:** 5 Desember 2026  
> **Status:** Final Technical & Product Blueprint (Siap Eksekusi Bertahap)  
> **Dokumen Sumber:**  
> 1. [PRD TEMBUS FLEET_ TECHNICAL SPECIFICATION.MD.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/fleet%20management%20ride%20hiling/PRD%20TEMBUS%20FLEET_%20TECHNICAL%20SPECIFICATION.MD.md)  
> 2. [TEMBUS FLEET _DATABASE DESIGN, ERD & POSTGRESQL MIGRATION.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/fleet%20management%20ride%20hiling/TEMBUS%20FLEET%20_DATABASE%20DESIGN,%20ERD%20&%20POSTGRESQL%20MIGRATION.md)  
> 3. [OpenAPI 3.1.0 _Tembus Fleet API Specification.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/docs/fleet%20management%20ride%20hiling/OpenAPI%203.1.0%20_Tembus%20Fleet%20API%20Specification.md)

---

## 1. Executive Summary & Codebase Alignment

Dokumen ini adalah **spesifikasi teknis dan produk end-to-end** untuk modul **Tembus Fleet** (Fleet Motor & Fleet Mobil) yang telah diselaraskan 100% dengan kondisi aktual codebase **LANCAR (Brand: TEMBUS)**.

Ketiga dokumen draft awal mengasumsikan *Go Modular Monolith* dengan schema PostgreSQL terpisah (`identity.*`, `ride.*`, `fleet.*`). Hasil inspeksi codebase LANCAR menunjukkan arsitektur aktual berupa **Polyglot Microservices** dengan satu database PostgreSQL (`public` schema, dikelola via **Goose** di `database/migrations/`), fondasi **Ride-Hailing** yang sudah aktif (`RH-001`–`RH-003`), serta **Append-Only Double-Entry Ledger** (`ledger_journals`, `ledger_entries`).

### 1.1 Alignment Matrix: Draft Awal vs Codebase LANCAR Aktual

| Dimensi | Asumsi Draft Awal | Kondisi Codebase LANCAR Aktual | Keputusan Arsitektur Final |
| :--- | :--- | :--- | :--- |
| **Backend Services** | Go Modular Monolith | `api-gateway` (Node/TS), `admin-service` (Node/TS), `auth-service` (Go), `order-service` (Go), `payment-service` (Go) | **Modular-First (AGENTS.md §8):** Tidak membuat microservice baru. Domain Fleet ditempatkan pada bounded service yang sudah ada sesuai kepemilikan domain. |
| **Database Schema** | Schema `fleet.*`, `identity.users` | Schema `public`, migrasi **Goose** (`-- +goose Up` / `-- +goose Down`) | Seluruh tabel `fleet_*` dibuat di `public` schema via Goose migration dan berelasi langsung ke `users(id)`, `courier_profiles(id)`, `courier_zones(id)`, `orders(id)`, `ride_vehicle_catalog(id)`, `ledger_journals(id)`. |
| **Identitas Driver** | `driver` / `fleet_driver_profiles` | `courier` (`users`, `courier_profiles`, `courier_documents`, Android app `com.tembus.courier`) | `users` & `courier_profiles` tetap menjadi sumber kebenaran identitas & KYC driver. `fleet_driver_profiles` hanya menyimpan status kelayakan operasional Fleet (`ELIGIBLE`, `RESTRICTED`, `SUSPENDED`). |
| **Katalog Kendaraan** | `fleet_vehicle_categories` | Sudah ada `ride_vehicle_catalog` & `ride_service_class_rules` (`20261203000004_ride_vehicle_catalog.sql`) | **Reuse, Do Not Duplicate:** `fleet_vehicles.catalog_id` merujuk `ride_vehicle_catalog(id)` dan otomatis menurunkan `service_class` (`RH_MOTOR_HEMAT`, `RH_CAR_NYAMAN`, dll.) dari `ride_service_class_rules`. |
| **Bridge Kendaraan Dispatch & Customer** | `fleet_vehicles` berdiri sendiri | `order-service` & Customer App membaca kendaraan aktif driver dari `courier_vehicles` (`courier_profile_id NOT NULL`) | Tambah `courier_vehicles.fleet_vehicle_id` nullable FK. Saat assignment `ACTIVE`, upsert row di `courier_vehicles` (`is_primary = TRUE`) agar **Customer & Dispatch melihat plat nomor dan `service_class` Fleet Unit**. |
| **Transaksi Ride** | `ride.trips` + event `ride.trip.completed` | Tabel `orders` dengan `service_category = 'ride_hailing'` | Tambah `fleet_unit_id`, `fleet_assignment_id`, `fleet_vendor_id` pada `orders`. `order-service` menerbitkan `ride.trip.completed` via Transactional Outbox + Redis EventBus. |
| **Financial Ledger** | Ledger abstrak | `ledger_journals` & `ledger_entries` (append-only dengan trigger `prevent_ledger_mutation()`) | Semua alokasi trip, komisi, invoice subscription, settlement vendor, dan refund reversal **wajib** menulis balanced double-entry ke `ledger_journals` & `ledger_entries` (integer `BIGINT` IDR). |
| **Auth Roles** | Role vendor terpisah | `users.role` (`customer`, `courier`, `merchant`, `merchant_staff`, `admin`, `super_admin`, `finance`) | Ikuti pola `RoleMerchant`/`RoleMerchantStaff` di `backend/auth-service/internal/domain/user.go`: tambah `fleet_vendor` & `fleet_vendor_staff`, sedangkan role kanonik (`OWNER`, `MANAGER`, `FINANCE`) ada di `fleet_vendor_users`. |
| **Shared Contracts** | OpenAPI YAML saja | `packages/api-contracts/src/` | Export/generate TypeScript DTO & error types ke `packages/api-contracts/src/fleet.ts` agar dipakai bersama oleh `api-gateway`, `admin-service`, `admin-dashboard`, dan `fleet-web`. |
| **Frontend & Mobile** | Tidak dirinci | `admin-dashboard` (React/Vite/TS), `merchant-web` (React/Vite/TS), `frontend` (Next.js), `android-app` (Kotlin Compose), `android-app-customer` | 1. **`fleet-web/`** (React/Vite/TS baru, pola `merchant-web` + `TembusCore`)<br>2. **`admin-dashboard/`** (halaman Fleet Ops & Finance)<br>3. **`android-app/`** (layar Driver Fleet)<br>4. Verifikasi display plat kendaraan di **`frontend/` & `android-app-customer/`**. |

---

## 2. Arsitektur Sistem & Service Ownership

```mermaid
flowchart LR
    subgraph Clients
        AD["admin-dashboard (React + Vite + TS)"]
        FW["fleet-web Vendor Portal (React + Vite + TS)"]
        AA["android-app Driver (Kotlin Compose)"]
        CA["frontend & android-app-customer"]
    end

    GW["api-gateway (Node/TS)<br/>JWT, CSRF, Rate Limit, routeAuthMatrix.ts"]

    AD --> GW
    FW --> GW
    AA --> GW
    CA --> GW

    GW -->|"/api/v1/fleet/vendors*, /driver-registrations*"| AUTH["auth-service (Go)<br/>Vendor Account, RBAC, Membership, Driver Invite"]
    GW -->|"/api/v1/fleet/vehicles*, /documents*, /fleet-units*, /assignments*, /driver-changes*, /maintenance*, /trip-snapshots*"| ORD["order-service (Go)<br/>Fleet Core, Dispatch Bridge, Ride Order Snapshot"]
    GW -->|"/api/v1/fleet/target-policies*, /daily-obligations*, /monetization*, /allocations*, /subscription-invoices*, /payouts*"| PAY["payment-service (Go)<br/>Double-Entry Ledger, Obligations, Billing, Payout"]
    GW -->|"/api/v1/fleet/reports/*, /api/v1/admin/fleet/*"| ADM["admin-service (Node/TS)<br/>Admin Review Queue, Reports BFF"]

    ORD -->|Outbox + Redis EventBus: ride.trip.completed, order.refunded| PAY
    AUTH --- DB[(PostgreSQL - public schema)]
    ORD --- DB
    PAY --- DB
    ADM --- DB
```

### 2.1 Batas Kepemilikan Data (Strict Ownership)
1. **`auth-service`:** Pemilik `users`, `fleet_vendors`, `fleet_vendor_users`, token undangan `fleet_driver_registration_requests` (Jalur B), dan klaim JWT `fleet_memberships`.
2. **`order-service`:** Pemilik `fleet_vehicles`, `fleet_vehicle_documents`, `fleet_units`, `fleet_driver_profiles`, `fleet_driver_assignments`, `fleet_driver_change_requests`, `fleet_maintenance_records`, `orders` (`ride_hailing`), serta sinkronisasi `courier_vehicles` & `courier_service_capabilities`.
3. **`payment-service`:** Pemilik `fleet_target_policies`, `fleet_monetization_contracts`, `fleet_daily_obligations`, `fleet_obligation_entries`, `fleet_trip_snapshots`, `fleet_allocation_records`, `fleet_subscription_invoices`, `fleet_vendor_payout_accounts`, `fleet_vendor_settlements`, dan `ledger_journals` / `ledger_entries`.
4. **`admin-service`:** BFF untuk `admin-dashboard` (aggregasi laporan `fleet/reports/*`, antrean review admin `/api/v1/admin/fleet/*`, dan `fleet_audit_logs` viewer).

---

## 3. Deep-Dive Database Design & Goose Migration Plan

Seluruh migrasi ditempatkan di `database/migrations/` menggunakan format Goose (`-- +goose Up` / `-- +goose Down`) pada schema `public`.

### 3.1 `20261205000001_fleet_foundation.sql` (Vendor, Vehicles, Documents, Fleet Units)

- **`fleet_vendors`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `legal_name VARCHAR(200) NOT NULL`, `display_name VARCHAR(200) NOT NULL`
  - `business_type VARCHAR(50) NOT NULL CHECK (business_type IN ('PT', 'CV', 'KOPERASI', 'INDIVIDUAL_PARTNER'))`
  - `tax_identifier VARCHAR(100)`, `timezone VARCHAR(64) NOT NULL DEFAULT 'Asia/Jakarta'`
  - `status VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'ACTIVE', 'SUSPENDED', 'CLOSED'))`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`fleet_vendor_users`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id) ON DELETE CASCADE`
  - `user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE`
  - `role VARCHAR(40) NOT NULL CHECK (role IN ('OWNER', 'MANAGER', 'FINANCE'))`
  - `status VARCHAR(30) NOT NULL DEFAULT 'INVITED' CHECK (status IN ('INVITED', 'ACTIVE', 'REVOKED'))`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
  - `UNIQUE (vendor_id, user_id)`
- **`fleet_vehicles`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`
  - `catalog_id UUID NOT NULL REFERENCES ride_vehicle_catalog(id)`
  - `plate_number VARCHAR(20) NOT NULL` (disimpan uppercase tanpa spasi berlebih; `UNIQUE INDEX uq_fleet_vehicles_plate ON fleet_vehicles (UPPER(REGEXP_REPLACE(plate_number, '\s+', '', 'g'))) WHERE registration_status <> 'REJECTED'`)
  - `brand VARCHAR(100) NOT NULL`, `model VARCHAR(100) NOT NULL`, `manufacture_year SMALLINT NOT NULL CHECK (manufacture_year BETWEEN 2005 AND 2100)`
  - `vehicle_type VARCHAR(20) NOT NULL CHECK (vehicle_type IN ('MOTOR', 'CAR'))`
  - `service_class TEXT NOT NULL` (diturunkan dari `ride_service_class_rules` saat registrasi)
  - `ownership_type VARCHAR(30) NOT NULL CHECK (ownership_type IN ('OWNED', 'FINANCED', 'LEASED'))`
  - `registration_status VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (registration_status IN ('PENDING', 'VERIFIED', 'REJECTED', 'SUSPENDED'))`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`fleet_vehicle_documents`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vehicle_id UUID NOT NULL REFERENCES fleet_vehicles(id) ON DELETE CASCADE`
  - `document_type VARCHAR(40) NOT NULL CHECK (document_type IN ('STNK', 'BPKB', 'INSURANCE', 'COMMERCIAL_AUTH', 'OTHER'))`
  - `storage_key TEXT NOT NULL`, `document_number VARCHAR(100)`
  - `issued_at DATE`, `expires_at DATE`
  - `verification_status VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (verification_status IN ('PENDING', 'VERIFIED', 'REJECTED', 'EXPIRED'))`
  - `rejection_reason TEXT`, `verified_by UUID REFERENCES users(id)`, `verified_at TIMESTAMPTZ`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`fleet_units`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`
  - `vehicle_id UUID NOT NULL UNIQUE REFERENCES fleet_vehicles(id)` (1 kendaraan maksimal 1 Fleet Unit)
  - `fleet_code VARCHAR(50) NOT NULL UNIQUE` (contoh: `FLT-JKT-000123`)
  - `service_type VARCHAR(20) NOT NULL CHECK (service_type IN ('MOTOR', 'CAR'))`
  - `region_id UUID REFERENCES courier_zones(id)`
  - `operational_status VARCHAR(30) NOT NULL DEFAULT 'DRAFT' CHECK (operational_status IN ('DRAFT', 'ACTIVE', 'INACTIVE', 'SUSPENDED'))`
  - `current_assignment_id UUID` (FK ditambahkan di migrasi 2)
  - `created_by UUID NOT NULL REFERENCES users(id)`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`

### 3.2 `20261205000002_fleet_drivers_and_assignments.sql` (Drivers, Assignments, Change Requests, Bridges)

- **`CREATE EXTENSION IF NOT EXISTS btree_gist;`**
- **`fleet_driver_profiles`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `user_id UUID NOT NULL UNIQUE REFERENCES users(id)`
  - `courier_profile_id UUID NOT NULL UNIQUE REFERENCES courier_profiles(id)`
  - `verification_status VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (verification_status IN ('PENDING', 'VERIFIED', 'REJECTED'))`
  - `eligibility_status VARCHAR(30) NOT NULL DEFAULT 'ELIGIBLE' CHECK (eligibility_status IN ('ELIGIBLE', 'RESTRICTED', 'SUSPENDED'))`
  - `restricted_reason TEXT`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`fleet_driver_registration_requests`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`
  - `fleet_unit_id UUID NOT NULL REFERENCES fleet_units(id)`
  - `registration_type VARCHAR(30) NOT NULL CHECK (registration_type IN ('EXISTING_ACCOUNT', 'NEW_ACCOUNT'))`
  - `existing_user_id UUID REFERENCES users(id)`
  - `invited_full_name VARCHAR(150)`, `invited_phone VARCHAR(30)`, `invited_email VARCHAR(200)`, `invite_token_hash TEXT`
  - `status VARCHAR(30) NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'INVITED', 'PENDING_DRIVER_CONSENT', 'PENDING_VERIFICATION', 'APPROVED', 'REJECTED', 'EXPIRED'))`
  - `requested_by UUID NOT NULL REFERENCES users(id)`, `reviewed_by UUID REFERENCES users(id)`, `expires_at TIMESTAMPTZ`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **`fleet_driver_assignments`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`
  - `fleet_unit_id UUID NOT NULL REFERENCES fleet_units(id)`
  - `driver_user_id UUID NOT NULL REFERENCES users(id)`
  - `start_at TIMESTAMPTZ NOT NULL`, `end_at TIMESTAMPTZ`
  - `status VARCHAR(30) NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'ACTIVE', 'ENDED', 'REJECTED'))`
  - `target_policy_version_id UUID`, `contract_reference TEXT`
  - `created_by UUID NOT NULL REFERENCES users(id)`, `ended_by UUID REFERENCES users(id)`, `end_reason TEXT`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
  - **Exclusion Constraints (Anti-Collision Concurrency Lock):**
    ```sql
    ALTER TABLE fleet_driver_assignments
      ADD CONSTRAINT excl_fleet_unit_single_active_assignment
      EXCLUDE USING gist (
        fleet_unit_id WITH =,
        tstzrange(start_at, COALESCE(end_at, 'infinity'::timestamptz), '[)') WITH &&
      ) WHERE (status = 'ACTIVE');

    ALTER TABLE fleet_driver_assignments
      ADD CONSTRAINT excl_driver_single_active_assignment
      EXCLUDE USING gist (
        driver_user_id WITH =,
        tstzrange(start_at, COALESCE(end_at, 'infinity'::timestamptz), '[)') WITH &&
      ) WHERE (status = 'ACTIVE');
    ```
- **`fleet_driver_change_requests`**
  - `id UUID PRIMARY KEY DEFAULT gen_random_uuid()`
  - `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`, `fleet_unit_id UUID NOT NULL REFERENCES fleet_units(id)`
  - `old_assignment_id UUID NOT NULL REFERENCES fleet_driver_assignments(id)`
  - `new_driver_user_id UUID NOT NULL REFERENCES users(id)`
  - `reason_code VARCHAR(50) NOT NULL CHECK (reason_code IN ('PERFORMANCE', 'DRIVER_REQUEST', 'CONTRACT_END', 'SAFETY_CONCERN', 'VEHICLE_REASSIGNMENT', 'OTHER'))`
  - `reason_description TEXT NOT NULL`
  - `review_mode VARCHAR(30) NOT NULL DEFAULT 'AUTO' CHECK (review_mode IN ('AUTO', 'PLATFORM_REVIEW'))`
  - `review_triggers JSONB NOT NULL DEFAULT '[]'::jsonb`
  - `status VARCHAR(30) NOT NULL DEFAULT 'SUBMITTED' CHECK (status IN ('SUBMITTED', 'VALIDATING', 'PENDING_REVIEW', 'APPROVED', 'REJECTED', 'COMPLETED'))`
  - `effective_at TIMESTAMPTZ`, `old_driver_ack_status VARCHAR(20) DEFAULT 'PENDING'`, `new_driver_ack_status VARCHAR(20) DEFAULT 'PENDING'`
  - `requested_by UUID NOT NULL REFERENCES users(id)`, `reviewed_by UUID REFERENCES users(id)`, `review_notes TEXT`
  - `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`, `updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`
- **Foreign Key & Bridge Extensions:**
  - `ALTER TABLE fleet_units ADD CONSTRAINT fk_fleet_units_current_assignment FOREIGN KEY (current_assignment_id) REFERENCES fleet_driver_assignments(id);`
  - `ALTER TABLE courier_vehicles ADD COLUMN IF NOT EXISTS fleet_vehicle_id UUID REFERENCES fleet_vehicles(id) ON DELETE SET NULL;`
  - `ALTER TABLE orders ADD COLUMN IF NOT EXISTS fleet_unit_id UUID REFERENCES fleet_units(id), ADD COLUMN IF NOT EXISTS fleet_assignment_id UUID REFERENCES fleet_driver_assignments(id), ADD COLUMN IF NOT EXISTS fleet_vendor_id UUID REFERENCES fleet_vendors(id);`

### 3.3 `20261205000003_fleet_finance_and_operations.sql` (Targets, Obligations, Monetization, Snapshots, Ledger, Maintenance, Payouts, Audit)

- **`fleet_target_policies`**: `id`, `service_class TEXT NOT NULL`, `region_id UUID REFERENCES courier_zones(id)`, `daily_target_amount BIGINT NOT NULL CHECK (daily_target_amount >= 0)`, `carry_forward_enabled BOOLEAN NOT NULL DEFAULT FALSE`, `effective_from DATE NOT NULL`, `effective_until DATE`, `version INTEGER NOT NULL CHECK (version > 0)`, `status VARCHAR(20) NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'ACTIVE', 'RETIRED'))`, `created_by UUID NOT NULL REFERENCES users(id)`, `created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`.
- **`fleet_monetization_contracts`**: `id`, `vendor_id UUID NOT NULL REFERENCES fleet_vendors(id)`, `plan_type VARCHAR(30) NOT NULL CHECK (plan_type IN ('REVENUE_SHARE', 'SUBSCRIPTION'))`, `revenue_share_rate_bps INTEGER CHECK (revenue_share_rate_bps BETWEEN 0 AND 10000)`, `subscription_amount_per_unit BIGINT CHECK (subscription_amount_per_unit >= 0)`, `billing_period VARCHAR(20) NOT NULL DEFAULT 'MONTHLY'`, `effective_from DATE NOT NULL`, `effective_until DATE`, `status VARCHAR(20) NOT NULL DEFAULT 'DRAFT' CHECK (status IN ('DRAFT', 'ACTIVE', 'EXPIRED', 'TERMINATED'))`, `created_at`, `updated_at`.
  - **Anti-Stacking Exclusion Constraint:**
    ```sql
    ALTER TABLE fleet_monetization_contracts
      ADD CONSTRAINT excl_vendor_single_active_monetization
      EXCLUDE USING gist (
        vendor_id WITH =,
        daterange(effective_from, COALESCE(effective_until, 'infinity'::date), '[]') WITH &&
      ) WHERE (status = 'ACTIVE');
    ```
- **`fleet_daily_obligations`**: `id`, `vendor_id`, `fleet_unit_id`, `assignment_id`, `business_date DATE`, `target_amount BIGINT`, `collected_amount BIGINT DEFAULT 0`, `shortfall_amount BIGINT DEFAULT 0`, `surplus_amount BIGINT DEFAULT 0`, `status VARCHAR(30) CHECK (status IN ('OPEN', 'PARTIAL', 'MET', 'CARRIED', 'SETTLED'))`, `target_policy_version_id UUID REFERENCES fleet_target_policies(id)`, `created_at`, `updated_at`, `UNIQUE (assignment_id, business_date)`.
- **`fleet_obligation_entries`**: `id`, `obligation_id`, `source_obligation_id`, `allocation_record_id`, `entry_type VARCHAR(30) CHECK (entry_type IN ('TRIP_CREDIT', 'CARRY_FORWARD_IN', 'CARRY_FORWARD_OUT', 'MANUAL_ADJUSTMENT', 'SETTLEMENT'))`, `amount BIGINT`, `description TEXT`, `created_by UUID REFERENCES users(id)`, `created_at TIMESTAMPTZ`.
- **`fleet_trip_snapshots`**: `id`, `order_id UUID NOT NULL UNIQUE REFERENCES orders(id)`, `vendor_id`, `fleet_unit_id`, `vehicle_id`, `driver_user_id`, `assignment_id`, `service_type`, `service_class`, `payment_method VARCHAR(30)`, `pricing_snapshot JSONB NOT NULL`, `eligible_commission_base BIGINT NOT NULL`, `monetization_contract_id`, `trip_status VARCHAR(30)`, `payment_status VARCHAR(30)`, `completed_at TIMESTAMPTZ`, `ingested_at TIMESTAMPTZ NOT NULL DEFAULT NOW()`.
  - **Trigger Immutability:** `BEFORE UPDATE OR DELETE` pada `fleet_trip_snapshots` melempar exception (`RAISE EXCEPTION 'fleet_trip_snapshots is immutable'`) jika row sudah ada.
- **`fleet_allocation_records`**: `id`, `trip_snapshot_id`, `vendor_id`, `assignment_id`, `allocation_type VARCHAR(40) CHECK (allocation_type IN ('DRIVER_SHARE', 'VENDOR_SHARE', 'PLATFORM_FEE', 'PICKUP_FEE_DRIVER', 'TIP_DRIVER', 'REVERSAL'))`, `amount BIGINT NOT NULL`, `currency CHAR(3) NOT NULL DEFAULT 'IDR'`, `calculation_version VARCHAR(30)`, `status VARCHAR(30) CHECK (status IN ('PENDING', 'POSTED', 'RECONCILED', 'REVERSED'))`, `ledger_journal_id UUID REFERENCES ledger_journals(id)`, `idempotency_key VARCHAR(120) NOT NULL UNIQUE`, `created_at TIMESTAMPTZ`.
- **`fleet_subscription_invoices`**: `id`, `vendor_id`, `contract_id`, `billing_period_start DATE`, `billing_period_end DATE`, `active_unit_count INT`, `subtotal_amount BIGINT`, `tax_amount BIGINT`, `total_amount BIGINT`, `status VARCHAR(30) CHECK (status IN ('DRAFT', 'ISSUED', 'PAID', 'OVERDUE', 'FAILED', 'VOID'))`, `ledger_journal_id UUID REFERENCES ledger_journals(id)`, `issued_at`, `due_at`, `paid_at`.
- **`fleet_vendor_payout_accounts`** & **`fleet_vendor_settlements`**: Rekening bank terverifikasi vendor (`bank_code`, `account_number_encrypted`, `account_holder_name`, `verification_status`) dan histori pencairan saldo `fleet_vendor_payable` (`amount_idr BIGINT`, `ledger_journal_id`, `provider_dispatch_id`, `status`).
- **`fleet_maintenance_records`**: `id`, `vendor_id`, `vehicle_id`, `fleet_unit_id`, `maintenance_type VARCHAR(50)`, `description TEXT`, `cost_amount BIGINT`, `status VARCHAR(30) CHECK (status IN ('SCHEDULED', 'IN_PROGRESS', 'COMPLETED', 'CANCELLED'))`, `downtime_required BOOLEAN NOT NULL DEFAULT FALSE`, `scheduled_at`, `started_at`, `completed_at`, `created_by`, `created_at`.
- **`fleet_audit_logs`**: `id`, `vendor_id`, `actor_user_id`, `action VARCHAR(100)`, `resource_type VARCHAR(100)`, `resource_id UUID`, `old_values JSONB`, `new_values JSONB`, `reason TEXT`, `correlation_id UUID`, `created_at TIMESTAMPTZ`.

---

## 4. State Machines & End-to-End Operational Flows

### 4.1 State Machines Ringkas (Valid Transitions Only)

| Entitas | State Awal | Transisi Valid | Guard / Syarat Wajib |
| :--- | :--- | :--- | :--- |
| **`fleet_vendors`** | `PENDING` | `PENDING -> ACTIVE`, `ACTIVE <-> SUSPENDED`, `* -> CLOSED` | Approve oleh `super_admin` / `ops_admin`. `CLOSED` permanen (unit harus nonaktif semua). |
| **`fleet_units`** | `DRAFT` | `DRAFT -> ACTIVE`, `ACTIVE <-> INACTIVE`, `ACTIVE/INACTIVE -> SUSPENDED`, `SUSPENDED -> INACTIVE` | Aktivasi wajib: Vendor `ACTIVE`, seluruh dokumen wajib (`STNK`, `INSURANCE`, + `COMMERCIAL_AUTH` jika `LEASED`/`FINANCED`) berstatus `VERIFIED` dan belum expired. |
| **`fleet_driver_assignments`** | `PENDING` | `PENDING -> ACTIVE` / `REJECTED`, `ACTIVE -> ENDED` | `PENDING -> ACTIVE` butuh consent driver + exclusion constraint lolos. `ACTIVE -> ENDED` wajib isi `end_reason` & `ended_by`. |
| **`fleet_driver_change_requests`** | `SUBMITTED` | `SUBMITTED -> VALIDATING -> APPROVED -> COMPLETED` (AUTO), atau `VALIDATING -> PENDING_REVIEW -> APPROVED/REJECTED` (PLATFORM_REVIEW) | Ditolak otomatis di `VALIDATING` jika ada trip `ride_hailing` aktif pada `old_assignment_id` atau driver baru tidak `ELIGIBLE`. |
| **`fleet_daily_obligations`** | `OPEN` | `OPEN -> PARTIAL -> MET`, `OPEN/PARTIAL -> CARRIED -> SETTLED` | Cut-off akhir hari oleh worker berdasarkan `fleet_vendors.timezone`. |

### 4.2 Flow 1: Vendor Onboarding, Vehicle Verification, Fleet Unit Activation & Dispatch Bridge

```mermaid
sequenceDiagram
    actor V as Vendor Owner
    participant FW as fleet-web
    participant GW as api-gateway
    participant AUTH as auth-service
    participant ORD as order-service
    participant ADM as admin-dashboard

    V->>FW: Daftar Vendor (legal_name, business_type, tax_id)
    FW->>GW: POST /api/v1/fleet/vendors
    GW->>AUTH: Insert fleet_vendors(PENDING) + fleet_vendor_users(OWNER, ACTIVE)
    ADM->>GW: PATCH /api/v1/fleet/vendors/{id}/status (ACTIVE)
    GW->>AUTH: Activate vendor + write audit_logs

    V->>FW: Tambah Kendaraan (pilih ride_vehicle_catalog, plat nomor, ownership)
    FW->>GW: POST /api/v1/fleet/vehicles
    GW->>ORD: Cek plat unik, hitung service_class via ride_service_class_rules
    V->>FW: Upload STNK, BPKB/Leasing Auth, Asuransi (S3 Presign)
    FW->>GW: POST /api/v1/fleet/vehicles/{id}/documents
    ADM->>GW: POST /api/v1/fleet/documents/{docId}/review (VERIFIED)
    V->>FW: Buat & Aktivasi Fleet Unit (FLT-JKT-001)
    FW->>GW: POST /api/v1/fleet/units/{id}/activate
    GW->>ORD: Guard dokumen VERIFIED & Vendor ACTIVE -> operational_status = ACTIVE
```

### 4.3 Flow 2: Driver Registration (Jalur A & Jalur B) + Assignment Dispatch Bridge

1. **Jalur A (`EXISTING_ACCOUNT`):**
   - Vendor lookup HP driver (`GET /api/v1/fleet/drivers/lookup?phone=08xxx`) → response hanya menampilkan `driver_user_id`, nama depan/masked, `verification_status`, `eligibility_status`, dan `has_active_assignment`.
   - Vendor submit `POST /api/v1/fleet/driver-registrations` (`fleet_unit_id`, `existing_user_id`).
   - `order-service` kirim FCM push notification ke `android-app` driver → Driver tap **Setujui** (`POST /api/v1/fleet/driver-registrations/{id}/consent`).
2. **Jalur B (`NEW_ACCOUNT`):**
   - Vendor submit `POST /api/v1/fleet/driver-registrations` (`full_name`, `phone`, `email`, `fleet_unit_id`).
   - `auth-service` cek duplikasi. Jika sudah ada → `409 FLEET_DRIVER_ALREADY_EXISTS`. Jika belum → buat `invite_token_hash` (TTL 72 jam) & kirim link aktivasi.
   - Driver buka link di `android-app` / onboarding web, buat akun personal `users` (`role = 'courier'`), upload KTP + SIM + Selfie Liveness.
   - Admin review KYC di `CourierApplications.tsx`. Setelah `APPROVED`, `fleet_driver_profiles.eligibility_status` menjadi `ELIGIBLE` dan driver menyetujui assignment.
3. **Dispatch & Customer App Bridge (Saat Assignment Menjadi `ACTIVE`):**
   - Dalam transaksi DB yang sama:
     1. Insert `fleet_driver_assignments` (`status = 'ACTIVE'`).
     2. Update `fleet_units.current_assignment_id = assignment.id`.
     3. Upsert `courier_vehicles` milik `courier_profile_id` driver dengan `fleet_vehicle_id = fleet_vehicles.id`, `plate_number`, `brand`, `model`, `catalog_id`, `service_class`, `verification_status = 'approved'`, `is_primary = TRUE` (dan set `is_primary = FALSE` pada kendaraan pribadi sebelumnya).
     4. Pastikan `courier_service_capabilities` untuk `service_code = 'can_ride'` berstatus `enabled`.
   - **Dampak:** Driver langsung muncul di matching `order-service`, dan **Customer App (`frontend` & `android-app-customer`) otomatis menampilkan plat nomor, merek, dan model Fleet Unit** saat order diterima!

### 4.4 Flow 3: Driver Replacement (`AUTO` vs `PLATFORM_REVIEW`)

```mermaid
flowchart TD
    A["Vendor pilih Fleet Unit -> Ganti Driver"] --> B["Input driver pengganti, reason_code, reason_description, effective_at"]
    B --> C["Pre-Flight Validation:<br/>1. Driver baru ELIGIBLE & VERIFIED, tidak punya assignment ACTIVE<br/>2. Dokumen kendaraan masih VALID<br/>3. Fleet Unit ACTIVE<br/>4. Tidak ada order ride_hailing berstatus ACTIVE pada assignment lama"]
    C -->|Ada trip aktif| D1["409 FLEET_ACTIVE_TRIP_EXISTS: Tunggu trip selesai"]
    C -->|Data tidak valid| D2["422 FLEET_DRIVER_NOT_ELIGIBLE / FLEET_DOCUMENTS_INCOMPLETE"]
    C -->|Lolos Pre-Flight| E{"Rule Engine:<br/>Ada pemicu risiko?"}
    E -->|"Normal (0 triggers)"| F["review_mode = AUTO -> APPROVED"]
    E -->|"Ada trigger: driver fraud flag / dispute material /<br/>vendor restricted / dugaan dokumen palsu"| G["review_mode = PLATFORM_REVIEW -> PENDING_REVIEW"]
    G --> H["Admin Fleet Ops review di admin-dashboard<br/>(SLA 24 jam, wajib catatan keputusan)"]
    H -->|Approved| F
    H -->|Rejected| R["Status REJECTED + notif vendor"]
    F --> I["Eksekusi Atomik saat effective_at:<br/>1. Tutup assignment lama (ENDED, end_at, end_reason)<br/>2. Nonaktifkan courier_vehicles bridge driver lama (is_primary=FALSE)<br/>3. Bekukan kewajiban assignment lama (shortfall TIDAK pindah ke driver baru)<br/>4. Aktifkan assignment baru & bridge courier_vehicles driver baru<br/>5. Fleet Unit ID TETAP SAMA + catat fleet_audit_logs"]
```

### 4.5 Flow 4: Ride Trip Completion → Snapshot → Double-Entry Ledger → Cash/Non-Cash & Daily Obligation

1. **Order Lock (`order-service`):** Saat driver Fleet menerima order `ride_hailing`, `orders` mengunci `fleet_unit_id`, `fleet_assignment_id`, `fleet_vendor_id`.
2. **Event Publish (`order-service` Outbox → Redis EventBus):** Saat trip `COMPLETED` dan payment `CAPTURED`, terbitkan `ride.trip.completed` berisi `order_id`, `driver_id`, `fleet_unit_id`, `assignment_id`, `vendor_id`, `payment_method` (`CASH` | `LAPAY` | `QRIS` | `CARD`), dan `pricing_breakdown` (`trip_fare`, `pickup_fee`, `customer_service_fee`, `discount`, `tip`, `tax`).
3. **Ingestion Idempotent (`payment-service`):**
   - Insert `fleet_trip_snapshots` (`ON CONFLICT (order_id) DO NOTHING`).
   - Ambil `fleet_monetization_contracts` yang aktif pada `completed_at`.
   - Hitung `eligible_commission_base` (mengeluarkan `tip` dan `pickup_fee` hak driver sesuai kebijakan).
4. **Double-Entry Chart of Accounts (`ledger_journals` & `ledger_entries`):**

| Skenario | `journal_type` | Debit Account(s) | Credit Account(s) | Aturan Khusus |
| :--- | :--- | :--- | :--- | :--- |
| **Non-Cash Trip (`REVENUE_SHARE`)** | `fleet_trip_allocation` | `cash_main` / `customer_wallet_liability` | `courier_payable` (hak driver + pickup fee + tip)<br>`fleet_vendor_payable` (hak vendor)<br>`platform_fee_revenue` (`rate_bps`) | `SUM(debit_idr) == SUM(credit_idr)` |
| **Non-Cash Trip (`SUBSCRIPTION`)** | `fleet_trip_allocation` | `cash_main` / `customer_wallet_liability` | `courier_payable` (hak driver + pickup fee + tip)<br>`fleet_vendor_payable` (hak vendor) | `platform_fee_revenue` Fleet = `0` (anti-stacking) |
| **Cash Trip (Tunai ke Driver)** | `fleet_trip_cash_settlement` | `courier_payable` / `courier_wallets` (potong komisi + porsi setoran wajib) | `fleet_vendor_payable` (porsi setoran)<br>`platform_fee_revenue` (jika revenue share) | Jika saldo wallet driver di bawah batas minimum, dispatch `order-service` blokir order Cash berikutnya sampai top-up |
| **Subscription Invoice Issued** | `fleet_subscription_invoice` | `fleet_subscription_receivable` | `fleet_subscription_revenue` (+ `cash_tax`) | Dihitung per unit aktif sesuai periode & prorata |
| **Subscription Invoice Paid** | `fleet_subscription_payment` | `cash_main` / `fleet_vendor_payable` | `fleet_subscription_receivable` | Idempotent `sub_pay:<invoice_id>` |
| **Full / Partial Refund** | `fleet_trip_reversal` | `courier_payable`, `fleet_vendor_payable`, `platform_fee_revenue` | `customer_wallet_liability` / `cash_main` | `fleet_trip_snapshots` tetap immutable |
| **Vendor Payout / Settlement** | `fleet_vendor_settlement` | `fleet_vendor_payable` | `cash_main` | Via adapter Xendit/Midtrans di `payment-service` |

5. **Daily Obligation Update:** Update `fleet_daily_obligations` untuk `(assignment_id, business_date)` sesuai `fleet_vendors.timezone`: tambah `collected_amount` dan hitung `shortfall_amount = max(target_amount - collected_amount, 0)` / `surplus_amount = max(collected_amount - target_amount, 0)`.

### 4.6 Go-Online Operational Guard (`order-service`)
Saat driver Fleet menekan **Go Online** di `android-app`:
- `order-service` memeriksa: `fleet_vendors.status == 'ACTIVE'`, `fleet_units.operational_status == 'ACTIVE'`, tidak ada dokumen wajib (`STNK`/`INSURANCE`) yang `EXPIRED`, tidak ada `fleet_maintenance_records` berstatus `IN_PROGRESS` dengan `downtime_required = TRUE`, dan `fleet_driver_profiles.eligibility_status == 'ELIGIBLE'`.
- Jika salah satu gagal, Go-Online ditolak dengan error code spesifik (`FLEET_UNIT_INACTIVE`, `FLEET_DOCUMENT_EXPIRED`, `FLEET_VENDOR_SUSPENDED`) agar driver langsung tahu penyebabnya.

---

## 5. Backend API, Gateway & Shared Contracts

### 5.1 Gateway Routing (`backend/api-gateway/src/index.ts` & `routeAuthMatrix.ts`)

| Path Prefix | Target Service | Auth Matrix Requirement |
| :--- | :--- | :--- |
| `/api/v1/fleet/vendors*` | `auth-service` | `bearer-jwt` (tenant context dari membership JWT) |
| `/api/v1/fleet/driver-registrations/accept-invite` | `auth-service` | `public` (token-scoped invite hash + rate limit) |
| `/api/v1/fleet/driver-registrations*` | `auth-service` / `order-service` | `bearer-jwt` |
| `/api/v1/fleet/{vehicles,documents,fleet-units,drivers,assignments,driver-changes,maintenance-records,trip-snapshots}*` | `order-service` | `bearer-jwt` + tenant isolation middleware |
| `/api/v1/fleet/{target-policies,daily-obligations,monetization-contracts,allocations,subscription-invoices,payouts}*` | `payment-service` | `bearer-jwt` + RBAC Finance/Owner |
| `/api/v1/fleet/reports/*` & `/api/v1/admin/fleet/*` | `admin-service` | `admin-session-or-jwt` / `bearer-jwt` |

### 5.2 Complete Endpoint Matrix (OpenAPI 3.1.0 Aligned)

| Modul | Method & Path (`/api/v1/fleet...`) | Service | Allowed Roles | Idempotency |
| :--- | :--- | :--- | :--- | :--- |
| **Vendor** | `POST /vendors`, `GET /vendors`, `GET/PATCH /vendors/{vendorId}`, `PATCH /vendors/{vendorId}/status` | `auth-service` | `fleet_vendor`, `OWNER`, `super_admin`, `ops_admin` | Ya (POST/PATCH status) |
| **Membership** | `GET/POST /vendors/{vendorId}/members`, `PATCH/DELETE /vendors/{vendorId}/members/{memberId}` | `auth-service` | `OWNER`, `super_admin` | Ya (POST) |
| **Vehicle** | `POST/GET /vehicles`, `GET/PATCH /vehicles/{vehicleId}`, `PATCH /vehicles/{vehicleId}/status` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` | Ya (POST) |
| **Document** | `POST/GET /vehicles/{vehicleId}/documents`, `GET/PATCH /documents/{documentId}`, `POST /documents/{documentId}/review` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` (review) | Ya (POST) |
| **Fleet Unit** | `POST/GET /fleet-units`, `GET/PATCH /fleet-units/{fleetUnitId}`, `POST /fleet-units/{fleetUnitId}/activate` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` | Ya (POST activate) |
| **Driver** | `GET /drivers`, `GET /drivers/lookup`, `GET /drivers/{driverId}` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` | Tidak |
| **Registration** | `POST/GET /driver-registrations`, `GET /driver-registrations/{requestId}`, `POST /driver-registrations/{requestId}/{review,consent}` | `auth-service` + `order-service` | `OWNER`, `MANAGER`, `ops_admin`, `courier` (consent) | Ya (POST) |
| **Assignment** | `POST/GET /assignments`, `GET /assignments/{assignmentId}`, `POST /assignments/{assignmentId}/end` | `order-service` | `OWNER`, `MANAGER`, `ops_admin`, `courier` (own) | Ya (POST) |
| **Driver Change** | `POST/GET /driver-changes`, `GET /driver-changes/{requestId}`, `POST /driver-changes/{requestId}/{review,acknowledge}` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` (review), `courier` (ack) | Ya (POST) |
| **Target Policy** | `POST/GET /target-policies`, `GET/PATCH /target-policies/{policyId}` | `payment-service` | `super_admin`, `finance_admin`, `ops_admin` (read: all) | Ya (POST) |
| **Obligation** | `GET /daily-obligations`, `GET /daily-obligations/{obligationId}`, `POST /daily-obligations/{obligationId}/adjustments` | `payment-service` | `OWNER`, `FINANCE`, `finance_admin`, `courier` (own) | Ya (POST adjustment) |
| **Monetization** | `GET/POST /monetization-contracts`, `GET/PATCH /monetization-contracts/{contractId}` | `payment-service` | `OWNER`, `FINANCE`, `finance_admin`, `super_admin` | Ya (POST) |
| **Trip Snapshot** | `GET /trip-snapshots`, `GET /trip-snapshots/{snapshotId}` | `order-service` | `OWNER`, `MANAGER`, `FINANCE`, `ops_admin`, `finance_admin` | Tidak |
| **Allocation** | `GET /allocations`, `GET /allocations/{allocationId}`, `POST /allocations/{allocationId}/reconcile` | `payment-service` | `OWNER`, `FINANCE`, `finance_admin` (reconcile) | Ya (POST reconcile) |
| **Subscription** | `GET /subscription-invoices`, `GET /subscription-invoices/{invoiceId}`, `POST /subscription-invoices/{invoiceId}/retry-payment` | `payment-service` | `OWNER`, `FINANCE`, `finance_admin` | Ya (POST retry) |
| **Vendor Payout** | `GET/POST /payout-accounts`, `GET/POST /settlements` | `payment-service` | `OWNER`, `FINANCE`, `finance_admin` | Ya (POST) |
| **Maintenance** | `POST/GET /maintenance-records`, `GET/PATCH /maintenance-records/{recordId}`, `POST /maintenance-records/{recordId}/complete` | `order-service` | `OWNER`, `MANAGER`, `ops_admin` | Ya (POST) |
| **Reporting** | `GET /reports/{overview,fleet-performance,driver-performance,financial-summary,daily-obligations}` | `admin-service` | `OWNER`, `MANAGER`, `FINANCE`, `ops_admin`, `finance_admin` | Tidak |

### 5.3 Shared DTO (`packages/api-contracts`) & Error Codes
- Export seluruh tipe request/response & enum ke `packages/api-contracts/src/fleet.ts` (re-export di `index.ts`).
- Error codes kanonik: `FLEET_TENANT_FORBIDDEN` (403), `FLEET_ASSIGNMENT_CONFLICT` (409), `FLEET_ACTIVE_TRIP_EXISTS` (409), `FLEET_DOCUMENTS_INCOMPLETE` (422), `FLEET_DRIVER_NOT_ELIGIBLE` (422), `FLEET_DRIVER_ALREADY_EXISTS` (409), `FLEET_CONTRACT_OVERLAP` (409), `FLEET_UNIT_INACTIVE` (422), `FLEET_DOCUMENT_EXPIRED` (422), `FLEET_IDEMPOTENCY_CONFLICT` (409).

---

## 6. Deep-Dive Frontend & Mobile UI/UX Specification

Mengacu pada [DESIGN.md](file:///e:/antigraviti%20google/SUDAH%20DEPLOY/LANCAR/DESIGN.md) dan `tembus-tokens.generated.css` (**TEMBUS Design DNA:** Dark Forest Green `#0D3B2E`, Bright Orange `#FF6B00` high-priority CTA, White/Off-white rounded cards, semantic badges).

### 6.1 `fleet-web/` — Vendor Fleet Portal (New React + Vite + TS App)
Menggunakan arsitektur `merchant-web/` (React Query / TanStack Query, Zustand auth store, React Hook Form + Zod `mode: 'onBlur'`, URL `searchParams` untuk filter/pagination, `Shimmer.tsx`/`Skeleton.tsx`, `ErrorBoundary`, `FocusTrap.tsx`, `useAnnounce.ts`):

1. **`/dashboard` (`Dashboard.tsx`):**
   - **KPI Cards (4 kolom):** Unit Aktif/Total, Driver Online Saat Ini, Setoran Terkumpul Hari Ini vs Target, Saldo Siap Cair (`fleet_vendor_payable`).
   - **Action Alerts:** Banner oranye untuk dokumen mendekati expired (< 14 hari), invoice overdue, atau driver change pending.
   - **Charts:** Tren setoran harian 7/30 hari & utilisasi armada.
2. **`/units` & `/units/:id` (`Units.tsx`, `UnitDetail.tsx`):**
   - Filter by `operational_status`, `service_type` (`MOTOR`/`CAR`), search `fleet_code` / `plate_number`.
   - **Wizard Tambah Kendaraan + Unit:** Step 1 pilih model dari `ride_vehicle_catalog` (otomatis tampilkan badge `service_class`), isi plat nomor & tahun, pilih `ownership_type`. Step 2 upload dokumen wajib (`STNK`, `BPKB`, `INSURANCE`, + `COMMERCIAL_AUTH` jika `LEASED`/`FINANCED`) via presigned URL. Step 3 generate `fleet_code` & tombol **Ajukan Aktivasi**.
   - **Detail Unit:** Tab Overview (driver aktif + progress setoran hari ini), Tab Dokumen (countdown expiry + re-upload), Tab Riwayat Assignment (immutable timeline), Tab Trip Snapshots, Tab Maintenance.
3. **`/drivers` & `/assignments` (`Drivers.tsx`, `Assignments.tsx`):**
   - **Modal Hubungkan Driver (Jalur A):** Input nomor HP → Lookup preview masked identity & eligibility → Pilih Fleet Unit → Kirim Permintaan Persetujuan (status real-time polling/WebSocket).
   - **Modal Undang Driver Baru (Jalur B):** Form Zod (`full_name`, `phone` regex Indonesia, `email`, `fleet_unit_id`) → Generate & copy link undangan.
   - **Wizard Ganti Driver (`DriverReplacementModal.tsx`):** Step 1 pilih driver pengganti & alasan (`reason_code` + deskripsi + `effective_at`). Step 2 **Pre-Flight Check Otomatis** (tampilkan centang hijau/merah: Trip Aktif, Eligibility Driver Baru, Dokumen Kendaraan, Mode Review `AUTO` vs `PLATFORM_REVIEW`). Step 3 Konfirmasi.
4. **`/obligations`, `/monetization`, `/invoices`, `/settlements`:**
   - **Obligations:** Tabel per `(unit, driver, business_date)` dengan kolom `Target`, `Terkumpul`, `Shortfall`, `Surplus`, `Status` (`OPEN`/`PARTIAL`/`MET`/`CARRIED`). Drawer detail menampilkan `fleet_obligation_entries` (trip-by-trip credit & carry-forward).
   - **Monetization & Invoices:** Kartu paket aktif (`REVENUE_SHARE` bps vs `SUBSCRIPTION` per unit) dengan indikator anti-stacking, daftar invoice bulanan + tombol `Bayar / Retry Payment`.
   - **Settlements:** Kelola rekening bank vendor & ajukan pencairan `fleet_vendor_payable`.
5. **`/maintenance`, `/team`, `/audit`:** Jadwal maintenance dengan toggle `downtime_required`, manajemen anggota (`OWNER`/`MANAGER`/`FINANCE`), dan audit log read-only.

### 6.2 `admin-dashboard/` — Platform Fleet Ops & Finance
Menu baru **Fleet Management** di `DashboardLayout.tsx` & `App.tsx`:
1. **`/fleet/vendors` (`FleetVendors.tsx`):** Review pendaftaran vendor baru, approve/suspend/close dengan modal wajib alasan.
2. **`/fleet/vehicle-reviews` (`FleetVehicleReviews.tsx`):** Antrean verifikasi dokumen kendaraan (`STNK`, `BPKB`, `INSURANCE`, `COMMERCIAL_AUTH`) dengan side-by-side image viewer & tombol Verify/Reject.
3. **`/fleet/driver-changes` (`FleetChangeReviews.tsx`):** Antrean `PLATFORM_REVIEW` penggantian driver dengan badge pemicu risiko, SLA countdown, perbandingan riwayat driver lama vs baru, dan tombol Approve/Reject.
4. **`/fleet/policies` (`FleetPolicies.tsx`):** Konfigurasi `fleet_target_policies` (per `service_class` & `courier_zones`, effective date, versioning) dan `fleet_monetization_contracts` vendor.
5. **`/fleet/reconciliation` (`FleetReconciliation.tsx`):** Rekonsiliasi `fleet_trip_snapshots` vs `ledger_journals` vs `fleet_allocation_records`, form manual adjustment (wajib `Idempotency-Key` & alasan), dan trigger reversal.

### 6.3 `android-app/` (`com.tembus.courier`) & Customer App Impact
- **`android-app/` (Kotlin Jetpack Compose):**
  1. **Assignment Consent Screen (FCM Deep Link):** Tampilkan nama vendor, foto/model kendaraan, plat nomor, target setoran harian, ringkasan kontrak. Tombol **Setujui** / **Tolak** (dengan confirmation dialog).
  2. **Home Screen Fleet Banner:** Saat ter-assign, tampilkan chip `Fleet: FLT-xxx · B 1234 XYZ` + progress bar `Setoran Hari Ini: Rp180.000 / Rp300.000`. Jika Go-Online diblokir karena dokumen expired / maintenance, tampilkan banner error actionable.
  3. **Fleet Earnings & Obligation Screen:** Breakdown transparan: `Total Ongkos`, `Hak Driver`, `Tip (100% Driver)`, `Pickup Fee`, `Masuk Target Setoran`, `Shortfall Hari Ini` + catatan bahwa shortfall tidak berpindah antar-driver.
  4. **Driver Change Acknowledgment:** Layar persetujuan/keberatan saat vendor mengajukan penggantian.
- **Customer App (`frontend/` & `android-app-customer/`):**
  - Verifikasi E2E bahwa saat order `ride_hailing` ter-match ke driver Fleet, kartu informasi driver menampilkan **plat nomor, merek, dan model `fleet_vehicles`** yang sinkron dari `courier_vehicles.is_primary = TRUE`.

---

## 7. Complete Task Breakdown & Execution Playbook (22 Tasks)

Semua task wajib memenuhi `AGENTS.md` (inspeksi kode aktual, migration-first, tanpa placeholder, `make test`, `make lint`, dan Reality Gates `REALITY-2026-003` & `REALITY-2026-011`).

### Phase 1: Database & Identity Foundation
- **`FLT-2026-001` — Goose Migrations Fleet Schema** (`database/migrations/20261205000001..000003_*.sql`)
  - *Verifikasi:* `run_all_migrations.sh` Up & Down + SQL test exclusion constraint overlap & immutability `fleet_trip_snapshots`.
- **`FLT-2026-002` — Vendor Onboarding, RBAC & Tenant Isolation** (`auth-service` + `api-gateway` `routeAuthMatrix.ts`)
  - *Verifikasi:* Test isolation antar-vendor (IDOR blocked 403), `vendor_fleet_manager` ditolak pada endpoint Finance.

### Phase 2: Fleet Core, Vehicles, Drivers & Assignments (`order-service`)
- **`FLT-2026-003` — Vehicle Registration, Documents & `ride_vehicle_catalog` Integration** (`order-service`)
  - *Verifikasi:* Test plat nomor unik normalized, `service_class` otomatis dari `ride_service_class_rules`, blokir aktivasi jika dokumen belum `VERIFIED`.
- **`FLT-2026-004` — Fleet Unit Lifecycle & Operational Guard** (`order-service`)
  - *Verifikasi:* State transition `DRAFT -> ACTIVE -> INACTIVE/SUSPENDED`, cegah hard-delete unit bertransaksi.
- **`FLT-2026-005` — Driver Registration Jalur A & Jalur B** (`auth-service` + `order-service`)
  - *Verifikasi:* Test kedua jalur, duplikasi phone/email ditolak `409`, akun `NEW_ACCOUNT` tidak otomatis `ELIGIBLE` sebelum KYC lulus.
- **`FLT-2026-006` — Driver Assignment, `courier_vehicles` Dispatch Bridge & Go-Online Guard** (`order-service`)
  - *Verifikasi:* Concurrency test 2 assignment simultan pada 1 Fleet Unit (1 sukses, 1 `409`), verifikasi Go-Online terblokir saat dokumen expired/unit suspended, verifikasi `orders` mengunci snapshot Fleet.
- **`FLT-2026-007` — Driver Replacement Flow & Rule Engine (`AUTO` vs `PLATFORM_REVIEW`)** (`order-service`)
  - *Verifikasi:* Test `AUTO`, `PLATFORM_REVIEW`, blokir saat trip aktif (`409`), dan histori assignment & shortfall lama tetap terpisah.
- **`FLT-2026-008` — Maintenance Records & Operational Downtime Sync** (`order-service`)
  - *Verifikasi:* Unit test `IN_PROGRESS` + `downtime_required=true` otomatis set Fleet Unit `INACTIVE`.

### Phase 3: Ride Ingestion, Double-Entry Ledger & Monetization (`payment-service`)
- **`FLT-2026-009` — `ride.trip.completed` Outbox Publisher (`order-service`) & Idempotent Snapshot Consumer (`payment-service`)**
  - *Verifikasi:* Duplicate event idempotent, trip `CANCELED` / `PENDING` payment tidak dialokasikan.
- **`FLT-2026-010` — Financial Allocation Engine (Cash & Non-Cash) + Double-Entry Ledger** (`payment-service`)
  - *Verifikasi:* `SUM(debit_idr) == SUM(credit_idr)`, pemisahan `pickup_fee` & `tip`, test Cash deduction & Non-Cash credit, test Refund reversal.
- **`FLT-2026-011` — Target Policies, Daily Obligations & Carry-Forward Engine** (`payment-service`)
  - *Verifikasi:* Hitung `shortfall` & `surplus`, cut-off timezone vendor, perubahan target tidak mengubah histori lama.
- **`FLT-2026-012` — Monetization Contracts (Anti-Stacking), Subscription Billing & Vendor Payouts** (`payment-service`)
  - *Verifikasi:* Exclusion constraint anti-stacking, kalkulasi invoice per unit aktif, vendor bank verification & settlement dispatch.
- **`FLT-2026-013` — Background Workers (Doc Expiry, Invite Expiry, Reconciliation)** (`order-service` & `payment-service`)
  - *Verifikasi:* Dokumen expired otomatis suspensi unit, undangan expired tertutup, rekonsiliasi harian mendeteksi mismatch = 0.

### Phase 4: Admin BFF, Reporting & Shared Contracts
- **`FLT-2026-014` — Admin Fleet Endpoints, Reports BFF (`admin-service`) & `packages/api-contracts` DTO**
  - *Verifikasi:* Supertest + validasi OpenAPI schema + `packages/api-contracts` build clean.

### Phase 5: Frontend Web & Android Mobile (End-to-End UI/UX)
- **`FLT-2026-015` — Scaffold `fleet-web/` Vendor Portal** (`fleet-web/`)
  - *Verifikasi:* `npm run build` & `npm run lint` pass, switcher multi-vendor & `ErrorBoundary` bekerja.
- **`FLT-2026-016` — `fleet-web/` Vehicles, Documents & Fleet Units UI**
  - *Verifikasi:* Playwright E2E buat kendaraan → upload dokumen → aktivasi unit.
- **`FLT-2026-017` — `fleet-web/` Drivers, Assignments & Driver Replacement Wizard UI**
  - *Verifikasi:* Playwright E2E Jalur A, Jalur B, dan Wizard Ganti Driver.
- **`FLT-2026-018` — `fleet-web/` Obligations, Monetization, Invoices, Settlements, Maintenance & Reports UI**
  - *Verifikasi:* Playwright E2E + zero console errors + responsive check.
- **`FLT-2026-019` — `admin-dashboard/` Fleet Ops & Finance Pages** (`admin-dashboard/src/pages/fleet/*`)
  - *Verifikasi:* Playwright E2E approve vendor → verify dokumen → approve driver change → cek audit log.
- **`FLT-2026-020` — `android-app/` Driver Fleet Screens & Customer App Vehicle Display Verification**
  - *Verifikasi:* `./gradlew testDebugUnitTest` + emulator smoke test + verifikasi Customer App menampilkan plat Fleet Unit.

### Phase 6: Security, Observability & Release Sign-Off
- **`FLT-2026-021` — Security & Tenant Isolation Penetration Suite** (`tests/contract/`, `tests/e2e/fleet/`)
  - *Verifikasi:* Seluruh skenario IDOR, privilege escalation, mantan driver, dan snapshot immutability pass 100%.
- **`FLT-2026-022` — Full E2E Smoke, Grafana Metrics & Reality Gates Sign-Off** (`docs/task-evidence/FLT-2026-*.md`)
  - *Verifikasi:* `make test`, `make lint`, E2E end-to-end hijau, `REALITY-2026-003 = PASS`, `REALITY-2026-011 = PASS`.

