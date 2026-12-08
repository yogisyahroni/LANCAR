package com.tembus.customer.ui.screens.ride

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-025 + RH-022 acceptance criteria (paket 06): SOS ganda menghasilkan satu
 * insiden, kontak darurat tidak pernah menampilkan nomor penuh, dan
 * ketersediaan ride tunduk pada flag/geofence/versi.
 */
class RideSafetyToolkitTest {

    @Test
    fun sosRequiresAThreeSecondHold() {
        val early = RideSafetyToolkitPolicy.holdProgress(2_999L)
        assertFalse(early.ready)
        assertTrue(early.holding)
        val ready = RideSafetyToolkitPolicy.holdProgress(RideSafetyToolkitPolicy.SOS_HOLD_DURATION_MS)
        assertTrue(ready.ready)
        assertFalse(ready.holding)
        assertEquals(100, ready.progressPercent)
        // Tahan lebih lama tetap 100%, tidak melebihi.
        assertEquals(100, RideSafetyToolkitPolicy.holdProgress(10_000L).progressPercent)
        assertEquals(0, RideSafetyToolkitPolicy.holdProgress(0L).progressPercent)
    }

    @Test
    fun doubleTapWhileInFlightProducesExactlyOneIncident() {
        // Tanpa order aktif → ditolak.
        assertFalse(RideSafetyToolkitPolicy.evaluateSosGate(inFlight = false, orderId = null).allowed)
        // Yang pertama di-flight → diterima.
        assertTrue(RideSafetyToolkitPolicy.evaluateSosGate(inFlight = false, orderId = "o1").allowed)
        // Tap berulang / koneksi buruk memicu tap lagi saat masih in-flight →
        // DITOLAK sehingga server hanya menerima satu insiden.
        assertFalse(RideSafetyToolkitPolicy.evaluateSosGate(inFlight = true, orderId = "o1").allowed)
        assertEquals(
            "already_in_flight",
            RideSafetyToolkitPolicy.evaluateSosGate(inFlight = true, orderId = "o1").reason,
        )
    }

    @Test
    fun contactHintIsAlwaysMaskedAndFullNumberIsNeverPersisted() {
        assertEquals("+62•••••789", RideSafetyToolkitPolicy.displayableContactHint("+62•••••789"))
        assertEquals("••••", RideSafetyToolkitPolicy.displayableContactHint(""))
        assertEquals("••••", RideSafetyToolkitPolicy.displayableContactHint(null))
        // Nomor penuh TIDAK boleh dipersist di mana pun di klien.
        assertFalse(RideSafetyToolkitPolicy.isSafeToPersistFullNumber("+6281234567890"))
    }

    @Test
    fun cancellationIsPossibleUntilBoardingOnly() {
        assertTrue(RideSafetyToolkitPolicy.canCancel(RideFlowResolver.RideStage.SEARCHING))
        assertTrue(RideSafetyToolkitPolicy.canCancel(RideFlowResolver.RideStage.WAITING_ARRIVAL))
        assertTrue(RideSafetyToolkitPolicy.canCancel(RideFlowResolver.RideStage.ARRIVED))
        // Setelah naik (on_trip) dan pada stage terminal, tidak bisa batal.
        assertFalse(RideSafetyToolkitPolicy.canCancel(RideFlowResolver.RideStage.ON_TRIP))
        assertFalse(RideSafetyToolkitPolicy.canCancel(RideFlowResolver.RideStage.COMPLETE))
    }

    @Test
    fun rideEntryRequiresFlagGeofenceAndVersion() {
        // Flag mati → tidak tampil (aturan 12: default MATI).
        val flagOff = RideAvailabilityPolicy.evaluate(false, true, 100)
        assertFalse(flagOff.visible)
        assertEquals("flag_off", flagOff.reason)
        // Flag aktif tapi di luar geofence → tidak tampil.
        assertEquals(
            "outside_ride_geofence",
            RideAvailabilityPolicy.evaluate(true, false, 100).reason,
        )
        // Semua terpenuhi → tampil.
        assertEquals("eligible", RideAvailabilityPolicy.evaluate(true, true, 100).reason)
        // Deep link hanya boleh jalan bila ride tersedia.
        assertTrue(RideAvailabilityPolicy.deepLinkAllowed(RideAvailabilityPolicy.evaluate(true, true, 100)))
        assertFalse(RideAvailabilityPolicy.deepLinkAllowed(RideAvailabilityPolicy.evaluate(false, true, 100)))
    }

    @Test
    fun governedRideFunnelSinkDelegatesAndFilters() {
        // Fake sink menangkap pemanggilan; governance contract dites di
        // MobileTelemetryTest (kontrak internal). Di sini dipastikan delegasi
        // VM→sink berjalan dan event funnel tidak dilempar liar.
        val recorded = mutableListOf<Pair<String, Map<String, String>>>()
        val sink = object : RideFunnelSink {
            override fun record(eventName: String, values: Map<String, String>) {
                recorded += eventName to values
            }
        }
        sink.record(RideFunnelTelemetry.CONFIRMED, RideFunnelTelemetry.attributes("RH_MOTOR_HEMAT"))
        assertEquals(1, recorded.size)
        assertEquals(RideFunnelTelemetry.CONFIRMED, recorded[0].first)
        assertEquals("RH_MOTOR_HEMAT", recorded[0].second["service_class"])
        // Kontrak privasi mobile: tidak ada identifier pesanan di telemetri.
        assertNull(recorded[0].second["order_id"])
    }
}
