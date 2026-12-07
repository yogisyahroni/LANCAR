package com.tembus.customer.ui.screens.tracking

/**
 * RH-011 / RH-025 (paket 05 & 06): kebijakan UI murni untuk permukaan
 * keselamatan ride di aplikasi customer. Tidak menyentuh Android framework —
 * semuanya fungsi murni agar bisa dites JUnit tanpa emulator.
 *
 * Standar industri:
 * - PIN naik hanya terlihat oleh penumpang pada jendela boarding
 *   (status `driver_arrived`); begitu perjalanan mulai (`on_trip`) PIN tidak
 *   lagi berguna dan harus hilang dari layar.
 * - Banner keselamatan (deviasi rute / berhenti lama / tidak bergerak) hanya
 *   relevan saat perjalanan berjalan (`on_trip`), dengan debounce per jenis
 *   alert yang mengikuti debounce server (5 menit) supaya UI tidak berkedip.
 * - PIN tidak pernah ditulis ke log: [redactBoardingPINForLog] dipakai di
 *   setiap titik logging yang mencoba menyertakan PIN.
 */
object RideSafetyUiPolicy {

    /** Status order ride saat driver sudah tiba di titik jemput. */
    const val STATUS_DRIVER_ARRIVED = "driver_arrived"

    /** Status order ride saat perjalanan berjalan. */
    const val STATUS_ON_TRIP = "on_trip"

    /** Kategori layanan ride-hailing (kanonik server). */
    const val CATEGORY_RIDE_HAILING = "ride_hailing"

    /** Debounce banner per jenis alert, mengikuti server (5 menit). */
    const val ALERT_BANNER_DEBOUNCE_MILLIS = 5 * 60 * 1000L

    /**
     * True bila kartu PIN harus tampil: hanya order ride, hanya status
     * driver_arrived, dan hanya bila PIN benar-benar ada.
     */
    fun visibleBoardingPIN(
        serviceCategory: String?,
        status: String?,
        boardingPin: String?,
    ): Boolean = !boardingPin.isNullOrBlank() &&
        serviceCategory == CATEGORY_RIDE_HAILING &&
        status == STATUS_DRIVER_ARRIVED

    /**
     * Redaksi PIN untuk log/telemetri: selalu "****". Kalau dipanggil dengan
     * null/blank tetap mengembalikan penanda aman, bukan nilai aslinya.
     */
    fun redactBoardingPINForLog(@Suppress("UNUSED_PARAMETER") pin: String?): String = "****"

    /**
     * Satu jenis alert keselamatan yang dikirim server.
     */
    data class SafetyAlert(
        val kind: String,
        val detailKm: Double? = null,
        val detailMin: Int? = null,
        val createdAtMillis: Long,
    )

    /**
     * Pilih alert yang paling patut ditampilkan sekarang.
     *
     * Aturan:
     * - hanya saat order ride berada di `on_trip`,
     * - alert terbaru menang,
     * - debounce: alert yang sama tidak ditampilkan ulang sebelum
     *   [ALERT_BANNER_DEBOUNCE_MILLIS] sejak terakhir ditampilkan
     *   ([lastShownAtMillisPerKind]),
     * - jenis yang tidak dikenal diabaikan (aman terhadap versi server baru).
     */
    fun selectSafetyAlertBanner(
        serviceCategory: String?,
        status: String?,
        alerts: List<SafetyAlert>,
        nowMillis: Long,
        lastShownAtMillisPerKind: Map<String, Long>,
    ): SafetyAlert? {
        if (status != STATUS_ON_TRIP || serviceCategory != CATEGORY_RIDE_HAILING) return null
        val known = alerts.filter { it.kind in KNOWN_ALERT_KINDS }
        val latest = known.maxByOrNull { it.createdAtMillis } ?: return null
        val lastShown = lastShownAtMillisPerKind[latest.kind] ?: 0L
        if (nowMillis - lastShown < ALERT_BANNER_DEBOUNCE_MILLIS) return null
        return latest
    }

    /** Teks banner berbahasa Indonesia per jenis alert. */
    fun alertBannerMessage(alert: SafetyAlert): String = when (alert.kind) {
        ALERT_ROUTE_DEVIATION ->
            "Perjalanan terdeteksi menyimpang dari rute. Perhatikan lokasimu dan hubungi driver bila perlu."
        ALERT_STOPPED_TOO_LONG ->
            "Kendaraan terdeteksi berhenti terlalu lama. Bila kamu tidak aman, gunakan tombol darurat."
        ALERT_NO_MOVEMENT ->
            "Kendaraan tidak menunjukkan pergerakan beberapa waktu terakhir. Periksa situasimu."
        else -> "Terdeteksi situasi yang perlu kamu perhatikan."
    }

    const val ALERT_ROUTE_DEVIATION = "route_deviation"
    const val ALERT_STOPPED_TOO_LONG = "stopped_too_long"
    const val ALERT_NO_MOVEMENT = "no_movement"

    private val KNOWN_ALERT_KINDS = setOf(ALERT_ROUTE_DEVIATION, ALERT_STOPPED_TOO_LONG, ALERT_NO_MOVEMENT)
}
