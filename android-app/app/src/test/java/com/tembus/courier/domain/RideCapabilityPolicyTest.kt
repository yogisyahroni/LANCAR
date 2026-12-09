package com.tembus.courier.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-026: one test per application state, plus the two client-side invariants that
 * must hold no matter what the server sends — no raw NIK and no capture before
 * consent.
 */
class RideCapabilityPolicyTest {

    private fun app(
        state: RideApplicationState,
        attemptsUsed: Int = 0,
        maxAttempts: Int = RideCapabilityPolicy.DEFAULT_MAX_ATTEMPTS,
        inManualReview: Boolean = false,
        documentsExpireAtMillis: Long? = null,
        reasons: List<String> = emptyList()
    ) = RideCapabilityApplication(
        state = state,
        rejectionReasons = reasons,
        attemptsUsed = attemptsUsed,
        maxAttempts = maxAttempts,
        inManualReview = inManualReview,
        documentsExpireAtMillis = documentsExpireAtMillis,
        vehicleClass = "RH_MOTOR_HEMAT"
    )

    private val now = 1_000_000L

    // --- server status mapping ----------------------------------------------

    @Test
    fun `every server status maps to a state a driver can act on`() {
        assertEquals(RideApplicationState.NOT_STARTED, RideCapabilityPolicy.fromServerStatus(null))
        assertEquals(RideApplicationState.NOT_STARTED, RideCapabilityPolicy.fromServerStatus(""))

        assertEquals(RideApplicationState.PENDING, RideCapabilityPolicy.fromServerStatus("pending_review"))
        assertEquals(RideApplicationState.PENDING, RideCapabilityPolicy.fromServerStatus("in_review"))

        assertEquals(RideApplicationState.REJECTED, RideCapabilityPolicy.fromServerStatus("rejected"))
        assertEquals(RideApplicationState.NEEDS_FIX, RideCapabilityPolicy.fromServerStatus("documents_ineligible"))
        assertEquals(RideApplicationState.NEEDS_FIX, RideCapabilityPolicy.fromServerStatus("vehicle_ineligible"))

        assertEquals(RideApplicationState.APPROVED, RideCapabilityPolicy.fromServerStatus("enabled"))
        assertEquals(RideApplicationState.EXPIRED, RideCapabilityPolicy.fromServerStatus("expired"))
    }

    @Test
    fun `an unknown status is never treated as permission to drive`() {
        assertEquals(RideApplicationState.NEEDS_FIX, RideCapabilityPolicy.fromServerStatus("some_future_status"))
        assertEquals(RideApplicationState.NEEDS_FIX, RideCapabilityPolicy.fromServerStatus("enabled", isEligible = false))
    }

    // --- one test per state --------------------------------------------------

    @Test
    fun `not started asks the driver to complete the application`() {
        val application = app(RideApplicationState.NOT_STARTED)
        assertFalse(RideCapabilityPolicy.canAcceptTrips(application, now))
        assertTrue(RideCapabilityPolicy.statusHeadline(application, now).contains("Belum"))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("verifikasi wajah"))
        // Nothing was submitted yet, so there is no reason list to show.
        assertTrue(RideCapabilityPolicy.reasonLines(application).isEmpty())
    }

    @Test
    fun `pending says it is under review and offers no resubmit button`() {
        val application = app(RideApplicationState.PENDING)
        assertFalse(RideCapabilityPolicy.canAcceptTrips(application, now))
        assertFalse(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("diterima"))
    }

    @Test
    fun `pending in manual review tells the driver not to resend`() {
        val application = app(RideApplicationState.PENDING, inManualReview = true)
        assertFalse(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("review manual"))
    }

    @Test
    fun `needs fix shows the reason and the remaining attempts`() {
        val application = app(
            RideApplicationState.NEEDS_FIX,
            attemptsUsed = 1,
            reasons = listOf("Foto STNK tidak terbaca", "Selfie tidak cocok dengan KTP")
        )
        assertEquals(
            listOf("Foto STNK tidak terbaca", "Selfie tidak cocok dengan KTP"),
            RideCapabilityPolicy.reasonLines(application)
        )
        assertEquals(2, RideCapabilityPolicy.attemptsRemaining(application))
        assertTrue(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("Sisa percobaan: 2"))
        assertFalse(RideCapabilityPolicy.canAcceptTrips(application, now))
    }

    @Test
    fun `rejected with attempts left still allows one more submission`() {
        val application = app(RideApplicationState.REJECTED, attemptsUsed = 2)
        assertTrue(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("Sisa percobaan: 1"))
    }

    @Test
    fun `exhausted attempts stop resubmission instead of looping`() {
        val application = app(RideApplicationState.REJECTED, attemptsUsed = 3)
        assertFalse(RideCapabilityPolicy.canResubmit(application, now))
        assertEquals(0, RideCapabilityPolicy.attemptsRemaining(application))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("percobaan habis"))
    }

    @Test
    fun `approved can accept trips`() {
        val application = app(RideApplicationState.APPROVED)
        assertTrue(RideCapabilityPolicy.canAcceptTrips(application, now))
        assertFalse(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusHeadline(application, now).contains("Siap"))
    }

    @Test
    fun `expired documents stop an approved driver from accepting trips`() {
        val application = app(RideApplicationState.APPROVED, documentsExpireAtMillis = now - 1)
        assertEquals(RideApplicationState.EXPIRED, RideCapabilityPolicy.effectiveState(application, now))
        assertFalse(RideCapabilityPolicy.canAcceptTrips(application, now))
        assertTrue(RideCapabilityPolicy.statusDetail(application, now).contains("SIM/STNK"))
    }

    @Test
    fun `a document expiry in the future does not block the driver`() {
        val application = app(RideApplicationState.APPROVED, documentsExpireAtMillis = now + 86_400_000L)
        assertTrue(RideCapabilityPolicy.canAcceptTrips(application, now))
    }

    @Test
    fun `expired capability can be re-applied once documents are renewed`() {
        val application = app(RideApplicationState.EXPIRED)
        assertTrue(RideCapabilityPolicy.canResubmit(application, now))
        assertTrue(RideCapabilityPolicy.statusHeadline(application, now).contains("kedaluwarsa"))
    }

    // --- privacy: no raw NIK ever -------------------------------------------

    @Test
    fun `NIK is masked to a prefix and suffix`() {
        val masked = RideCapabilityPolicy.maskNik("3174012507900001")
        assertEquals("3174••••••••0001", masked)
        assertFalse(masked.contains("01250790"))
    }

    @Test
    fun `short or malformed NIK never echoes back`() {
        assertEquals("••••", RideCapabilityPolicy.maskNik("1234"))
        assertEquals("", RideCapabilityPolicy.maskNik(null))
        assertEquals("", RideCapabilityPolicy.maskNik(""))
        // Five digits is below the visible-prefix threshold, so nothing leaks.
        assertFalse(RideCapabilityPolicy.maskNik("12345").contains("12345"))
    }

    @Test
    fun `spaces and dashes in a pasted NIK are stripped before masking`() {
        assertEquals("3174••••••••0001", RideCapabilityPolicy.maskNik("3174-0125-0790-0001"))
        assertEquals("3174••••••••0001", RideCapabilityPolicy.maskNik("3174 0125 0790 0001"))
    }

    @Test
    fun `the log form is the same mask so the two can never drift apart`() {
        assertEquals(
            RideCapabilityPolicy.maskNik("3174012507900001"),
            RideCapabilityPolicy.redactNikForLog("3174012507900001")
        )
    }

    // --- consent -------------------------------------------------------------

    @Test
    fun `identity capture stays closed until consent is recorded`() {
        assertFalse(RideCapabilityPolicy.canStartIdentityCapture(consentRecorded = false))
        assertTrue(RideCapabilityPolicy.canStartIdentityCapture(consentRecorded = true))
    }

    @Test
    fun `consent copy states that raw NIK is not stored`() {
        assertTrue(RideCapabilityPolicy.consentCopy().any { it.contains("NIK mentah tidak disimpan") })
        assertEquals("ride-identity-consent-v1", RideCapabilityPolicy.CONSENT_VERSION)
    }
}
