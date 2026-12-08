package com.tembus.customer.ui.screens.main

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * UX-SRC-2: intent matching universal search harus jujur — query yang tidak
 * match menghasilkan daftar kosong (memicu state "Tidak ada hasil untuk …"),
 * bukan daftar statis yang sama dengan layar awal.
 */
class TembusUniversalSearchIntentTest {

    @Test
    fun blankQueryShowsAllIntents() {
        assertEquals(TEMBUS_SEARCH_INTENTS.size, resolveTembusSearchIntents("").size)
        assertEquals(TEMBUS_SEARCH_INTENTS.size, resolveTembusSearchIntents("   ").size)
    }

    @Test
    fun foodKeywordsMatchFoodIntent() {
        val matches = resolveTembusSearchIntents("makanan")
        assertEquals(1, matches.size)
        assertEquals("food_delivery", matches.first().code)
    }

    @Test
    fun courierKeywordsMatchEmergencyIntents() {
        val matches = resolveTembusSearchIntents("bocor")
        assertEquals(listOf("tambal_ban"), matches.map { it.code })
    }

    @Test
    fun unmatchedQueryReturnsEmptyList() {
        // Tidak ada intent yang cocok → UI menampilkan "Tidak ada hasil untuk …"
        assertTrue(resolveTembusSearchIntents("zzzqqqxxx").isEmpty())
    }
}
