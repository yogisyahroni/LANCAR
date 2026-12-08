package com.tembus.customer.ui.screens.booking

import com.tembus.customer.data.model.CustomerAddress
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * UX-BKG-1: chip alamat tersimpan diurutkan favorit → terakhir dipakai →
 * frekuensi pemakaian, sehingga alamat paling relevan tampil duluan.
 */
class SavedAddressOrderingTest {

    private fun address(
        id: String,
        favorite: Boolean = false,
        lastUsed: String? = null,
        usage: Int = 0
    ) = CustomerAddress(
        id = id,
        label = id,
        address = "Jl. Test $id",
        lat = -6.2,
        lng = 106.8,
        kind = "receiver",
        isFavorite = favorite,
        usageCount = usage,
        lastUsedAt = lastUsed,
    )

    @Test
    fun favoritesComeFirst() {
        val sorted = SavedAddressOrdering.sort(
            listOf(
                address("rumah", lastUsed = "2026-12-08T10:00:00Z", usage = 9),
                address("kantor-fav", favorite = true, lastUsed = "2026-12-01T10:00:00Z", usage = 1),
            )
        )
        assertEquals("kantor-fav", sorted.first().id)
    }

    @Test
    fun mostRecentlyUsedComesBeforeOlderAndUnused() {
        val sorted = SavedAddressOrdering.sort(
            listOf(
                address("lama", lastUsed = "2026-01-01T10:00:00Z", usage = 99),
                address("baru", lastUsed = "2026-12-08T10:00:00Z", usage = 1),
                address("tanpa-usage"),
            )
        )
        assertEquals(listOf("baru", "lama", "tanpa-usage"), sorted.map { it.id })
    }

    @Test
    fun usageCountBreaksTie() {
        val sorted = SavedAddressOrdering.sort(
            listOf(
                address("jarang", lastUsed = "2026-12-08T10:00:00Z", usage = 1),
                address("sering", lastUsed = "2026-12-08T10:00:00Z", usage = 12),
            )
        )
        assertEquals("sering", sorted.first().id)
    }

    @Test
    fun neverMutatesOriginalList() {
        val original = listOf(address("a"), address("b", favorite = true))
        val sorted = SavedAddressOrdering.sort(original)
        assertEquals("a", original.first().id)
        assertEquals("b", sorted.first().id)
    }
}
