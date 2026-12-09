package com.tembus.courier.domain

/**
 * RH-027: everything a ride offer screen must decide, kept as pure functions so
 * the rules are testable without a device.
 *
 * The server is authoritative for every number here: the countdown comes from
 * the offer's `expires_at`, the payout from the offer snapshot, and the mode from
 * the dispatch decision. The client only decides presentation and whether the
 * accept button is live.
 */

/** Server dispatch modes (RH-005). Unknown keeps forward compatibility. */
enum class RideDispatchMode {
    STANDARD,
    THRESHOLD_PICKUP,
    CHAINED,
    UNKNOWN;

    companion object {
        fun fromServer(raw: String?): RideDispatchMode = when (raw?.trim()?.uppercase()) {
            "STANDARD" -> STANDARD
            "THRESHOLD_PICKUP" -> THRESHOLD_PICKUP
            "CHAINED" -> CHAINED
            else -> UNKNOWN
        }
    }
}

/**
 * A ride offer as the driver app receives it.
 *
 * `destinationArea` is deliberately the only destination field: decision 2.22
 * shows the area before accept and the full address only after the driver
 * commits. Carrying the full address here would make it impossible to enforce
 * that at the UI layer.
 */
data class RideOffer(
    val orderId: String,
    val orderNumber: String,
    val offerSeq: Int,
    val expiresAtMillis: Long,
    val pickupDistanceMeters: Int,
    val pickupEtaMinutes: Int,
    val tripDistanceKm: Double,
    val driverNetPayoutIdr: Int,
    val dispatchMode: RideDispatchMode = RideDispatchMode.STANDARD,
    val destinationArea: String = ""
)

/**
 * Why an accept did not succeed. The distinction that matters for RH-027: losing
 * the race to another driver is normal marketplace behaviour, not an error the
 * driver should see a red banner for.
 */
enum class RideAcceptFailure {
    ALREADY_ASSIGNED,
    OFFER_EXPIRED,
    DRIVER_NOT_ELIGIBLE,
    NETWORK,
    UNKNOWN
}

object RideOfferPolicy {

    /** Backend contract: 409 + this code means another driver won. */
    const val CODE_ALREADY_ASSIGNED = "ERR_ORDER_ALREADY_ASSIGNED"

    /**
     * Below this the offer is decorative: the driver cannot physically read the
     * card and slide to accept, so the button is disabled rather than letting
     * them start an accept that will fail.
     */
    const val MIN_ACTIONABLE_SECONDS = 1

    fun remainingSeconds(expiresAtMillis: Long, nowMillis: Long): Int {
        val remainingMs = (expiresAtMillis - nowMillis).coerceAtLeast(0L)
        return ((remainingMs + 999L) / 1000L).toInt()
    }

    /**
     * A driver may accept only while there is time left and no other blocking
     * condition is set (already accepting, ride capability missing, hour limit
     * reached).
     */
    fun canAccept(
        expiresAtMillis: Long,
        nowMillis: Long,
        acceptBlocked: Boolean,
        alreadyAccepting: Boolean = false
    ): Boolean {
        if (acceptBlocked || alreadyAccepting) return false
        return remainingSeconds(expiresAtMillis, nowMillis) >= MIN_ACTIONABLE_SECONDS
    }

    fun isChained(mode: RideDispatchMode): Boolean = mode == RideDispatchMode.CHAINED

    /**
     * Chained offers are worth explaining: the pickup is measured from where the
     * current trip ends, and there is no pickup incentive by design (RH-005).
     * Telling the driver that up front is cheaper than answering it in support.
     */
    fun chainedNotice(): String =
        "Perjalanan sambungan: penjemputan dihitung dari titik akhir trip kamu sekarang, tanpa bonus jemput."

    /**
     * Percentage of the accept window still left, for the countdown ring. Clamped
     * to 0..1 so a clock skew on the device cannot draw outside the ring.
     */
    fun remainingFraction(expiresAtMillis: Long, offeredAtMillis: Long, nowMillis: Long): Float {
        val total = (expiresAtMillis - offeredAtMillis).toFloat()
        if (total <= 0f) return 0f
        val left = (expiresAtMillis - nowMillis).toFloat()
        return (left / total).coerceIn(0f, 1f)
    }

    /**
     * A duplicate offer is the same order pushed again (retry, reconnect, or a
     * second FCM delivery). It must not reset the countdown or restart the
     * accept animation; a newer offer_seq for the same order is a re-offer and
     * does replace it.
     */
    fun isDuplicate(current: RideOffer?, incoming: RideOffer): Boolean {
        if (current == null) return false
        if (current.orderId != incoming.orderId) return false
        return incoming.offerSeq <= current.offerSeq
    }

    /**
     * Maps an accept failure to what the driver should read. Losing the race and
     * missing the window are ordinary outcomes and are worded like information,
     * not like a fault.
     */
    fun acceptFailureMessage(failure: RideAcceptFailure): String = when (failure) {
        RideAcceptFailure.ALREADY_ASSIGNED ->
            "Perjalanan ini sudah diambil driver lain. Kami carikan tawaran berikutnya."
        RideAcceptFailure.OFFER_EXPIRED ->
            "Waktu menerima tawaran sudah habis."
        RideAcceptFailure.DRIVER_NOT_ELIGIBLE ->
            "Kamu belum memenuhi syarat untuk perjalanan ini. Periksa status verifikasi dan jam online."
        RideAcceptFailure.NETWORK ->
            "Koneksi terputus saat menerima. Coba lagi."
        RideAcceptFailure.UNKNOWN ->
            "Tawaran gagal diterima."
    }

    /** Losing the race is not a fault, so it must not be styled as one. */
    fun isNeutralOutcome(failure: RideAcceptFailure): Boolean =
        failure == RideAcceptFailure.ALREADY_ASSIGNED || failure == RideAcceptFailure.OFFER_EXPIRED

    /**
     * Parses the error code the API returned into a failure kind. Anything the
     * app does not recognise stays UNKNOWN so a new server code never surfaces
     * as a crash or a silent success.
     */
    fun classifyAcceptError(code: String?, httpStatus: Int?): RideAcceptFailure = when {
        code.equals(CODE_ALREADY_ASSIGNED, ignoreCase = true) -> RideAcceptFailure.ALREADY_ASSIGNED
        code.equals("ERR_OFFER_EXPIRED", ignoreCase = true) -> RideAcceptFailure.OFFER_EXPIRED
        code.equals("ERR_DRIVER_NOT_ELIGIBLE", ignoreCase = true) -> RideAcceptFailure.DRIVER_NOT_ELIGIBLE
        httpStatus == 409 -> RideAcceptFailure.ALREADY_ASSIGNED
        httpStatus != null && httpStatus >= 500 -> RideAcceptFailure.NETWORK
        else -> RideAcceptFailure.UNKNOWN
    }

    /** Payout chip text. A zero payout is shown as such, never hidden. */
    fun payoutLabel(driverNetPayoutIdr: Int): String =
        "Rp" + driverNetPayoutIdr.toString().reversed().chunked(3).joinToString(".").reversed()

    /** Pickup line: distance and ETA are what the driver weighs the detour on. */
    fun pickupLabel(pickupDistanceMeters: Int, pickupEtaMinutes: Int): String {
        val distance = if (pickupDistanceMeters >= 1000) {
            String.format("%.1f km", pickupDistanceMeters / 1000.0)
        } else {
            "$pickupDistanceMeters m"
        }
        return "$distance · $pickupEtaMinutes mnt"
    }

    /** Trip line. Distance only before accept: the area is in the destination chip. */
    fun tripLabel(tripDistanceKm: Double): String = String.format("%.1f km perjalanan", tripDistanceKm)

    /** Destination chip before accept (decision 2.22: area, not full address). */
    fun destinationLabel(destinationArea: String): String =
        destinationArea.ifBlank { "Area tujuan ditampilkan setelah menerima" }

    /**
     * Derives an area from a full address so decision 2.22 can be honoured even when
     * the order payload only carries the street address.
     *
     * Indonesian addresses read coarse-to-fine as street, kelurahan, kecamatan, city,
     * so the street segment is dropped and at most the last two segments are kept.
     * That leaves "Kec. Setiabudi, Jakarta Selatan" — recognisable for routing
     * decisions, without the house number the passenger is standing in front of.
     */
    fun areaOnly(address: String): String {
        val segments = address.split(',').map { it.trim() }.filter { it.isNotEmpty() }
        return when {
            segments.isEmpty() -> ""
            segments.size == 1 -> segments.first()
            else -> segments.drop(1).takeLast(2).joinToString(", ")
        }
    }
}
