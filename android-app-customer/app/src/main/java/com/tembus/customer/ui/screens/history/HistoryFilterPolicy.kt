package com.tembus.customer.ui.screens.history

/**
 * UX-HIST-1: semantik chip filter layar Aktivitas, dipisah dari UI agar
 * konsisten dan teruji.
 *
 * Aturan:
 * - "Berlangsung" menampilkan HANYA section pesanan aktif (section riwayat
 *   disembunyikan, termasuk empty state-nya) — chip yang dipilih harus
 *   mengubah konten sesuai ekspektasi.
 * - "Selesai" / "Dibatalkan" menampilkan HANYA riwayat (section aktif disembunyikan).
 * - "Semua" menampilkan keduanya.
 */
object HistoryFilterPolicy {
    const val CHIP_SEMUA = "Semua"
    const val CHIP_BERLANGSUNG = "Berlangsung"
    const val CHIP_SELESAI = "Selesai"
    const val CHIP_DIBATALKAN = "Dibatalkan"

    val chips: List<String> = listOf(CHIP_SEMUA, CHIP_BERLANGSUNG, CHIP_SELESAI, CHIP_DIBATALKAN)

    fun showsActiveSection(filter: String): Boolean =
        filter != CHIP_SELESAI && filter != CHIP_DIBATALKAN

    fun showsHistorySection(filter: String): Boolean = filter != CHIP_BERLANGSUNG

    fun showsActiveEmptyState(filter: String): Boolean = filter == CHIP_BERLANGSUNG
}
