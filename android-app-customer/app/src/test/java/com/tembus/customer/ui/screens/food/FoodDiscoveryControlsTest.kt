package com.tembus.customer.ui.screens.food

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * UX-FOOD-1: filter dan urutan discovery food harus konsep terpisah. Nilai
 * urutan harus cocok dengan whitelist server-side `setDiscoverySort`
 * ("distance", "rating", "popular", "recent", "favorites").
 */
class FoodDiscoveryControlsTest {

    @Test
    fun sortValuesStayWithinServerWhitelist() {
        val whitelist = setOf("distance", "rating", "popular", "recent", "favorites")
        FoodDiscoveryControls.sortOptions.forEach { (value, _) ->
            assertTrue("$value harus ada di whitelist server", value in whitelist)
        }
    }

    @Test
    fun filterAndSortDoNotOverlap() {
        val filterKeys = FoodDiscoveryControls.filterOptions.map { it.first }.toSet()
        val sortKeys = FoodDiscoveryControls.sortOptions.map { it.first }.toSet()
        assertTrue(filterKeys.intersect(sortKeys).isEmpty())
    }

    @Test
    fun halalFilterIsASetFilterNotASort() {
        assertEquals(listOf("all", "halal_certified"), FoodDiscoveryControls.filterOptions.map { it.first })
        assertTrue("favorites" !in FoodDiscoveryControls.filterOptions.map { it.first })
    }
}
