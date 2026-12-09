package com.tembus.courier.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-027: offer policy for ride-hailing. These are the rules that decide whether
 * the accept button is live, what the driver reads when they lose the race, and
 * what a duplicate delivery of the same offer does.
 */
class RideOfferPolicyTest {

    private fun offer(
        orderId: String = "RIDE-1",
        offerSeq: Int = 1,
        expiresAtMillis: Long = 20_000L,
        dispatchMode: RideDispatchMode = RideDispatchMode.STANDARD
    ) = RideOffer(
        orderId = orderId,
        orderNumber = "TMB-$orderId",
        offerSeq = offerSeq,
        expiresAtMillis = expiresAtMillis,
        pickupDistanceMeters = 1800,
        pickupEtaMinutes = 6,
        tripDistanceKm = 7.4,
        driverNetPayoutIdr = 21_500,
        dispatchMode = dispatchMode,
        destinationArea = "Kuningan"
    )

    // --- countdown and accept window ----------------------------------------

    @Test
    fun `countdown rounds up and never goes negative`() {
        assertEquals(12, RideOfferPolicy.remainingSeconds(20_000L, 8_001L))
        assertEquals(1, RideOfferPolicy.remainingSeconds(20_000L, 19_001L))
        assertEquals(0, RideOfferPolicy.remainingSeconds(20_000L, 20_000L))
        assertEquals(0, RideOfferPolicy.remainingSeconds(20_000L, 30_000L))
    }

    @Test
    fun `expired offer cannot be accepted`() {
        assertFalse(RideOfferPolicy.canAccept(expiresAtMillis = 20_000L, nowMillis = 20_000L, acceptBlocked = false))
        assertFalse(RideOfferPolicy.canAccept(expiresAtMillis = 20_000L, nowMillis = 25_000L, acceptBlocked = false))
    }

    @Test
    fun `a live offer is acceptable until the last second`() {
        assertTrue(RideOfferPolicy.canAccept(expiresAtMillis = 20_000L, nowMillis = 19_001L, acceptBlocked = false))
        assertTrue(RideOfferPolicy.canAccept(expiresAtMillis = 20_000L, nowMillis = 0L, acceptBlocked = false))
    }

    @Test
    fun `capability or hour-limit block wins over a live countdown`() {
        assertFalse(RideOfferPolicy.canAccept(expiresAtMillis = 20_000L, nowMillis = 1_000L, acceptBlocked = true))
    }

    @Test
    fun `an in-flight accept cannot be started twice`() {
        // Double-tapping accept used to mean two accept calls for one offer.
        assertFalse(
            RideOfferPolicy.canAccept(
                expiresAtMillis = 20_000L,
                nowMillis = 1_000L,
                acceptBlocked = false,
                alreadyAccepting = true
            )
        )
    }

    @Test
    fun `countdown ring is clamped between zero and one`() {
        assertEquals(0.5f, RideOfferPolicy.remainingFraction(20_000L, 0L, 10_000L), 0.001f)
        // Device clock ahead of the server must not draw outside the ring.
        assertEquals(0f, RideOfferPolicy.remainingFraction(20_000L, 0L, 40_000L), 0.001f)
        // A window with no duration at all cannot be drawn.
        assertEquals(0f, RideOfferPolicy.remainingFraction(20_000L, 20_000L, 20_000L), 0.001f)
    }

    // --- CHAINED ------------------------------------------------------------

    @Test
    fun `chained mode is recognised from the server value`() {
        assertEquals(RideDispatchMode.CHAINED, RideDispatchMode.fromServer("chained"))
        assertEquals(RideDispatchMode.CHAINED, RideDispatchMode.fromServer(" CHAINED "))
        assertTrue(RideOfferPolicy.isChained(RideDispatchMode.fromServer("CHAINED")))
    }

    @Test
    fun `an unknown mode from a newer server stays safe`() {
        assertEquals(RideDispatchMode.UNKNOWN, RideDispatchMode.fromServer("BATCH_OPTIMISED"))
        assertEquals(RideDispatchMode.UNKNOWN, RideDispatchMode.fromServer(null))
        assertFalse(RideOfferPolicy.isChained(RideDispatchMode.UNKNOWN))
    }

    @Test
    fun `chained offers carry an explanation`() {
        assertTrue(RideOfferPolicy.chainedNotice().contains("tanpa bonus jemput"))
    }

    // --- duplicate offers ----------------------------------------------------

    @Test
    fun `the same offer delivered twice does not restart the countdown`() {
        val current = offer(offerSeq = 3)
        assertTrue(RideOfferPolicy.isDuplicate(current, offer(offerSeq = 3)))
        assertTrue(RideOfferPolicy.isDuplicate(current, offer(offerSeq = 2)))
    }

    @Test
    fun `a higher offer sequence is a re-offer and must be shown`() {
        val current = offer(offerSeq = 3)
        assertFalse(RideOfferPolicy.isDuplicate(current, offer(offerSeq = 4)))
    }

    @Test
    fun `a different order is never a duplicate`() {
        assertFalse(RideOfferPolicy.isDuplicate(offer(orderId = "A"), offer(orderId = "B")))
        assertFalse(RideOfferPolicy.isDuplicate(null, offer()))
    }

    // --- race loss and failure wording --------------------------------------

    @Test
    fun `losing the race maps to a neutral message, not an error`() {
        val failure = RideOfferPolicy.classifyAcceptError("ERR_ORDER_ALREADY_ASSIGNED", 409)
        assertEquals(RideAcceptFailure.ALREADY_ASSIGNED, failure)
        assertTrue(RideOfferPolicy.isNeutralOutcome(failure))
        assertTrue(RideOfferPolicy.acceptFailureMessage(failure).contains("driver lain"))
    }

    @Test
    fun `a 409 without a known code is still a lost race`() {
        assertEquals(RideAcceptFailure.ALREADY_ASSIGNED, RideOfferPolicy.classifyAcceptError(null, 409))
    }

    @Test
    fun `expiry and ineligibility are told apart`() {
        assertEquals(RideAcceptFailure.OFFER_EXPIRED, RideOfferPolicy.classifyAcceptError("ERR_OFFER_EXPIRED", 410))
        assertEquals(
            RideAcceptFailure.DRIVER_NOT_ELIGIBLE,
            RideOfferPolicy.classifyAcceptError("ERR_DRIVER_NOT_ELIGIBLE", 403)
        )
        // Ineligibility is a real blocker, so it is not a neutral outcome.
        assertFalse(RideOfferPolicy.isNeutralOutcome(RideAcceptFailure.DRIVER_NOT_ELIGIBLE))
    }

    @Test
    fun `server errors and unknown codes never read as success`() {
        assertEquals(RideAcceptFailure.NETWORK, RideOfferPolicy.classifyAcceptError(null, 503))
        assertEquals(RideAcceptFailure.UNKNOWN, RideOfferPolicy.classifyAcceptError("SOMETHING_NEW", 400))
    }

    // --- presentation -------------------------------------------------------

    @Test
    fun `payout is formatted in Rupiah with thousand separators`() {
        assertEquals("Rp21.500", RideOfferPolicy.payoutLabel(21_500))
        assertEquals("Rp0", RideOfferPolicy.payoutLabel(0))
        assertEquals("Rp1.250.000", RideOfferPolicy.payoutLabel(1_250_000))
    }

    @Test
    fun `pickup label shows metres under a kilometre and kilometres above`() {
        assertEquals("850 m · 3 mnt", RideOfferPolicy.pickupLabel(850, 3))
        assertEquals("1.8 km · 6 mnt", RideOfferPolicy.pickupLabel(1800, 6))
    }

    @Test
    fun `destination before accept is an area, never a full address`() {
        assertEquals("Kuningan", RideOfferPolicy.destinationLabel("Kuningan"))
        // No area yet: say so instead of leaking a street address.
        assertTrue(RideOfferPolicy.destinationLabel("").contains("setelah menerima"))
    }

    // --- area derivation (decision 2.22) ------------------------------------

    @Test
    fun `a full address is reduced to its area without the street`() {
        val area = RideOfferPolicy.areaOnly(
            "Jl. Jenderal Sudirman No. 52, Karet Semanggi, Setiabudi, Jakarta Selatan"
        )
        assertEquals("Setiabudi, Jakarta Selatan", area)
        assertFalse(area.contains("Sudirman"))
        assertFalse(area.contains("52"))
    }

    @Test
    fun `a short address keeps what it has instead of inventing segments`() {
        assertEquals("Kuningan", RideOfferPolicy.areaOnly("Kuningan"))
        assertEquals("Kuningan", RideOfferPolicy.areaOnly("Jl. Rasuna Said, Kuningan"))
        assertEquals("", RideOfferPolicy.areaOnly(""))
        assertEquals("", RideOfferPolicy.areaOnly("  ,  , "))
    }
}
