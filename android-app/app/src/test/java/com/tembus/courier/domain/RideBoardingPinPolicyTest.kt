package com.tembus.courier.domain

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * RH-028 AC3: a wrong PIN three times must show a locked state, not an endless
 * retry. The lock comes from the server (423), so the client is tested on both
 * halves: reading the status and closing the retry path.
 */
class RideBoardingPinPolicyTest {

    // --- server outcome mapping ---------------------------------------------

    @Test
    fun `each gate status maps to the outcome the driver needs to see`() {
        assertEquals(RideBoardingPinFailure.REQUIRED, RideBoardingPinPolicy.fromHttpStatus(400))
        assertEquals(RideBoardingPinFailure.INVALID, RideBoardingPinPolicy.fromHttpStatus(422))
        assertEquals(RideBoardingPinFailure.LOCKED, RideBoardingPinPolicy.fromHttpStatus(423))
        assertEquals(RideBoardingPinFailure.NONE, RideBoardingPinPolicy.fromHttpStatus(200))
        assertEquals(RideBoardingPinFailure.SERVER_ERROR, RideBoardingPinPolicy.fromHttpStatus(500))
        assertEquals(RideBoardingPinFailure.SERVER_ERROR, RideBoardingPinPolicy.fromHttpStatus(0))
    }

    @Test
    fun `an outage is not reported as a wrong PIN`() {
        // A driver seeing "PIN salah" during an outage would keep retyping a correct
        // PIN until the account locked. 500 must stay a server message.
        assertFalse(RideBoardingPinPolicy.message(RideBoardingPinFailure.SERVER_ERROR).contains("tidak cocok"))
        assertTrue(RideBoardingPinPolicy.message(RideBoardingPinFailure.SERVER_ERROR).contains("gangguan"))
    }

    // --- PIN shape -----------------------------------------------------------

    @Test
    fun `only four digits is a valid PIN`() {
        assertTrue(RideBoardingPinPolicy.isValidPin("0042"))
        assertTrue(RideBoardingPinPolicy.isValidPin("9999"))
        assertFalse(RideBoardingPinPolicy.isValidPin("042"))
        assertFalse(RideBoardingPinPolicy.isValidPin("00423"))
        assertFalse(RideBoardingPinPolicy.isValidPin("00a2"))
        assertFalse(RideBoardingPinPolicy.isValidPin(null))
        assertFalse(RideBoardingPinPolicy.isValidPin(""))
    }

    @Test
    fun `a leading zero survives normalization`() {
        // Parsing to Int would turn 0042 into 42 and reject every such passenger.
        assertEquals("0042", RideBoardingPinPolicy.normalizeInput("0042"))
        assertEquals("0042", RideBoardingPinPolicy.normalizeInput(" 0-0 4 2 "))
        assertEquals("0042", RideBoardingPinPolicy.normalizeInput("00429"))
        assertEquals("", RideBoardingPinPolicy.normalizeInput("abcd"))
    }

    // --- submit gate ---------------------------------------------------------

    @Test
    fun `submit is closed while incomplete, submitting, or locked`() {
        assertTrue(RideBoardingPinPolicy.canSubmit("0042", submitting = false, locked = false))
        assertFalse(RideBoardingPinPolicy.canSubmit("004", submitting = false, locked = false))
        assertFalse(RideBoardingPinPolicy.canSubmit("0042", submitting = true, locked = false))
        assertFalse(RideBoardingPinPolicy.canSubmit("0042", submitting = false, locked = true))
    }

    // --- lock is terminal ----------------------------------------------------

    @Test
    fun `locked stops retrying and points at support`() {
        assertTrue(RideBoardingPinPolicy.isTerminal(RideBoardingPinFailure.LOCKED))
        assertFalse(RideBoardingPinPolicy.canRetry(RideBoardingPinFailure.LOCKED))
        val message = RideBoardingPinPolicy.message(RideBoardingPinFailure.LOCKED)
        assertTrue(message.contains("terkunci"))
        assertTrue(message.contains("dukungan"))
    }

    @Test
    fun `a wrong PIN stays retryable and counts down the attempts`() {
        assertTrue(RideBoardingPinPolicy.canRetry(RideBoardingPinFailure.INVALID))
        assertFalse(RideBoardingPinPolicy.isTerminal(RideBoardingPinFailure.INVALID))
        // Follows MAX_ATTEMPTS so tuning the policy does not turn this into a
        // description of the old number.
        assertTrue(
            RideBoardingPinPolicy.message(RideBoardingPinFailure.INVALID, attemptsUsed = 1)
                .contains("Sisa kesempatan: ${RideBoardingPinPolicy.MAX_ATTEMPTS - 1}")
        )
        assertTrue(
            RideBoardingPinPolicy.message(RideBoardingPinFailure.INVALID, attemptsUsed = 3).contains("tidak cocok")
        )
    }

    @Test
    fun `a missing PIN asks for four digits instead of blaming the passenger`() {
        assertTrue(RideBoardingPinPolicy.canRetry(RideBoardingPinFailure.REQUIRED))
        assertTrue(RideBoardingPinPolicy.message(RideBoardingPinFailure.REQUIRED).contains("4 angka"))
    }

    // --- countdown -----------------------------------------------------------

    @Test
    fun `lock countdown never goes negative`() {
        assertEquals(0, RideBoardingPinPolicy.lockRemainingSeconds(1_000L, 5_000L))
        assertEquals(0, RideBoardingPinPolicy.lockRemainingSeconds(null, 5_000L))
        assertEquals(60, RideBoardingPinPolicy.lockRemainingSeconds(65_000L, 5_000L))
    }

    @Test
    fun `countdown rounds up so a sub-second remainder is still shown`() {
        assertEquals(1, RideBoardingPinPolicy.lockRemainingSeconds(5_001L, 5_000L))
        assertEquals("Coba lagi dalam 0:01", RideBoardingPinPolicy.lockCountdownLabel(5_001L, 5_000L))
        assertEquals("Coba lagi dalam 15:00", RideBoardingPinPolicy.lockCountdownLabel(905_000L, 5_000L))
        assertEquals("", RideBoardingPinPolicy.lockCountdownLabel(5_000L, 5_000L))
    }

    // --- privacy -------------------------------------------------------------

    @Test
    fun `a valid PIN is never written to a log`() {
        assertEquals("••••", RideBoardingPinPolicy.redactForLog("0042"))
        // An invalid value is not echoed either: it may be a misplaced real PIN.
        assertEquals("", RideBoardingPinPolicy.redactForLog("004"))
        assertEquals("", RideBoardingPinPolicy.redactForLog(null))
    }
}
