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
    const val CANCELLED = "ride_cancelled"

    data class Message(val title: String, val body: String)

    /**
     * null berarti bukan notifikasi ride; pemanggil memakai jalur lama.
     *
     * Nilai PIN TIDAK PERNAH dibaca dari payload push (RH-011): PIN hanya
     * berasal dari respons server pada layar cek kendaraan, sehingga payload
     * push yang dipalsukan tidak bisa menampilkan PIN palsu ke penumpang.
     */
    @Suppress("UNUSED_PARAMETER")
    fun messageFor(type: String?, data: Map<String, String> = emptyMap()): Message? =
        when (type) {
            DRIVER_FOUND -> Message(
                title = "Driver ditemukan",
                body = "Driver menuju titik jemput. Cek nama, plat, dan model kendaraan di aplikasi.",
            )
            DRIVER_ARRIVED -> Message(
                title = "Driver tiba",
                body = "Buka aplikasi dan tunjukkan PIN naik ke driver sebelum naik.",
            )
            TRIP_STARTED -> Message(
                title = "Perjalanan dimulai",
                body = "Perjalanan menuju tujuan sudah dimulai.",
            )
            TRIP_COMPLETED -> Message(
                title = "Perjalanan selesai",
                body = "Perjalanan selesai. Tarif final dan struk ada di aplikasi.",
            )
            CANCELLED -> Message(
                title = "Perjalanan dibatalkan",
                body = "Perjalanan dibatalkan. Cek status dan biaya yang berlaku di aplikasi.",
            )
            else -> null
        }
}
