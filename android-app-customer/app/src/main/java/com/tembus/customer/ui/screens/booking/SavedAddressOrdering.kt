package com.tembus.customer.ui.screens.booking

import com.tembus.customer.data.model.CustomerAddress

/**
 * UX-BKG-1: urutan chip "Alamat tersimpan" di picker booking.
 *
 * Standar industri (Gojek/Grab): alamat yang paling relevan tampil duluan.
 * Server sudah melacak `is_favorite`, `last_used_at`, dan `usage_count`; klien
 * tinggal mengurutkan tanpa menambah state baru:
 * 1. Favorit di atas.
 * 2. Terakhir dipakai — ISO-8601 dari satu server dengan format konsisten
 *    membandingkan leksikografis dengan benar; null/kosong paling belakang.
 * 3. Frekuensi pemakaian tertinggi.
 *
 * Daftar asli tidak dimutasi.
 */
object SavedAddressOrdering {
    fun sort(addresses: List<CustomerAddress>): List<CustomerAddress> =
        addresses.sortedWith(
            compareByDescending<CustomerAddress> { it.isFavorite }
                .thenByDescending { lastUsedKey(it.lastUsedAt) }
                .thenByDescending { it.usageCount }
        )

    /** Kunci urutan last-used: string ISO-8601 apa adanya, kosong = "" (terbawah). */
    internal fun lastUsedKey(raw: String?): String = raw?.trim().orEmpty()
}
