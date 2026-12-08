package com.tembus.customer.ui.screens.ride

import java.util.Locale
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-025 C12 acceptance criteria (paket 06): pembatalan ride menampilkan
 * kebijakan biaya dari server (bukan hitungan klien), hanya bisa dikirim
 * dengan alasan yang sah, dan memakai satu idempotency key per percobaan.
 */
class RideCancellationPolicyTest {

    private fun <T> withLocale(locale: Locale, block: () -> T): T {
        val previous = Locale.getDefault()
        return try {
            Locale.setDefault(locale)
            block()
        } finally {
            Locale.setDefault(previous)
        }
    }

    @Test
    fun feeLineNeverInventsAnAmount() {
        // Server belum mengirim nominal → jangan mengarang angka.
        assertEquals(
            RideCancellationPolicy.FeeState.UNKNOWN,
            RideCancellationPolicy.feeState(null),
        )
        assertEquals(
            RideCancellationPolicy.FeeState.UNKNOWN,
            RideCancellationPolicy.feeState(RideCancellationPolicy.Terms(feeIdr = null)),
        )

        withLocale(Locale("id", "ID")) {
            assertTrue(RideCancellationPolicy.feeLine(null).contains("dikonfirmasi server"))
            // Server menyatakan gratis → tampil eksplisit, bukan nol tanpa konteks.
            assertTrue(
                RideCancellationPolicy.feeLine(RideCancellationPolicy.Terms(feeIdr = 0))
                    .contains("Tidak ada biaya")
            )
            // Nominal dari server dipakai apa adanya (Rupiah utuh).
            val charged = RideCancellationPolicy.feeLine(RideCancellationPolicy.Terms(feeIdr = 5_000))
            assertTrue(charged.contains("Rp5000"))
            assertEquals(
                "Biaya pembatalan Rp5000",
                charged.trim(),
            )
        }

        assertEquals(
            RideCancellationPolicy.FeeState.FREE,
            RideCancellationPolicy.feeState(RideCancellationPolicy.Terms(feeIdr = 0)),
        )

        // Teks EN tersedia untuk semua state biaya (bukan hanya ID).
        withLocale(Locale.ENGLISH) {
            assertEquals(
                "No cancellation fee for this cancellation.",
                RideCancellationPolicy.feeLine(RideCancellationPolicy.Terms(feeIdr = 0)),
            )
            assertTrue(RideCancellationPolicy.feeLine(null).contains("confirmed by the server"))
        }
    }

    @Test
    fun submitGateRequiresReasonOnlineAndCancellableStage() {
        val ok = RideCancellationPolicy.evaluateSubmitGate(
            selectedReasonId = "change_of_mind",
            stage = RideFlowResolver.RideStage.SEARCHING,
            submitting = false,
            isOnline = true,
        )
        assertTrue(ok.enabled)
        assertNull(ok.reason)

        assertEquals(
            "reason_required",
            RideCancellationPolicy.evaluateSubmitGate(
                selectedReasonId = null,
                stage = RideFlowResolver.RideStage.SEARCHING,
                submitting = false,
                isOnline = true,
            ).reason,
        )
        assertEquals(
            "unknown_reason",
            RideCancellationPolicy.evaluateSubmitGate(
                selectedReasonId = "drop_me_anywhere",
                stage = RideFlowResolver.RideStage.SEARCHING,
                submitting = false,
                isOnline = true,
            ).reason,
        )
        assertEquals(
            "offline",
            RideCancellationPolicy.evaluateSubmitGate(
                selectedReasonId = "driver_too_far",
                stage = RideFlowResolver.RideStage.WAITING_ARRIVAL,
                submitting = false,
                isOnline = false,
            ).reason,
        )
        assertEquals(
            "submitting",
            RideCancellationPolicy.evaluateSubmitGate(
                selectedReasonId = "driver_too_far",
                stage = RideFlowResolver.RideStage.WAITING_ARRIVAL,
                submitting = true,
                isOnline = true,
            ).reason,
        )
        // Setelah naik (on_trip) pembatalan tidak ditawarkan sama sekali.
        assertEquals(
            "stage_not_cancellable",
            RideCancellationPolicy.evaluateSubmitGate(
                selectedReasonId = "change_of_mind",
                stage = RideFlowResolver.RideStage.ON_TRIP,
                submitting = false,
                isOnline = true,
            ).reason,
        )
    }

    @Test
    fun reasonsStayCompatibleWithTheExistingPolicyAndLabels() {
        // Satu sumber kebenaran: daftar lama di RideSafetyToolkitPolicy harus
        // tetap sama supaya kontrak server tidak berubah tanpa sengaja.
        assertEquals(
            listOf("change_of_mind", "driver_too_far", "wrong_pickup", "booked_by_accident"),
            RideSafetyToolkitPolicy.CANCELLATION_REASONS,
        )
        assertEquals("change_of_mind", RideCancellationPolicy.defaultReasonId())
        assertEquals(
            RideCancellationPolicy.REASONS.size,
            RideCancellationPolicy.REASONS.map { it.id }.distinct().size,
        )
        withLocale(Locale("id", "ID")) {
            assertEquals("Berubah pikiran", RideCancellationPolicy.reasonLabel("change_of_mind"))
            // Alasan tak dikenal jatuh ke alasan pertama, bukan crash.
            assertEquals("Berubah pikiran", RideCancellationPolicy.reasonLabel("not_a_reason"))
        }
        withLocale(Locale.ENGLISH) {
            assertEquals("Changed my mind", RideCancellationPolicy.reasonLabel("change_of_mind"))
        }
    }

    @Test
    fun idempotencyKeyIsStablePerAttemptAndRotatesOnlyForNewAttempts() {
        val first = RideCancellationPolicy.idempotencyKeyForAttempt(null) { "key-1" }
        assertEquals("key-1", first)
        // Retry memakai key yang sama.
        assertEquals("key-1", RideCancellationPolicy.idempotencyKeyForAttempt(first) { "key-2" })
        // Percobaan baru (setelah kegagalan final) memutar key baru.
        assertEquals("key-2", RideCancellationPolicy.idempotencyKeyForAttempt(null) { "key-2" })
        assertNotEquals(first, "key-2")
    }

    @Test
    fun onlyConnectivityFailuresAreRetriedWithTheSameKey() {
        assertTrue(RideCancellationPolicy.isRetryableFailure(null))
        assertTrue(RideCancellationPolicy.isRetryableFailure("timeout"))
        assertTrue(RideCancellationPolicy.isRetryableFailure("Offline"))
        assertFalse(RideCancellationPolicy.isRetryableFailure("Order tidak bisa dibatalkan pada status ini"))
    }
}
