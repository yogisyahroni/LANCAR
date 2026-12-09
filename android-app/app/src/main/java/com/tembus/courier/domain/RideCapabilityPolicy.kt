package com.tembus.courier.domain

/**
 * RH-026: the driver's ride-hailing capability application, as the app needs it.
 *
 * The server owns the truth (courier capability rows + identity review). This
 * file only translates that into the five states a driver can act on, and keeps
 * the rules that must hold on the client regardless of what the server sends:
 * no raw NIK anywhere, no capture before consent, no endless resubmission.
 */

enum class RideApplicationState {
    NOT_STARTED,
    PENDING,
    NEEDS_FIX,
    REJECTED,
    APPROVED,
    EXPIRED
}

data class RideCapabilityApplication(
    val state: RideApplicationState = RideApplicationState.NOT_STARTED,
    /** Server-provided, already human-readable reasons. Rendered verbatim. */
    val rejectionReasons: List<String> = emptyList(),
    /** Attempts already spent (index 00 decision 2.15). */
    val attemptsUsed: Int = 0,
    val maxAttempts: Int = RideCapabilityPolicy.DEFAULT_MAX_ATTEMPTS,
    /** True when the case is queued for a human instead of the automatic path. */
    val inManualReview: Boolean = false,
    /** SIM/STNK/vehicle document expiry, epoch millis. Null = unknown. */
    val documentsExpireAtMillis: Long? = null,
    val vehicleClass: String = ""
)

object RideCapabilityPolicy {

    /** Index decision 2.15: three attempts, then a human reviews the case. */
    const val DEFAULT_MAX_ATTEMPTS = 3

    /**
     * Maps every server status the capability table can hold onto one of the five
     * driver-facing states. Anything unrecognised becomes NEEDS_FIX rather than
     * APPROVED: a server value the client does not understand must never be read
     * as permission to drive.
     */
    fun fromServerStatus(raw: String?, isEligible: Boolean? = null): RideApplicationState {
        if (isEligible == false) return RideApplicationState.NEEDS_FIX
        return when (raw?.trim()?.lowercase()) {
            null, "" -> RideApplicationState.NOT_STARTED
            "pending", "pending_review", "submitted", "in_review", "waiting_review" ->
                RideApplicationState.PENDING
            "rejected", "denied" -> RideApplicationState.REJECTED
            "needs_fix", "documents_ineligible", "incomplete", "resubmission_required",
            "vehicle_ineligible", "manual_review" -> RideApplicationState.NEEDS_FIX
            "enabled", "approved", "active", "verified" -> RideApplicationState.APPROVED
            "expired", "not_yet_effective", "suspended", "paused", "disabled" ->
                RideApplicationState.EXPIRED
            else -> RideApplicationState.NEEDS_FIX
        }
    }

    /**
     * Documents have their own expiry independent of the review outcome: an
     * approved driver whose SIM lapsed must stop taking trips.
     */
    fun isDocumentExpired(application: RideCapabilityApplication, nowMillis: Long): Boolean {
        val expiry = application.documentsExpireAtMillis ?: return false
        return nowMillis >= expiry
    }

    fun effectiveState(application: RideCapabilityApplication, nowMillis: Long): RideApplicationState {
        if (application.state == RideApplicationState.APPROVED && isDocumentExpired(application, nowMillis)) {
            return RideApplicationState.EXPIRED
        }
        return application.state
    }

    /** Only an approved driver with valid documents may receive ride offers. */
    fun canAcceptTrips(application: RideCapabilityApplication, nowMillis: Long): Boolean =
        effectiveState(application, nowMillis) == RideApplicationState.APPROVED

    fun attemptsRemaining(application: RideCapabilityApplication): Int =
        (application.maxAttempts - application.attemptsUsed).coerceAtLeast(0)

    /**
     * Resubmission is allowed while attempts remain and the case is not already
     * in a human queue. Once the limit is reached the driver is told to wait for
     * the manual review instead of being shown a button that will fail.
     */
    fun canResubmit(application: RideCapabilityApplication, nowMillis: Long): Boolean {
        if (application.inManualReview) return false
        val state = effectiveState(application, nowMillis)
        if (state == RideApplicationState.PENDING || state == RideApplicationState.APPROVED) return false
        return attemptsRemaining(application) > 0
    }

    fun statusHeadline(application: RideCapabilityApplication, nowMillis: Long): String =
        when (effectiveState(application, nowMillis)) {
            RideApplicationState.NOT_STARTED -> "Belum mendaftar ride"
            RideApplicationState.PENDING -> "Pengajuan sedang ditinjau"
            RideApplicationState.NEEDS_FIX -> "Perlu perbaikan"
            RideApplicationState.REJECTED -> "Pengajuan ditolak"
            RideApplicationState.APPROVED -> "Siap menerima perjalanan"
            RideApplicationState.EXPIRED -> "Dokumen kedaluwarsa"
        }

    /**
     * One sentence the driver can act on. Deliberately free of HTTP codes and
     * server jargon: a rejected application is a business outcome, not a bug.
     */
    fun statusDetail(application: RideCapabilityApplication, nowMillis: Long): String {
        val state = effectiveState(application, nowMillis)
        val attemptsLeft = attemptsRemaining(application)
        return when (state) {
            RideApplicationState.NOT_STARTED ->
                "Lengkapi kendaraan, STNK, SIM, KTP, dan verifikasi wajah untuk mulai menerima perjalanan."
            RideApplicationState.PENDING ->
                if (application.inManualReview) {
                    "Berkas kamu masuk antrean review manual. Tidak perlu mengirim ulang."
                } else {
                    "Berkas sudah diterima. Kamu akan diberi tahu setelah review selesai."
                }
            RideApplicationState.NEEDS_FIX ->
                if (application.inManualReview) {
                    "Berkas perlu ditinjau tim operasional. Kami hubungi kamu setelah pemeriksaan."
                } else if (attemptsLeft > 0) {
                    "Perbaiki berkas lalu kirim ulang. Sisa percobaan: $attemptsLeft."
                } else {
                    "Percobaan kirim ulang habis. Berkas akan ditinjau manual oleh tim operasional."
                }
            RideApplicationState.REJECTED ->
                if (attemptsLeft > 0) {
                    "Pengajuan ditolak. Perbaiki penyebabnya lalu ajukan ulang. Sisa percobaan: $attemptsLeft."
                } else {
                    "Pengajuan ditolak dan percobaan habis. Hubungi operasional bila kamu ingin mengajukan banding."
                }
            RideApplicationState.APPROVED ->
                "Kamu bisa menerima perjalanan selama online."
            RideApplicationState.EXPIRED ->
                "Perbarui SIM/STNK yang kedaluwarsa. Sampai diperbarui, perjalanan baru tidak bisa diterima."
        }
    }

    /** Rejection reasons are rendered as-is; an empty list must not leave a blank card. */
    fun reasonLines(application: RideCapabilityApplication): List<String> =
        application.rejectionReasons.map { it.trim() }.filter { it.isNotEmpty() }

    // --- privacy -------------------------------------------------------------

    /**
     * Indonesian NIK is 16 digits. Only the province/city prefix (first 4) and the
     * serial tail (last 4) are shown, which is enough for the driver to recognise
     * their own number without exposing it in a screenshot or a support thread.
     *
     * Non-digit or too-short input never echoes back: an unexpected shape is
     * masked entirely rather than partially guessed.
     */
    fun maskNik(raw: String?): String {
        val digits = raw?.filter { it.isDigit() } ?: return ""
        if (digits.length < 8) return if (digits.isEmpty()) "" else "••••"
        val head = digits.take(4)
        val tail = digits.takeLast(4)
        val hidden = "•".repeat((digits.length - 8).coerceAtLeast(4))
        return "$head$hidden$tail"
    }

    /**
     * Anything written to a device log or crash report goes through this. It is
     * the same mask on purpose: two functions would drift and one would eventually
     * leak.
     */
    fun redactNikForLog(raw: String?): String = maskNik(raw)

    /**
     * Index decision 2.14 / RH-010: biometric and identity processing needs an
     * explicit consent recorded before the first capture. Without it the capture
     * buttons stay closed, so the app can never upload data the driver did not
     * agree to.
     */
    const val CONSENT_VERSION = "ride-identity-consent-v1"

    fun consentCopy(): List<String> = listOf(
        "Kami memproses KTP, selfie, dan data wajah hanya untuk memverifikasi identitas pengemudi.",
        "NIK disimpan dalam bentuk pseudonim (HMAC); NIK mentah tidak disimpan di aplikasi ini.",
        "Foto dan hasil verifikasi disimpan sesuai kebijakan retensi dan tidak dipakai untuk iklan."
    )

    fun canStartIdentityCapture(consentRecorded: Boolean): Boolean = consentRecorded
}
