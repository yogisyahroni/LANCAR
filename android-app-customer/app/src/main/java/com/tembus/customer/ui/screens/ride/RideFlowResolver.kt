package com.tembus.customer.ui.screens.ride

/**
 * RH-024 (paket 06): resolver murni dari status order ride ke layar/stage
 * yang harus tampil, plus penanganan event realtime yang datang tidak
 * berurutan (versi event dinilai seperti `RealtimeEventVersionStore`).
 *
 * Alur kanonis (ux-spec RH-020): C5 searching → C6 driver found →
 * C7 waiting arrival (driver_arrived) → C8 on_trip → C9 complete.
 */
object RideFlowResolver {

    /** Status kanonis server untuk order ride. */
    const val STATUS_PENDING = "pending"
    const val STATUS_MATCHED = "matched"
    const val STATUS_ACCEPTED = "accepted"
    const val STATUS_DRIVER_ARRIVED = "driver_arrived"
    const val STATUS_ON_TRIP = "on_trip"
    const val STATUS_COMPLETED = "completed"
    const val STATUS_CANCELLED = "cancelled"
    const val STATUS_CANCELLED_NO_DRIVER = "cancelled_no_driver"
    const val STATUS_CANCELLED_BY_CUSTOMER = "cancelled_by_customer"

    /** Stage UI untuk order ride. */
    enum class RideStage {
        SEARCHING,        // C5: menunggu tawaran diterima
        DRIVER_FOUND,     // C6: cek kendaraan + PIN
        WAITING_ARRIVAL,  // C7: driver menuju lokasi (accepted)
        ARRIVED,          // driver_arrived: PIN naik diminta
        ON_TRIP,          // C8: perjalanan berlangsung (TrackingScreen)
        COMPLETE,         // C9: struk + rating + tip
        NO_DRIVER,        // C13: tidak ada driver
        CANCELLED,        // pembatalan lain
        UNKNOWN
    }

    /**
     * Versi event realtime yang sudah diproses; event dengan versi lebih
     * kecil atau sama diabaikan agar event tak berurutan tidak mengembalikan
     * UI ke stage lama.
     */
    data class EventAcceptance(val accepted: Boolean, val reason: String)

    fun acceptEventVersion(orderId: String, incomingVersion: Long, lastAcceptedVersion: Long?): EventAcceptance =
        when {
            incomingVersion <= 0L -> EventAcceptance(false, "missing_version")
            lastAcceptedVersion != null && incomingVersion <= lastAcceptedVersion ->
                EventAcceptance(false, "stale_event")
            else -> EventAcceptance(true, "accepted")
        }

    /** Pemetaan status → stage. Status yang belum dikenal jatuh ke UNKNOWN. */
    fun resolveStage(status: String?): RideStage = when (status?.trim()?.lowercase()) {
        STATUS_PENDING, STATUS_MATCHED -> RideStage.SEARCHING
        STATUS_ACCEPTED -> RideStage.WAITING_ARRIVAL
        STATUS_DRIVER_ARRIVED -> RideStage.ARRIVED
        STATUS_ON_TRIP -> RideStage.ON_TRIP
        STATUS_COMPLETED -> RideStage.COMPLETE
        STATUS_CANCELLED_NO_DRIVER -> RideStage.NO_DRIVER
        STATUS_CANCELLED, STATUS_CANCELLED_BY_CUSTOMER -> RideStage.CANCELLED
        else -> RideStage.UNKNOWN
    }

    /**
     * Stage yang sedang "bergerak" (masih bisa berubah) — layar-layar ini
     * mengikuti polling/socket. Stage terminal tidak perlu polling penuh.
     */
    fun isTerminalStage(stage: RideStage): Boolean = when (stage) {
        RideStage.COMPLETE, RideStage.NO_DRIVER, RideStage.CANCELLED -> true
        else -> false
    }

    /**
     * C6: data driver ditemukan dipakai layar "cek kendaraan". Plate harus
     * dibacakan per karakter (aksesibilitas) dan PIN tidak pernah masuk log.
     */
    fun plateAccessibilityLabel(plate: String): String =
        plate.trim().uppercase().filter { it.isLetterOrDigit() }
            .toCharArray().joinToString(" ") { it.toString() }

    /**
     * Batas waktu pencarian driver. UNVERIFIED: nilai default konservatif
     * (2.16 pola). Bila server membatalkan dengan `cancelled_no_driver`
     * lebih cepat, server yang menang.
     */
    const val SEARCH_TIMEOUT_MS: Long = 120_000L

    fun searchTimedOut(searchStartedAtMillis: Long, nowMillis: Long): Boolean =
        searchStartedAtMillis > 0 && nowMillis - searchStartedAtMillis >= SEARCH_TIMEOUT_MS
}
