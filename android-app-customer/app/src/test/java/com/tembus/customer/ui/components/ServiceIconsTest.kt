package com.tembus.customer.ui.components

import org.junit.Assert.assertEquals
import org.junit.Test

class ServiceIconsTest {
    @Test
    fun primaryServiceCodesResolveToCanonicalLabels() {
        assertEquals("Paket Instan", getTembusServiceLabel("on_demand"))
        assertEquals("Ekspedisi Antar Kota", getTembusServiceLabel("regular"))
        assertEquals("Food", getTembusServiceLabel("food_delivery"))
        assertEquals("Tambal Ban Mobil", getTembusServiceLabel("tambal_ban_mobil"))
        assertEquals("Towing Motor", getTembusServiceLabel("towing_motor"))
        assertEquals("TEMBUS Ride", getTembusServiceLabel("ride_hailing"))
        assertEquals("Layanan TEMBUS", getTembusServiceLabel("unknown_service"))
    }

    @Test
    fun homeServiceSpecsUseTheSameCanonicalLabels() {
        assertEquals("Paket Instan", TembusServiceIcons.PaketInstan.label)
        assertEquals("Food", TembusServiceIcons.Food.label)
        assertEquals("Ekspedisi Antar Kota", TembusServiceIcons.EkspedisiAntarKota.label)
        assertEquals("Tambal Ban", TembusServiceIcons.TambalBan.label)
        assertEquals("Towing", TembusServiceIcons.Towing.label)
    }

    @Test
    fun largeSlotsCarryReal3dArtInsteadOfGlyphs() {
        assertEquals(com.tembus.customer.R.drawable.ic_3d_food, TembusServiceIcons.Food.imageRes)
        assertEquals(com.tembus.customer.R.drawable.ic_3d_ride_motor, TembusServiceIcons.Ride.imageRes)
        assertEquals(com.tembus.customer.R.drawable.ic_3d_tambal_ban, TembusServiceIcons.TambalBan.imageRes)
        assertEquals(com.tembus.customer.R.drawable.ic_3d_towing, TembusServiceIcons.Towing.imageRes)
        assertEquals(com.tembus.customer.R.drawable.ic_3d_kirim_paket, TembusServiceIcons.PaketInstan.imageRes)
        assertEquals(com.tembus.customer.R.drawable.ic_3d_ekspedisi, TembusServiceIcons.EkspedisiAntarKota.imageRes)
        // Layanan tak dikenal tidak boleh meminjam art layanan lain.
        assertEquals(null, TembusServiceIcons.Unknown.imageRes)
    }

    @Test
    fun rideClassesResolveToCorporateLabelsAndDistinct3dIcons() {
        assertEquals("TEMBUS Motor EV", getTembusRideClassLabel("RH_MOTOR_EV"))
        assertEquals("TEMBUS Motor Hemat", getTembusRideClassLabel("RH_MOTOR_HEMAT"))
        assertEquals("TEMBUS Motor Nyaman", getTembusRideClassLabel("RH_MOTOR_NYAMAN"))
        assertEquals(com.tembus.customer.R.drawable.ic_3d_ride_motor_ev, getTembusRideClassImageRes("RH_MOTOR_EV"))
        assertEquals(com.tembus.customer.R.drawable.ic_3d_ride_motor, getTembusRideClassImageRes("RH_MOTOR_HEMAT"))
        assertEquals(com.tembus.customer.R.drawable.ic_3d_ride_motor_nyaman, getTembusRideClassImageRes("RH_MOTOR_NYAMAN"))
    }
}
