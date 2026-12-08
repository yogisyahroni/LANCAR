package com.tembus.customer.ui.screens.tracking

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/**
 * UX-TRK-1: hint stall hanya muncul saat kurir berposisi, ada data waktu
 * perubahan posisi, dan melewati threshold — tanpa menyimpulkan penyebab.
 */
class CourierStallPolicyTest {

    private val tenMinutesMs = CourierStallPolicy.DEFAULT_STALL_THRESHOLD_MS

    @Test
    fun noHintWithoutCourierLocation() {
        assertNull(
            CourierStallPolicy.stallHint(
                hasCourierLocation = false,
                positionChangedAtMs = 0L,
                nowMs = tenMinutesMs,
            )
        )
    }

    @Test
    fun noHintWithoutPositionTimestamp() {
        assertNull(
            CourierStallPolicy.stallHint(
                hasCourierLocation = true,
                positionChangedAtMs = null,
                nowMs = tenMinutesMs,
            )
        )
    }

    @Test
    fun noHintBeforeThreshold() {
        assertNull(
            CourierStallPolicy.stallHint(
                hasCourierLocation = true,
                positionChangedAtMs = 1_000L,
                nowMs = 1_000L + tenMinutesMs - 1,
            )
        )
    }

    @Test
    fun hintAfterThresholdWithExactCopy() {
        val hint = CourierStallPolicy.stallHint(
            hasCourierLocation = true,
            positionChangedAtMs = 1_000L,
            nowMs = 1_000L + tenMinutesMs,
        )
        assertEquals(
            "Kurir belum bergerak beberapa waktu terakhir. Butuh bantuan? Hubungi kurir lewat chat atau telepon.",
            hint
        )
    }

    @Test
    fun freshPositionResetDoesNotHint() {
        assertNull(
            CourierStallPolicy.stallHint(
                hasCourierLocation = true,
                positionChangedAtMs = 5_000L,
                nowMs = 4_000L, // clock regress / posisi baru saja berubah
            )
        )
    }
}
