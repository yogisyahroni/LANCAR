package com.tembus.courier.domain

import com.tembus.courier.data.model.RideAudioStatusView

/**
 * F8: aturan rekaman audio trip, cermin dari
 * backend/order-service/internal/domain/ride_audio.go dan order_audio.go.
 *
 * Server tetap pemegang keputusan: flag, retensi, dan syarat consent dibaca
 * dari status. Objek ini hanya mencegah kurir menekan tombol yang pasti
 * ditolak (400/403/409) dan memastikan header unggah selalu valid.
 */
object RideAudioPolicy {

    const val MAX_DURATION_SECONDS = 21_600L
    const val CONTENT_TYPE = "audio/mp4"

    /**
     * Backend menerima start pada status accepted, driver_arrived, pickup_arrived,
     * dan on_trip. Di layar kurir: menuju jemput, tiba di jemput (termasuk PIN
     * terkunci), dan dalam perjalanan.
     */
    fun stageAllowsRecording(stage: CourierStage): Boolean = when (stage) {
        CourierStage.GOING_TO_PICKUP,
        CourierStage.ARRIVED_AT_PICKUP,
        CourierStage.PICKUP_PIN_LOCKED,
        CourierStage.IN_TRANSIT -> true
        else -> false
    }

    /**
     * Saat `dual_consent_required` false, server tidak memeriksa consent sama
     * sekali, jadi klien tidak boleh mengunci tombol karena consent yang tidak
     * diminta. Saat true, kedua pihak wajib setuju pada versi kebijakan yang sama.
     */
    fun consentSatisfied(status: RideAudioStatusView): Boolean =
        !status.dualConsentRequired || (status.customerConsented && status.courierConsented)

    fun canStart(status: RideAudioStatusView?, stage: CourierStage, busy: Boolean): Boolean =
        status != null &&
            status.enabled &&
            !busy &&
            status.recording == null &&
            stageAllowsRecording(stage) &&
            consentSatisfied(status)

    /** Indikator on-screen hanya untuk rekaman yang benar-benar sedang jalan. */
    fun isRecording(status: RideAudioStatusView?): Boolean =
        status?.recording?.status == "RECORDING"

    /** Server menolak durasi nol atau negatif dan di atas 6 jam. */
    fun durationSeconds(elapsedMs: Long): Long =
        (elapsedMs / 1000).coerceIn(1, MAX_DURATION_SECONDS)

    /** Nama file cache lokal; orderId datang dari server, tetap dibersihkan. */
    fun fileName(orderId: String, startedAtMs: Long): String {
        val safe = orderId.filter { it.isLetterOrDigit() || it == '-' }
        return "ride-audio-$safe-$startedAtMs.m4a"
    }
}
