package com.tembus.courier.domain

import com.tembus.courier.data.model.Order
import com.tembus.courier.ui.screens.ride.toRideOffer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-027: the offer the driver sees must be a faithful projection of the order.
 * The two things that must never leak through this mapping are the passenger's
 * street address and an invented accept deadline.
 */
class RideOfferAdapterTest {

    private fun order(
        number: String? = "RIDE-0007",
        seq: Int? = 3,
        drop: String = "Jl. MH Thamrin No. 1, Menteng, Jakarta Pusat"
    ) = Order(
        orderId = "order-1",
        orderNumber = number,
        serviceCode = "ride_hailing",
        status = "searching",
        dropAddress = drop,
        distance = "7.4",
        sequenceNo = seq,
        offerExpiresAt = seq?.let { 30_000L }
    )

    @Test
    fun `the offer carries the order identity and payout`() {
        val offer = order().toRideOffer(nowMillis = 1_000L)
        assertEquals("order-1", offer.orderId)
        assertEquals("RIDE-0007", offer.orderNumber)
        assertEquals(3, offer.offerSeq)
        // Window comes from the server's offer_expires_at, not from the client.
        assertEquals(30_000L, offer.expiresAtMillis)
        assertEquals(7.4, offer.tripDistanceKm, 0.0001)
    }

    @Test
    fun `a missing order number falls back to a short id instead of a blank card`() {
        val offer = order(number = "  ").toRideOffer(nowMillis = 1_000L)
        assertFalse(offer.orderNumber.isBlank())
        assertTrue(offer.orderNumber.length <= 8)
    }

    @Test
    fun `the destination is an area, not the passenger street`() {
        val offer = order().toRideOffer(nowMillis = 1_000L)
        assertEquals("Menteng, Jakarta Pusat", offer.destinationArea)
        assertFalse(offer.destinationArea.contains("Thamrin"))
        assertFalse(offer.destinationArea.contains("No. 1"))
    }

    @Test
    fun `the dispatch mode is read from the server value`() {
        assertEquals(
            RideDispatchMode.CHAINED,
            order().toRideOffer(nowMillis = 1_000L, dispatchMode = "chained").dispatchMode
        )
        assertEquals(
            RideDispatchMode.UNKNOWN,
            order().toRideOffer(nowMillis = 1_000L, dispatchMode = "something_new").dispatchMode
        )
        // A server that sends no mode must not be read as a STANDARD decision:
        // UNKNOWN keeps the chained badge off without claiming an intent.
        assertEquals(
            RideDispatchMode.UNKNOWN,
            order().toRideOffer(nowMillis = 1_000L).dispatchMode
        )
    }

    @Test
    fun `negative pickup numbers are clamped instead of shown`() {
        val offer = order().toRideOffer(
            nowMillis = 1_000L,
            pickupDistanceMeters = -5,
            pickupEtaMinutes = -2
        )
        assertEquals(0, offer.pickupDistanceMeters)
        assertEquals(0, offer.pickupEtaMinutes)
    }

    @Test
    fun `an order without a sequence number is still a valid offer`() {
        val offer = order(seq = null).toRideOffer(nowMillis = 1_000L)
        assertEquals(0, offer.offerSeq)
    }
}
