package com.tembus.customer.ui.screens.ride

import com.tembus.customer.data.model.RideQuote

/**
 * RH-023 (paket 06): kebijakan murni alur pemesanan ride. Semua keputusan
 * yang bisa dites unit ada di sini supaya ViewModel hanya menjalankan efek.
 *
 * Aturan dari lingkup RH-023:
 * - Klien TIDAK PERNAH menghitung atau mengirim harga; quote datang dari
 *   server (`PricingEstimateResponse`) dan punya masa berlaku.
 * - `Idempotency-Key` dibuat SEKALI per percobaan dan disimpan di draf agar
 *   stabil saat retry dan saat proses dimatikan sistem.
 * - Perubahan lokasi memicu quote ulang.
 */
object RideBookingPolicy {

    // Quote kedaluwarsa lebih cepat dari TTL server supaya pengguna tidak
    // mengonfirmasi dengan quote yang akan ditolak server beberapa detik
    // kemudian. UNVERIFIED (2.16 pola default konservatif).
    const val QUOTE_CLIENT_EXPIRY_MARGIN_MS: Long = 30_000L

    /** State alur booking yang dipakai layar. */
    enum class BookingState {
        PICK_LOCATIONS,      // C1/C2: pilih jemput dan tujuan
        LOADING_CLASSES,     // C3: mengambil daftar kelas
        NO_CLASSES,          // C3 kosong: tidak ada layanan untuk rute ini
        CLASS_SELECT,        // C3: kartu kelas siap dipilih
        LOADING_QUOTE,       // C3: quote untuk kelas terpilih dimuat
        CONFIRM,             // C4: konfirmasi dengan quote valid
        SUBMITTING,          // C4: tombol pesan disabled dengan spinner
        PAYMENT_FAILED,      // C14
        OFFLINE              // C15: tombol dinonaktifkan dengan pesan
    }

    /**
     * Kapan quote masih boleh dipakai untuk konfirmasi. Klien menambahkan
     * margin kecil agar tidak mengirim quote yang akan ditolak server.
     */
    fun isQuoteUsable(quote: RideQuote?, nowMillis: Long): Boolean {
        if (quote == null || quote.estimateId.isBlank()) return false
        val expiresAt = quote.expiresAt ?: return false
        val expiresMillis = parseIsoMillis(expiresAt) ?: return false
        return nowMillis + QUOTE_CLIENT_EXPIRY_MARGIN_MS < expiresMillis
    }

    /**
     * Fingerprint input quote (jemput + tujuan + kelas + promo). Dipakai untuk
     * memutuskan apakah lokasi berubah dan quote harus dimuat ulang — klien
     * TIDAK memakai fingerprint untuk menghitung harga.
     */
    fun quoteInputFingerprint(
        pickupLat: Double, pickupLng: Double,
        dropoffLat: Double, dropoffLng: Double,
        serviceClass: String,
        promoCode: String?,
    ): String = listOf(
        round6(pickupLat), round6(pickupLng),
        round6(dropoffLat), round6(dropoffLng),
        serviceClass.trim().uppercase(),
        promoCode?.trim()?.uppercase().orEmpty(),
    ).joinToString("|")

    /**
     * True bila input berubah sehingga quote lama tidak lagi berlaku dan
     * quote baru harus diminta dari server.
     */
    fun requiresRequote(oldFingerprint: String?, newFingerprint: String): Boolean =
        oldFingerprint.isNullOrBlank() || oldFingerprint != newFingerprint

    /**
     * Keputusan apakah tombol "Pesan sekarang" boleh aktif, dengan alasan
     * untuk pesan state error di layar.
     */
    data class ConfirmGate(val enabled: Boolean, val disabledReason: String? = null)

    fun evaluateConfirmGate(
        state: BookingState,
        isOnline: Boolean,
        inRideGeofence: Boolean,
        quote: RideQuote?,
        nowMillis: Long,
    ): ConfirmGate = when {
        !isOnline -> ConfirmGate(false, "offline")
        !inRideGeofence -> ConfirmGate(false, "outside_ride_geofence")
        state == BookingState.SUBMITTING -> ConfirmGate(false, "submitting")
        state == BookingState.PAYMENT_FAILED -> ConfirmGate(false, "payment_failed")
        !isQuoteUsable(quote, nowMillis) -> ConfirmGate(false, "quote_expired")
        else -> ConfirmGate(true)
    }

    /**
     * Idempotency key stabil per percobaan: bila draf sudah punya key, key
     * yang sama dipakai untuk retry (termasuk setelah process death karena
     * key disimpan di draf); key baru HANYA saat percobaan baru dimulai.
     */
    fun idempotencyKeyForAttempt(existingKey: String?, newKeyFactory: () -> String): String {
        val existing = existingKey?.trim().orEmpty()
        return existing.ifEmpty { newKeyFactory() }
    }

    /**
     * Percobaan baru HARUS menghasilkan key baru (misal setelah order gagal
     * dibuat dengan error fatal, atau pengguna mengubah quote).
     */
    fun shouldRotateIdempotencyKey(previousAttemptFailed: Boolean, quoteChanged: Boolean): Boolean =
        previousAttemptFailed || quoteChanged

    /** Nomor order ride valid untuk dilanjutkan ke layar pencarian. */
    fun isRideOrderCreated(orderId: String?, status: String?): Boolean =
        !orderId.isNullOrBlank() && !status.isNullOrBlank()

    private fun round6(value: Double): String = "%.6f".format(value)

    fun parseIsoMillis(iso: String): Long? = runCatching {
        java.time.Instant.parse(iso).toEpochMilli()
    }.getOrNull()
}
