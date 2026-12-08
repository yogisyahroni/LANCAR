package com.tembus.customer.ui.screens.ride

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-024 butir 8: keempat notifikasi ride punya pesan, pengingat PIN hanya
 * pada driver tiba, dan tipe vertikal lain tidak direbut.
 */
class RideNotificationPolicyTest {

    private val rideTypes = listOf(
        RideNotificationPolicy.DRIVER_FOUND,
        RideNotificationPolicy.DRIVER_ARRIVED,
        RideNotificationPolicy.TRIP_STARTED,
        RideNotificationPolicy.TRIP_COMPLETED,
        RideNotificationPolicy.CANCELLED,
    )

    @Test
    fun everyRideTypeHasATitleAndBody() {
        rideTypes.forEach { type ->
            val message = RideNotificationPolicy.messageFor(type)
            assertNotNull(type, message)
            assertTrue(type, message!!.title.isNotBlank())
            assertTrue(type, message.body.isNotBlank())
        }
    }

    @Test
    fun driverArrivedRemindsTheBoardingPinButNeverReadsItFromThePayload() {
        // RH-011: PIN tidak boleh berasal dari payload push. Payload yang
        // membawa "boarding_pin" harus DIABAIKAN supaya push palsu tidak bisa
        // menampilkan PIN yang salah ke penumpang.
        val message = RideNotificationPolicy.messageFor(
            RideNotificationPolicy.DRIVER_ARRIVED,
            mapOf("boarding_pin" to "4821"),
        )
        assertTrue(message!!.body.contains("PIN"))
        assertTrue(!message.body.contains("4821"))
    }

    @Test
    fun driverArrivedWithoutPinStillGivesAnInstruction() {
        val message = RideNotificationPolicy.messageFor(RideNotificationPolicy.DRIVER_ARRIVED)
        assertTrue(message!!.body.contains("PIN"))
    }

    @Test
    fun otherVerticalsAndMissingTypesAreNotHijacked() {
        assertNull(RideNotificationPolicy.messageFor("order_cancelled"))
        assertNull(RideNotificationPolicy.messageFor(null))
    }

    @Test
    fun messagesStayDistinctPerStage() {
        val titles = rideTypes.map { RideNotificationPolicy.messageFor(it)!!.title }
        assertEquals(titles.size, titles.toSet().size)
    }
}
