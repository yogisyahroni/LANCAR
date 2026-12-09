package com.tembus.courier.domain

import com.tembus.courier.data.model.Order
import com.tembus.courier.data.model.isRideHailingOrder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-028: the ride lifecycle inside the canonical resolver.
 *
 * Server truth is rideTransitions in
 * backend/order-service/internal/domain/order_state_machine_ride.go:
 * searching -> accepted -> driver_arrived -> on_trip -> completed, plus the
 * cancelled variants. Every status in that table gets a row here so a status the
 * driver app forgets to handle fails the build instead of showing a blank screen.
 */
class CourierFlowRideResolverTest {

    private fun ride(status: String) = Order(
        orderId = "RIDE-001",
        status = status,
        workflowRole = "on_demand",
        serviceCode = "ride_hailing",
        pickupAddress = "Jl. Sudirman 1",
        dropAddress = "Jl. Thamrin 2"
    )

    private fun resolveRide(
        status: String,
        boardingPinLockedUntilMillis: Long? = null,
        hasReservedNextTrip: Boolean = false,
        nowMillis: Long = 1_000_000L
    ) = CourierFlowResolver.resolve(
        order = ride(status),
        boardingPinLockedUntilMillis = boardingPinLockedUntilMillis,
        hasReservedNextTrip = hasReservedNextTrip,
        nowMillis = nowMillis
    )

    // --- every ride status maps to one correct action ------------------------

    @Test
    fun `searching ride is an offer waiting for accept`() {
        val flow = resolveRide("searching")

        assertEquals(CourierStage.PENDING_OFFER, flow.stage)
        assertEquals(CourierNextActionType.ACCEPT_OFFER, flow.nextAction.type)
        assertTrue(flow.targetIsPickup)
    }

    @Test
    fun `accepted ride navigates to pickup and confirms arrival`() {
        val flow = resolveRide("accepted")

        assertEquals(CourierStage.GOING_TO_PICKUP, flow.stage)
        assertEquals(CourierNextActionType.MARK_PICKUP_ARRIVED, flow.nextAction.type)
        assertEquals("driver_arrived", flow.nextAction.targetStatus)
        assertEquals("Jl. Sudirman 1", flow.activeAddress)
    }

    @Test
    fun `driver arrived ride asks for the boarding PIN and starts the trip`() {
        val flow = resolveRide("driver_arrived")

        assertEquals(CourierStage.PICKUP_PIN_REQUIRED, flow.stage)
        assertEquals(CourierNextActionType.VERIFY_BOARDING_PIN, flow.nextAction.type)
        // The server verifies the PIN *as* the driver_arrived -> on_trip edge, so
        // the PIN action must carry on_trip. A separate "start" call would invent
        // a state the backend does not have.
        assertEquals("on_trip", flow.nextAction.targetStatus)
    }

    @Test
    fun `on trip ride offers completion not proof of delivery`() {
        val flow = resolveRide("on_trip")

        assertEquals(CourierStage.IN_TRANSIT, flow.stage)
        assertEquals(CourierNextActionType.COMPLETE_RIDE, flow.nextAction.type)
        assertEquals("completed", flow.nextAction.targetStatus)
        // A ride never asks for a POD photo or signature.
        assertNotEquals(CourierNextActionType.CAPTURE_DELIVERY_PROOF, flow.nextAction.type)
        assertFalse(flow.targetIsPickup)
        assertEquals("Jl. Thamrin 2", flow.activeAddress)
    }

    @Test
    fun `completed ride has no next action`() {
        val flow = resolveRide("completed")

        assertEquals(CourierStage.DELIVERED, flow.stage)
        assertEquals(CourierNextActionType.NONE, flow.nextAction.type)
        assertTrue(flow.deliveryDone)
    }

    @Test
    fun `every cancelled variant ends the ride`() {
        listOf("cancelled", "cancelled_by_customer", "cancelled_by_driver", "cancelled_no_driver").forEach { status ->
            val flow = resolveRide(status)
            assertEquals("status=$status", CourierStage.CANCELLED, flow.stage)
            assertEquals("status=$status", CourierNextActionType.NONE, flow.nextAction.type)
        }
    }

    @Test
    fun `unknown ride status falls back to navigation instead of a blank screen`() {
        val flow = resolveRide("some_future_status")

        assertEquals(CourierStage.ASSIGNED, flow.stage)
        assertEquals(CourierNextActionType.NAVIGATE_TO_PICKUP, flow.nextAction.type)
    }

    // --- boarding PIN lock ---------------------------------------------------

    @Test
    fun `locked boarding PIN shows the locked stage instead of an endless retry`() {
        val flow = resolveRide(
            status = "driver_arrived",
            boardingPinLockedUntilMillis = 2_000_000L,
            nowMillis = 1_000_000L
        )

        assertEquals(CourierStage.PICKUP_PIN_LOCKED, flow.stage)
        assertEquals(CourierNextActionType.CONTACT_SUPPORT, flow.nextAction.type)
        // The driver must not be offered the PIN field again while locked.
        assertNotEquals(CourierNextActionType.VERIFY_BOARDING_PIN, flow.nextAction.type)
    }

    @Test
    fun `an expired PIN lock returns the driver to PIN entry`() {
        val flow = resolveRide(
            status = "driver_arrived",
            boardingPinLockedUntilMillis = 999_000L,
            nowMillis = 1_000_000L
        )

        assertEquals(CourierStage.PICKUP_PIN_REQUIRED, flow.stage)
        assertEquals(CourierNextActionType.VERIFY_BOARDING_PIN, flow.nextAction.type)
    }

    // --- chained reservation -------------------------------------------------

    @Test
    fun `a reserved next trip surfaces only after the current ride completes`() {
        val completed = resolveRide("completed", hasReservedNextTrip = true)
        assertEquals(CourierNextActionType.VIEW_RESERVED_TRIP, completed.nextAction.type)

        // While the trip is still running the driver must not be nudged to the
        // next one: that would ask for two trips at once.
        val onTrip = resolveRide("on_trip", hasReservedNextTrip = true)
        assertEquals(CourierNextActionType.COMPLETE_RIDE, onTrip.nextAction.type)
    }

    @Test
    fun `a completed ride without a reserved trip has nothing to show`() {
        val flow = resolveRide("completed", hasReservedNextTrip = false)
        assertEquals(CourierNextActionType.NONE, flow.nextAction.type)
    }

    // --- regression: other verticals are untouched ---------------------------

    @Test
    fun `a package order keeps the parcel flow even when a note mentions ride`() {
        val order = Order(
            orderId = "PKG-001",
            status = "pickup_arrived",
            workflowRole = "on_demand",
            serviceCode = "package",
            serviceName = "Kirim paket",
            pickupAddress = "Jl. A",
            dropAddress = "Jl. B"
        )

        val flow = CourierFlowResolver.resolve(
            order = order,
            faceVerifiedForPickup = true,
            pickupPhotoRequired = false
        )

        // Parcel flow: a scan is required before anything else. The ride branch
        // must not have taken over because "ride" appears nowhere.
        assertEquals(CourierStage.PICKUP_SCAN_REQUIRED, flow.stage)
        assertEquals(CourierNextActionType.SCAN_PICKUP, flow.nextAction.type)
    }

    @Test
    fun `food order keeps its own stages`() {
        val order = Order(
            orderId = "FOOD-001",
            status = "accepted",
            workflowRole = "on_demand",
            serviceCode = "food_delivery",
            serviceName = "Food delivery",
            pickupAddress = "Resto A",
            dropAddress = "Jl. C"
        )

        val flow = CourierFlowResolver.resolve(order, pickupPhotoRequired = false)

        assertEquals(CourierStage.GOING_TO_PICKUP, flow.stage)
        assertEquals(CourierNextActionType.MARK_PICKUP_ARRIVED, flow.nextAction.type)
        assertEquals("pickup_arrived", flow.nextAction.targetStatus)
    }

    @Test
    fun `ride detection needs the service identity, not the bare word ride`() {
        val packageWithRideInName = Order(
            orderId = "PKG-002",
            status = "accepted",
            workflowRole = "on_demand",
            serviceCode = "package",
            serviceName = "Paket sepeda ride on"
        )
        assertFalse(packageWithRideInName.isRideHailingOrder())

        assertTrue(ride("accepted").isRideHailingOrder())
    }
}
