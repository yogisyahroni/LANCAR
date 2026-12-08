package com.tembus.customer.data.model

import kotlinx.serialization.builtins.ListSerializer
import kotlinx.serialization.json.Json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * UX-BKG-4 regression fixture: respons riil `POST /customer/orders/calculate-all`
 * dari stack lokal (2026-12-09, gateway 18080) harus bisa di-decode penuh oleh
 * model `PriceBreakdown` dengan konfigurasi Json yang sama dengan NetworkModule.
 * Jika parse gagal (field mismatch / tipe salah), booking tidak pernah menampilkan
 * harga walaupun API mengembalikan 200 dengan estimasi valid — persis gejala yang
 * ditemukan saat walkthrough runtime (harga tetap "-").
 */
class CalculateAllResponseParseTest {

    private val json = Json {
        ignoreUnknownKeys = true
        isLenient = false
        encodeDefaults = true
        coerceInputValues = true
    }

    @Test
    fun `respons calculate-all lokal ter-decode penuh dan lolos gate hasRoadRoute`() {
        val raw = javaClass.getResourceAsStream("/calculate_all_fixture.json")!!
            .bufferedReader().readText()
        val body = json.decodeFromString(
            CustomerBulkPriceEstimateResponse.serializer(),
            raw
        )
        assertTrue(body.success)
        assertEquals(6, body.data.size)

        val first = body.data.first()
        // Gate hasRoadRoute di BookingViewModel: polyline non-blank, provider bukan
        // haversine, dan distance_km > 0.
        val snapshot = first.routeSnapshot
        assertNotNull("route_snapshot tidak boleh null", snapshot)
        assertNotNull("route_polyline tidak boleh kosong", snapshot?.routePolyline)
        assertTrue(snapshot!!.routePolyline!!.isNotBlank())
        assertTrue(!snapshot.provider.contains("haversine", ignoreCase = true))
        assertTrue(first.distanceKm > 0.0)
        assertTrue(first.totalPriceIdr > 0)
    }
}
