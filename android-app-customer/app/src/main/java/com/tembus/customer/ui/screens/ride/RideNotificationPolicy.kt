package com.tembus.customer.ui.screens.ride

/**
 * RH-024 butir 8 (paket 06): notifikasi ride. Murni supaya bisa dites tanpa
 * perangkat dan service FCM tidak menyimpan string ride yang tersebar.
 */
object RideNotificationPolicy {

    const val DRIVER_FOUND = "ride_driver_found"
    const val DRIVER_ARRIVED = "ride_driver_arrived"
    const val TRIP_STARTED = "ride_trip_started"
    const val TRIP_COMPLETED = "ride_trip_completed"

    data class Message(val title: String, val body: String)

    /**
     * null berarti bukan notifikasi ride; pemanggil memakai jalur lama.
     * PIN hanya jadi pengingat di layar notifikasi, tidak pernah di-log.
     */
    fun messageFor(type: String?, data: Map<String, String> = emptyMap()): Message? =
        when (type) {
            DRIVER_FOUND -> Message(
                title = "Driver ditemukan",
                body = "Driver menuju titik jemput. Cek nama, plat, dan model kendaraan di aplikasi.",
            )
            DRIVER_ARRIVED -> Message(
                title = "Driver tiba",
                body = data["boarding_pin"]?.takeIf { it.isNotBlank() }
                    ?.let { "Tunjukkan PIN $it ke driver sebelum naik." }
                    ?: "Tunjukkan PIN naik ke driver sebelum naik.",
            )
            TRIP_STARTED -> Message(
                title = "Perjalanan dimulai",
                body = "Perjalanan menuju tujuan sudah dimulai.",
            )
            TRIP_COMPLETED -> Message(
                title = "Perjalanan selesai",
                body = "Perjalanan selesai. Tarif final dan struk ada di aplikasi.",
            )
            else -> null
        }
}
