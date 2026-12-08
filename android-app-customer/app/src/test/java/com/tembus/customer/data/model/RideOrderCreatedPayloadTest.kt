package com.tembus.customer.data.model

import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-023 C5: POST /api/v1/orders mengembalikan objek order langsung (`id`).
 * Test ini mengunci kontrak itu supaya order 201 tidak lagi terbaca gagal.
 */
class RideOrderCreatedPayloadTest {

    private val json = Json { ignoreUnknownKeys = true }

    @Test
    fun `flat order payload maps id to orderId`() {
        val raw = """
            {"id":"5c0b0b7e-1f9a-4c1f-9b5f-1f0e6a5f0a11","order_number":"TMBS0D5500",
             "status":"searching","boarding_pin":"4821","total_price_idr":85071,
             "pickup_address":"Senopati","dropoff_address":"Tambak"}
        """.trimIndent()

        val created = json.decodeFromString<RideOrderCreatedPayload>(raw).toCreated()

        assertEquals("5c0b0b7e-1f9a-4c1f-9b5f-1f0e6a5f0a11", created.orderId)
        assertEquals("TMBS0D5500", created.orderNumber)
        assertEquals("searching", created.status)
        assertEquals("4821", created.boardingPin)
        assertEquals(85071L, created.totalPriceIdr)
    }

    @Test
    fun `legacy order_id payload still resolves`() {
        val raw = """{"order_id":"abc-1","order_number":"TMBS1","status":"searching"}"""
        val created = json.decodeFromString<RideOrderCreatedPayload>(raw).toCreated()
        assertEquals("abc-1", created.orderId)
    }

    @Test
    fun `payload without any id yields blank orderId so the caller fails closed`() {
        val raw = """{"order_number":"TMBS1","status":"searching"}"""
        val created = json.decodeFromString<RideOrderCreatedPayload>(raw).toCreated()
        assertTrue(created.orderId.isBlank())
    }
}
