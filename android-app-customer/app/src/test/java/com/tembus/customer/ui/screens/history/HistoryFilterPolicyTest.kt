package com.tembus.customer.ui.screens.history

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * UX-HIST-1: setiap chip harus mengubah konten yang terlihat secara konsisten.
 */
class HistoryFilterPolicyTest {

    @Test
    fun chipListMatchesUiOrder() {
        assertEquals(
            listOf("Semua", "Berlangsung", "Selesai", "Dibatalkan"),
            HistoryFilterPolicy.chips
        )
    }

    @Test
    fun berlangsungShowsOnlyActiveSection() {
        assertTrue(HistoryFilterPolicy.showsActiveSection("Berlangsung"))
        assertFalse(HistoryFilterPolicy.showsHistorySection("Berlangsung"))
        assertTrue(HistoryFilterPolicy.showsActiveEmptyState("Berlangsung"))
    }

    @Test
    fun terminalFiltersShowOnlyHistory() {
        listOf("Selesai", "Dibatalkan").forEach { filter ->
            assertFalse(HistoryFilterPolicy.showsActiveSection(filter))
            assertTrue(HistoryFilterPolicy.showsHistorySection(filter))
            assertFalse(HistoryFilterPolicy.showsActiveEmptyState(filter))
        }
    }

    @Test
    fun semuaShowsBothSections() {
        assertTrue(HistoryFilterPolicy.showsActiveSection("Semua"))
        assertTrue(HistoryFilterPolicy.showsHistorySection("Semua"))
        assertFalse(HistoryFilterPolicy.showsActiveEmptyState("Semua"))
    }
}
