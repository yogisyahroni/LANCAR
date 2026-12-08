package com.tembus.customer.ui.screens.tracking

/**
 * UX-TRK-1: deteksi kurir yang tidak bergerak dalam waktu lama selama order
 * aktif, murni dari data yang sudah dimiliki klien (posisi kurir + waktu).
 *
 * Aturan agar tidak false alarm:
 * - Hanya relevan saat ada posisi kurir (order sudah berjalan).
 * - Threshold default 10 menit tanpa perubahan posisi.
 * - Tidak pernah menyimpulkan penyebab (bukan "kurir lalai") — copy hanya
 *   menawarkan bantuan; kebenaran operasional tetap di server.
 */
object CourierStallPolicy {
    const val DEFAULT_STALL_THRESHOLD_MS: Long = 10 * 60_000L

    fun stallHint(
        hasCourierLocation: Boolean,
        positionChangedAtMs: Long?,
        nowMs: Long,
        thresholdMs: Long = DEFAULT_STALL_THRESHOLD_MS,
    ): String? {
        if (!hasCourierLocation) return null
        val changedAt = positionChangedAtMs ?: return null
        if (changedAt <= 0L || nowMs <= changedAt) return null
        return if (nowMs - changedAt >= thresholdMs) {
            "Kurir belum bergerak beberapa waktu terakhir. Butuh bantuan? Hubungi kurir lewat chat atau telepon."
        } else {
            null
        }
    }
}
