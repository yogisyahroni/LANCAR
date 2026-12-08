package com.tembus.customer.ui.screens.ride

/**
 * RH-022 (paket 06): nama event telemetri funnel ride. Murni agar nama event
 * konsisten antara VM, layar, dan backend analitik — dan bisa dites tanpa
 * perangkat. Event funnel wajib dari lingkup RH-022: lihat layar, pilih kelas,
 * konfirmasi, driver ditemukan, selesai, batal, error.
 */
object RideFunnelTelemetry {

    const val SCREEN_VIEW = "ride_screen_view"
    const val CLASS_SELECTED = "ride_class_selected"
    const val CONFIRMED = "ride_booking_confirmed"
    const val DRIVER_FOUND = "ride_driver_found"
    const val COMPLETED = "ride_trip_completed"
    const val CANCELLED = "ride_booking_cancelled"
    const val ERROR = "ride_flow_error"

    /** Layar funnel yang melaporkan [SCREEN_VIEW]. */
    object Screen {
        const val HOME = "ride_home"
        const val CLASS_SELECT = "ride_class_select"
        const val CONFIRM = "ride_confirm"
        const val SEARCHING = "ride_searching"
        const val DRIVER_FOUND = "ride_driver_found"
        const val TRIP = "ride_trip"
        const val COMPLETE = "ride_complete"
        const val SAFETY_SETTINGS = "ride_safety_settings"
    }

    /** Atribut standar yang mengikuti setiap event funnel ride. */
    fun attributes(orderId: String? = null, serviceClass: String? = null): Map<String, String> {
        val attrs = mutableMapOf<String, String>()
        if (!orderId.isNullOrBlank()) attrs["order_id"] = orderId
        if (!serviceClass.isNullOrBlank()) attrs["service_class"] = serviceClass
        return attrs
    }
}

/**
 * RH-022: pintu funnel yang bisa di-fake di unit test ViewModel. Implementasi
 * produksinya mendelegasikan ke kontrak governance MobileTelemetry.
 */
interface RideFunnelSink {
    fun record(eventName: String, values: Map<String, String>)
}

@javax.inject.Singleton
class GovernedRideFunnelSink @javax.inject.Inject constructor(
    private val telemetry: com.tembus.customer.util.MobileTelemetry,
) : RideFunnelSink {
    override fun record(eventName: String, values: Map<String, String>) {
        telemetry.rideFunnelEvent(eventName, values)
    }
}
