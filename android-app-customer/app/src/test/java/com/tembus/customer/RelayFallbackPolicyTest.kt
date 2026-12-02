package com.tembus.customer.ui.screens.call

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** PARITY-2026-006: without a media relay the call UI must point the user at order chat. */
class RelayFallbackPolicyTest {

    @Test
    fun showsFallbackWhileCallIsStillActionable() {
        InAppCallState.entries
            .filter { it !in setOf(InAppCallState.ENDED, InAppCallState.MISSED, InAppCallState.FAILED) }
            .forEach { state ->
                assertTrue("relay warning harus tampil pada state $state", shouldShowRelayFallback(relayAvailable = false, callState = state))
            }
    }

    @Test
    fun hidesFallbackOnceCallIsOver() {
        listOf(InAppCallState.ENDED, InAppCallState.MISSED, InAppCallState.FAILED).forEach { state ->
            assertFalse("relay warning tidak relevan pada state $state", shouldShowRelayFallback(relayAvailable = false, callState = state))
        }
    }

    @Test
    fun hidesFallbackWhenRelayExists() {
        InAppCallState.entries.forEach { state ->
            assertFalse("relay tersedia, warning tidak boleh tampil pada $state", shouldShowRelayFallback(relayAvailable = true, callState = state))
        }
    }
}
