package com.tembus.customer.data.model

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// ============================================================
// RIDE-HAILING (paket 06, RH-022..RH-025) — model untuk alur
// kelas layanan, quote server, dan pembuatan order ride.
// ============================================================

/** Satu kelas ride dari GET /api/v1/ride/service-classes (RH-023). */
@Serializable
data class RideServiceClassItem(
    @SerialName("service_class") val serviceClass: String,
    @SerialName("vehicle_type") val vehicleType: String = "",
    @SerialName("position_pct") val positionPct: Int = 0,
    @SerialName("available_for_zone") val availableForZone: Boolean = false,
    @SerialName("unavailable_reason") val unavailableReason: String? = null,
)

@Serializable
data class RideServiceClassesData(
    @SerialName("zone_code") val zoneCode: String = "",
    @SerialName("classes") val classes: List<RideServiceClassItem> = emptyList()
)

@Serializable
data class RideServiceClassesResponse(
    @SerialName("success") val success: Boolean,
    @SerialName("data") val data: RideServiceClassesData? = null,
    @SerialName("message") val message: String? = null
)

/** Request quote ride: POST /api/v1/pricing/estimate (kontrak RH-020). */
@Serializable
data class RideQuoteRequest(
    @SerialName("pickup_lat") val pickupLat: Double,
    @SerialName("pickup_lng") val pickupLng: Double,
    @SerialName("dropoff_lat") val dropoffLat: Double,
    @SerialName("dropoff_lng") val dropoffLng: Double,
    // Ride tidak memakai dimensi barang; nilai 1 mengikuti fixture kontrak
    // server (middleware validator menuntut field non-zero).
    @SerialName("length") val length: Double = 1.0,
    @SerialName("width") val width: Double = 1.0,
    @SerialName("height") val height: Double = 1.0,
    @SerialName("weight") val weight: Double = 1.0,
    @SerialName("models") val models: List<String> = listOf("ride_hailing"),
    @SerialName("service_class") val serviceClass: String,
    @SerialName("promo_code") val promoCode: String? = null,
    @SerialName("market") val market: String? = null,
)

/** Potongan respons quote yang dipakai layar (sisa field diabaikan). */
@Serializable
data class RideQuote(
    @SerialName("estimate_id") val estimateId: String = "",
    @SerialName("quote_id") val quoteId: String? = null,
    @SerialName("service_category") val serviceCategory: String = "",
    @SerialName("eta_minutes") val etaMinutes: Int? = null,
    @SerialName("pickup_travel_minutes") val pickupTravelMinutes: Int? = null,
    @SerialName("expires_at") val expiresAt: String? = null,
    @SerialName("total_price_idr") val totalPriceIdr: Long = 0,
    @SerialName("base_price_idr") val basePriceIdr: Long = 0,
    @SerialName("distance_fee_idr") val distanceFeeIdr: Long = 0,
    @SerialName("discount_idr") val discountIdr: Long = 0,
    @SerialName("surge_fee_idr") val surgeFeeIdr: Long = 0,
    @SerialName("distance_km") val distanceKm: Double = 0.0,
    @SerialName("input_fingerprint") val inputFingerprint: String? = null,
    @SerialName("snapshot_hash") val snapshotHash: String? = null,
    @SerialName("currency") val currency: String = "IDR",
    @SerialName("currency_minor_unit") val currencyMinorUnit: Int = 0
)

@Serializable
data class RideQuoteResponse(
    @SerialName("success") val success: Boolean,
    @SerialName("data") val data: RideQuote? = null,
    @SerialName("message") val message: String? = null
)

/**
 * Respons pembuatan order ride. Server mengembalikan objek order langsung
 * (`id`, bukan envelope `success/data` + `order_id`), sehingga klien memetakan
 * `id` → `orderId`. Envelope yang salah membuat order 201 tetap terlihat gagal
 * (ditemukan 2026-12-08).
 */
@Serializable
data class RideOrderCreatedPayload(
    @SerialName("id") val id: String = "",
    @SerialName("order_id") val orderIdLegacy: String? = null,
    @SerialName("order_number") val orderNumber: String = "",
    @SerialName("status") val status: String = "",
    @SerialName("boarding_pin") val boardingPin: String? = null,
    @SerialName("total_price_idr") val totalPriceIdr: Long? = null,
) {
    fun toCreated(): RideOrderCreated = RideOrderCreated(
        orderId = id.ifBlank { orderIdLegacy.orEmpty() },
        orderNumber = orderNumber,
        status = status,
        boardingPin = boardingPin,
        totalPriceIdr = totalPriceIdr,
    )
}

/** Request order ride: POST /api/v1/orders (kontrak RH-020 createRideOrder). */
@Serializable
data class CreateRideOrderRequest(
    @SerialName("estimate_id") val estimateId: String,
    @SerialName("item_description") val itemDescription: String,
    @SerialName("quote_input_fingerprint") val quoteInputFingerprint: String? = null,
    @SerialName("quote_snapshot_hash") val quoteSnapshotHash: String? = null,
    @SerialName("category") val category: String = "ride_hailing",
    @SerialName("pickup_address") val pickupAddress: String = "",
    @SerialName("pickup_lat") val pickupLat: Double? = null,
    @SerialName("pickup_lng") val pickupLng: Double? = null,
    @SerialName("dropoff_address") val dropoffAddress: String = "",
    @SerialName("dropoff_lat") val dropoffLat: Double? = null,
    @SerialName("dropoff_lng") val dropoffLng: Double? = null,
    @SerialName("market_code") val marketCode: String? = null,
    // F6: memesan ride untuk orang lain.
    //
    // Semua opsional dan default null/false supaya pemesanan untuk diri sendiri
    // terkirim PERSIS seperti sebelumnya. Server memperlakukan relationship yang
    // kosong sebagai "self", jadi klien lama tidak terpengaruh.
    //
    // Nominal tidak pernah dikirim dari sini: server menetapkan harga dari
    // konfigurasi.
    @SerialName("passenger_relationship") val passengerRelationship: String? = null,
    @SerialName("passenger_name") val passengerName: String? = null,
    @SerialName("passenger_phone") val passengerPhone: String? = null,
    // Pernyataan bahwa penumpang tahu namanya akan dilihat driver. Tanpa ini
    // server menolak pesanan untuk orang lain — penumpang tidak membuka aplikasi,
    // jadi pemesan satu-satunya yang bisa memastikan.
    @SerialName("passenger_consent") val passengerConsent: Boolean = false,
    // L14 / Pasal 6 huruf g: kebutuhan khusus penumpang.
    //
    // Kosong/null berarti tidak ada kebutuhan khusus, dan itu jalur lama yang
    // harus tetap terkirim persis seperti sebelumnya. Kodenya berasal dari katalog
    // tertutup di server; server menolak kode tak dikenal, karena permintaan yang
    // tidak bisa dicocokkan kendaraan mana pun berarti penumpang menunggu tanpa
    // batas.
    @SerialName("ride_accessibility_needs") val rideAccessibilityNeeds: List<String>? = null,
)

@Serializable
data class RideOrderCreated(
    @SerialName("order_id") val orderId: String = "",
    @SerialName("order_number") val orderNumber: String = "",
    @SerialName("status") val status: String = "",
    @SerialName("boarding_pin") val boardingPin: String? = null,
    @SerialName("total_price_idr") val totalPriceIdr: Long? = null
)

@Serializable
data class RideOrderCreatedResponse(
    @SerialName("success") val success: Boolean,
    @SerialName("data") val data: RideOrderCreated? = null,
    @SerialName("message") val message: String? = null
)

// ============================================================
// STRUK RIDE (L6 / Perpres 27/2026 Pasal 11 ayat (2))
//
// Angka struk datang dari server, bukan dihitung klien: struk dan jurnal
// settlement harus menyebut angka yang sama, dan hanya server yang memegang
// keduanya.
//
// Dua biaya di sini perlakuannya BERBEDA dan itu disengaja:
//  - waiting_fee_idr SUDAH ditagih di muka dan menjadi pendapatan driver
//    (waiting_fee_charged = true), jadi ia berada DI DALAM total.
//  - pickup_fee_idr DITAMPILKAN tetapi belum ditagih (pickup_fee_charged =
//    false), jadi ia berada DI LUAR total.
// Klien tidak boleh menyimpulkan dari nominal nol; gunakan flag-nya.
// ============================================================

@Serializable
data class RideReceipt(
    @SerialName("OrderID") val orderId: String = "",
    @SerialName("TransportFeeIDR") val transportFeeIdr: Long = 0,
    @SerialName("ApplicationFeeIDR") val applicationFeeIdr: Long = 0,
    @SerialName("TotalChargedIDR") val totalChargedIdr: Long = 0,
    @SerialName("DriverTransportEarningIDR") val driverTransportEarningIdr: Long = 0,
    @SerialName("DriverIncentiveIDR") val driverIncentiveIdr: Long = 0,
    @SerialName("DriverTotalCreditedIDR") val driverTotalCreditedIdr: Long = 0,
    @SerialName("PickupFeeIDR") val pickupFeeIdr: Long = 0,
    @SerialName("PickupFeeCharged") val pickupFeeCharged: Boolean = false,
    @SerialName("WaitingFeeIDR") val waitingFeeIdr: Long = 0,
    @SerialName("WaitingFeeCharged") val waitingFeeCharged: Boolean = false,
    @SerialName("WaitingBlockMinutes") val waitingBlockMinutes: Int = 0,
    @SerialName("Currency") val currency: String = "IDR",
    @SerialName("CurrencyMinorUnit") val currencyMinorUnit: Int = 0,
    @SerialName("application_fee_share_bps") val applicationFeeShareBps: Long = 0,
)

@Serializable
data class RideReceiptResponse(
    @SerialName("success") val success: Boolean = false,
    @SerialName("data") val data: RideReceipt? = null,
    @SerialName("message") val message: String? = null,
)

// ============================================================
// KONTAK DARURAT (RH-025, C20) — nomor disimpan server sebagai
// ciphertext; klien hanya menerima contact_hint tersamaran.
// ============================================================

@Serializable
data class EmergencyContact(
    @SerialName("id") val id: String,
    @SerialName("display_name") val displayName: String = "",
    @SerialName("channel") val channel: String = "PHONE",
    @SerialName("contact_hint") val contactHint: String = "",
    @SerialName("is_active") val isActive: Boolean = true
)

@Serializable
data class EmergencyContactsResponse(
    @SerialName("success") val success: Boolean,
    @SerialName("data") val data: List<EmergencyContact> = emptyList(),
    @SerialName("message") val message: String? = null
)

@Serializable
data class CreateEmergencyContactRequest(
    @SerialName("display_name") val displayName: String,
    @SerialName("channel") val channel: String = "PHONE",
    @SerialName("value") val value: String
)

@Serializable
data class EmergencyContactRevocation(
    @SerialName("id") val id: String = "",
    @SerialName("revoked") val revoked: Boolean = false
)

// ============================================================
// F8: PEREKAMAN AUDIO DUA PIHAK (default OFF, di balik flag server).
//
// Klien tidak pernah memutuskan boleh merekam. Status datang dari server:
// `enabled` false berarti kontrol disembunyikan, dan `recording` null berarti
// belum ada rekaman. Indikator hanya tampil saat `status == "RECORDING"`.
// ============================================================

@Serializable
data class RideAudioConsentRequest(
    @SerialName("party") val party: String = "CUSTOMER",
    @SerialName("policy_version") val policyVersion: String,
)

/**
 * Versi kebijakan yang disetujui customer. Server menyimpan versi ini bersama
 * timestamp sebagai bukti persetujuan, jadi nilainya hanya boleh berubah
 * bersamaan dengan teks kebijakan yang ditampilkan.
 */
const val RIDE_AUDIO_POLICY_VERSION = "ride-audio-v1"

@Serializable
data class RideAudioConsentResult(
    @SerialName("status") val status: String = "",
)

@Serializable
data class RideAudioRecordingMeta(
    @SerialName("id") val id: String = "",
    @SerialName("order_id") val orderId: String = "",
    @SerialName("courier_id") val courierId: String = "",
    @SerialName("status") val status: String = "",
    @SerialName("incident_id") val incidentId: String? = null,
    @SerialName("retention_until") val retentionUntil: String = "",
    @SerialName("purged_at") val purgedAt: String? = null,
    @SerialName("sha256") val sha256: String? = null,
    @SerialName("size_bytes") val sizeBytes: Long? = null,
    @SerialName("duration_seconds") val durationSeconds: Long? = null,
    @SerialName("content_type") val contentType: String = "",
    @SerialName("recorded_at") val recordedAt: String? = null,
    @SerialName("has_ciphertext") val hasCiphertext: Boolean = false,
)

@Serializable
data class RideAudioStatusView(
    @SerialName("enabled") val enabled: Boolean = false,
    @SerialName("dual_consent_required") val dualConsentRequired: Boolean = false,
    @SerialName("retention_days") val retentionDays: Int = 0,
    @SerialName("customer_consented") val customerConsented: Boolean = false,
    @SerialName("courier_consented") val courierConsented: Boolean = false,
    @SerialName("recording") val recording: RideAudioRecordingMeta? = null,
)
