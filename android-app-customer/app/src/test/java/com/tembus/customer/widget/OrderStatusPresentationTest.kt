package com.tembus.customer.widget

import com.tembus.customer.data.model.Order
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class OrderStatusPresentationTest {

    private fun order(
        status: String = "picking_up",
        etaMinutes: Int? = null,
        orderId: String = "order-1",
    ) = Order(
        orderId = orderId,
        orderNumber = "TEMBUS-SECRET-001",
        status = status,
        pickupAddress = "Jl Pickup Rahasia 1",
        dropAddress = "Jl Tujuan Rahasia 2",
        customerName = "Nama Rahasia",
    ).apply { this.etaMinutes = etaMinutes }

    private val plusMinus = "\u00B1"
    private val dot = " \u00B7 "

    @Test
    fun `no order renders the empty state`() {
        val snapshot = OrderStatusPresentation.build(null)
        assertFalse(snapshot.hasActiveOrder)
        assertEquals(OrderStatusPresentation.EMPTY_TITLE, snapshot.title)
        assertEquals(OrderStatusPresentation.EMPTY_BODY, snapshot.body)
        assertEquals("", snapshot.orderId)
    }

    @Test
    fun `terminal order renders the empty state`() {
        listOf("delivered", "completed", "cancelled", "failed", "no_courier_found").forEach { status ->
            val snapshot = OrderStatusPresentation.build(order(status = status))
            assertFalse("$status must not count as active", snapshot.hasActiveOrder)
            assertEquals(OrderStatusPresentation.EMPTY_BODY, snapshot.body)
        }
    }

    @Test
    fun `active order shows Indonesian status and ETA`() {
        val snapshot = OrderStatusPresentation.build(
            order(status = "picking_up", etaMinutes = 12),
            trackingEtaMinutes = null,
        )
        assertTrue(snapshot.hasActiveOrder)
        assertEquals("order-1", snapshot.orderId)
        assertEquals("Kurir menuju pickup$dot$plusMinus" + "12 mnt", snapshot.body)
        assertEquals(55, snapshot.progressPercent)
    }

    @Test
    fun `tracking status and ETA win over history snapshot`() {
        val snapshot = OrderStatusPresentation.build(
            order(status = "accepted", etaMinutes = 40),
            trackingEtaMinutes = 7,
            trackingStatus = "in_transit",
        )
        assertEquals("Dalam perjalanan$dot$plusMinus" + "7 mnt", snapshot.body)
        assertEquals(80, snapshot.progressPercent)
    }

    @Test
    fun `blank tracking status falls back to the order status`() {
        val snapshot = OrderStatusPresentation.build(
            order(status = "accepted"),
            trackingStatus = "   ",
        )
        assertEquals("Kurir ditugaskan", snapshot.statusLabel)
    }

    @Test
    fun `eta formatting handles minutes, whole hours, and mixed hours`() {
        assertEquals("Perkiraan tiba menyusul", OrderStatusPresentation.etaLabel(null))
        assertEquals("Perkiraan tiba menyusul", OrderStatusPresentation.etaLabel(0))
        assertEquals(plusMinus + "1 mnt", OrderStatusPresentation.etaLabel(1))
        assertEquals(plusMinus + "59 mnt", OrderStatusPresentation.etaLabel(59))
        assertEquals(plusMinus + "1 jam", OrderStatusPresentation.etaLabel(60))
        assertEquals(plusMinus + "2 jam", OrderStatusPresentation.etaLabel(120))
        assertEquals(plusMinus + "1 jam 30 mnt", OrderStatusPresentation.etaLabel(90))
    }

    @Test
    fun `widget and lock-screen text carry no personal data`() {
        val snapshot = OrderStatusPresentation.build(order(status = "in_transit", etaMinutes = 9))
        val rendered = "${snapshot.title} ${snapshot.body}"
        listOf("TEMBUS-SECRET-001", "Nama Rahasia", "Jl Pickup", "Jl Tujuan").forEach { secret ->
            assertFalse("leaked: $secret", rendered.contains(secret))
        }
    }

    @Test
    fun `widget deep link targets the tracking screen of the active order`() {
        assertEquals("tembus://orders/abc-123/tracking", OrderStatusWidget.trackingUri("abc-123"))
    }
}
