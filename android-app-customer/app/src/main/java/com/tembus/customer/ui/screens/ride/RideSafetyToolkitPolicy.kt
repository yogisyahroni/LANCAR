package com.tembus.customer.ui.screens.ride

/**
 * RH-025 (paket 06): kebijakan toolkit keselamatan di sisi klien — SOS dengan
 * tekan-tahan + konfirmasi, dedupe penekanan ganda, share trip, dan kontak
 * darurat yang nomornya tidak pernah ditampilkan penuh.
 *
 * Bukti server-side RH-011/RH-012 sudah ada (paket 05): idempotency key
 * klien membuat SOS ganda tetap menghasilkan satu insiden.
 */
object RideSafetyToolkitPolicy {

    /** Lamanya tekan-tahan sebelum dialog konfirmasi SOS terbuka (C19). */
    const val SOS_HOLD_DURATION_MS: Long = 3_000L

    /** Penghitung mundur di dialog konfirmasi sebelum kirim otomatis. */
    const val SOS_CONFIRM_COUNTDOWN_MS: Long = 5_000L

    /**
     * Keputusan tombol SOS selama tekan-tahan. Sengat panjang progres harus
     * dibacakan pembaca layar (live region), bukan lewat warna saja.
     */
    data class HoldProgress(val holding: Boolean, val progressPercent: Int, val ready: Boolean)

    fun holdProgress(heldMillis: Long): HoldProgress {
        val clamped = heldMillis.coerceIn(0L, SOS_HOLD_DURATION_MS)
        return HoldProgress(
            holding = clamped in 1 until SOS_HOLD_DURATION_MS,
            progressPercent = ((clamped * 100) / SOS_HOLD_DURATION_MS).toInt(),
            ready = clamped >= SOS_HOLD_DURATION_MS,
        )
    }

    /**
     * Teks status yang diumumkan pembaca layar. Sengaja hanya berubah pada
     * ambang kasar supaya TalkBack tidak mengumumkan setiap frame (C19:
     * "status pengiriman diumumkan sekali"). `null` = tidak ada pengumuman.
     */
    fun holdAnnouncement(hold: HoldProgress): String? = when {
        hold.ready -> "SOS siap dikonfirmasi"
        hold.progressPercent >= 50 -> "Tahan terus untuk mengaktifkan SOS"
        else -> null
    }

    /**
     * Status pengiriman SOS yang diumumkan setelah permintaan terkirim.
     * Dipakai layar sebagai peran live region supaya hanya satu pengumuman
     * yang keluar per perubahan status.
     */
    fun sosDeliveryAnnouncement(state: SosDeliveryState): String? = when (state) {
        SosDeliveryState.IDLE, SosDeliveryState.SENDING -> null
        SosDeliveryState.SENT -> "SOS terkirim ke tim keselamatan"
        SosDeliveryState.FAILED ->
            "SOS gagal terkirim. Hubungi 112 atau kontak darurat yang tersimpan."
    }

    enum class SosDeliveryState { IDLE, SENDING, SENT, FAILED }

    /**
     * Dedupe klien: selama ada permintaan SOS yang masih in-flight, penekanan
     * baru DITOLAK (menghasilkan satu insiden meski tap berulang atau
     * koneksi buruk memicu tap ulang).
     */
    data class SosGate(val allowed: Boolean, val reason: String)

    fun evaluateSosGate(inFlight: Boolean, orderId: String?): SosGate = when {
        orderId.isNullOrBlank() -> SosGate(false, "no_active_order")
        inFlight -> SosGate(false, "already_in_flight")
        else -> SosGate(true, "allowed")
    }

    /**
     * Kontak darurat: nomor lengkap TIDAK PERNAH ditampilkan ulang. Hanya
     * `contact_hint` tersamaran dari server boleh tampil di layar.
     */
    fun displayableContactHint(contactHint: String?): String =
        contactHint?.takeIf { it.isNotBlank() } ?: "••••"

    /**
     * Nomor penuh yang diketik pengguna pada sesi itu boleh dipakai sekali
     * untuk membuka WhatsApp, tetapi tidak boleh disimpan ke log.
     */
    fun isSafeToPersistFullNumber(fullNumber: String?): Boolean = false

    /**
     * Izin yang benar-benar dipakai alur ride (C19/C20). Disimpan sebagai data
     * agar layar pengaturan keselamatan dan evidence memakai daftar yang sama —
     * tidak ada izin yang diminta tanpa alasan yang bisa dijelaskan.
     */
    val REQUIRED_PERMISSION_NOTES: List<String> = listOf(
        "Lokasi hanya dipakai selama perjalanan berjalan, untuk peta dan tombol darurat.",
        "Notifikasi dipakai untuk status driver, pengingat PIN naik, dan peringatan keselamatan.",
    )

    /** Alasan pembatalan yang ditawarkan (C12) — satu sumber di [RideCancellationPolicy]. */
    val CANCELLATION_REASONS: List<String> = RideCancellationPolicy.REASONS.map { it.id }

    /** Batal tersedia selama order belum on_trip (server tetap otoritatif). */
    fun canCancel(stage: RideFlowResolver.RideStage): Boolean = when (stage) {
        RideFlowResolver.RideStage.SEARCHING,
        RideFlowResolver.RideStage.WAITING_ARRIVAL,
        RideFlowResolver.RideStage.ARRIVED,
        -> true
        else -> false
    }
}
