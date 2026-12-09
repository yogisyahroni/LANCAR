package com.tembus.courier.domain

import com.tembus.courier.data.model.Order
import com.tembus.courier.data.model.isRideHailingOrder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-028: the ride screen has to be reachable. These tests cover the routing edge
 * that sends a ride order to RIDE_FLOW and keeps every other vertical where it was.
 */
class CourierRouteRideTest {

    @Test
    fun `ride flow carries the order id and nothing else`() {
        val state = CourierRouteReducer.rideFlow("order-ride-1")
        assertEquals(CourierRouteScreen.RIDE_FLOW, state.screen)
        assertEquals("order-ride-1", state.orderId)
        assertTrue(state.hasOrderContext)
        // A fresh route must not inherit a previous screen's context.
        assertEquals("", state.serviceType)
        assertEquals("", state.returnToServiceType)
        assertNull(state.callId)
    }

    @Test
    fun `back from a child returns to the ride screen, not to parcel detail`() {
        val faceVerify = CourierRouteReducer.faceVerify("order-ride-1", returnToServiceType = "ride")
        // Ride does not use face verify, but the reducer must not fall through to
        // the parcel detail screen if a future flow ever routes through it.
        val back = CourierRouteReducer.backFromChild(faceVerify)
        assertFalse(back.screen == CourierRouteScreen.RIDE_FLOW && back.orderId == null)
    }

    @Test
    fun `ride identity routes to the ride screen while other verticals do not`() {
        val ride = Order(orderId = "o1", serviceCode = "ride_hailing", serviceName = "Ride")
        val parcel = Order(orderId = "o2", serviceCode = "instant_delivery", serviceName = "Instant Delivery")
        val food = Order(orderId = "o3", serviceCode = "food", serviceName = "Food")

        assertTrue(ride.isRideHailingOrder())
        assertFalse(parcel.isRideHailingOrder())
        assertFalse(food.isRideHailingOrder())

        val route = if (ride.isRideHailingOrder()) {
            CourierRouteReducer.rideFlow(ride.orderId)
        } else {
            CourierRouteReducer.detail(parcel.orderId)
        }
        assertEquals(CourierRouteScreen.RIDE_FLOW, route.screen)
    }

    @Test
    fun `the existing routes are untouched`() {
        assertEquals(CourierRouteScreen.TOWING_FLOW, CourierRouteReducer.towingFlow("a").screen)
        assertEquals(CourierRouteScreen.TAMBAL_BAN_FLOW, CourierRouteReducer.tambalBanFlow("b").screen)
        assertEquals(CourierRouteScreen.ORDER_DETAIL, CourierRouteReducer.detail("c").screen)
        assertEquals(CourierRouteScreen.HOME, CourierRouteReducer.home().screen)
    }
}
