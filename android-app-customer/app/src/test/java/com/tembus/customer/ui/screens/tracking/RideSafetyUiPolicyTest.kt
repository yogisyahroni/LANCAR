package com.tembus.customer.ui.screens.tracking

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class RideSafetyUiPolicyTest {

    private val alerts = listOf(
        RideSafetyUiPolicy.SafetyAlert("route_deviation", detailKm = 2.4, createdAtMillis = 1_000L),
    )

    @Test
    fun pinVisibleOnlyForRideOrderAtDriverArrived() {
        assertTrue(
            RideSafetyUiPolicy.visibleBoardingPIN("ride_hailing", "driver_arrived", "4821"),
        )
        // Bukan ride → tidak tampil.
        assertFalse(RideSafetyUiPolicy.visibleBoardingPIN("on_demand", "driver_arrived", "4821"))
        // Status lain → tidak tampil (PIN habis setelah boarding).
        assertFalse(RideSafetyUiPolicy.visibleBoardingPIN("ride_hailing", "on_trip", "4821"))
        assertFalse(RideSafetyUiPolicy.visibleBoardingPIN("ride_hailing", "matched", "4821"))
        // PIN kosong → tidak tampil.
        assertFalse(RideSafetyUiPolicy.visibleBoardingPIN("ride_hailing", "driver_arrived", ""))
        assertFalse(RideSafetyUiPolicy.visibleBoardingPIN("ride_hailing", "driver_arrived", null))
    }

    @Test
    fun pinNeverLeaksThroughLog() {
        assertEquals("****", RideSafetyUiPolicy.redactBoardingPINForLog("4821"))
        assertEquals("****", RideSafetyUiPolicy.redactBoardingPINForLog(null))
    }

    @Test
    fun bannerOnlyDuringOnTripForRideOrders() {
        val now = 10 * 60 * 1000L
        assertNull(
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "ride_hailing", "driver_arrived", alerts, now, emptyMap(),
            ),
        )
        assertNull(
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "on_demand", "on_trip", alerts, now, emptyMap(),
            ),
        )
        assertEquals(
            alerts.first(),
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "ride_hailing", "on_trip", alerts, now, emptyMap(),
            ),
        )
    }

    @Test
    fun bannerDebouncesPerKindForFiveMinutes() {
        val shownAt = 10 * 60 * 1000L
        // 1 menit setelah tampil → ditekan.
        assertNull(
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "ride_hailing", "on_trip", alerts, shownAt + 60_000L, mapOf("route_deviation" to shownAt),
            ),
        )
        // Tepat 5 menit → boleh tampil lagi.
        assertEquals(
            alerts.first(),
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "ride_hailing", "on_trip", alerts, shownAt + RideSafetyUiPolicy.ALERT_BANNER_DEBOUNCE_MILLIS,
                mapOf("route_deviation" to shownAt),
            ),
        )
    }

    @Test
    fun latestAlertWinsAndUnknownKindsIgnored() {
        val newer = RideSafetyUiPolicy.SafetyAlert("no_movement", detailMin = 11, createdAtMillis = 5_000L)
        val selected = RideSafetyUiPolicy.selectSafetyAlertBanner(
            "ride_hailing", "on_trip", alerts + newer, 10 * 60 * 1000L, emptyMap(),
        )
        assertEquals(newer, selected)

        val unknownOnly = listOf(
            RideSafetyUiPolicy.SafetyAlert("brand_new_kind", createdAtMillis = 9_000L),
        )
        assertNull(
            RideSafetyUiPolicy.selectSafetyAlertBanner(
                "ride_hailing", "on_trip", unknownOnly, 10 * 60 * 1000L, emptyMap(),
            ),
        )
    }

    @Test
    fun bannerMessagesAreIndonesianAndKindSpecific() {
        assertTrue(
            RideSafetyUiPolicy.alertBannerMessage(
                RideSafetyUiPolicy.SafetyAlert("route_deviation", createdAtMillis = 0L),
            ).contains("menyimpang"),
        )
        assertTrue(
            RideSafetyUiPolicy.alertBannerMessage(
                RideSafetyUiPolicy.SafetyAlert("stopped_too_long", createdAtMillis = 0L),
            ).contains("berhenti"),
        )
        assertTrue(
            RideSafetyUiPolicy.alertBannerMessage(
                RideSafetyUiPolicy.SafetyAlert("no_movement", createdAtMillis = 0L),
            ).contains("pergerakan"),
        )
    }
}
