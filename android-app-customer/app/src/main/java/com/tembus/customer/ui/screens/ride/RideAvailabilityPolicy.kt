package com.tembus.customer.ui.screens.ride

/**
 * RH-022 (paket 06): kebijakan ketersediaan ride-hailing di aplikasi customer.
 * Murni tanpa framework Android supaya keputusan bisa dites JUnit.
 *
 * Entri ride di grid layanan / beranda dinamis dan deep link ride hanya boleh
 * aktif bila SEMUA terpenuhi:
 *  1. feature flag ride aktif (`RIDE_HAILING_ENABLED`, default MATI — aturan
 *     12 indeks: fitur ride dikunci flag dan default MATI di semua lingkungan),
 *  2. pengguna berada dalam geofence ride (titik terakhir di dalam salah satu
 *     zona ride yang diizinkan server),
 *  3. versi aplikasi memenuhi syarat minimum (RH-032 mengunci angkanya;
 *     default menerima semua versi build ini sampai angka final ditetapkan).
 */
object RideAvailabilityPolicy {

    /** Kunci feature flag kanonis untuk ride-hailing di aplikasi customer. */
    const val FEATURE_FLAG_KEY = "ride_hailing_enabled"

    /** Kode kategori layanan kanonis dari server. */
    const val SERVICE_CODE = "ride_hailing"

    /**
     * Versi aplikasi minimum untuk melihat ride. UNVERIFIED (2.21): angka
     * final diset oleh RH-032; nilai 0 berarti tidak ada syarat versi.
     */
    const val MIN_SUPPORTED_VERSION_CODE: Int = 0

    /**
     * Keputusan ketersediaan untuk satu pengguna.
     */
    data class Availability(
        val visible: Boolean,
        val reason: String,
    )

    /**
     * @param flagEnabled nilai feature flag dari FeatureFlagManager.
     * @param inRideGeofence true bila posisi terakhir pengguna berada di dalam
     *   zona ride (server mengirim daftar zona; kosong berarti tidak ada zona
     *   aktif sehingga ride tidak boleh tampil).
     * @param appVersionCode versi aplikasi saat ini.
     */
    fun evaluate(
        flagEnabled: Boolean,
        inRideGeofence: Boolean,
        appVersionCode: Int,
    ): Availability = when {
        !flagEnabled -> Availability(false, "flag_off")
        !inRideGeofence -> Availability(false, "outside_ride_geofence")
        appVersionCode < MIN_SUPPORTED_VERSION_CODE -> Availability(false, "app_version_below_minimum")
        else -> Availability(true, "eligible")
    }

    /**
     * Deep link ride (`tembus://ride/home`) hanya boleh dijalankan bila ride
     * tersedia. Ketika tidak tersedia, deep link ditolak dengan aman (null)
     * sehingga pengguna tetap di layar semula, bukan jatuh ke layar rusak.
     */
    fun deepLinkAllowed(availability: Availability): Boolean = availability.visible
}
