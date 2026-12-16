package com.tembus.courier.domain

import com.tembus.courier.data.model.RideAudioRecordingMeta
import com.tembus.courier.data.model.RideAudioStatusView
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * F8: klien harus menolak tombol yang pasti ditolak server, dan menerima
 * kombinasi yang server terima. Setiap cabang di sini punya pasangan di
 * backend/order-service/internal/service/order_audio.go.
 */
class RideAudioPolicyTest {

    private fun status(
        enabled: Boolean = true,
        dualConsent: Boolean = true,
        customer: Boolean = true,
        courier: Boolean = true,
        recording: RideAudioRecordingMeta? = null
    ) = RideAudioStatusView(
        enabled = enabled,
        dualConsentRequired = dualConsent,
        retentionDays = 5,
        customerConsented = customer,
        courierConsented = courier,
        recording = recording
    )

    @Test
    fun `recording is allowed only while the trip is running`() {
        assertTrue(RideAudioPolicy.stageAllowsRecording(CourierStage.GOING_TO_PICKUP))
        assertTrue(RideAudioPolicy.stageAllowsRecording(CourierStage.ARRIVED_AT_PICKUP))
        assertTrue(RideAudioPolicy.stageAllowsRecording(CourierStage.PICKUP_PIN_LOCKED))
        assertTrue(RideAudioPolicy.stageAllowsRecording(CourierStage.IN_TRANSIT))
        assertFalse(RideAudioPolicy.stageAllowsRecording(CourierStage.PENDING_OFFER))
        assertFalse(RideAudioPolicy.stageAllowsRecording(CourierStage.DELIVERED))
        assertFalse(RideAudioPolicy.stageAllowsRecording(CourierStage.CANCELLED))
    }

    @Test
    fun `dual consent requires both parties`() {
        assertFalse(RideAudioPolicy.consentSatisfied(status(customer = true, courier = false)))
        assertFalse(RideAudioPolicy.consentSatisfied(status(customer = false, courier = true)))
        assertTrue(RideAudioPolicy.consentSatisfied(status()))
        assertTrue(RideAudioPolicy.consentSatisfied(status(dualConsent = false, courier = false)))
    }

    @Test
    fun `start is blocked when the flag is off or a recording already exists`() {
        assertFalse(RideAudioPolicy.canStart(status(enabled = false), CourierStage.IN_TRANSIT, busy = false))
        assertFalse(
            RideAudioPolicy.canStart(
                status(recording = RideAudioRecordingMeta(status = "RECORDING")),
                CourierStage.IN_TRANSIT,
                busy = false
            )
        )
        assertFalse(RideAudioPolicy.canStart(status(), CourierStage.IN_TRANSIT, busy = true))
        assertFalse(RideAudioPolicy.canStart(null, CourierStage.IN_TRANSIT, busy = false))
        assertTrue(RideAudioPolicy.canStart(status(), CourierStage.IN_TRANSIT, busy = false))
    }

    @Test
    fun `indicator follows the server status`() {
        assertTrue(
            RideAudioPolicy.isRecording(status(recording = RideAudioRecordingMeta(status = "RECORDING")))
        )
        assertFalse(
            RideAudioPolicy.isRecording(status(recording = RideAudioRecordingMeta(status = "UPLOADED")))
        )
        assertFalse(RideAudioPolicy.isRecording(null))
    }

    @Test
    fun `duration stays inside the server bounds`() {
        assertEquals(1L, RideAudioPolicy.durationSeconds(0))
        assertEquals(1L, RideAudioPolicy.durationSeconds(400))
        assertEquals(12L, RideAudioPolicy.durationSeconds(12_900))
        assertEquals(
            RideAudioPolicy.MAX_DURATION_SECONDS,
            RideAudioPolicy.durationSeconds(RideAudioPolicy.MAX_DURATION_SECONDS * 1000 + 5000)
        )
    }

    @Test
    fun `file name keeps the order id and drops path characters`() {
        assertEquals(
            "ride-audio-abc-123-1700000000000.m4a",
            RideAudioPolicy.fileName("abc-123", 1_700_000_000_000)
        )
        assertEquals(
            "ride-audio-abc-1700000000000.m4a",
            RideAudioPolicy.fileName("../abc/", 1_700_000_000_000)
        )
    }
}
