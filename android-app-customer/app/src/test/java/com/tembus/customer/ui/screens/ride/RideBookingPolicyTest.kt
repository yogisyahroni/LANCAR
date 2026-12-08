package com.tembus.customer.ui.screens.ride

import com.tembus.customer.data.model.RideQuote
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-023 acceptance criteria (paket 06): quote kedaluwarsa, idempotency key
 * stabil saat retry, dan state error/confirm gate.
 */
class RideBookingPolicyTest {

    private fun quote(expiresInMs: Long, now: Long = 1_000_000L): RideQuote =
        RideQuote(
            estimateId = "est-1",
            expiresAt = java.time.Instant.ofEpochMilli(now + expiresInMs).toString(),
        )

    @Test
    fun quoteWithoutIdOrExpiryIsNotUsable() {
        assertFalse(RideBookingPolicy.isQuoteUsable(null, 0L))
        assertFalse(RideBookingPolicy.isQuoteUsable(RideQuote(estimateId = ""), 0L))
        assertFalse(RideBookingPolicy.isQuoteUsable(RideQuote(estimateId = "e"), 0L))
    }

    @Test
    fun quoteIsUsableOnlyBeyondTheClientExpiryMargin() {
        val now = 1_000_000L
        // 60 detik lagi > margin 30 detik → masih boleh.
        assertTrue(RideBookingPolicy.isQuoteUsable(quote(60_000L, now), now))
        // 20 detik lagi < margin → sudah dianggap kedaluwarsa di klien.
        assertFalse(RideBookingPolicy.isQuoteUsable(quote(20_000L, now), now))
        // Sudah lewat.
        assertFalse(RideBookingPolicy.isQuoteUsable(quote(-1L, now), now))
    }

    @Test
    fun locationChangeTriggersRequoteViaFingerprint() {
        val a = RideBookingPolicy.quoteInputFingerprint(
            -6.2, 106.8, -6.3, 106.9, "RH_MOTOR_HEMAT", null,
        )
        val same = RideBookingPolicy.quoteInputFingerprint(
            -6.2, 106.8, -6.3, 106.9, "rh_motor_hemat", null,
        )
        val moved = RideBookingPolicy.quoteInputFingerprint(
            -6.21, 106.8, -6.3, 106.9, "RH_MOTOR_HEMAT", null,
        )
        val promo = RideBookingPolicy.quoteInputFingerprint(
            -6.2, 106.8, -6.3, 106.9, "RH_MOTOR_HEMAT", "HEMAT10",
        )
        // Kode kelas case-insensitive; input lokasi beda 6 desimal dianggap beda.
        assertEquals(a, same)
        assertTrue(RideBookingPolicy.requiresRequote(a, moved))
        assertTrue(RideBookingPolicy.requiresRequote(a, promo))
        assertTrue(RideBookingPolicy.requiresRequote(null, a))
        assertFalse(RideBookingPolicy.requiresRequote(a, a))
    }

    @Test
    fun idempotencyKeyIsStableAcrossRetriesAndFreshPerAttempt() {
        val first = RideBookingPolicy.idempotencyKeyForAttempt(null) { "key-1" }
        assertEquals("key-1", first)
        // Retry memakai key yang SAMA.
        assertEquals("key-1", RideBookingPolicy.idempotencyKeyForAttempt(first) { "key-2" })
        // Key kosong/blank dianggap tidak ada.
        assertEquals("key-3", RideBookingPolicy.idempotencyKeyForAttempt("   ") { "key-3" })
    }

    @Test
    fun idempotencyKeyRotatesOnlyAfterFailureOrQuoteChange() {
        assertTrue(RideBookingPolicy.shouldRotateIdempotencyKey(previousAttemptFailed = true, quoteChanged = false))
        assertTrue(RideBookingPolicy.shouldRotateIdempotencyKey(previousAttemptFailed = false, quoteChanged = true))
        assertFalse(RideBookingPolicy.shouldRotateIdempotencyKey(previousAttemptFailed = false, quoteChanged = false))
    }

    @Test
    fun confirmGateBlocksEveryErrorStateWithAClearReason() {
        val now = 1_000_000L
        val good = RideBookingPolicy.BookingState.CONFIRM
        assertTrue(RideBookingPolicy.evaluateConfirmGate(good, true, true, quote(60_000L, now), now).enabled)

        assertEquals(
            "offline",
            RideBookingPolicy.evaluateConfirmGate(good, false, true, quote(60_000L, now), now).disabledReason,
        )
        assertEquals(
            "outside_ride_geofence",
            RideBookingPolicy.evaluateConfirmGate(good, true, false, quote(60_000L, now), now).disabledReason,
        )
        assertEquals(
            "submitting",
            RideBookingPolicy.evaluateConfirmGate(RideBookingPolicy.BookingState.SUBMITTING, true, true, quote(60_000L, now), now).disabledReason,
        )
        assertEquals(
            "payment_failed",
            RideBookingPolicy.evaluateConfirmGate(RideBookingPolicy.BookingState.PAYMENT_FAILED, true, true, quote(60_000L, now), now).disabledReason,
        )
        assertEquals(
            "quote_expired",
            RideBookingPolicy.evaluateConfirmGate(good, true, true, quote(10_000L, now), now).disabledReason,
        )
        assertNull(RideBookingPolicy.evaluateConfirmGate(good, true, true, quote(60_000L, now), now).disabledReason)
    }

    @Test
    fun malformedExpiryFailsClosed() {
        assertFalse(
            RideBookingPolicy.isQuoteUsable(
                RideQuote(estimateId = "e", expiresAt = "not-a-date"),
                0L,
            ),
        )
    }
}
