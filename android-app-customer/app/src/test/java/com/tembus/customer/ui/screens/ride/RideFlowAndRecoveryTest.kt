package com.tembus.customer.ui.screens.ride

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-022 + RH-024 acceptance criteria (paket 06): kebijakan tracking ride,
 * event realtime tak berurutan, dan pemulihan setelah process death.
 */
class RideFlowAndRecoveryTest {

    @Test
    fun statusMapsToTheCanonicalStageFlow() {
        assertEquals(RideFlowResolver.RideStage.SEARCHING, RideFlowResolver.resolveStage("pending"))
        assertEquals(RideFlowResolver.RideStage.SEARCHING, RideFlowResolver.resolveStage("matched"))
        assertEquals(RideFlowResolver.RideStage.WAITING_ARRIVAL, RideFlowResolver.resolveStage("accepted"))
        assertEquals(RideFlowResolver.RideStage.ARRIVED, RideFlowResolver.resolveStage("driver_arrived"))
        assertEquals(RideFlowResolver.RideStage.ON_TRIP, RideFlowResolver.resolveStage("on_trip"))
        assertEquals(RideFlowResolver.RideStage.COMPLETE, RideFlowResolver.resolveStage("completed"))
        assertEquals(RideFlowResolver.RideStage.NO_DRIVER, RideFlowResolver.resolveStage("cancelled_no_driver"))
        assertEquals(RideFlowResolver.RideStage.CANCELLED, RideFlowResolver.resolveStage("cancelled_by_customer"))
        // Status yang belum dikenal tidak boleh crash.
        assertEquals(RideFlowResolver.RideStage.UNKNOWN, RideFlowResolver.resolveStage("future_status"))
        assertEquals(RideFlowResolver.RideStage.UNKNOWN, RideFlowResolver.resolveStage(null))
    }

    @Test
    fun outOfOrderRealtimeEventsAreIgnored() {
        // Event pertama diterima.
        assertTrue(RideFlowResolver.acceptEventVersion("o1", 5, null).accepted)
        // Event lama (versi lebih kecil) ditolak agar UI tidak mundur.
        assertFalse(RideFlowResolver.acceptEventVersion("o1", 4, 5).accepted)
        assertFalse(RideFlowResolver.acceptEventVersion("o1", 5, 5).accepted)
        // Versi baru diterima.
        assertTrue(RideFlowResolver.acceptEventVersion("o1", 6, 5).accepted)
        // Versi hilang tidak dipercaya.
        assertFalse(RideFlowResolver.acceptEventVersion("o1", 0, 5).accepted)
    }

    @Test
    fun onlyNonTerminalStagesAreRecoverable() {
        assertTrue(RideRecoveryPolicy.isRecoverable("pending"))
        assertTrue(RideRecoveryPolicy.isRecoverable("accepted"))
        assertTrue(RideRecoveryPolicy.isRecoverable("driver_arrived"))
        assertTrue(RideRecoveryPolicy.isRecoverable("on_trip"))
        assertFalse(RideRecoveryPolicy.isRecoverable("completed"))
        assertFalse(RideRecoveryPolicy.isRecoverable("cancelled_no_driver"))
        assertFalse(RideRecoveryPolicy.isRecoverable("cancelled"))
        assertFalse(RideRecoveryPolicy.isRecoverable(null))
    }

    @Test
    fun recoveryPicksTheMostAdvancedActiveRide() {
        val restored = RideRecoveryPolicy.selectActiveRide(
            listOf(
                RideRecoveryPolicy.ActiveRide("o1", "pending"),
                RideRecoveryPolicy.ActiveRide("o2", "on_trip"),
                RideRecoveryPolicy.ActiveRide("o3", "completed"),
            ),
        )
        assertEquals("o2", restored?.orderId)
    }

    @Test
    fun recoveryReturnsNullWhenNothingIsRecoverable() {
        assertNull(
            RideRecoveryPolicy.selectActiveRide(
                listOf(
                    RideRecoveryPolicy.ActiveRide("o1", "completed"),
                    RideRecoveryPolicy.ActiveRide("o2", "cancelled_no_driver"),
                ),
            ),
        )
        assertNull(RideRecoveryPolicy.selectActiveRide(emptyList()))
    }

    @Test
    fun serverIsAuthoritativeDuringReconciliation() {
        // Room bilang on_trip, server bilang completed → server menang (null).
        assertNull(
            RideRecoveryPolicy.reconcile(
                roomOrder = RideRecoveryPolicy.ActiveRide("o1", "on_trip"),
                serverOrder = null,
            ),
        )
        // Server punya ride aktif → dipakai apa pun kata Room.
        assertEquals(
            "o2",
            RideRecoveryPolicy.reconcile(
                roomOrder = RideRecoveryPolicy.ActiveRide("o1", "on_trip"),
                serverOrder = RideRecoveryPolicy.ActiveRide("o2", "accepted"),
            )?.orderId,
        )
        // Tidak ada keduanya → tidak ada pemulihan.
        assertNull(RideRecoveryPolicy.reconcile(null, null))
    }

    @Test
    fun searchTimeoutUsesTheConfiguredThreshold() {
        val started = 1_000_000L
        assertFalse(RideFlowResolver.searchTimedOut(started, started + 60_000L))
        assertTrue(RideFlowResolver.searchTimedOut(started, started + RideFlowResolver.SEARCH_TIMEOUT_MS))
        // Pencarian yang belum mulai tidak pernah timeout.
        assertFalse(RideFlowResolver.searchTimedOut(0, started + RideFlowResolver.SEARCH_TIMEOUT_MS))
    }

    @Test
    fun plateIsReadCharacterByCharacterForTalkBack() {
        assertEquals("B 1 2 3 4 C D E", RideFlowResolver.plateAccessibilityLabel("b-1234cde"))
    }
}
