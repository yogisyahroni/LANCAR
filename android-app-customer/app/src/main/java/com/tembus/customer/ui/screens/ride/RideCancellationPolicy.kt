package com.tembus.customer.ui.screens.ride

import com.tembus.customer.ui.localization.CustomerTextCatalog

/**
 * RH-025 C12 (paket 06): kebijakan murni layar pembatalan ride.
 *
 * Aturan yang dijaga di sini:
 * - Klien TIDAK menghitung biaya batal. Nominal hanya boleh berasal dari
 *   server ([Terms.feeIdr]); bila server belum mengirimnya, layar menyatakan
 *   bahwa kebijakan dikonfirmasi server, bukan menebak angka (keputusan 2.9
 *   masih `UNVERIFIED`).
 * - Pembatalan hanya ditawarkan selama order belum `on_trip`, dan server
 *   tetap otoritatif ([RideSafetyToolkitPolicy.canCancel]).
 * - `Idempotency-Key` dibuat sekali per percobaan batal sehingga penekanan
 *   ganda atau retry setelah koneksi buruk tidak membuat dua permintaan.
 */
object RideCancellationPolicy {

    /** Satu alasan batal: id kontrak server plus label ID/EN. */
    data class Reason(val id: String, val labelId: String, val labelEn: String) {
        fun label(): String =
            CustomerTextCatalog.translate(labelId)
    }

    val REASONS: List<Reason> = listOf(
        Reason("change_of_mind", "Berubah pikiran", "Changed my mind"),
        Reason("driver_too_far", "Driver terlalu jauh", "Driver is too far"),
        Reason("wrong_pickup", "Titik jemput salah", "Wrong pickup point"),
        Reason("booked_by_accident", "Tidak sengaja memesan", "Booked by accident"),
    )

    fun defaultReasonId(): String = REASONS.first().id

    fun reasonLabel(reasonId: String?): String =
        REASONS.firstOrNull { it.id == reasonId }?.label() ?: REASONS.first().label()

    /**
     * Ketentuan pembatalan dari server. `feeIdr == null` berarti server belum
     * mengirim besaran biaya; klien tidak boleh mengarang angka.
     */
    data class Terms(
        val feeIdr: Long? = null,
        val note: String? = null,
    )

    enum class FeeState { FREE, CHARGED, UNKNOWN }

    fun feeState(terms: Terms?): FeeState = when {
        terms?.feeIdr == null -> FeeState.UNKNOWN
        terms.feeIdr <= 0L -> FeeState.FREE
        else -> FeeState.CHARGED
    }

    /** Baris biaya yang tampil di dialog konfirmasi (C12). */
    fun feeLine(terms: Terms?): String = when (feeState(terms)) {
        FeeState.FREE -> CustomerTextCatalog.translate("Tidak ada biaya pembatalan untuk pembatalan ini.")
        FeeState.CHARGED -> CustomerTextCatalog.translate("Biaya pembatalan") +
            " " + formatRupiah(terms?.feeIdr ?: 0L)
        FeeState.UNKNOWN -> CustomerTextCatalog.translate(
            "Besaran biaya pembatalan dikonfirmasi server setelah pembatalan."
        )
    }

    /** Catatan tambahan dari server, dipakai apa adanya bila ada. */
    fun noteLine(terms: Terms?): String? = terms?.note?.takeIf { it.isNotBlank() }

    data class SubmitGate(val enabled: Boolean, val reason: String? = null)

    /**
     * Tombol "Batalkan perjalanan" hanya aktif bila alasan dipilih, tidak ada
     * permintaan yang sedang berjalan, perangkat online, dan stage masih
     * memperbolehkan pembatalan.
     */
    fun evaluateSubmitGate(
        selectedReasonId: String?,
        stage: RideFlowResolver.RideStage,
        submitting: Boolean,
        isOnline: Boolean,
    ): SubmitGate = when {
        !RideSafetyToolkitPolicy.canCancel(stage) -> SubmitGate(false, "stage_not_cancellable")
        !isOnline -> SubmitGate(false, "offline")
        submitting -> SubmitGate(false, "submitting")
        selectedReasonId.isNullOrBlank() -> SubmitGate(false, "reason_required")
        REASONS.none { it.id == selectedReasonId } -> SubmitGate(false, "unknown_reason")
        else -> SubmitGate(true)
    }

    /**
     * Idempotency key stabil per percobaan batal: key yang sudah ada dipakai
     * lagi pada retry; key baru hanya untuk percobaan baru.
     */
    fun idempotencyKeyForAttempt(existingKey: String?, newKeyFactory: () -> String): String {
        val existing = existingKey?.trim().orEmpty()
        return existing.ifEmpty { newKeyFactory() }
    }

    /** Kegagalan yang boleh dicoba ulang dengan key yang sama. */
    fun isRetryableFailure(reason: String?): Boolean = when (reason?.lowercase()) {
        null, "", "offline", "timeout", "network_error", "connection_lost" -> true
        else -> false
    }
}
