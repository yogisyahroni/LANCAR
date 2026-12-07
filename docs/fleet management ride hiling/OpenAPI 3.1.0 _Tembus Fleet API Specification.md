# **OpenAPI 3.1.0 — Tembus Fleet API Specification** 

Dokumen ini menjadi kontrak API bersama untuk **Frontend Web, Mobile, Backend Go, dan QA** . Jadi bukan sekadar daftar endpoint: setiap operasi akan memiliki method, path, authorization, parameter, request body, response, error, serta schema yang konsisten. 

Ada beberapa prinsip yang harus dijaga: 

1. **Fleet tidak mengambil alih domain Ride.** Tarif, dispatch, lifecycle perjalanan, dan rincian pembayaran tetap bersumber dari Ride. 

2. **Identity tetap menjadi sumber identitas pengguna dan driver.** Fleet hanya mengelola relasi operasional vendor, kendaraan, Fleet Unit, dan penugasan. 

3. **Semua nominal menggunakan integer Rupiah** , bukan floating point. 

4. **Semua operasi yang dapat menciptakan transaksi atau mengubah status penting harus idempotent dan dapat diaudit.** 

5. **Data historis perjalanan dan alokasi keuangan tidak boleh berubah** hanya karena driver atau kendaraan mengalami pergantian penugasan. 

6. **Tenant isolation wajib diterapkan** pada seluruh endpoint yang mengakses data vendor. 

Dokumen berikut merupakan kontrak baseline yang bisa dijadikan sumber pembuatan file openapi.yaml. Integrasi final tetap perlu dicocokkan dengan schema Identity, Ride, Payment, dan Financial Ledger yang benar-benar ada di backend Project Tembus. 

# **1. Konvensi API** 

|**Item**|**Kontrak**|
|---|---|
|OpenAPI|3.1.0|
|API version|v1|
|Base path|/api/v1/fleet|
|Format|JSON (application/json)|
|ID|UUID|
|Waktu|RFC 3339, UTC|
|Zona tanggal operasional|Berdasarkan timezone region/vendor|
|Nominal|Integer IDR|
|Persentase|Basis points (2000 = 20%)|
|Pagination|Cursor-based|
|Authentication|Bearer JWT|
|Tenant context|Dari authenticated principal, bukan dari body request|



# **Header standar** 

**Header Wajib Kegunaan** Authorization Ya Bearer access token Content-Type Untuk request body application/json X-Request-ID Disarankan Korelasi request Idempotency-Key Untuk operasi mutasi tertentu Mencegah transaksi ganda If-Match Opsional Optimistic concurrency control 

# **Format response sukses** 

{ "data": { "id": "01936b4e-8c20-7f12-8b20-123456789abc" }, "meta": { "request_id": "req_01JEXAMPLE", "timestamp": "2026-12-03T14:00:00Z" } } **Format response error** 

{ "error": { "code": "FLEET_ASSIGNMENT_CONFLICT", "message": "Fleet Unit already has an active driver assignment", "details": [ { "field": "fleet_unit_id", "reason": "active_assignment_exists" } ] }, "meta": { "request_id": "req_01JEXAMPLE", 

"timestamp": "2026-12-03T14:00:00Z" 

} 

} 

# **2. Daftar endpoint** 

Semua path di bawah menggunakan prefix /api/v1/fleet. 

|**Modul**|**Method dan endpoint**|**Fungsi**|
|---|---|---|
|Vendor|POST /vendors|Membuat vendor|
|Vendor|GET /vendors|Daftar vendor|
|Vendor|GET /vendors/{vendorId}|Detail vendor|
|Vendor|PATCH /vendors/{vendorId}|Update vendor|
|Vendor|PATCH /vendors/{vendorId}/status|Ubah status vendor|
|Membership|GET /vendors/{vendorId}/members|Daftar anggota|
|Membership|POST /vendors/{vendorId}/members|Tambah anggota|
|Membership|PATCH /vendors/{vendorId}/members/{memberId}|Ubah role/status anggota|
|Membership|DELETE /vendors/{vendorId}/members/{memberId}|Nonaktifkan anggota|
|Vehicle|POST /vehicles|Membuat kendaraan|
|Vehicle|GET /vehicles|Daftar kendaraan|
|Vehicle|GET /vehicles/{vehicleId}|Detail kendaraan|
|Vehicle|PATCH /vehicles/{vehicleId}|Update kendaraan|
|Vehicle|PATCH /vehicles/{vehicleId}/status|Ubah status kendaraan|
|Document|POST /vehicles/{vehicleId}/documents|Tambah dokumen|
|Document|GET /vehicles/{vehicleId}/documents|Daftar dokumen|
|Document|GET /documents/{documentId}|Detail dokumen|
|Document|PATCH /documents/{documentId}|Update metadata dokumen|
|Document|POST /documents/{documentId}/review|Review dokumen|
|Fleet Unit|POST /fleet-units|Membuat Fleet Unit|
|Fleet Unit|GET /fleet-units|Daftar Fleet Unit|
|Fleet Unit|GET /fleet-units/{fleetUnitId}|Detail Fleet Unit|
|Fleet Unit|PATCH /fleet-units/{fleetUnitId}|Update Fleet Unit|



Driver GET /drivers Daftar driver Driver GET /drivers/{driverId} Detail driver Registration POST /driver-registrations Registrasi/invitasi driver baru Registration GET /driver-registrations Daftar permohonan registrasi Registration GET /driver-registrations/{requestId} Detail permohonan Registration POST /driver-registrations/{requestId}/review Review registrasi Assignment POST /assignments Membuat penugasan Assignment GET /assignments Daftar penugasan Assignment GET /assignments/{assignmentId} Detail penugasan Assignment POST /assignments/{assignmentId}/end Mengakhiri penugasan Driver Change POST /driver-changes Mengajukan pergantian driver Driver Change GET /driver-changes Daftar pergantian driver Driver Change GET /driver-changes/{requestId} Detail pergantian Driver Change POST /driver-changes/{requestId}/review Review pergantian Target Policy POST /target-policies Membuat kebijakan target Target Policy GET /target-policies Daftar kebijakan target Target Policy GET /target-policies/{policyId} Detail kebijakan Target Policy PATCH /target-policies/{policyId} Update kebijakan Obligation GET /daily-obligations Daftar kewajiban harian Obligation GET /daily-obligations/{obligationId} Detail kewajiban Obligation POST /daily-obligations/{obligationId}/adjustments Penyesuaian kewajiban Monetization GET /monetization-contracts Daftar kontrak monetisasi Monetization POST /monetization-contracts Membuat kontrak Monetization GET /monetization-contracts/{contractId} Detail kontrak Monetization PATCH /monetization-contracts/{contractId} Update kontrak Trip Snapshot GET /trip-snapshots Daftar snapshot perjalanan Trip Snapshot GET /trip-snapshots/{snapshotId} Detail snapshot Allocation GET /allocations Daftar alokasi Allocation GET /allocations/{allocationId} Detail alokasi 

|Allocation|POST /allocations/{allocationId}/reconcile|Rekonsiliasi alokasi|
|---|---|---|
|Subscription|GET /subscription-invoices|Daftar invoice|
|Subscription|GET /subscription-invoices/{invoiceId}|Detail invoice|
|Subscription|POST /subscription-invoices/{invoiceId}/retry-payme|int Retry pembayaran|
|Maintenance|POST /maintenance-records|Membuat catatan perawatan|
|Maintenance|GET /maintenance-records|Daftar perawatan|
|Maintenance|GET /maintenance-records/{recordId}|Detail perawatan|
|Maintenance|PATCH /maintenance-records/{recordId}|Update perawatan|
|Maintenance|POST /maintenance-records/{recordId}/complete|Menyelesaikan perawatan|
|Reporting|GET /reports/overview|Ringkasan operasional|
|Reporting|GET /reports/fleet-performance|Performa armada|
|Reporting|GET /reports/driver-performance|Performa driver|
|Reporting|GET /reports/financial-summary|Ringkasan keuangan|
|Reporting|GET /reports/daily-obligations|Laporan kewajiban harian|



# **3. OpenAPI 3.1 specification** 

Berikut struktur spesifikasi inti. Komponen schema digunakan ulang agar implementasi frontend, mobile, backend, dan QA tidak membuat definisi DTO sendiri-sendiri. 

openapi: 3.1.0 

info: 

title: Project Tembus Fleet API version: 1.0.0 

summary: API contract for Tembus Fleet Management description: | Fleet management API for vendors, fleet units, vehicles, drivers, assignments, targets, monetization, obligations, trip snapshots, financial allocations, subscriptions, maintenance, and reporting. 

Ride remains the source of truth for trip lifecycle, dispatch, 

pricing, and payment breakdown. 

contact: 

name: Tembus Engineering email: engineering@tembus.example 

servers: 

- url: https://api.tembus.example/api/v1/fleet description: Production placeholder - url: https://staging-api.tembus.example/api/v1/fleet description: Staging placeholder - url: http://localhost:8080/api/v1/fleet description: Local development 

tags: 

- name: Vendors - name: Membership - name: Vehicles - name: Documents - name: Fleet Units - name: Drivers - name: Driver Registration - name: Assignments - name: Driver Changes - name: Target Policies - name: Daily Obligations - name: Monetization - name: Trip Snapshots - name: Allocations - name: Subscription Billing - name: Maintenance - name: Reports 

security: - bearerAuth: [] 

paths: 

/vendors: get: tags: [Vendors] operationId: listVendors summary: List vendors parameters: - $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: status in: query schema: $ref: '#/components/schemas/VendorStatus' - name: search in: query schema: type: string responses: '200': description: Vendor list content: application/json: schema: $ref: '#/components/schemas/VendorListResponse' '401': $ref: '#/components/responses/Unauthorized' 

'403': 

$ref: '#/components/responses/Forbidden' post: tags: [Vendors] operationId: createVendor summary: Create vendor security: - bearerAuth: [] parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateVendorRequest' responses: '201': description: Vendor created content: application/json: schema: $ref: '#/components/schemas/VendorResponse' '400': $ref: '#/components/responses/ValidationError' '409': $ref: '#/components/responses/Conflict' 

/vendors/{vendorId}: parameters: - $ref: '#/components/parameters/VendorId' 

get: tags: [Vendors] operationId: getVendor summary: Get vendor details responses: '200': description: Vendor details content: application/json: schema: $ref: '#/components/schemas/VendorResponse' '404': $ref: '#/components/responses/NotFound' patch: tags: [Vendors] operationId: updateVendor summary: Update vendor parameters: 

- $ref: '#/components/parameters/IfMatch' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/UpdateVendorRequest' responses: '200': description: Vendor updated content: application/json: schema: 

$ref: '#/components/schemas/VendorResponse' '409': $ref: '#/components/responses/Conflict' 

/vendors/{vendorId}/status: parameters: - $ref: '#/components/parameters/VendorId' patch: tags: [Vendors] operationId: updateVendorStatus summary: Change vendor status requestBody: required: true content: application/json: schema: type: object required: [status, reason] properties: status: $ref: '#/components/schemas/VendorStatus' reason: type: string minLength: 3 maxLength: 500 responses: '200': description: Status updated content: application/json: schema: 

$ref: '#/components/schemas/VendorResponse' '409': $ref: '#/components/responses/Conflict' 

/vendors/{vendorId}/members: parameters: - $ref: '#/components/parameters/VendorId' get: tags: [Membership] operationId: listVendorMembers summary: List vendor members responses: '200': description: Members content: application/json: schema: $ref: '#/components/schemas/MemberListResponse' post: tags: [Membership] operationId: addVendorMember summary: Add vendor member parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/AddMemberRequest' responses: 

'201': description: Member added content: application/json: schema: $ref: '#/components/schemas/MemberResponse' '409': $ref: '#/components/responses/Conflict' 

/vendors/{vendorId}/members/{memberId}: 

parameters: 

- $ref: '#/components/parameters/VendorId' 

- name: memberId in: path required: true schema: $ref: '#/components/schemas/UUID' patch: tags: [Membership] operationId: updateVendorMember summary: Update member role or status requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/UpdateMemberRequest' responses: '200': description: Member updated content: 

application/json: schema: 

$ref: '#/components/schemas/MemberResponse' delete: tags: [Membership] operationId: deactivateVendorMember summary: Deactivate vendor member responses: '204': description: Member deactivated /vehicles: get: tags: [Vehicles] operationId: listVehicles summary: List vehicles parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: category_id in: query schema: $ref: '#/components/schemas/UUID' - name: status in: query schema: $ref: '#/components/schemas/VehicleStatus' - name: ownership_type in: query schema: $ref: '#/components/schemas/OwnershipType' 

- name: search in: query schema: type: string responses: '200': description: Vehicle list content: application/json: schema: $ref: '#/components/schemas/VehicleListResponse' post: tags: [Vehicles] operationId: createVehicle summary: Register vehicle parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateVehicleRequest' responses: '201': description: Vehicle created content: application/json: schema: $ref: '#/components/schemas/VehicleResponse' '400': 

$ref: '#/components/responses/ValidationError' '409': 

$ref: '#/components/responses/Conflict' 

/vehicles/{vehicleId}: parameters: - $ref: '#/components/parameters/VehicleId' get: tags: [Vehicles] operationId: getVehicle summary: Get vehicle responses: '200': description: Vehicle content: application/json: schema: $ref: '#/components/schemas/VehicleResponse' '404': $ref: '#/components/responses/NotFound' patch: tags: [Vehicles] operationId: updateVehicle summary: Update vehicle information parameters: - $ref: '#/components/parameters/IfMatch' requestBody: required: true content: application/json: schema: 

$ref: '#/components/schemas/UpdateVehicleRequest' 

responses: 

'200': description: Vehicle updated content: application/json: schema: $ref: '#/components/schemas/VehicleResponse' '409': $ref: '#/components/responses/Conflict' 

/vehicles/{vehicleId}/status: 

parameters: 

- $ref: '#/components/parameters/VehicleId' patch: tags: [Vehicles] operationId: updateVehicleStatus summary: Change vehicle status requestBody: required: true content: application/json: schema: type: object required: [status, reason] properties: status: $ref: '#/components/schemas/VehicleStatus' reason: type: string responses: 

'200': description: Status updated content: application/json: schema: $ref: '#/components/schemas/VehicleResponse' '409': $ref: '#/components/responses/Conflict' 

/vehicles/{vehicleId}/documents: parameters: - $ref: '#/components/parameters/VehicleId' get: tags: [Documents] operationId: listVehicleDocuments summary: List vehicle documents responses: '200': description: Documents content: application/json: schema: $ref: '#/components/schemas/DocumentListResponse' post: tags: [Documents] operationId: createVehicleDocument summary: Register vehicle document metadata requestBody: required: true content: application/json: 

schema: 

$ref: '#/components/schemas/CreateDocumentRequest' responses: '201': description: Document registered content: application/json: schema: $ref: '#/components/schemas/DocumentResponse' 

/documents/{documentId}: parameters: - name: documentId in: path required: true schema: $ref: '#/components/schemas/UUID' get: tags: [Documents] operationId: getDocument summary: Get document details responses: '200': description: Document content: application/json: schema: $ref: '#/components/schemas/DocumentResponse' patch: tags: [Documents] operationId: updateDocument 

summary: Update document metadata requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/UpdateDocumentRequest' responses: '200': description: Document updated content: application/json: schema: $ref: '#/components/schemas/DocumentResponse' 

/documents/{documentId}/review: parameters: - name: documentId in: path required: true schema: $ref: '#/components/schemas/UUID' post: tags: [Documents] operationId: reviewDocument summary: Approve or reject document requestBody: required: true content: application/json: schema: 

type: object required: [decision] properties: decision: type: string enum: [APPROVED, REJECTED, REQUIRES_CORRECTION] notes: type: string maxLength: 1000 responses: '200': description: Review completed content: application/json: schema: $ref: '#/components/schemas/DocumentResponse' '409': $ref: '#/components/responses/Conflict' 

/fleet-units: get: tags: [Fleet Units] operationId: listFleetUnits summary: List Fleet Units parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: vehicle_type in: query schema: type: string 

enum: [MOTOR, CAR] - name: status in: query schema: $ref: '#/components/schemas/FleetUnitStatus' responses: '200': description: Fleet Unit list content: application/json: schema: $ref: '#/components/schemas/FleetUnitListResponse' post: tags: [Fleet Units] operationId: createFleetUnit summary: Create Fleet Unit from registered vehicle parameters: 

- $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: type: object required: [vehicle_id] properties: vehicle_id: $ref: '#/components/schemas/UUID' operational_code: type: string maxLength: 50 

notes: type: string responses: '201': description: Fleet Unit created content: application/json: schema: $ref: '#/components/schemas/FleetUnitResponse' '409': $ref: '#/components/responses/Conflict' /fleet-units/{fleetUnitId}: parameters: - $ref: '#/components/parameters/FleetUnitId' get: tags: [Fleet Units] operationId: getFleetUnit summary: Get Fleet Unit responses: '200': description: Fleet Unit content: application/json: schema: $ref: '#/components/schemas/FleetUnitResponse' patch: tags: [Fleet Units] operationId: updateFleetUnit summary: Update Fleet Unit metadata requestBody: 

required: true content: application/json: schema: type: object properties: operational_code: type: string notes: type: string responses: '200': description: Fleet Unit updated content: application/json: schema: $ref: '#/components/schemas/FleetUnitResponse' 

/drivers: get: tags: [Drivers] operationId: listDrivers summary: Search eligible drivers parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: verification_status in: query schema: type: string enum: [PENDING, VERIFIED, REJECTED] 

- name: availability in: query schema: type: string enum: [AVAILABLE, ASSIGNED, UNAVAILABLE] - name: search in: query schema: type: string responses: '200': description: Drivers content: application/json: schema: $ref: '#/components/schemas/DriverListResponse' 

/drivers/{driverId}: 

parameters: - $ref: '#/components/parameters/DriverId' get: tags: [Drivers] operationId: getDriver summary: Get driver profile and Fleet eligibility responses: '200': description: Driver content: application/json: schema: 

$ref: '#/components/schemas/DriverResponse' 

/driver-registrations: get: tags: [Driver Registration] operationId: listDriverRegistrations summary: List registration requests parameters: - $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: status in: query schema: $ref: '#/components/schemas/RegistrationStatus' responses: '200': description: Registration requests content: application/json: schema: $ref: '#/components/schemas/RegistrationListResponse' post: tags: [Driver Registration] operationId: createDriverRegistration summary: Invite or register a new driver parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: 

$ref: '#/components/schemas/CreateDriverRegistrationRequest' 

responses: 

'201': description: Registration request created content: application/json: schema: $ref: '#/components/schemas/RegistrationResponse' '409': $ref: '#/components/responses/Conflict' 

/driver-registrations/{requestId}: parameters: - $ref: '#/components/parameters/RequestId' get: tags: [Driver Registration] operationId: getDriverRegistration summary: Get registration request responses: '200': description: Registration request content: application/json: schema: $ref: '#/components/schemas/RegistrationResponse' 

/driver-registrations/{requestId}/review: parameters: - $ref: '#/components/parameters/RequestId' post: tags: [Driver Registration] 

operationId: reviewDriverRegistration summary: Review driver registration requestBody: required: true content: application/json: schema: type: object required: [decision] properties: decision: type: string enum: [APPROVE, REJECT, REQUEST_CORRECTION] notes: type: string responses: '200': description: Registration reviewed content: application/json: schema: $ref: '#/components/schemas/RegistrationResponse' /assignments: get: tags: [Assignments] operationId: listAssignments summary: List driver assignments parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' 

- name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' - name: driver_id in: query schema: $ref: '#/components/schemas/UUID' - name: status in: query schema: $ref: '#/components/schemas/AssignmentStatus' responses: '200': description: Assignments content: application/json: schema: $ref: '#/components/schemas/AssignmentListResponse' post: tags: [Assignments] operationId: createAssignment summary: Assign driver to Fleet Unit description: | Assignment must validate driver eligibility, Fleet Unit status, vendor ownership, document validity, and overlapping assignments. The operation must be atomic. parameters: 

- $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true 

content: application/json: schema: $ref: '#/components/schemas/CreateAssignmentRequest' responses: '201': description: Assignment created content: application/json: schema: $ref: '#/components/schemas/AssignmentResponse' '409': $ref: '#/components/responses/Conflict' 

/assignments/{assignmentId}: parameters: - $ref: '#/components/parameters/AssignmentId' get: tags: [Assignments] operationId: getAssignment summary: Get assignment details responses: '200': description: Assignment content: application/json: schema: $ref: '#/components/schemas/AssignmentResponse' 

/assignments/{assignmentId}/end: parameters: 

- $ref: '#/components/parameters/AssignmentId' post: tags: [Assignments] operationId: endAssignment summary: End driver assignment parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: type: object required: [effective_at, reason] properties: effective_at: type: string format: date-time reason: type: string maxLength: 500 responses: '200': description: Assignment ended content: application/json: schema: $ref: '#/components/schemas/AssignmentResponse' '409': $ref: '#/components/responses/Conflict' 

/driver-changes: get: tags: [Driver Changes] operationId: listDriverChanges summary: List driver change requests parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: status in: query schema: $ref: '#/components/schemas/DriverChangeStatus' responses: '200': description: Driver change requests content: application/json: schema: $ref: '#/components/schemas/DriverChangeListResponse' post: tags: [Driver Changes] operationId: createDriverChange summary: Request replacement of assigned driver parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateDriverChangeRequest' 

responses: '201': description: Driver change request created content: application/json: schema: $ref: '#/components/schemas/DriverChangeResponse' '409': $ref: '#/components/responses/Conflict' 

/driver-changes/{requestId}: parameters: - $ref: '#/components/parameters/RequestId' get: tags: [Driver Changes] operationId: getDriverChange summary: Get driver change request responses: '200': description: Driver change content: application/json: schema: $ref: '#/components/schemas/DriverChangeResponse' 

/driver-changes/{requestId}/review: parameters: - $ref: '#/components/parameters/RequestId' post: tags: [Driver Changes] operationId: reviewDriverChange 

summary: Review driver change request requestBody: required: true content: application/json: schema: type: object required: [decision] properties: decision: type: string enum: [APPROVE, REJECT, REQUEST_PLATFORM_REVIEW] notes: type: string responses: '200': description: Driver change reviewed content: application/json: schema: $ref: '#/components/schemas/DriverChangeResponse' /target-policies: get: tags: [Target Policies] operationId: listTargetPolicies summary: List daily target policies parameters: - name: vehicle_category_id in: query schema: 

$ref: '#/components/schemas/UUID' - name: region_id in: query schema: $ref: '#/components/schemas/UUID' - name: effective_at in: query schema: type: string format: date-time responses: '200': description: Target policies content: application/json: schema: $ref: '#/components/schemas/TargetPolicyListResponse' post: tags: [Target Policies] operationId: createTargetPolicy summary: Create versioned target policy parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateTargetPolicyRequest' responses: '201': 

description: Target policy created 

content: application/json: schema: 

$ref: '#/components/schemas/TargetPolicyResponse' '409': $ref: '#/components/responses/Conflict' 

/target-policies/{policyId}: parameters: - $ref: '#/components/parameters/PolicyId' get: tags: [Target Policies] operationId: getTargetPolicy summary: Get target policy responses: '200': description: Target policy content: application/json: schema: $ref: '#/components/schemas/TargetPolicyResponse' patch: tags: [Target Policies] operationId: updateTargetPolicy summary: Update target policy metadata or future-effective version requestBody: required: true content: application/json: schema: 

$ref: '#/components/schemas/UpdateTargetPolicyRequest' 

responses: 

'200': description: Target policy updated content: application/json: schema: 

$ref: '#/components/schemas/TargetPolicyResponse' 

/daily-obligations: get: tags: [Daily Obligations] operationId: listDailyObligations summary: List daily vehicle obligations parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: date_from in: query schema: type: string format: date - name: date_to in: query schema: type: string format: date - name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' 

- name: status in: query schema: $ref: '#/components/schemas/ObligationStatus' responses: '200': description: Daily obligations content: application/json: schema: $ref: '#/components/schemas/ObligationListResponse' 

/daily-obligations/{obligationId}: parameters: - $ref: '#/components/parameters/ObligationId' get: tags: [Daily Obligations] operationId: getDailyObligation summary: Get daily obligation detail responses: '200': description: Obligation content: application/json: schema: $ref: '#/components/schemas/ObligationResponse' 

/daily-obligations/{obligationId}/adjustments: parameters: - $ref: '#/components/parameters/ObligationId' post: 

tags: [Daily Obligations] operationId: createObligationAdjustment summary: Create auditable obligation adjustment parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: type: object required: [amount, adjustment_type, reason] properties: amount: $ref: '#/components/schemas/Money' adjustment_type: type: string enum: [CREDIT, DEBIT, WAIVER, CORRECTION] reason: type: string minLength: 3 maxLength: 1000 reference: type: string responses: '201': description: Adjustment created content: application/json: schema: $ref: '#/components/schemas/ObligationAdjustmentResponse' 

'409': 

$ref: '#/components/responses/Conflict' /monetization-contracts: get: tags: [Monetization] operationId: listMonetizationContracts summary: List vendor monetization contracts parameters: - name: vendor_id in: query schema: $ref: '#/components/schemas/UUID' - name: status in: query schema: type: string enum: [DRAFT, SCHEDULED, ACTIVE, EXPIRED, TERMINATED] responses: '200': description: Contracts content: application/json: schema: $ref: '#/components/schemas/MonetizationContractListResponse' post: tags: [Monetization] operationId: createMonetizationContract summary: Create vendor monetization contract parameters: 

- $ref: '#/components/parameters/IdempotencyKey' 

requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateMonetizationContractRequest' responses: '201': description: Contract created content: application/json: schema: $ref: '#/components/schemas/MonetizationContractResponse' '409': $ref: '#/components/responses/Conflict' 

/monetization-contracts/{contractId}: parameters: - $ref: '#/components/parameters/ContractId' get: tags: [Monetization] operationId: getMonetizationContract summary: Get monetization contract responses: '200': description: Contract content: application/json: schema: $ref: '#/components/schemas/MonetizationContractResponse' patch: 

tags: [Monetization] operationId: updateMonetizationContract summary: Update draft or future-effective contract requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/UpdateMonetizationContractRequest' responses: '200': description: Contract updated content: application/json: schema: $ref: '#/components/schemas/MonetizationContractResponse' '409': $ref: '#/components/responses/Conflict' 

/trip-snapshots: get: tags: [Trip Snapshots] operationId: listTripSnapshots summary: List immutable Fleet trip snapshots parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: trip_id in: query schema: $ref: '#/components/schemas/UUID' 

- name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' - name: driver_id in: query schema: $ref: '#/components/schemas/UUID' - name: date_from in: query schema: type: string format: date-time - name: date_to in: query schema: type: string format: date-time responses: '200': description: Trip snapshots content: application/json: schema: $ref: '#/components/schemas/TripSnapshotListResponse' 

/trip-snapshots/{snapshotId}: parameters: - name: snapshotId in: path required: true 

schema: $ref: '#/components/schemas/UUID' get: tags: [Trip Snapshots] operationId: getTripSnapshot summary: Get immutable trip snapshot responses: '200': description: Trip snapshot content: application/json: schema: $ref: '#/components/schemas/TripSnapshotResponse' 

/allocations: get: tags: [Allocations] operationId: listAllocations summary: List financial allocations parameters: - $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: status in: query schema: $ref: '#/components/schemas/AllocationStatus' - name: vendor_id in: query schema: $ref: '#/components/schemas/UUID' - name: date_from 

in: query schema: type: string format: date-time - name: date_to in: query schema: type: string format: date-time responses: '200': description: Allocations content: application/json: schema: $ref: '#/components/schemas/AllocationListResponse' 

/allocations/{allocationId}: parameters: - $ref: '#/components/parameters/AllocationId' get: tags: [Allocations] operationId: getAllocation summary: Get allocation detail responses: '200': description: Allocation content: application/json: schema: 

$ref: '#/components/schemas/AllocationResponse' 

/allocations/{allocationId}/reconcile: 

parameters: 

- $ref: '#/components/parameters/AllocationId' post: tags: [Allocations] operationId: reconcileAllocation summary: Reconcile allocation against Financial Ledger parameters: 

- $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: type: object required: [reason] properties: reason: type: string maxLength: 1000 responses: '200': description: Reconciliation result content: application/json: schema: $ref: '#/components/schemas/AllocationResponse' '409': $ref: '#/components/responses/Conflict' '503': 

$ref: '#/components/responses/DependencyUnavailable' 

/subscription-invoices: get: tags: [Subscription Billing] operationId: listSubscriptionInvoices summary: List subscription invoices parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: vendor_id in: query schema: $ref: '#/components/schemas/UUID' - name: status in: query schema: $ref: '#/components/schemas/InvoiceStatus' 

responses: '200': description: Invoices content: application/json: schema: $ref: '#/components/schemas/InvoiceListResponse' 

/subscription-invoices/{invoiceId}: parameters: - name: invoiceId in: path required: true 

schema: $ref: '#/components/schemas/UUID' get: tags: [Subscription Billing] operationId: getSubscriptionInvoice summary: Get subscription invoice responses: '200': description: Invoice content: application/json: schema: $ref: '#/components/schemas/InvoiceResponse' 

/subscription-invoices/{invoiceId}/retry-payment: parameters: - name: invoiceId in: path required: true schema: $ref: '#/components/schemas/UUID' post: tags: [Subscription Billing] operationId: retrySubscriptionPayment summary: Retry subscription invoice payment parameters: 

- $ref: '#/components/parameters/IdempotencyKey' responses: '202': description: Payment retry accepted content: 

application/json: schema: 

$ref: '#/components/schemas/InvoiceResponse' '409': $ref: '#/components/responses/Conflict' '503': $ref: '#/components/responses/DependencyUnavailable' 

/maintenance-records: get: tags: [Maintenance] operationId: listMaintenanceRecords summary: List vehicle maintenance records parameters: 

- $ref: '#/components/parameters/Cursor' - $ref: '#/components/parameters/Limit' - name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' - name: status in: query schema: $ref: '#/components/schemas/MaintenanceStatus' 

responses: '200': description: Maintenance records content: application/json: schema: 

$ref: '#/components/schemas/MaintenanceListResponse' 

post: tags: [Maintenance] operationId: createMaintenanceRecord summary: Create maintenance record parameters: - $ref: '#/components/parameters/IdempotencyKey' requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/CreateMaintenanceRequest' responses: '201': description: Maintenance record created content: application/json: schema: $ref: '#/components/schemas/MaintenanceResponse' 

/maintenance-records/{recordId}: parameters: - name: recordId in: path required: true schema: $ref: '#/components/schemas/UUID' get: tags: [Maintenance] operationId: getMaintenanceRecord summary: Get maintenance record 

responses: '200': description: Maintenance record content: application/json: schema: $ref: '#/components/schemas/MaintenanceResponse' patch: tags: [Maintenance] operationId: updateMaintenanceRecord summary: Update maintenance record requestBody: required: true content: application/json: schema: $ref: '#/components/schemas/UpdateMaintenanceRequest' responses: '200': description: Maintenance record updated content: application/json: schema: $ref: '#/components/schemas/MaintenanceResponse' 

/maintenance-records/{recordId}/complete: parameters: - name: recordId in: path required: true schema: 

$ref: '#/components/schemas/UUID' post: tags: [Maintenance] operationId: completeMaintenanceRecord summary: Complete maintenance requestBody: required: true content: application/json: schema: type: object required: [completed_at] properties: completed_at: type: string format: date-time final_cost: $ref: '#/components/schemas/Money' notes: type: string responses: '200': description: Maintenance completed content: application/json: schema: $ref: '#/components/schemas/MaintenanceResponse' 

/reports/overview: get: tags: [Reports] 

operationId: getFleetOverview summary: Get Fleet operational overview parameters: 

- $ref: '#/components/parameters/DateFrom' - $ref: '#/components/parameters/DateTo' responses: '200': description: Overview content: application/json: schema: $ref: '#/components/schemas/OverviewReportResponse' 

/reports/fleet-performance: get: tags: [Reports] operationId: getFleetPerformanceReport summary: Get Fleet Unit performance parameters: 

- $ref: '#/components/parameters/DateFrom' - $ref: '#/components/parameters/DateTo' - name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' responses: '200': description: Fleet performance content: application/json: schema: 

$ref: '#/components/schemas/FleetPerformanceReportResponse' 

/reports/driver-performance: get: tags: [Reports] operationId: getDriverPerformanceReport summary: Get driver performance parameters: 

- $ref: '#/components/parameters/DateFrom' - $ref: '#/components/parameters/DateTo' - name: driver_id in: query schema: $ref: '#/components/schemas/UUID' responses: '200': description: Driver performance content: application/json: schema: $ref: '#/components/schemas/DriverPerformanceReportResponse' 

/reports/financial-summary: get: tags: [Reports] operationId: getFinancialSummaryReport summary: Get Fleet financial summary parameters: - $ref: '#/components/parameters/DateFrom' - $ref: '#/components/parameters/DateTo' responses: 

'200': description: Financial summary content: application/json: schema: 

$ref: '#/components/schemas/FinancialSummaryReportResponse' 

/reports/daily-obligations: get: tags: [Reports] operationId: getDailyObligationReport summary: Get daily obligation report parameters: - $ref: '#/components/parameters/DateFrom' - $ref: '#/components/parameters/DateTo' - name: fleet_unit_id in: query schema: $ref: '#/components/schemas/UUID' responses: '200': description: Daily obligation report content: application/json: schema: $ref: '#/components/schemas/ObligationReportResponse' 

components: 

securitySchemes: bearerAuth: 

type: http 

scheme: bearer bearerFormat: JWT 

parameters: 

Cursor: name: cursor in: query schema: type: string Limit: name: limit in: query schema: type: integer minimum: 1 maximum: 100 default: 20 IdempotencyKey: 

name: Idempotency-Key in: header required: true schema: type: string minLength: 8 maxLength: 128 IfMatch: name: If-Match in: header required: false schema: 

type: string VendorId: name: vendorId in: path required: true schema: $ref: '#/components/schemas/UUID' VehicleId: name: vehicleId in: path required: true schema: $ref: '#/components/schemas/UUID' FleetUnitId: name: fleetUnitId in: path required: true schema: $ref: '#/components/schemas/UUID' DriverId: name: driverId in: path required: true schema: $ref: '#/components/schemas/UUID' AssignmentId: name: assignmentId in: path required: true schema: $ref: '#/components/schemas/UUID' 

RequestId: name: requestId in: path required: true schema: $ref: '#/components/schemas/UUID' PolicyId: name: policyId in: path required: true schema: $ref: '#/components/schemas/UUID' ObligationId: name: obligationId in: path required: true schema: $ref: '#/components/schemas/UUID' ContractId: name: contractId in: path required: true schema: $ref: '#/components/schemas/UUID' AllocationId: name: allocationId in: path required: true schema: $ref: '#/components/schemas/UUID' DateFrom: 

name: date_from in: query schema: type: string format: date-time DateTo: name: date_to in: query schema: type: string format: date-time 

responses: 

Unauthorized: description: Authentication required 

content: application/json: schema: $ref: '#/components/schemas/ErrorResponse' Forbidden: 

description: Insufficient permission or tenant access content: application/json: schema: 

$ref: '#/components/schemas/ErrorResponse' 

NotFound: 

description: Resource not found 

content: 

application/json: schema: 

$ref: '#/components/schemas/ErrorResponse' 

ValidationError: 

description: Request validation failed 

content: 

application/json: 

schema: 

$ref: '#/components/schemas/ErrorResponse' Conflict: description: Business rule or concurrency conflict 

content: application/json: 

schema: 

$ref: '#/components/schemas/ErrorResponse' 

DependencyUnavailable: 

description: Dependent service unavailable 

content: 

application/json: 

schema: 

$ref: '#/components/schemas/ErrorResponse' 

schemas: 

UUID: 

type: string format: uuid 

Money: 

type: integer minimum: 0 description: Integer amount in IDR 

PercentageBPS: 

type: integer minimum: 0 maximum: 10000 description: Percentage in basis points; 2000 means 20 percent 

DateTime: type: string format: date-time Meta: type: object required: [request_id, timestamp] properties: request_id: type: string timestamp: $ref: '#/components/schemas/DateTime' next_cursor: type: [string, 'null'] has_more: type: boolean ErrorDetail: type: object required: [field, reason] properties: field: type: string reason: type: string message: 

type: string 

ErrorObject: type: object required: [code, message] properties: code: type: string message: type: string details: type: array items: $ref: '#/components/schemas/ErrorDetail' 

ErrorResponse: type: object required: [error, meta] properties: error: $ref: '#/components/schemas/ErrorObject' meta: $ref: '#/components/schemas/Meta' VendorStatus: type: string enum: [PENDING, ACTIVE, SUSPENDED, REJECTED, TERMINATED] VehicleStatus: type: string enum: [PENDING_VERIFICATION, ACTIVE, INACTIVE, MAINTENANCE, SUSPENDED] 

FleetUnitStatus: type: string enum: [ACTIVE, INACTIVE, MAINTENANCE, SUSPENDED] OwnershipType: type: string enum: [VENDOR_OWNED, FINANCED, LEASED] AssignmentStatus: type: string enum: [SCHEDULED, ACTIVE, ENDED, CANCELLED] RegistrationStatus: type: string enum: [PENDING, UNDER_REVIEW, APPROVED, REJECTED, CANCELLED] 

DriverChangeStatus: type: string enum: [PENDING, UNDER_REVIEW, APPROVED, REJECTED, COMPLETED, CANCELLED] ObligationStatus: type: string enum: [OPEN, PARTIALLY_FULFILLED, FULFILLED, SHORTFALL, WAIVED, UNDER_REVIEW] AllocationStatus: type: string enum: [PENDING, PROCESSING, POSTED, FAILED, RECONCILIATION_REQUIRED, REVERSED] 

InvoiceStatus: type: string 

enum: [DRAFT, ISSUED, PENDING_PAYMENT, PAID, OVERDUE, FAILED, VOID] 

MaintenanceStatus: type: string enum: [SCHEDULED, IN_PROGRESS, COMPLETED, CANCELLED] 

Vendor: type: object required: [id, name, status, created_at] properties: id: $ref: '#/components/schemas/UUID' name: type: string legal_name: type: [string, 'null'] business_registration_number: type: [string, 'null'] phone: type: [string, 'null'] email: type: [string, 'null'] format: email address: type: [string, 'null'] status: $ref: '#/components/schemas/VendorStatus' created_at: $ref: '#/components/schemas/DateTime' updated_at: $ref: '#/components/schemas/DateTime' 

CreateVendorRequest: 

type: object required: [name, phone] properties: name: type: string minLength: 2 maxLength: 200 legal_name: type: string phone: type: string email: type: string format: email address: type: string 

UpdateVendorRequest: type: object minProperties: 1 properties: name: type: string legal_name: type: string phone: type: string email: type: string 

format: email address: type: string VendorResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Vendor' meta: $ref: '#/components/schemas/Meta' 

VendorListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Vendor' meta: $ref: '#/components/schemas/Meta' Member: type: object required: [id, user_id, role, status] properties: id: $ref: '#/components/schemas/UUID' user_id: 

$ref: '#/components/schemas/UUID' display_name: type: [string, 'null'] role: type: string enum: [OWNER, FLEET_MANAGER, FINANCE_VIEWER, OPERATIONS_VIEWER] status: type: string enum: [INVITED, ACTIVE, INACTIVE] created_at: $ref: '#/components/schemas/DateTime' 

AddMemberRequest: type: object required: [user_id, role] properties: user_id: $ref: '#/components/schemas/UUID' role: type: string enum: [OWNER, FLEET_MANAGER, FINANCE_VIEWER, OPERATIONS_VIEWER] 

UpdateMemberRequest: type: object minProperties: 1 properties: role: type: string enum: [OWNER, FLEET_MANAGER, FINANCE_VIEWER, OPERATIONS_VIEWER] status: type: string 

enum: [ACTIVE, INACTIVE] 

MemberResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Member' meta: $ref: '#/components/schemas/Meta' 

MemberListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Member' meta: $ref: '#/components/schemas/Meta' 

Vehicle: type: object required: [id, category_id, plate_number, ownership_type, status] properties: id: $ref: '#/components/schemas/UUID' category_id: $ref: '#/components/schemas/UUID' category_code: 

type: string vehicle_type: type: string enum: [MOTOR, CAR] plate_number: type: string brand: type: string model: type: string manufacture_year: type: integer color: type: string ownership_type: $ref: '#/components/schemas/OwnershipType' status: $ref: '#/components/schemas/VehicleStatus' created_at: $ref: '#/components/schemas/DateTime' updated_at: $ref: '#/components/schemas/DateTime' 

CreateVehicleRequest: type: object required: - category_id - plate_number - brand - model 

- manufacture_year 

- ownership_type properties: category_id: $ref: '#/components/schemas/UUID' plate_number: type: string minLength: 3 maxLength: 20 brand: type: string model: type: string manufacture_year: type: integer minimum: 1980 color: type: string chassis_number: type: string engine_number: type: string ownership_type: $ref: '#/components/schemas/OwnershipType' ownership_evidence_reference: type: string description: Reference to uploaded ownership or financing evidence commercial_use_consent_reference: type: string description: Required when applicable for leased or financed vehicle 

UpdateVehicleRequest: 

type: object minProperties: 1 properties: category_id: $ref: '#/components/schemas/UUID' plate_number: type: string brand: type: string model: type: string color: type: string manufacture_year: type: integer VehicleResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Vehicle' meta: $ref: '#/components/schemas/Meta' 

VehicleListResponse: type: object required: [data, meta] properties: data: type: array 

items: $ref: '#/components/schemas/Vehicle' meta: $ref: '#/components/schemas/Meta' Document: type: object required: [id, document_type, file_reference, status] properties: id: $ref: '#/components/schemas/UUID' document_type: type: string enum: [STNK, BPKB, KIR, INSURANCE, OWNERSHIP_PROOF, COMMERCIAL_USE_CONSENT, OTHER] file_reference: type: string document_number: type: [string, 'null'] issued_at: type: [string, 'null'] format: date expires_at: type: [string, 'null'] format: date status: type: string enum: [PENDING_REVIEW, APPROVED, REJECTED, EXPIRED] review_notes: type: [string, 'null'] created_at: 

$ref: '#/components/schemas/DateTime' 

CreateDocumentRequest: 

type: object required: [document_type, file_reference] properties: document_type: type: string file_reference: type: string document_number: type: string issued_at: type: string format: date expires_at: type: string format: date 

UpdateDocumentRequest: 

type: object minProperties: 1 properties: file_reference: type: string document_number: type: string issued_at: type: string format: date expires_at: 

type: string format: date DocumentResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Document' meta: $ref: '#/components/schemas/Meta' 

DocumentListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Document' meta: $ref: '#/components/schemas/Meta' 

FleetUnit: type: object required: [id, vehicle_id, vendor_id, status] properties: id: $ref: '#/components/schemas/UUID' vehicle_id: $ref: '#/components/schemas/UUID' 

vendor_id: $ref: '#/components/schemas/UUID' operational_code: type: [string, 'null'] status: $ref: '#/components/schemas/FleetUnitStatus' current_assignment: oneOf: - $ref: '#/components/schemas/Assignment' - type: 'null' created_at: 

$ref: '#/components/schemas/DateTime' 

FleetUnitResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/FleetUnit' meta: $ref: '#/components/schemas/Meta' 

FleetUnitListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/FleetUnit' meta: 

$ref: '#/components/schemas/Meta' 

Driver: type: object required: [id, identity_user_id, verification_status] properties: id: $ref: '#/components/schemas/UUID' identity_user_id: $ref: '#/components/schemas/UUID' display_name: type: string phone_masked: type: [string, 'null'] verification_status: type: string enum: [PENDING, VERIFIED, REJECTED, SUSPENDED] eligibility: type: string enum: [ELIGIBLE, INELIGIBLE, REVIEW_REQUIRED] active_assignment_id: oneOf: - $ref: '#/components/schemas/UUID' - type: 'null' 

DriverResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Driver' 

meta: $ref: '#/components/schemas/Meta' 

DriverListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Driver' meta: $ref: '#/components/schemas/Meta' CreateDriverRegistrationRequest: type: object required: [registration_mode] properties: registration_mode: type: string enum: [INVITE_EXISTING_IDENTITY, CREATE_NEW_IDENTITY] identity_user_id: $ref: '#/components/schemas/UUID' full_name: type: string phone: type: string email: type: string format: email notes: 

type: string description: | INVITE_EXISTING_IDENTITY requires identity_user_id. CREATE_NEW_IDENTITY requires the minimum Identity registration attributes and must delegate account creation and verification to Identity. Do not accept passwords in this Fleet endpoint. Registration: type: object required: [id, registration_mode, status] properties: id: $ref: '#/components/schemas/UUID' registration_mode: type: string enum: [INVITE_EXISTING_IDENTITY, CREATE_NEW_IDENTITY] identity_user_id: oneOf: - $ref: '#/components/schemas/UUID' - type: 'null' status: $ref: '#/components/schemas/RegistrationStatus' created_at: $ref: '#/components/schemas/DateTime' 

RegistrationResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Registration' 

meta: 

$ref: '#/components/schemas/Meta' 

RegistrationListResponse: 

type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Registration' meta: $ref: '#/components/schemas/Meta' 

CreateAssignmentRequest: 

type: object required: [fleet_unit_id, driver_id, effective_from] properties: fleet_unit_id: 

$ref: '#/components/schemas/UUID' driver_id: $ref: '#/components/schemas/UUID' effective_from: $ref: '#/components/schemas/DateTime' effective_until: oneOf: 

- $ref: '#/components/schemas/DateTime' - type: 'null' notes: 

type: string 

Assignment: 

type: object required: [id, fleet_unit_id, driver_id, vendor_id, status, effective_from] properties: 

id: $ref: '#/components/schemas/UUID' fleet_unit_id: $ref: '#/components/schemas/UUID' driver_id: $ref: '#/components/schemas/UUID' vendor_id: $ref: '#/components/schemas/UUID' status: $ref: '#/components/schemas/AssignmentStatus' effective_from: $ref: '#/components/schemas/DateTime' effective_until: oneOf: - $ref: '#/components/schemas/DateTime' - type: 'null' created_at: $ref: '#/components/schemas/DateTime' 

AssignmentResponse: 

type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Assignment' meta: $ref: '#/components/schemas/Meta' 

AssignmentListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Assignment' meta: $ref: '#/components/schemas/Meta' 

CreateDriverChangeRequest: type: object required: [assignment_id, replacement_driver_id, effective_at, reason] properties: assignment_id: $ref: '#/components/schemas/UUID' replacement_driver_id: $ref: '#/components/schemas/UUID' effective_at: $ref: '#/components/schemas/DateTime' reason: type: string maxLength: 1000 supporting_reference: type: string DriverChange: type: object required: [id, assignment_id, replacement_driver_id, status] 

properties: 

id: $ref: '#/components/schemas/UUID' assignment_id: $ref: '#/components/schemas/UUID' previous_driver_id: 

$ref: '#/components/schemas/UUID' replacement_driver_id: $ref: '#/components/schemas/UUID' status: 

$ref: '#/components/schemas/DriverChangeStatus' effective_at: $ref: '#/components/schemas/DateTime' reason: type: string review_required: type: boolean 

DriverChangeResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/DriverChange' meta: $ref: '#/components/schemas/Meta' 

DriverChangeListResponse: type: object required: [data, meta] properties: 

data: 

type: array items: $ref: '#/components/schemas/DriverChange' meta: $ref: '#/components/schemas/Meta' 

CreateTargetPolicyRequest: 

type: object required: [vehicle_category_id, daily_target, effective_from] properties: vehicle_category_id: $ref: '#/components/schemas/UUID' region_id: oneOf: - $ref: '#/components/schemas/UUID' - type: 'null' daily_target: $ref: '#/components/schemas/Money' effective_from: $ref: '#/components/schemas/DateTime' effective_until: oneOf: - $ref: '#/components/schemas/DateTime' - type: 'null' notes: type: string 

UpdateTargetPolicyRequest: type: object minProperties: 1 

properties: 

daily_target: $ref: '#/components/schemas/Money' effective_until: type: [string, 'null'] format: date-time notes: type: string 

TargetPolicy: type: object required: [id, vehicle_category_id, daily_target, version, effective_from] properties: id: $ref: '#/components/schemas/UUID' vehicle_category_id: $ref: '#/components/schemas/UUID' region_id: oneOf: - $ref: '#/components/schemas/UUID' - type: 'null' daily_target: $ref: '#/components/schemas/Money' version: type: integer minimum: 1 effective_from: $ref: '#/components/schemas/DateTime' effective_until: type: [string, 'null'] format: date-time 

created_at: $ref: '#/components/schemas/DateTime' 

TargetPolicyResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/TargetPolicy' meta: $ref: '#/components/schemas/Meta' 

TargetPolicyListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/TargetPolicy' meta: $ref: '#/components/schemas/Meta' 

Obligation: type: object required: [id, fleet_unit_id, business_date, target_amount, status] properties: id: $ref: '#/components/schemas/UUID' fleet_unit_id: $ref: '#/components/schemas/UUID' 

assignment_id: $ref: '#/components/schemas/UUID' driver_id: $ref: '#/components/schemas/UUID' business_date: type: string format: date timezone: type: string target_policy_id: $ref: '#/components/schemas/UUID' target_policy_version: type: integer target_amount: $ref: '#/components/schemas/Money' fulfilled_amount: $ref: '#/components/schemas/Money' shortfall_amount: $ref: '#/components/schemas/Money' status: $ref: '#/components/schemas/ObligationStatus' ObligationResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Obligation' meta: $ref: '#/components/schemas/Meta' 

ObligationListResponse: 

type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Obligation' meta: $ref: '#/components/schemas/Meta' 

ObligationAdjustment: type: object required: [id, amount, adjustment_type, reason] properties: id: $ref: '#/components/schemas/UUID' amount: type: integer description: Signed integer IDR adjustment adjustment_type: type: string enum: [CREDIT, DEBIT, WAIVER, CORRECTION] reason: type: string created_at: $ref: '#/components/schemas/DateTime' 

ObligationAdjustmentResponse: 

type: object required: [data, meta] 

properties: 

data: 

$ref: '#/components/schemas/ObligationAdjustment' meta: 

$ref: '#/components/schemas/Meta' 

CreateMonetizationContractRequest: type: object required: [vendor_id, plan_type, effective_from] properties: vendor_id: $ref: '#/components/schemas/UUID' plan_type: type: string enum: [REVENUE_SHARE, SUBSCRIPTION] revenue_share_bps: $ref: '#/components/schemas/PercentageBPS' monthly_fee: $ref: '#/components/schemas/Money' currency: type: string const: IDR effective_from: $ref: '#/components/schemas/DateTime' effective_until: type: [string, 'null'] format: date-time terms_reference: type: string description: | Exactly one plan is active for a vendor at a time. 

REVENUE_SHARE requires revenue_share_bps and forbids monthly_fee. SUBSCRIPTION requires monthly_fee and forbids revenue_share_bps. Do not stack subscription fee and fleet revenue-share commission. 

UpdateMonetizationContractRequest: type: object minProperties: 1 properties: effective_until: type: [string, 'null'] format: date-time terms_reference: type: string MonetizationContract: type: object required: [id, vendor_id, plan_type, status, effective_from] properties: id: $ref: '#/components/schemas/UUID' vendor_id: $ref: '#/components/schemas/UUID' plan_type: type: string enum: [REVENUE_SHARE, SUBSCRIPTION] revenue_share_bps: type: [integer, 'null'] monthly_fee: type: [integer, 'null'] currency: type: string 

const: IDR status: type: string enum: [DRAFT, SCHEDULED, ACTIVE, EXPIRED, TERMINATED] effective_from: $ref: '#/components/schemas/DateTime' effective_until: type: [string, 'null'] format: date-time MonetizationContractResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/MonetizationContract' meta: $ref: '#/components/schemas/Meta' MonetizationContractListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/MonetizationContract' meta: $ref: '#/components/schemas/Meta' 

TripSnapshot: 

type: object required: - id - ride_trip_id - vendor_id - fleet_unit_id - driver_id - assignment_id - pricing_snapshot properties: id: 

$ref: '#/components/schemas/UUID' ride_trip_id: $ref: '#/components/schemas/UUID' vendor_id: $ref: '#/components/schemas/UUID' fleet_unit_id: $ref: '#/components/schemas/UUID' vehicle_id: $ref: '#/components/schemas/UUID' driver_id: $ref: '#/components/schemas/UUID' assignment_id: $ref: '#/components/schemas/UUID' monetization_contract_id: $ref: '#/components/schemas/UUID' service_type: type: string enum: [RIDE_MOTOR, RIDE_CAR] pricing_snapshot: 

$ref: '#/components/schemas/PricingSnapshot' 

completed_at: 

$ref: '#/components/schemas/DateTime' created_at: 

$ref: '#/components/schemas/DateTime' 

PricingSnapshot: 

type: object required: [currency, total_collected] properties: currency: type: string const: IDR trip_fare: 

$ref: '#/components/schemas/Money' pickup_fee: 

$ref: '#/components/schemas/Money' customer_service_fee: 

$ref: '#/components/schemas/Money' toll_fee: 

$ref: '#/components/schemas/Money' parking_fee: 

$ref: '#/components/schemas/Money' tip: 

$ref: '#/components/schemas/Money' discount: 

$ref: '#/components/schemas/Money' refund: 

$ref: '#/components/schemas/Money' total_collected: 

$ref: '#/components/schemas/Money' eligible_revenue_share_base: 

$ref: '#/components/schemas/Money' source_version: type: string description: Ride pricing contract version 

TripSnapshotResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/TripSnapshot' meta: $ref: '#/components/schemas/Meta' 

TripSnapshotListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/TripSnapshot' meta: $ref: '#/components/schemas/Meta' 

Allocation: type: object required: [id, trip_snapshot_id, status, currency] properties: id: $ref: '#/components/schemas/UUID' 

trip_snapshot_id: 

$ref: '#/components/schemas/UUID' vendor_id: $ref: '#/components/schemas/UUID' status: 

$ref: '#/components/schemas/AllocationStatus' currency: type: string const: IDR eligible_base: $ref: '#/components/schemas/Money' platform_amount: $ref: '#/components/schemas/Money' vendor_amount: $ref: '#/components/schemas/Money' driver_amount: $ref: '#/components/schemas/Money' ledger_journal_id: oneOf: 

- $ref: '#/components/schemas/UUID' - type: 'null' external_reference: type: string posted_at: type: [string, 'null'] format: date-time 

AllocationResponse: type: object required: [data, meta] properties: 

data: 

$ref: '#/components/schemas/Allocation' meta: $ref: '#/components/schemas/Meta' 

AllocationListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/Allocation' meta: $ref: '#/components/schemas/Meta' 

Invoice: 

type: object required: [id, vendor_id, amount, status, due_at] properties: id: $ref: '#/components/schemas/UUID' vendor_id: $ref: '#/components/schemas/UUID' contract_id: $ref: '#/components/schemas/UUID' amount: 

$ref: '#/components/schemas/Money' currency: type: string const: IDR 

status: $ref: '#/components/schemas/InvoiceStatus' period_start: type: string format: date period_end: type: string format: date due_at: $ref: '#/components/schemas/DateTime' paid_at: type: [string, 'null'] format: date-time payment_reference: type: [string, 'null'] 

InvoiceResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/Invoice' meta: $ref: '#/components/schemas/Meta' 

InvoiceListResponse: type: object required: [data, meta] properties: data: type: array 

items: $ref: '#/components/schemas/Invoice' meta: $ref: '#/components/schemas/Meta' 

CreateMaintenanceRequest: type: object required: [fleet_unit_id, maintenance_type, description] properties: fleet_unit_id: $ref: '#/components/schemas/UUID' maintenance_type: type: string enum: [PREVENTIVE, CORRECTIVE, INSPECTION, EMERGENCY] description: type: string scheduled_at: type: string format: date-time estimated_cost: $ref: '#/components/schemas/Money' vendor_reference: type: string UpdateMaintenanceRequest: type: object minProperties: 1 properties: description: type: string scheduled_at: 

type: string format: date-time estimated_cost: $ref: '#/components/schemas/Money' status: $ref: '#/components/schemas/MaintenanceStatus' 

MaintenanceRecord: type: object required: [id, fleet_unit_id, maintenance_type, status] properties: id: $ref: '#/components/schemas/UUID' fleet_unit_id: $ref: '#/components/schemas/UUID' maintenance_type: type: string description: type: string status: $ref: '#/components/schemas/MaintenanceStatus' scheduled_at: type: [string, 'null'] format: date-time completed_at: type: [string, 'null'] format: date-time estimated_cost: type: [integer, 'null'] final_cost: type: [integer, 'null'] 

MaintenanceResponse: 

type: object required: [data, meta] properties: data: $ref: '#/components/schemas/MaintenanceRecord' meta: $ref: '#/components/schemas/Meta' 

MaintenanceListResponse: type: object required: [data, meta] properties: data: type: array items: $ref: '#/components/schemas/MaintenanceRecord' meta: $ref: '#/components/schemas/Meta' 

OverviewReport: type: object properties: total_fleet_units: type: integer active_fleet_units: type: integer inactive_fleet_units: type: integer active_assignments: 

type: integer active_drivers: type: integer completed_trips: type: integer gross_collected: $ref: '#/components/schemas/Money' vendor_allocation: $ref: '#/components/schemas/Money' platform_allocation: 

$ref: '#/components/schemas/Money' 

OverviewReportResponse: type: object required: [data, meta] properties: data: $ref: '#/components/schemas/OverviewReport' meta: $ref: '#/components/schemas/Meta' 

FleetPerformanceReportResponse: 

type: object required: [data, meta] properties: data: type: array items: type: object properties: fleet_unit_id: 

$ref: '#/components/schemas/UUID' completed_trips: type: integer gross_collected: $ref: '#/components/schemas/Money' target_amount: $ref: '#/components/schemas/Money' fulfilled_amount: $ref: '#/components/schemas/Money' utilization_rate_bps: 

$ref: '#/components/schemas/PercentageBPS' meta: $ref: '#/components/schemas/Meta' 

DriverPerformanceReportResponse: 

type: object required: [data, meta] properties: data: type: array items: type: object properties: driver_id: $ref: '#/components/schemas/UUID' completed_trips: type: integer gross_collected: $ref: '#/components/schemas/Money' active_days: type: integer 

meta: 

$ref: '#/components/schemas/Meta' 

FinancialSummaryReportResponse: 

type: object required: [data, meta] properties: data: type: object properties: gross_collected: $ref: '#/components/schemas/Money' eligible_revenue_share_base: $ref: '#/components/schemas/Money' vendor_amount: $ref: '#/components/schemas/Money' platform_amount: $ref: '#/components/schemas/Money' driver_amount: 

$ref: '#/components/schemas/Money' refunds: $ref: '#/components/schemas/Money' pending_allocations: type: integer failed_allocations: type: integer meta: 

$ref: '#/components/schemas/Meta' 

ObligationReportResponse: type: object 

required: [data, meta] properties: data: type: array items: type: object properties: business_date: type: string format: date target_amount: $ref: '#/components/schemas/Money' fulfilled_amount: $ref: '#/components/schemas/Money' shortfall_amount: $ref: '#/components/schemas/Money' status: 

$ref: '#/components/schemas/ObligationStatus' meta: 

$ref: '#/components/schemas/Meta' 

# **4. Authorization dan permission matrix** 

Role di bawah adalah role otorisasi aplikasi, bukan sekadar role yang dikirim oleh frontend. Backend harus memvalidasi permission berdasarkan JWT dan membership yang aktif. 

|**Resource/action**|**Super**<br>**Admin**|**Fleet Ops**<br>**Admin**|**Finance**<br>**Admin**|**Vendor**<br>**Owner**|**Fleet**<br>**Manager**|**Driver**|
|---|---|---|---|---|---|---|
|Vendor management|Ya|Ya|Lihat|Data sendiri|Data sendir|i Tidak|
|Vendor members|Ya|Ya|Tidak|Ya|Terbatas|Tidak|
|Vehicle management|Ya|Ya|Lihat|Ya|Ya|Tidak|
|Document review|Ya|Ya|Tidak|Upload|Upload|Upload jika<br>diizinkan|
|Fleet Unit|Ya|Ya|Lihat|Ya|Ya|Lihat miliknya|
|Driver registration|Ya|Ya|Tidak|Ya|Ya|Pengajuan|



|||||||sendiri|
|---|---|---|---|---|---|---|
|Assignment|Ya|Ya|Tidak|Ya|Ya|Lihat miliknya|
|Driver replacement<br>review|Ya|Ya|Tidak|Ajukan|Ajukan|Tidak|
|Target policy|Ya|Ya|Lihat|Lihat|Lihat|Lihat target<br>sendiri|
|Daily obligation|Ya|Ya|Ya|Ya|Ya|Lihat miliknya|
|Monetization<br>contract|Ya|Terbatas|Ya|Lihat/terima|Tidak|Tidak|
|Allocation|Ya|Lihat|Ya|Lihat miliknya|Terbatas|Lihat haknya|
|Subscription invoice|Ya|Lihat|Ya|Lihat miliknya|Tidak|Tidak|
|Maintenance|Ya|Ya|Lihat biaya|Ya|Ya|Lapor jika<br>diizinkan|
|Financial report|Ya|Terbatas|Ya|Data sendiri|Terbatas|Tidak|



**Aturan penting:** vendor_id, tenant_id, dan identitas aktor tidak boleh dipercaya dari request body untuk menentukan hak akses. Konteks tersebut harus berasal dari authenticated principal dan divalidasi terhadap membership. 

# **5. Event contract** 

Event internal tidak sama dengan endpoint publik. Event diterbitkan melalui transactional outbox dan dikonsumsi secara idempotent. 

|**Event**|**Producer**|**Consumer utama**|
|---|---|---|
|fleet.vendor.created.v1|Fleet|Notification, Audit|
|fleet.vehicle.created.v1|Fleet|Fleet Unit|
|fleet.fleet_unit.created.v1|Fleet|Reporting|
|fleet.driver.registration_requested.v1|Fleet|Identity|
|fleet.driver.registration_completed.v1|Identity/Fleet|Fleet|
|fleet.assignment.created.v1|Fleet|Ride, Reporting|
|fleet.assignment.ended.v1|Fleet|Ride, Reporting|
|fleet.driver_change.completed.v1|Fleet|Ride|
|fleet.target_policy.created.v1|Fleet|Obligation|
|fleet.obligation.generated.v1|Fleet|Reporting|
|ride.trip.completed.v1|Ride|Fleet|



|ride.trip.refunded.v1|Ride/Payment|Fleet Allocation|
|---|---|---|
|payment.collection.confirmed.v1|Payment|Financial Ledger, Fleet|
|ledger.journal.posted.v1|Financial Ledger|Fleet|
|fleet.allocation.posted.v1|Fleet|Reporting|
|fleet.subscription.invoice.issued.v1|Fleet|Notification, Payment|



# **Envelope event** 

{ 

"event_id": "01936b4e-8c20-7f12-8b20-123456789abc", 

"event_type": "fleet.assignment.created.v1", 

"event_version": 1, 

"occurred_at": "2026-12-03T14:00:00Z", "producer": "fleet", "correlation_id": "req_01JEXAMPLE", 

"causation_id": null, 

"tenant_id": "01936b4e-8c20-7f12-8b20-123456789abd", 

"payload": { 

"assignment_id": "01936b4e-8c20-7f12-8b20-123456789abe", 

"fleet_unit_id": "01936b4e-8c20-7f12-8b20-123456789abf", 

"driver_id": "01936b4e-8c20-7f12-8b20-123456789ac0", 

"effective_from": "2026-12-03T14:00:00Z" 

} } 

# **Aturan event** 

- event_id unik dan disimpan di inbox consumer. 

- Event yang sama tidak boleh mengeksekusi business operation dua kali. 

- Event yang gagal diproses harus memiliki retry policy, dead-letter handling, dan observability. 

- Event yang berhubungan dengan uang harus menyertakan referensi transaksi sumber. 

- Jangan menganggap event ride.trip.completed berarti pembayaran sudah berhasil dikumpulkan. 

- Alokasi keuangan hanya boleh diposting setelah status collection dan aturan refund/adjustment diverifikasi sesuai kontrak Payment dan Ride. 

- Jika respons Ledger timeout, lakukan inquiry berdasarkan external reference sebelum mencoba posting ulang. 

# **6. Standard error code** 

- **HTTP Error code Makna** 400 VALIDATION_ERROR Input tidak valid 401 UNAUTHENTICATED Token tidak valid/tidak tersedia 403 FORBIDDEN Tidak memiliki permission 404 RESOURCE_NOT_FOUND Resource tidak ditemukan 

- 409 FLEET_ASSIGNMENT_CONFLICT Penugasan bertabrakan 

- 409 FLEET_UNIT_ALREADY_EXISTS Kendaraan sudah memiliki Fleet Unit 409 DRIVER_NOT_ELIGIBLE Driver tidak memenuhi syarat 409 VEHICLE_NOT_ELIGIBLE Kendaraan tidak memenuhi syarat 

- 409 DOCUMENT_EXPIRED Dokumen kedaluwarsa 

- 409 ACTIVE_CONTRACT_EXISTS Kontrak aktif bertabrakan 

- 409 IDEMPOTENCY_KEY_REUSED Key dipakai untuk payload berbeda 

- 409 RESOURCE_VERSION_CONFLICT Versi data berubah 

- 422 BUSINESS_RULE_VIOLATION Melanggar aturan bisnis 

- 429 RATE_LIMIT_EXCEEDED Batas request tercapai 500 INTERNAL_ERROR Kesalahan internal 

- 503 DEPENDENCY_UNAVAILABLE Dependency tidak tersedia 

# **7. Idempotency contract** 

Wajib diterapkan untuk operasi berikut: 

- Create vendor, vehicle, Fleet Unit, driver registration, assignment. 

- End assignment dan driver change. 

- Create target policy dan monetization contract. 

- Obligation adjustment. 

- Allocation reconciliation. 

- Subscription payment retry. 

- Maintenance creation. 

Aturannya: 

1. Client membuat Idempotency-Key unik per operasi. 

2. Backend menyimpan key, actor, tenant, request hash, status, dan response. 

3. Key yang sama dengan payload yang sama mengembalikan hasil operasi sebelumnya. 

4. Key yang sama dengan payload berbeda menghasilkan 409 IDEMPOTENCY_KEY_REUSED. 

5. Penyimpanan idempotency harus berada dalam transaction boundary yang benar. 

6. Untuk operasi keuangan, external reference juga harus unik di sisi Financial Ledger. 

# **8. Aturan validasi lintas modul** 

# **Area Validasi wajib** 

|Vehicle|Nomor polisi unik sesuai kebijakan scope dan status kendaraan|
|---|---|
|Fleet Unit|Satu kendaraan hanya memiliki satu Fleet Unit|
|Driver|Akun Identity valid dan status verifikasi memenuhi syarat|
|Assignment|Tidak boleh ada penugasan aktif yang overlap untuk Fleet Unit yang sama|
|Driver change|Assignment lama harus direkonsiliasi dan riwayatnya tetap utuh|
|Target|Snapshot target per tanggal tidak boleh berubah ketika policy diperbarui|



Monetization Revenue share dan subscription tidak boleh aktif bersamaan untuk vendor yang sama Trip snapshot Satu trip Ride hanya boleh memiliki satu snapshot Fleet 

Allocation Tidak boleh posting lebih dari sekali untuk external reference yang sama Subscription Invoice harus mengacu pada kontrak dan periode yang benar 

- Maintenance<sup>Fleet Unit yang sedang dalam status maintenance tidak boleh menerima assignment</sup> baru sesuai policy 

- Tenant Tidak boleh membaca atau memodifikasi resource tenant lain 

# **9. Acceptance criteria untuk QA** 

|**ID**|**Test case**|**Expected result**|
|---|---|---|
|API-0<br>01|Request tanpa bearer token|401|
|API-0<br>02|Vendor mengakses vendor lain|404 atau 403 sesuai kebijakan anti-enumeration|
|API-0<br>03|Create vehicle dengan kategori tidak<br>valid|i<br>400|
|API-0<br>04|Membuat Fleet Unit kedua untuk<br>vehicle sama|409|



|API-0<br>05|Assign driver yang belum verified|409 DRIVER_NOT_ELIGIBLE|
|---|---|---|
|API-0<br>06|Assign Fleet Unit yang sudah<br>memiliki assignment aktif|409|
|API-0<br>07|Dua request assignment bersamaan|Hanya satu yang berhasil|
|API-0<br>08|Mengakhiri assignment|Riwayat assignment tetap tersimpan|
|API-0<br>09|Mengganti driver|Snapshot trip lama tetap memakai driver lama|
|API-0<br>10|Membuat target policy baru|Snapshot kewajiban lama tidak berubah|
|API-0<br>11|Membuat dua kontrak monetisasi<br>yang overlap|Request kedua ditolak|
|API-0<br>12|Membuat subscription dan revenue<br>share aktif bersamaan|i<br>Ditolak|
|API-0<br>13|Event Ride terkirim dua kali|Snapshot tidak terduplikasi|
|API-0<br>14|Payment belum collected|Allocation tidak diposting|
|API-0<br>15|Ledger timeout|Inquiry dilakukan sebelum retry|
|API-0<br>16|Refund trip|Allocation dikoreksi melalui reversal/adjustment|
|API-0<br>17|Retry request dengan idempotency<br>key sama|Tidak terjadi transaksi ganda|
|API-0<br>18|Idempotency key sama, payload<br>berbeda|409|
|API-0<br>19|Driver lama diganti|Driver lama tidak menerima trip baru dari Fleet Unit<br>tersebut setelah assignment berakhir|
|API-0<br>20|Maintenance selesai|Fleet Unit dapat kembali aktif setelah validasi|



# **10. Catatan sebelum kontrak dibekukan** 

Ada beberapa hal yang perlu disinkronkan dengan implementasi Project Tembus yang sebenarnya. Ini bukan alasan untuk menunda desain, tetapi wajib diselesaikan sebelum OpenAPI dijadikan kontrak final lintas tim. 

1. **Identity:** nama dan bentuk ID driver, mekanisme invite, pembuatan akun, verifikasi, dan status suspend. 

2. **Ride:** ID trip, jenis layanan motor/mobil, assignment snapshot, dan format event perjalanan selesai. 

3. **Pricing:** definisi final eligible revenue-share base, pickup fee, service fee, diskon, tip, refund, dan pembulatan. 

4. **Payment:** definisi collected, partial payment, settlement, refund, dan chargeback. 

5. **Financial Ledger:** bentuk journal ID, external reference, reversal, dan idempotency. 

6. **Region:** master wilayah dan timezone yang digunakan untuk menentukan hari operasional. 

7. **File storage:** mekanisme upload dan referensi dokumen kendaraan. 

8. **RBAC:** permission key final dan pemetaan role ke permission. 

9. **Database:** pastikan tipe ID, nama kolom, enum, dan constraint sesuai migration aktual. 

**Catatan koreksi penting:** spesifikasi ini adalah baseline kontrak OpenAPI, bukan bukti bahwa semua endpoint sudah tersedia di backend. Beberapa endpoint seperti document review, driver registration, dan reconciliation masih perlu dipastikan kesesuaian workflow-nya dengan service yang benar-benar akan dibangun. URL server dan alamat email di bagian info juga masih placeholder. 

# **11. Struktur file yang direkomendasikan** 

# docs/ 

- └── fleet/ 

- └── api/ 

- ├── openapi.yaml 

- ├── README.md 

- ├── conventions.md 

- ├── authorization-matrix.md 

- ├── error-catalog.md 

- ├── event-contracts.md 

└── examples/ 

- ├── create-vendor.json 

- ├── create-vehicle.json 

- ├── create-assignment.json 

- ├── create-driver-change.json 

- ├── create-target-policy.json 

├── create-monetization-contract.json 

└── allocation-response.json 

# **12. Quality gate OpenAPI** 

Sebelum file diterima sebagai kontrak resmi: 

- Validasi parser OpenAPI 3.1 berhasil. 

- Tidak ada $ref yang unresolved. 

- Setiap endpoint memiliki operationId unik. 

- Semua endpoint mutasi memiliki request schema. 

- Semua endpoint memiliki response sukses dan error yang relevan. 

- Semua nominal menggunakan integer IDR. 

- Semua endpoint memiliki security requirement yang sesuai. 

- Tenant isolation diuji pada setiap resource vendor. 

- Idempotency diuji untuk endpoint yang diwajibkan. 

- Schema DTO Go sesuai dengan OpenAPI. 

- Frontend dan mobile menghasilkan client dari kontrak yang sama. 

- QA memiliki positive, negative, concurrency, dan authorization test. 

